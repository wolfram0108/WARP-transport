// Package orchestrator is the single owner of WARP transport state. It runs
// the pure core event loop, executes emitted effects through adapters
// (kernelnet, discovery worker, meow, provision), persists state, writes the
// diagnostic journal and serves the existing frontend API contract.
package orchestrator

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	mathrand "math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/discovery"
	"warp-transport/internal/domain"
	"warp-transport/internal/history"
	"warp-transport/internal/kernelnet"
	"warp-transport/internal/localdns"
	"warp-transport/internal/meow"
	"warp-transport/internal/provision"
	"warp-transport/internal/recorder"
	"warp-transport/internal/settings"
	"warp-transport/internal/storage"
)

// Orchestrator owns the machine loop and adapters.
type Orchestrator struct {
	version    string
	instanceID string
	rec        *recorder.Recorder
	store      *storage.Store
	kernel     *kernelnet.Adapter
	hist       *history.Store
	engine     *meow.Engine
	events     chan core.Event
	done       chan struct{}
	stopCh     chan struct{}

	mu            sync.Mutex
	machine       *core.Machine
	subs          map[chan []byte]struct{}
	lastPublished []byte
	lastStateJSON []byte
	historyRev    uint64
	startupErr    string

	cfgMu    sync.RWMutex
	settings settings.Settings
	provider *provision.Provider
	worker   *discovery.Worker

	engineMu        sync.Mutex
	engineStarting  bool
	engineEpoch     uint64
	reconfiguring   bool
	engineRestartAt time.Time

	probeMu      sync.Mutex
	probeCancels map[string]context.CancelFunc
	activeProbe  string

	vlessMu sync.Mutex

	rngMu sync.Mutex
	rng   *mathrand.Rand

	dnsMu  sync.Mutex
	dnsSrv *localdns.Server

	wg sync.WaitGroup
}

func newInstanceID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// New builds the orchestrator from persisted state and product settings.
func New(version string) (*Orchestrator, error) {
	s := settings.Load()
	id := newInstanceID()
	rec, err := recorder.Open(recorder.Options{
		Path: domain.EventsFile, MaxBytes: s.LogMaxBytes, Keep: s.LogKeep,
		RingSize: 256, Instance: id, AppVersion: version,
	})
	if err != nil {
		return nil, fmt.Errorf("open journal: %w", err)
	}
	st := storage.New()
	kernel := kernelnet.New(id)
	engine := meow.NewEngine(s)
	provider := provision.NewProvider(s)
	hist, herr := history.New(filepath.Join(domain.RunDir, "history"))
	if herr != nil {
		log.Printf("history disabled: %v", herr)
		hist = nil
	} else {
		hist.SetLimits(s.AvailabilityMaxBytes, s.AvailabilityKeep)
	}

	// Startup ownership inspection and cleanup of our own leftovers.
	recovered, recErr := kernel.Recover()
	startupErr := ""
	if recErr != nil {
		startupErr = recErr.Error()
		log.Printf("startup ownership check: %v", recErr)
	}

	fresh := false
	if _, err := os.Stat(st.StatePath); os.IsNotExist(err) {
		fresh = true
	}
	state, err := st.LoadState()
	if err != nil {
		rec.Stop("state_load_failed")
		return nil, err
	}
	profiles, err := st.LoadProfiles()
	if err != nil {
		rec.Stop("profiles_load_failed")
		return nil, err
	}
	seed := core.Seed{
		Epoch: state.Epoch, Running: state.Running, Autostart: state.Autostart,
		Slots: state.Slots, Pool: state.Pool, Endpoints: state.Endpoints, Vless: state.Vless,
	}
	if fresh {
		seed.Running = true
	}
	if recErr != nil {
		seed.Running = false
	}
	machine := core.NewMachine(paramsFromSettings(s), seed, profiles, time.Now().UTC())
	o := &Orchestrator{
		version: version, instanceID: id, rec: rec, store: st, kernel: kernel, hist: hist, engine: engine,
		events: make(chan core.Event, 512), done: make(chan struct{}), stopCh: make(chan struct{}),
		machine: machine, subs: map[chan []byte]struct{}{}, startupErr: startupErr,
		settings: s, provider: provider, worker: discovery.NewWorker(kernel, s),
		probeCancels: map[string]context.CancelFunc{},
		rng:          mathrand.New(mathrand.NewSource(time.Now().UnixNano())),
	}
	engine.OnCoreExit = func(reason string) {
		o.engineMu.Lock()
		o.engineRestartAt = time.Now().Add(time.Duration(o.getSettings().CheckIntervalSeconds) * time.Second)
		o.engineMu.Unlock()
		o.post(core.EvCoreExit{At: time.Now().UTC(), Reason: reason})
	}
	startFields := map[string]any{
		"version": version, "arch": runtimeArch(), "recovered_ownership": recovered,
	}
	for k, v := range hostInfoFields() {
		startFields[k] = v
	}
	rec.Start(startFields)
	for _, name := range recovered {
		rec.Write("error", map[string]any{"class": "startup_recovered", "object": name})
	}
	if recErr != nil {
		rec.Write("error", map[string]any{"class": "ownership_conflict", "detail": startupErr})
	}
	return o, nil
}

