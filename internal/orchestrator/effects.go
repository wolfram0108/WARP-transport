package orchestrator

import (
	"context"
	"errors"
	"log"
	mathrand "math/rand"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/domain"
	"warp-transport/internal/kernelnet"
	"warp-transport/internal/meow"
	"warp-transport/internal/provision"
	"warp-transport/internal/settings"
	"warp-transport/internal/wprobe"
)

// vlessTag resolves the engine proxy tag for a slot and configured link. An
// empty or unknown link ID falls back to the first link's tag.
func (o *Orchestrator) vlessTag(slot domain.SlotID, linkID string) string {
	o.mu.Lock()
	links := o.machine.Vless()
	o.mu.Unlock()
	for i, l := range links {
		if l.ID == linkID {
			return meow.VlessTagFor(slot, l.ID, i)
		}
	}
	return meow.VlessTag(slot)
}

func (o *Orchestrator) executeEffects(ctx context.Context, effects []core.Effect) {
	for _, eff := range effects {
		switch e := eff.(type) {
		case core.EffectSaveProfiles:
			if err := o.store.SaveProfiles(e.Bundle); err != nil {
				log.Printf("save profiles: %v", err)
				o.rec.Write("error", map[string]any{"class": "profiles_save_failed"})
			}
		case core.EffectPlanCandidates:
			s := o.getSettings()
			// DNS resolution for the configured endpoint host must not stall
			// the single state loop; the plan carries its search ID so a stale
			// result after cancellation is ignored by the core.
			o.wg.Add(1)
			go func(e core.EffectPlanCandidates, s settings.Settings) {
				defer o.wg.Done()
				hostEndpoints := resolveConfiguredEndpoints(ctx, s)
				rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
				list, exhausted := planCandidatesExtra(e, s, rng, hostEndpoints)
				if ctx.Err() != nil {
					return
				}
				o.post(core.EvCandidatesPlanned{SearchID: e.SearchID, Endpoints: list, Exhausted: exhausted})
			}(e, s)
		case core.EffectCancelSearch:
			o.cancelProbe(e.SearchID)
		case core.EffectProvisionProfile:
			o.startProvision(ctx, e)
		case core.EffectOpenSession:
			o.startOpen(ctx, e)
		case core.EffectCloseSession:
			o.startClose(ctx, e)
		case core.EffectVerifySession:
			o.startVerifyW(ctx, e)
		case core.EffectVerifyVless:
			o.startVerifyV(ctx, e)
		case core.EffectSelectSlot:
			o.startSelect(ctx, e)
		case core.EffectDrain:
			o.startDrain(ctx, e)
		case core.EffectProbeCandidate:
			o.startProbe(ctx, e)
		}
	}
}

func (o *Orchestrator) startProvision(ctx context.Context, e core.EffectProvisionProfile) {
	prov := o.getProvider()
	o.mu.Lock()
	cfgVer := o.machine.Epoch() + 1
	o.mu.Unlock()
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		prof, strategy, err := prov.Provision(ctx, e.Role, cfgVer)
		if err != nil {
			class := "provision_failed"
			var pe *provision.Error
			if errors.As(err, &pe) {
				class = pe.Class
			}
			o.post(core.EvProvisionResult{OpID: e.OpID, Role: e.Role, OK: false, Err: class, At: time.Now().UTC()})
			return
		}
		o.post(core.EvProvisionResult{OpID: e.OpID, Role: e.Role, OK: true, Profile: &prof, StrategyID: strategy, At: time.Now().UTC()})
	}()
}

func (o *Orchestrator) startOpen(ctx context.Context, e core.EffectOpenSession) {
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		req := kernelnet.OpenRequest{
			Target: kernelnet.SlotTarget(e.Slot), Generation: e.Gen, OpID: e.OpID,
			Endpoint: e.Endpoint, Profile: e.Profile,
		}
		if err := o.kernel.Open(ctx, req); err != nil {
			reason := "open_failed"
			var conflict *kernelnet.OwnershipConflictError
			if errors.As(err, &conflict) {
				reason = "ownership_conflict"
			}
			o.post(core.EvSlotOpenFailed{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, Reason: reason})
			return
		}
		o.post(core.EvSlotOpened{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen})
	}()
}

