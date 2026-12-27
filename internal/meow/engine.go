package meow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

// Engine supervises the meow process and owns the fixed generated config.
type Engine struct {
	mu       sync.Mutex
	Settings settings.Settings
	Client   *Client

	// OnCoreExit is invoked on an unexpected process exit only.
	OnCoreExit func(reason string)

	cmd      *exec.Cmd
	done     chan struct{}
	running  bool
	stopping bool
	logFile  *os.File
}

// NewEngine creates an engine supervisor using settings paths.
func NewEngine(s settings.Settings) *Engine {
	return &Engine{Settings: s, Client: NewClient(s.ClashAPIController)}
}

// UpdateSettings replaces the settings used by the next engine start.
func (e *Engine) UpdateSettings(s settings.Settings) {
	e.mu.Lock()
	e.Settings = s
	e.mu.Unlock()
}

// ConfigPath returns the generated engine config path.
func (e *Engine) ConfigPath() string { return domain.MeowConfigFile }

// WriteConfig renders and atomically writes the engine YAML (0600).
func (e *Engine) WriteConfig(links []domain.VLESSLink) error {
	yaml, err := RenderYAML(links, e.Settings.ProxyPort, e.Settings.ClashAPIController)
	if err != nil {
		return err
	}
	path := e.ConfigPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "meow.yaml.tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if name != "" {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(yaml); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	name = ""
	return nil
}

// Running reports whether the engine process is alive.
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Start writes the config, starts meow and waits for API readiness. Readiness
// is the HTTP /version signal (or process exit), never a fixed sleep.
func (e *Engine) Start(ctx context.Context, links []domain.VLESSLink) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return 0, errors.New("meow already running")
	}
	if err := e.WriteConfig(links); err != nil {
		return 0, err
	}
	bin := e.Settings.MeowBinary
	if bin == "" {
		return 0, errors.New("meow binary path is not configured")
	}
	if _, err := os.Stat(bin); err != nil {
		return 0, fmt.Errorf("meow binary unavailable: %w", err)
	}
	dataDir := filepath.Join(domain.RunDir, "meow")
	if e.Settings.MeowDir != "" && e.Settings.MeowDir != domain.RunDir {
		dataDir = e.Settings.MeowDir
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return 0, err
	}
	logPath := filepath.Join(domain.RunDir, "meow.log")
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, err
	}
	_ = lf.Chmod(0600)
	cmd := exec.Command(bin, "-d", dataDir, "-f", e.ConfigPath())
	cmd.Dir = dataDir
	cmd.Stdout = lf
	cmd.Stderr = lf
	if err := cmd.Start(); err != nil {
		lf.Close()
		return 0, fmt.Errorf("start meow: %w", err)
	}
	done := make(chan struct{})
	e.cmd = cmd
	e.done = done
	e.running = true
	e.stopping = false
	e.logFile = lf
	pid := cmd.Process.Pid
	go func() {
		err := cmd.Wait()
		close(done)
		e.mu.Lock()
		unexpected := !e.stopping
		if e.cmd == cmd {
			e.running = false
		}
		lf := e.logFile
		e.logFile = nil
		e.mu.Unlock()
		if lf != nil {
			_ = lf.Close()
		}
		if unexpected && e.OnCoreExit != nil {
			reason := "process_exit"
			if err != nil {
				reason = "process_exit: " + err.Error()
			}
			e.OnCoreExit(reason)
		}
	}()
	// Wait for the API readiness signal or early process exit.
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			e.stopLocked()
			return 0, ctx.Err()
		case <-done:
			return 0, errors.New("meow exited before API readiness")
		case <-ticker.C:
			if e.Client.Ready(ctx) {
				return pid, nil
			}
		}
	}
}

// Stop terminates the process if running. Intentional stops do not fire
// OnCoreExit.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
}

func (e *Engine) stopLocked() {
	if !e.running || e.cmd == nil || e.cmd.Process == nil {
		return
	}
	e.stopping = true
	cmd := e.cmd
	done := e.done
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	e.running = false
	e.stopping = false
}

// DrainOutcome is the adapter result mapped to EvDrainCompleted.
type DrainOutcome struct {
	Mode             domain.DrainMode
	Remaining        int
	Closed           int
	Forced           bool
	RemainingUnknown int
}

// Drain waits for old connections of a slot to finish (graceful) or closes
// them immediately (forced). A graceful drain is bounded by timeout and then
// falls back to forced close; it never waits longer than the safeguard.
func (e *Engine) Drain(ctx context.Context, slot domain.SlotID, mode domain.DrainMode, timeout time.Duration) DrainOutcome {
	out := DrainOutcome{Mode: mode}
	if !e.Running() {
		return out // engine down: no connections through the old slot exist
	}
	listCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	list, err := e.Client.Connections(listCtx)
	cancel()
	if err != nil {
		return out
	}
	mine := ConnectionsForSlot(list, slot)
	out.Remaining = len(mine)
	if len(mine) == 0 {
		return out
	}
	if mode == domain.DrainForced {
		out.Closed = e.closeConnections(mine)
		out.Forced = true
		e.refreshRemaining(&out, slot)
		return out
	}
	// graceful: wait for the connections to disappear via WS subscription.
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	wctx, wcancel := context.WithTimeout(context.Background(), timeout)
	defer wcancel()
	empty := make(chan struct{}, 1)
	watchErr := make(chan error, 1)
	go func() {
		err := e.Client.watchConnections(wctx, func(list []Connection) {
			if len(ConnectionsForSlot(list, slot)) == 0 {
				select {
				case empty <- struct{}{}:
				default:
				}
			}
		})
		watchErr <- err
	}()
	select {
	case <-empty:
		out.Remaining = 0
		return out
	case <-wctx.Done():
		// Safeguard expired: force close the rest.
	case err := <-watchErr:
		// WS unavailable/failed: poll the REST list until deadline.
		if err == nil {
			out.Remaining = 0
			return out
		}
		if e.waitPolled(wctx, slot) {
			out.Remaining = 0
			return out
		}
	}
	// Force-close whatever remains.
	lctx, lcancel := context.WithTimeout(context.Background(), 2*time.Second)
	list, err = e.Client.Connections(lctx)
	lcancel()
	if err != nil {
		out.Forced = true
		out.RemainingUnknown = out.Remaining
		return out
	}
	mine = ConnectionsForSlot(list, slot)
	if len(mine) == 0 {
		out.Remaining = 0
		return out
	}
	out.Closed = e.closeConnections(mine)
	out.Forced = true
	e.refreshRemaining(&out, slot)
	return out
}

func (e *Engine) waitPolled(ctx context.Context, slot domain.SlotID) bool {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			lctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			list, err := e.Client.Connections(lctx)
			cancel()
			if err == nil && len(ConnectionsForSlot(list, slot)) == 0 {
				return true
			}
		}
	}
}

func (e *Engine) closeConnections(mine []Connection) int {
	closed := 0
	for _, c := range mine {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := e.Client.CloseConnection(cctx, c.ID)
		cancel()
		if err == nil {
			closed++
		}
	}
	return closed
}

func (e *Engine) refreshRemaining(out *DrainOutcome, slot domain.SlotID) {
	lctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	list, err := e.Client.Connections(lctx)
	if err != nil {
		out.RemainingUnknown = out.Remaining - out.Closed
		return
	}
	out.Remaining = len(ConnectionsForSlot(list, slot))
}

var _ = json.Marshal