// Version returns the daemon version string.
func (o *Orchestrator) Version() string { return o.version }

// JournalTail returns the recent structured journal events for diagnostics.
func (o *Orchestrator) JournalTail() []map[string]any { return o.rec.SeekRing() }

// InstanceID returns the run identifier.
func (o *Orchestrator) InstanceID() string { return o.instanceID }

// StartupError returns the ownership conflict description, if any.
func (o *Orchestrator) StartupError() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.startupErr
}

func (o *Orchestrator) post(ev core.Event) bool {
	select {
	case o.events <- ev:
		return true
	case <-o.stopCh:
		return false
	}
}

func (o *Orchestrator) getSettings() settings.Settings {
	o.cfgMu.RLock()
	defer o.cfgMu.RUnlock()
	return o.settings
}

func (o *Orchestrator) getProvider() *provision.Provider {
	o.cfgMu.RLock()
	defer o.cfgMu.RUnlock()
	return o.provider
}

// Run is the single event loop. It returns after ctx cancellation and cleanup.
func (o *Orchestrator) Run(ctx context.Context) {
	defer close(o.done)
	o.mu.Lock()
	o.persistAndPublishLocked(time.Now().UTC())
	o.mu.Unlock()
	o.startLocalDNS()
	go o.tickLoop(ctx)
	o.maybeEnsureEngine()
	for {
		select {
		case <-ctx.Done():
			// Unblock workers that deliver events, then let in-flight
			// effects finish before tearing down shared resources.
			close(o.stopCh)
			if !o.waitWorkers(30 * time.Second) {
				log.Printf("shutdown: background workers still running after safeguard")
			}
			o.shutdown()
			return
		case ev := <-o.events:
			o.handleEvent(ctx, ev)
			o.maybeEnsureEngine()
		}
	}
}

// Wait blocks until the loop has exited.
func (o *Orchestrator) Wait() { <-o.done }

// waitWorkers waits up to timeout for in-flight effect goroutines.
func (o *Orchestrator) waitWorkers(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		o.wg.Wait()
		close(done)
	}()
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}

func (o *Orchestrator) tickLoop(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			select {
			case o.events <- core.EvTick{Now: now.UTC()}:
			default:
			}
		}
	}
}

func (o *Orchestrator) handleEvent(ctx context.Context, ev core.Event) {
	if _, ok := ev.(core.EvVlessLinksChanged); ok {
		o.engineMu.Lock()
		o.reconfiguring = true
		o.engineEpoch++
		o.engineMu.Unlock()
		o.engine.Stop()
		o.mu.Lock()
		wasReady := o.machine.CoreReady()
		o.mu.Unlock()
		if wasReady {
			o.handleEvent(ctx, core.EvCoreExit{At: time.Now().UTC(), Reason: "reconfigure"})
		}
	}
	o.mu.Lock()
	effects := o.machine.Apply(ev)
	journal := o.machine.TakeJournal()
	now := time.Now().UTC()
	persisted := o.machine.Persisted()
	transitioned := false
	for _, j := range journal {
		o.rec.Write(j.Kind, j.Fields)
		switch j.Kind {
		case "w_check", "v_check", "state_transition", "selector_change", "candidate_verified":
			o.historyRev++
		}
		if j.Kind == "state_transition" {
			transitioned = true
		}
		if j.Kind == "w_check" && o.hist != nil {
			if slotName, ok := j.Fields["slot"].(string); ok && slotName != "probe" {
				slot := domain.SlotID(slotName)
				if ep := persisted.Slots[slot]; ep != nil && ep.Endpoint != "" {
					okv, _ := j.Fields["ok"].(bool)
					lat, _ := j.Fields["latency_ms"].(int)
					o.hist.Add(now, ep.Endpoint, okv, lat)
				}
			}
		}
	}
	o.persistAndPublishLocked(now)
	poolCount := len(persisted.Pool)
	o.mu.Unlock()
	if transitioned {
		o.writeResourceSample(poolCount)
	}
	o.executeEffects(ctx, effects)
	if _, ok := ev.(core.EvVlessLinksChanged); ok {
		o.engineMu.Lock()
		o.reconfiguring = false
		o.engineRestartAt = time.Now()
		o.engineMu.Unlock()
		o.maybeEnsureEngine()
	}
}

// writeResourceSample records one OBSERVABILITY resource_sample on a state
// transition. Counts come from the ownership manifest and the engine
// supervisor; reads never alter decisions or block the state loop.
func (o *Orchestrator) writeResourceSample(poolCount int) {
	ownIfaces, ownRules := 0, 0
	if o.kernel != nil && o.kernel.Manifest != nil {
		for _, ent := range o.kernel.Manifest.Entries() {
			switch ent.Kind {
			case kernelnet.KindInterface:
				ownIfaces++
			case kernelnet.KindRule:
				ownRules++
			}
		}
	}
	ownProcs := 0
	if o.engine != nil && o.engine.Running() {
		ownProcs = 1
	}
	o.rec.Write("resource_sample", resourceSampleFields(poolCount, ownIfaces, ownRules, ownProcs))
}