func (o *Orchestrator) startClose(ctx context.Context, e core.EffectCloseSession) {
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		cctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = ctx
		if err := o.kernel.Close(cctx, kernelnet.SlotTarget(e.Slot)); err != nil {
			reason := "close_failed"
			var conflict *kernelnet.OwnershipConflictError
			if errors.As(err, &conflict) {
				reason = "ownership_conflict"
			}
			o.post(core.EvSlotCloseFailed{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, Reason: reason})
			return
		}
		o.post(core.EvSlotClosed{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen})
	}()
}

func (o *Orchestrator) startVerifyW(ctx context.Context, e core.EffectVerifySession) {
	s := o.getSettings()
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		targets := s.ProbeTargets
		if len(targets) == 0 {
			targets = []string{s.ProbeHealthURL}
		}
		res := wprobe.CheckTargets(ctx, e.Slot.FWMark(), targets,
			time.Duration(s.ProbeTimeoutSeconds)*time.Second, time.Duration(s.ProbeDialTimeoutSeconds)*time.Second)
		o.post(core.EvWarpObserved{
			At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen,
			OK: res.OK, LatencyMS: res.LatencyMS, HTTPStatus: res.HTTPStatus, Reason: res.Reason, TargetID: res.TargetID,
		})
	}()
}

func (o *Orchestrator) startVerifyV(ctx context.Context, e core.EffectVerifyVless) {
	s := o.getSettings()
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		if !o.engine.Running() {
			o.post(core.EvVlessObserved{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, LinkID: e.LinkID, Tag: meow.VlessTag(e.Slot), OK: false, Reason: "core_not_ready"})
			return
		}
		tag := o.vlessTag(e.Slot, e.LinkID)
		vtimeout := s.VProbeTimeoutSeconds
		if vtimeout <= 0 {
			vtimeout = s.ProbeTimeoutSeconds
		}
		timeoutMS := vtimeout * 1000
		delay, ok, reason, _ := o.engine.Client.Delay(ctx, tag, s.ProbeHealthURL, timeoutMS)
		if !ok && !o.engine.Running() {
			reason = "core_not_ready"
		}
		o.post(core.EvVlessObserved{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, LinkID: e.LinkID, Tag: tag, OK: ok && reason == "ok", LatencyMS: delay, Reason: reason})
	}()
}

func (o *Orchestrator) startSelect(ctx context.Context, e core.EffectSelectSlot) {
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		if !o.engine.Running() {
			o.post(core.EvSelectorRejected{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, Reason: "core_not_ready"})
			return
		}
		target := meow.BlockTarget
		if e.Slot != "" {
			target = o.vlessTag(e.Slot, e.LinkID)
		}
		if err := o.engine.Client.Select(ctx, target); err != nil {
			o.post(core.EvSelectorRejected{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, Reason: "selector_api_error"})
			return
		}
		o.post(core.EvSelectorApplied{At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen})
	}()
}

func (o *Orchestrator) startDrain(ctx context.Context, e core.EffectDrain) {
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		out := o.engine.Drain(ctx, e.Slot, e.Mode, e.Timeout)
		o.post(core.EvDrainCompleted{
			At: time.Now().UTC(), OpID: e.OpID, Slot: e.Slot, Gen: e.Gen, Mode: e.Mode,
			Remaining: out.Remaining, Closed: out.Closed, Forced: out.Forced, RemainingUnknown: out.RemainingUnknown,
		})
	}()
}

