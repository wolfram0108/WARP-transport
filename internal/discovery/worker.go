// Package discovery is the single sequential lightweight search worker. It
// owns only the temporary wtprobe1 interface for the duration of one candidate
// check; it never touches service slots.
package discovery

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"warp-transport/internal/domain"
	"warp-transport/internal/kernelnet"
	"warp-transport/internal/settings"
	"warp-transport/internal/wprobe"
)

// ProbeResult is the sanitized result of one candidate check.
type ProbeResult struct {
	VLatencyMS int
	W          wprobe.Result
	OpenFailed bool
	Reason     string
}

// Worker serializes candidate probing behind one probe interface.
type Worker struct {
	mu       sync.Mutex
	kernel   *kernelnet.Adapter
	settings settings.Settings
	gen      atomic.Uint64
}

// NewWorker creates the sequential probe worker.
func NewWorker(k *kernelnet.Adapter, s settings.Settings) *Worker {
	return &Worker{kernel: k, settings: s}
}

// Probe opens wtprobe1 with the probe profile, checks real HTTP data through
// the marked socket and always removes the temporary interface afterwards.
func (w *Worker) Probe(ctx context.Context, opID uint64, endpoint string, profile domain.Profile, verifyV func(context.Context) (int, string)) ProbeResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	sel := ctx.Err()
	if sel != nil {
		return ProbeResult{Reason: "canceled"}
	}
	gen := w.gen.Add(1)
	req := kernelnet.OpenRequest{Target: kernelnet.ProbeTarget(), Generation: gen, OpID: opID, Endpoint: endpoint, Profile: profile}
	if err := w.kernel.Open(ctx, req); err != nil {
		reason := "open_failed"
		if _, ok := err.(*kernelnet.OwnershipConflictError); ok {
			reason = "ownership_conflict"
		}
		log.Printf("discovery probe open %s failed: %s", endpoint, reason)
		return ProbeResult{OpenFailed: true, Reason: reason}
	}
	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := w.kernel.Close(cctx, kernelnet.ProbeTarget()); err != nil {
			// The ownership manifest keeps the intent, so the next open or
			// startup recovery retries cleanup; never leave it silently.
			log.Printf("discovery probe close failed: %v", err)
		}
	}()
	timeout := time.Duration(w.settings.ProbeTimeoutSeconds) * time.Second
	dial := time.Duration(w.settings.ProbeDialTimeoutSeconds) * time.Second
	targets := w.settings.ProbeTargets
	if len(targets) == 0 {
		targets = []string{w.settings.ProbeHealthURL}
	}
	res := wprobe.CheckTargets(ctx, domain.ProbeFWMark, targets, timeout, dial)
	result := ProbeResult{W: res, Reason: res.Reason}
	if res.OK && verifyV != nil {
		result.VLatencyMS, result.Reason = verifyV(ctx)
	}
	return result
}