func (o *Orchestrator) persistAndPublishLocked(now time.Time) {
	p := o.machine.Persisted()
	st := storage.State{
		SchemaVersion: domain.SchemaVersion, Epoch: p.Epoch, Running: p.Running, Autostart: p.Autostart,
		Slots: p.Slots, Pool: p.Pool, Endpoints: p.Endpoints, Vless: p.Vless,
	}
	if b, err := json.Marshal(st); err == nil {
		if !bytes.Equal(b, o.lastStateJSON) {
			if err := o.store.SaveState(st); err != nil {
				o.rec.Write("error", map[string]any{"class": "state_save_failed"})
			} else {
				o.lastStateJSON = b
			}
		}
	}
	snap := o.buildSnapshotLocked(now)
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	if bytes.Equal(data, o.lastPublished) {
		return
	}
	o.lastPublished = data
	for ch := range o.subs {
		select {
		case ch <- data:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- data:
			default:
			}
		}
	}
}

// Subscribe registers an SSE/state waiter and returns an initial snapshot.
func (o *Orchestrator) Subscribe() (chan []byte, []byte) {
	ch := make(chan []byte, 4)
	o.mu.Lock()
	o.subs[ch] = struct{}{}
	initial, _ := json.Marshal(o.buildSnapshotLocked(time.Now().UTC()))
	o.mu.Unlock()
	return ch, initial
}

// Unsubscribe removes a subscriber.
func (o *Orchestrator) Unsubscribe(ch chan []byte) {
	o.mu.Lock()
	delete(o.subs, ch)
	o.mu.Unlock()
}

func (o *Orchestrator) shutdown() {
	o.engine.Stop()
	o.stopLocalDNS()
	o.probeMu.Lock()
	for _, cancel := range o.probeCancels {
		cancel()
	}
	o.probeCancels = map[string]context.CancelFunc{}
	o.probeMu.Unlock()
	for _, s := range domain.Slots() {
		o.mu.Lock()
		slotState := o.machine.Persisted().Slots[s].State
		o.mu.Unlock()
		cctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := o.kernel.Close(cctx, kernelnet.SlotTarget(s)); err != nil && slotState != domain.StateEmpty {
			log.Printf("shutdown close slot %s: %v", s, err)
		}
		cancel()
	}
	cctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	if err := o.kernel.Close(cctx, kernelnet.ProbeTarget()); err != nil {
		log.Printf("shutdown close probe: %v", err)
	}
	cancel()
	o.rec.Stop("shutdown")
}

func runtimeArch() string {
	if v := os.Getenv("WT_ARCH"); v != "" {
		return v
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func (o *Orchestrator) currentRNG() *mathrand.Rand {
	o.rngMu.Lock()
	defer o.rngMu.Unlock()
	return o.rng
}

// dnsMark returns the routing mark of a slot that can currently carry the
// local DNS queries: the Active slot first, then any W-verified service slot.
func (o *Orchestrator) dnsMark() (uint32, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	p := o.machine.Persisted()
	best := domain.SlotID("")
	rank := 0
	for _, s := range domain.Slots() {
		sl := p.Slots[s]
		if sl == nil || sl.W != domain.CheckOK {
			continue
		}
		r := 0
		switch sl.State {
		case domain.StateActive:
			r = 5
		case domain.StateActivating:
			r = 4
		case domain.StateStandby:
			r = 3
		case domain.StateVerifyingV:
			r = 2
		case domain.StateWarpReady:
			r = 1
		}
		if r > rank {
			rank = r
			best = s
		}
	}
	if best == "" {
		return 0, false
	}
	return best.FWMark(), true
}

func (o *Orchestrator) stopLocalDNS() {
	o.dnsMu.Lock()
	srv := o.dnsSrv
	o.dnsSrv = nil
	o.dnsMu.Unlock()
	if srv != nil {
		srv.Close()
	}
}

func (o *Orchestrator) startLocalDNS() {
	s := o.getSettings()
	o.dnsMu.Lock()
	defer o.dnsMu.Unlock()
	if o.dnsSrv != nil {
		return
	}
	timeout := time.Duration(s.ProbeTimeoutSeconds) * time.Second
	srv := &localdns.Server{
		Listen: s.DNSListen, Port: s.DNSListenPort,
		Upstream: s.DNSUpstream, UpstreamPort: s.DNSUpstreamPort,
		Timeout: timeout, Mark: o.dnsMark,
	}
	if err := srv.Start(context.Background()); err != nil {
		log.Printf("local dns %s:%d: %v", s.DNSListen, s.DNSListenPort, err)
		o.rec.Write("error", map[string]any{"class": "local_dns_bind_failed"})
		return
	}
	o.dnsSrv = srv
}

func (o *Orchestrator) restartLocalDNS() {
	o.stopLocalDNS()
	o.startLocalDNS()
}