func (o *Orchestrator) cancelProbe(searchID string) {
	o.probeMu.Lock()
	cancel := o.probeCancels[searchID]
	delete(o.probeCancels, searchID)
	o.probeMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (o *Orchestrator) startProbe(ctx context.Context, e core.EffectProbeCandidate) {
	o.mu.Lock()
	profile := o.machine.Profile(domain.ProfileProbe)
	links := o.machine.Vless()
	o.mu.Unlock()
	if profile == nil {
		o.post(core.EvCandidateFailed{OpID: e.OpID, SearchID: e.SearchID, Endpoint: e.Endpoint, Reason: "no_probe_profile", At: time.Now().UTC()})
		return
	}
	// Core guarantees one sequential probe; cancel any prior context anyway.
	o.probeMu.Lock()
	for id, cancel := range o.probeCancels {
		cancel()
		delete(o.probeCancels, id)
	}
	pctx, cancel := context.WithCancel(ctx)
	o.probeCancels[e.SearchID] = cancel
	o.probeMu.Unlock()
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		defer func() {
			o.probeMu.Lock()
			if c, ok := o.probeCancels[e.SearchID]; ok {
				_ = c
				delete(o.probeCancels, e.SearchID)
			}
			o.probeMu.Unlock()
			cancel()
		}()
		var verifyV func(context.Context) (int, string)
		if e.VerifyV {
			verifyV = func(ctx context.Context) (int, string) {
				if !o.engine.Running() {
					return 0, "core_not_ready"
				}
				s := o.getSettings()
				delay := o.engine.Client.ProbeCandidate(ctx, len(links), s.ProbeHealthURL, s.VProbeTimeoutSeconds*1000, e.Checks, e.LimitMS)
				if delay > 0 {
					return delay, ""
				}
				if !o.engine.Running() {
					return 0, "core_not_ready"
				}
				return 0, "probe_v_unhealthy"
			}
		}
		o.cfgMu.RLock()
		worker := o.worker
		o.cfgMu.RUnlock()
		res := worker.Probe(pctx, e.OpID, e.Endpoint, *profile, verifyV)
		if pctx.Err() != nil {
			return // cancelled search: the core has already discarded this run
		}
		if res.W.OK && (verifyV == nil || res.VLatencyMS > 0) {
			o.post(core.EvCandidateVerified{VLatencyMS: res.VLatencyMS, OpID: e.OpID, SearchID: e.SearchID, Endpoint: e.Endpoint, LatencyMS: res.W.LatencyMS, At: time.Now().UTC()})
			return
		}
		reason := res.Reason
		if reason == "" {
			reason = res.W.Reason
		}
		o.post(core.EvCandidateFailed{OpID: e.OpID, SearchID: e.SearchID, Endpoint: e.Endpoint, Reason: reason, At: time.Now().UTC()})
	}()
}

func (o *Orchestrator) maybeEnsureEngine() {
	o.engineMu.Lock()
	if o.engineStarting || o.reconfiguring || time.Now().Before(o.engineRestartAt) {
		o.engineMu.Unlock()
		return
	}
	o.mu.Lock()
	should := o.machine.Running() && o.startupErr == "" && len(o.machine.Vless()) > 0 && !o.machine.CoreReady()
	vless := o.machine.Vless()
	o.mu.Unlock()
	if !should || o.engine.Running() {
		o.engineMu.Unlock()
		return
	}
	o.engineStarting = true
	epoch := o.engineEpoch
	o.engineMu.Unlock()
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		s := o.getSettings()
		timeout := time.Duration(s.ProvisionTimeoutSeconds) * time.Second
		if timeout <= 0 {
			timeout = 20 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		pid, err := o.engine.Start(ctx, vless)
		o.engineMu.Lock()
		o.engineStarting = false
		if epoch != o.engineEpoch {
			if o.engine.Running() {
				o.engine.Stop()
			}
			o.engineMu.Unlock()
			o.maybeEnsureEngine()
			return
		}
		if err != nil {
			o.engineRestartAt = time.Now().Add(time.Duration(o.getSettings().CheckIntervalSeconds) * time.Second)
			o.engineMu.Unlock()
			o.post(core.EvCoreExit{At: time.Now().UTC(), Reason: "start_failed"})
			return
		}
		o.engineMu.Unlock()
		o.post(core.EvCoreReady{At: time.Now().UTC(), Pid: pid})
	}()
}
