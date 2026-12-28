package core

import (
	"testing"
	"time"

	"warp-transport/internal/domain"
)

type harness struct {
	t   *testing.T
	m   *Machine
	now time.Time
	buf []Effect
}

func testParams() Params {
	return Params{
		ProbePeriod:       10 * time.Second,
		FailThresholdW:    2,
		FailThresholdV:    2,
		QuarantineBase:    30 * time.Second,
		QuarantineMax:     3600 * time.Second,
		CandidateTTL:      300 * time.Second,
		BootstrapTarget:   3,
		BootstrapDeadline: 180 * time.Second,
		BackgroundBatch:   10,
		CloseRetry:        2 * time.Second,
		DrainTimeout:      15 * time.Second,
		ProvisionRetry:    30 * time.Second,
	}
}

func testProfile(role domain.ProfileRole, gen uint64) domain.Profile {
	return domain.Profile{
		Role: role, Generation: gen, SchemaVersion: domain.SchemaVersion,
		PrivateKey: "cHJpdmF0ZQ==", PeerPublicKey: "cGVlcg==",
		Addresses: []string{"172.16.0.2/32", "2606:4700:110::2/128"},
		Amnezia:   domain.AmneziaParams{Jc: 6, Jmin: 10, Jmax: 50, H1: 1, H2: 2, H3: 3, H4: 4},
		MTU:       1280,
	}
}

func testBundle() domain.ProfileBundle {
	return domain.ProfileBundle{
		SchemaVersion: domain.SchemaVersion,
		Current: map[domain.ProfileRole]*domain.Profile{
			domain.ProfileSlotA: {Role: domain.ProfileSlotA, Generation: 1, PrivateKey: "a", PeerPublicKey: "p", Addresses: []string{"172.16.0.2/32"}, MTU: 1280},
			domain.ProfileSlotB: {Role: domain.ProfileSlotB, Generation: 1, PrivateKey: "b", PeerPublicKey: "p", Addresses: []string{"172.16.0.2/32"}, MTU: 1280},
			domain.ProfileProbe: {Role: domain.ProfileProbe, Generation: 1, PrivateKey: "q", PeerPublicKey: "p", Addresses: []string{"172.16.0.2/32"}, MTU: 1280},
		},
		Pending: map[domain.ProfileRole]*domain.Profile{},
		Retired: map[domain.ProfileRole][]domain.Profile{},
	}
}

func newHarness(t *testing.T, vless bool, coreReady bool) *harness {
	t.Helper()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	seed := Seed{Epoch: 1}
	pb := testBundle()
	if vless {
		seed.Vless = []domain.VLESSLink{{ID: "l1", URL: "vless://test"}}
	}
	m := NewMachine(testParams(), seed, pb, now)
	if coreReady {
		m.Apply(EvCoreReady{At: now, Pid: 100})
	}
	h := &harness{t: t, m: m, now: now}
	h.buf = append(h.buf, h.m.Apply(EvCmdStart{At: now})...)
	return h
}

func (h *harness) at(d time.Duration) time.Time {
	h.now = h.now.Add(d)
	return h.now
}

func (h *harness) apply(ev Event) []Effect {
	h.t.Helper()
	fx := h.m.Apply(ev)
	h.buf = append(h.buf, fx...)
	return fx
}

func (h *harness) take() []Effect {
	out := h.buf
	h.buf = nil
	return out
}

func (h *harness) tick(d time.Duration) []Effect {
	return h.apply(EvTick{Now: h.at(d)})
}

func effectsOfType[T any](fx []Effect) []T {
	var out []T
	for _, e := range fx {
		if v, ok := e.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

func firstOpen(fx []Effect, slot domain.SlotID) *EffectOpenSession {
	for _, e := range effectsOfType[EffectOpenSession](fx) {
		if e.Slot == slot {
			return &e
		}
	}
	return nil
}

func firstVerify(fx []Effect, slot domain.SlotID) *EffectVerifySession {
	for _, e := range effectsOfType[EffectVerifySession](fx) {
		if e.Slot == slot {
			return &e
		}
	}
	return nil
}

func firstVerifyV(fx []Effect, slot domain.SlotID) *EffectVerifyVless {
	for _, e := range effectsOfType[EffectVerifyVless](fx) {
		if e.Slot == slot {
			return &e
		}
	}
	return nil
}

func firstPlan(fx []Effect) *EffectPlanCandidates {
	list := effectsOfType[EffectPlanCandidates](fx)
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

func firstProbe(fx []Effect) *EffectProbeCandidate {
	list := effectsOfType[EffectProbeCandidate](fx)
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

func firstSelect(fx []Effect) *EffectSelectSlot {
	list := effectsOfType[EffectSelectSlot](fx)
	if len(list) == 0 {
		return nil
	}
	return &list[0]
}

// driveBootstrap runs a cold-start bootstrap search with three verified
// candidates at given latencies and returns effects after the third success.
func (h *harness) driveBootstrap(endpoints []string, latencies []int) []Effect {
	h.t.Helper()
	fx := h.take()
	plan := firstPlan(fx)
	if plan == nil {
		fx = h.apply(EvTick{Now: h.at(time.Second)})
		plan = firstPlan(fx)
	}
	if plan == nil {
		h.t.Fatalf("expected bootstrap plan request, got %#v", fx)
	}
	if plan.Mode != domain.SearchBootstrap {
		h.t.Fatalf("expected bootstrap mode, got %s", plan.Mode)
	}
	fx = h.apply(EvCandidatesPlanned{SearchID: plan.SearchID, Endpoints: endpoints})
	for i, ep := range endpoints {
		probe := firstProbe(fx)
		if probe == nil {
			h.t.Fatalf("expected probe effect for %s (i=%d), got %#v", ep, i, fx)
		}
		if probe.Endpoint != ep {
			h.t.Fatalf("probe order mismatch: got %s want %s", probe.Endpoint, ep)
		}
		fx = h.apply(EvCandidateVerified{OpID: probe.OpID, SearchID: probe.SearchID, Endpoint: ep, LatencyMS: latencies[i], At: h.at(time.Second)})
	}
	return fx
}

func (h *harness) openAndWarpReady(slot domain.SlotID) []Effect {
	h.t.Helper()
	op, ok := h.m.openOps[slot]
	if !ok {
		fx := h.apply(EvTick{Now: h.at(time.Second)})
		open := firstOpen(fx, slot)
		if open == nil {
			h.t.Fatalf("expected open for slot %s, got %#v", slot, fx)
		}
		op = open.OpID
	}
	gen := h.slot(slot).Generation
	fx := h.apply(EvSlotOpened{At: h.at(time.Second), OpID: op, Slot: slot, Gen: gen})
	verify := firstVerify(fx, slot)
	if verify == nil {
		h.t.Fatalf("expected W verify for slot %s, got %#v", slot, fx)
	}
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: verify.OpID, Slot: slot, Gen: verify.Gen, OK: true, LatencyMS: 120, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})
	return fx
}

func (h *harness) vOK(slot domain.SlotID, fx []Effect) []Effect {
	h.t.Helper()
	v := firstVerifyV(fx, slot)
	if v == nil {
		h.t.Fatalf("expected V verify for slot %s, got %#v", slot, fx)
	}
	return h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: slot, Gen: v.Gen, LinkID: v.LinkID, OK: true, LatencyMS: 150, Reason: "ok"})
}

func (h *harness) slot(s domain.SlotID) *domain.Slot { return h.m.slots[s] }

// --- S1 / bootstrap ---

func TestBootstrapStopsAtThreeAndRanksByLatency(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{120, 80, 100})
	if h.m.Search() != nil {
		t.Fatalf("bootstrap must stop immediately at three verified candidates")
	}
	if len(effectsOfType[EffectProbeCandidate](fx)) != 0 {
		t.Fatalf("no further probes after three verified")
	}
	openA := firstOpen(fx, domain.SlotA)
	openB := firstOpen(fx, domain.SlotB)
	if openA == nil || openB == nil {
		t.Fatalf("both slots must open after bootstrap, effects=%#v", fx)
	}
	if openA.Endpoint != "ep2:2408" {
		t.Fatalf("best latency candidate must go to primary slot first, got %s", openA.Endpoint)
	}
	if openB.Endpoint != "ep3:2408" {
		t.Fatalf("second candidate must go to reserve slot, got %s", openB.Endpoint)
	}
	h.openAndWarpReady(domain.SlotA)
	h.openAndWarpReady(domain.SlotB)
	if h.slot(domain.SlotA).State != domain.StateWarpReady || h.slot(domain.SlotB).State != domain.StateWarpReady {
		t.Fatalf("without VLESS slots must stay WarpReady, got A=%s B=%s", h.slot(domain.SlotA).State, h.slot(domain.SlotB).State)
	}
	// Third candidate remains as a verified lead in the pool.
	if len(h.m.pool) != 1 || h.m.pool[0].Endpoint != "ep1:2408" {
		t.Fatalf("third candidate must remain in pool, pool=%#v", h.m.pool)
	}
}

func TestHandshakeOnlyNotAccepted(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.take()
	if firstPlan(fx) == nil {
		fx = h.apply(EvTick{Now: h.at(time.Second)})
	}
	plan := firstPlan(fx)
	fx = h.apply(EvCandidatesPlanned{SearchID: plan.SearchID, Endpoints: []string{"ep1:2408", "ep2:2408"}})
	probe := firstProbe(fx)
	fx = h.apply(EvCandidateFailed{OpID: probe.OpID, SearchID: probe.SearchID, Endpoint: probe.Endpoint, Reason: "timeout", At: h.at(time.Second)})
	if len(h.m.pool) != 0 {
		t.Fatalf("failed candidate must not enter pool")
	}
	if probe = firstProbe(fx); probe == nil || probe.Endpoint != "ep2:2408" {
		t.Fatalf("search must continue with next candidate, got %#v", fx)
	}
}

// --- service channel / V gate ---

func TestVGateStandbyPromoteActive(t *testing.T) {
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 80, 120})
	openA := firstOpen(fx, domain.SlotA)
	fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openA.OpID, Slot: domain.SlotA, Gen: openA.Gen})
	w := firstVerify(fx, domain.SlotA)
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: true, LatencyMS: 80, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})
	if h.slot(domain.SlotA).State != domain.StateVerifyingV {
		t.Fatalf("W=OK with VLESS and ready core must enter VerifyingV, got %s", h.slot(domain.SlotA).State)
	}
	fx = h.vOK(domain.SlotA, fx)
	if h.slot(domain.SlotA).State != domain.StateActivating {
		t.Fatalf("after V=OK Standby must auto-promote to Activating, got %s", h.slot(domain.SlotA).State)
	}
	sel := firstSelect(fx)
	if sel == nil || sel.Slot != domain.SlotA {
		t.Fatalf("expected selector command for slot A, got %#v", fx)
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	if h.slot(domain.SlotA).State != domain.StateActive || h.slot(domain.SlotA).Role != domain.RolePrimary {
		t.Fatalf("expected Active primary after SelectorApplied, got %s/%s", h.slot(domain.SlotA).State, h.slot(domain.SlotA).Role)
	}
	// Slot B opens, W OK, V OK -> Standby reserve.
	fx = h.openAndWarpReady(domain.SlotB)
	fx = h.vOK(domain.SlotB, fx)
	if h.slot(domain.SlotB).State != domain.StateStandby || h.slot(domain.SlotB).Role != domain.RoleReserve {
		t.Fatalf("slot B must be Standby reserve, got %s/%s", h.slot(domain.SlotB).State, h.slot(domain.SlotB).Role)
	}
	if _, ok := h.m.findStandbyHealthy(); ok == nil {
		t.Fatalf("standby must be healthy")
	}
}

func TestVUnknownWhenCoreNotReadyIsNotFailure(t *testing.T) {
	h := newHarness(t, true, false)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{90, 100, 110})
	openA := firstOpen(fx, domain.SlotA)
	fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openA.OpID, Slot: domain.SlotA, Gen: openA.Gen})
	w := firstVerify(fx, domain.SlotA)
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: true, LatencyMS: 90, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})
	if h.slot(domain.SlotA).State != domain.StateWarpReady {
		t.Fatalf("without ready core slot must stay WarpReady, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotA).V != domain.CheckUnknown || h.slot(domain.SlotA).VFails != 0 {
		t.Fatalf("V must stay Unknown and not count failures")
	}
	if len(h.m.endpoints) != 0 {
		t.Fatalf("no quarantine without V failure")
	}
	// Core becomes ready: WarpReady must enter V verification.
	fx = h.apply(EvCoreReady{At: h.at(time.Second), Pid: 7})
	if h.slot(domain.SlotA).State != domain.StateVerifyingV {
		t.Fatalf("WarpReady must enter VerifyingV on CoreReady, got %s", h.slot(domain.SlotA).State)
	}
	if firstVerifyV(fx, domain.SlotA) == nil {
		t.Fatalf("expected V verify after CoreReady")
	}
}

// --- failure thresholds and promotion ---

func TestSingleWFailureDoesNotClose(t *testing.T) {
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	// Bring A to Active and B to Standby.
	fx = h.openAndWarpReady(domain.SlotA)
	fx = h.vOK(domain.SlotA, fx)
	sel := firstSelect(fx)
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	fx = h.openAndWarpReady(domain.SlotB)
	fx = h.vOK(domain.SlotB, fx)
	fx = h.tick(10 * time.Second)
	w := firstVerify(fx, domain.SlotA)
	if w == nil {
		t.Fatalf("expected periodic W probe of Active, got %#v", fx)
	}
	// One failed probe below threshold 2.
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: false, Reason: "timeout", TargetID: "probe"})
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("single failure must not change Active, got %s", h.slot(domain.SlotA).State)
	}
	if h.m.endpoints[h.slot(domain.SlotA).Endpoint].Quarantined(h.now) {
		t.Fatalf("single failure must not quarantine")
	}
	if len(effectsOfType[EffectSelectSlot](fx)) != 0 {
		t.Fatalf("single failure must not trigger selector switch")
	}
	// Success resets counter.
	next := firstVerify(fx, domain.SlotA)
	if next == nil {
		// schedule on next tick
		fx = h.tick(10 * time.Second)
		next = firstVerify(fx, domain.SlotA)
	}
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: next.OpID, Slot: domain.SlotA, Gen: next.Gen, OK: true, LatencyMS: 90, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})
	if h.slot(domain.SlotA).WFails != 0 {
		t.Fatalf("success must reset W failures, got %d", h.slot(domain.SlotA).WFails)
	}
}

func TestActiveWThresholdPromotesStandbyThenDrains(t *testing.T) {
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	fx = h.openAndWarpReady(domain.SlotA)
	fx = h.vOK(domain.SlotA, fx)
	sel := firstSelect(fx)
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	fx = h.openAndWarpReady(domain.SlotB)
	fx = h.vOK(domain.SlotB, fx)
	if h.slot(domain.SlotB).State != domain.StateStandby {
		t.Fatalf("precondition: B must be Standby, got %s", h.slot(domain.SlotB).State)
	}
	// Probe A and fail twice (threshold 2).
	genA := h.slot(domain.SlotA).Generation
	for i := 0; i < 2; i++ {
		fx = h.tick(10 * time.Second)
		w := firstVerify(fx, domain.SlotA)
		if w == nil {
			t.Fatalf("expected W probe A, got %#v", fx)
		}
		fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: false, Reason: "timeout", TargetID: "probe"})
		if i == 0 && h.slot(domain.SlotA).State != domain.StateActive {
			t.Fatalf("after first failure A must stay Active")
		}
	}
	if h.slot(domain.SlotB).State != domain.StateActivating {
		t.Fatalf("threshold failure must promote healthy Standby to Activating, got %s", h.slot(domain.SlotB).State)
	}
	sel = firstSelect(fx)
	if sel == nil || sel.Slot != domain.SlotB {
		t.Fatalf("expected SelectSlot(B), got %#v", fx)
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("old Active must remain until new selector is applied, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotA).Role == domain.RolePrimary && h.slot(domain.SlotB).Role == domain.RolePrimary {
		// Both marked primary during handover is tolerated; only state matters.
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotB, Gen: sel.Gen})
	if h.slot(domain.SlotB).State != domain.StateActive {
		t.Fatalf("B must be Active after applied, got %s", h.slot(domain.SlotB).State)
	}
	if h.slot(domain.SlotA).State != domain.StateDraining {
		t.Fatalf("old A must be Draining after selector applied, got %s", h.slot(domain.SlotA).State)
	}
	drain := effectsOfType[EffectDrain](fx)
	if len(drain) == 0 || drain[0].Slot != domain.SlotA || drain[0].Mode != domain.DrainForced {
		t.Fatalf("expected forced drain of A, got %#v", fx)
	}
	fx = h.apply(EvDrainCompleted{At: h.at(time.Second), Slot: domain.SlotA, Gen: genA, Mode: domain.DrainForced})
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("after drain A must be Closing, got %s", h.slot(domain.SlotA).State)
	}
	closeFx := effectsOfType[EffectCloseSession](fx)
	if len(closeFx) == 0 || closeFx[0].Slot != domain.SlotA {
		t.Fatalf("expected CloseSession(A), got %#v", fx)
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeFx[0].OpID, Slot: domain.SlotA, Gen: closeFx[0].Gen})
	if h.slot(domain.SlotA).State != domain.StateEmpty {
		// A verified lead from the pool may already be promoted into the
		// freed slot; that is an immediate replacement, not a failure.
		if h.slot(domain.SlotA).State != domain.StateOpening {
			t.Fatalf("A must be Empty or Opening with pooled lead after closed, got %s", h.slot(domain.SlotA).State)
		}
		if firstOpen(fx, domain.SlotA) == nil {
			t.Fatalf("Opening of A must come with an OpenSession effect, got %#v", fx)
		}
	}
	// Drive the new reserve to Standby; with an empty pool a background search
	// for a verified lead must start without touching the Active slot.
	fx = h.openAndWarpReady(domain.SlotA)
	fx = h.vOK(domain.SlotA, fx)
	if h.slot(domain.SlotA).State != domain.StateStandby {
		t.Fatalf("replacement reserve must reach Standby, got %s", h.slot(domain.SlotA).State)
	}
	plan := firstPlan(fx)
	if plan == nil || plan.Mode != domain.SearchBackground {
		t.Fatalf("expected background search to replenish empty pool, got %#v", fx)
	}
	if plan.Count != 10 {
		t.Fatalf("background batch must be 10, got %d", plan.Count)
	}
}

func TestActiveFailureWithoutReserveClearsSelectorAndSearchesEmergency(t *testing.T) {
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	fx = h.openAndWarpReady(domain.SlotA)
	fx = h.vOK(domain.SlotA, fx)
	sel := firstSelect(fx)
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	// Slot B has an in-flight open from bootstrap; fail it so no reserve exists.
	// There is deliberately no pooled lead left to replace it immediately.
	h.m.pool = nil
	h.m.candidateOrder = nil
	if opB, ok := h.m.openOps[domain.SlotB]; ok {
		fxB := h.apply(EvSlotOpenFailed{At: h.at(time.Second), OpID: opB, Slot: domain.SlotB, Gen: h.slot(domain.SlotB).Generation, Reason: "no_reserve"})
		for _, cf := range effectsOfType[EffectCloseSession](fxB) {
			h.apply(EvSlotClosed{At: h.at(time.Second), OpID: cf.OpID, Slot: cf.Slot, Gen: cf.Gen})
		}
	}
	genA := h.slot(domain.SlotA).Generation
	for i := 0; i < 2; i++ {
		fx = h.tick(10 * time.Second)
		w := firstVerify(fx, domain.SlotA)
		if w == nil {
			t.Fatalf("expected W probe for A, fx=%#v", fx)
		}
		fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: false, Reason: "timeout", TargetID: "probe"})
	}
	sel = firstSelect(fx)
	if sel == nil || sel.Slot != "" {
		t.Fatalf("without reserve Active failure must clear selector, got %#v", fx)
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: ""})
	if h.slot(domain.SlotA).State != domain.StateDraining {
		t.Fatalf("A must be Draining after clear, got %s", h.slot(domain.SlotA).State)
	}
	drain := effectsOfType[EffectDrain](fx)
	if len(drain) == 0 || drain[0].Mode != domain.DrainForced {
		t.Fatalf("expected forced drain, got %#v", fx)
	}
	fx = h.apply(EvDrainCompleted{OpID: drain[0].OpID, Slot: domain.SlotA, Gen: genA, Mode: domain.DrainForced, At: h.at(time.Second)})
	closeFx := effectsOfType[EffectCloseSession](fx)
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeFx[0].OpID, Slot: domain.SlotA, Gen: closeFx[0].Gen})
	// Bootstrap had already found 3, emergency search must start immediately.
	plan := firstPlan(fx)
	if plan == nil || plan.Mode != domain.SearchEmergency {
		t.Fatalf("expected emergency search immediately after A is Empty, got %#v; states A=%s B=%s search=%v boot=%v retry=%v err=%q", fx, h.slot(domain.SlotA).State, h.slot(domain.SlotB).State, h.m.Search(), h.m.bootstrapped, h.m.searchRetryAt, h.m.searchError)
	}
}

func TestVFailThresholdDiscardsSlotEvenWhenWOK(t *testing.T) {
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	fx = h.openAndWarpReady(domain.SlotA)
	// First V failure below threshold keeps VerifyingV.
	v := firstVerifyV(fx, domain.SlotA)
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: v.LinkID, OK: false, LatencyMS: 0, Reason: "timeout"})
	if h.slot(domain.SlotA).State != domain.StateVerifyingV {
		t.Fatalf("below V threshold slot must stay VerifyingV, got %s", h.slot(domain.SlotA).State)
	}
	// Second V failure reaches threshold 2.
	v = firstVerifyV(fx, domain.SlotA)
	if v == nil {
		fx = h.tick(10 * time.Second)
		v = firstVerifyV(fx, domain.SlotA)
	}
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: v.LinkID, OK: false, Reason: "timeout"})
	if h.slot(domain.SlotA).W != domain.CheckOK {
		t.Fatalf("W must remain OK in this scenario")
	}
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("V threshold must send slot to Closing despite W=OK, got %s", h.slot(domain.SlotA).State)
	}
	rec := h.m.endpoints["ep2:2408"]
	_ = rec
	found := false
	for _, r := range h.m.endpoints {
		if r.Reason == reasonVlessUnreachable && r.VFails > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("V failure must quarantine endpoint with reason vless_unreachable")
	}
}

func TestEmergencyIgnoresQuarantineInPlanRequest(t *testing.T) {
	h := newHarness(t, false, false)
	// Seed quarantine via a failed probe in a bootstrap round, then force emergency.
	h.m.endpoints["bad:2408"] = &domain.EndpointRecord{WFails: 3, QuarantinedUntil: h.now.Add(time.Hour), Reason: "w_timeout"}
	h.m.bootstrapped = true
	h.m.search = nil
	h.take()
	fx := h.apply(EvTick{Now: h.at(time.Second)})
	plan := firstPlan(fx)
	if plan == nil || plan.Mode != domain.SearchEmergency {
		t.Fatalf("expected emergency plan, got %#v", fx)
	}
	if _, ok := plan.Quarantined["bad:2408"]; !ok {
		t.Fatalf("plan request must carry quarantine data so planner can ignore it only in emergency")
	}
}

func TestRestartResetsSessionsAndMarksPoolStale(t *testing.T) {
	old := newHarness(t, true, true)
	fx := old.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 90, 110})
	_ = fx
	old.m.pool = append(old.m.pool, domain.Candidate{Endpoint: "ep9:2408", WLatencyMS: 50, VerifiedAt: old.now, State: domain.CandidateVerified})
	p := old.m.Persisted()
	m2 := NewMachine(testParams(), Seed{Epoch: p.Epoch + 1, Running: true, Autostart: false, Slots: p.Slots, Pool: p.Pool, Endpoints: p.Endpoints, Vless: p.Vless}, old.m.ProfileBundle(), old.now)
	for _, s := range domain.Slots() {
		if m2.slots[s].State != domain.StateEmpty {
			t.Fatalf("slot %s must start Empty after restart, got %s", s, m2.slots[s].State)
		}
		if m2.slots[s].Endpoint != "" {
			t.Fatalf("slot %s must not retain endpoint after restart", s)
		}
	}
	for _, c := range m2.pool {
		if c.State != domain.CandidateStale {
			t.Fatalf("pool entry %s must be Stale after restart, got %s", c.Endpoint, c.State)
		}
	}
	if !m2.running {
		t.Fatalf("running flag must persist in seed")
	}
	if m2.bootstrapped {
		t.Fatalf("machine must need a fresh bootstrap after restart")
	}
}

func TestTTLOnlyLowersPriorityNeverDeletes(t *testing.T) {
	h := newHarness(t, false, false)
	h.m.pool = []domain.Candidate{{Endpoint: "ep1:2408", WLatencyMS: 100, VerifiedAt: h.now.Add(-time.Hour), State: domain.CandidateVerified}}
	h.apply(EvTick{Now: h.at(time.Second)})
	if len(h.m.pool) != 1 {
		t.Fatalf("TTL must not delete pool candidates")
	}
	if h.m.pool[0].State != domain.CandidateStale {
		t.Fatalf("expired candidate must become Stale, got %s", h.m.pool[0].State)
	}
}

func TestQuarantineGrowsAndBounded(t *testing.T) {
	h := newHarness(t, false, false)
	h.m.recordFailure("ep:2408", "timeout", "w")
	first := h.m.endpoints["ep:2408"].QuarantinedUntil.Sub(h.now)
	if first != 30*time.Second {
		t.Fatalf("first quarantine must equal base, got %v", first)
	}
	h.m.recordFailure("ep:2408", "timeout", "w")
	second := h.m.endpoints["ep:2408"].QuarantinedUntil.Sub(h.now)
	if second != 60*time.Second {
		t.Fatalf("second quarantine must double, got %v", second)
	}
	for i := 0; i < 20; i++ {
		h.m.recordFailure("ep:2408", "timeout", "w")
	}
	max := h.m.endpoints["ep:2408"].QuarantinedUntil.Sub(h.now)
	if max != 3600*time.Second {
		t.Fatalf("quarantine must cap at max, got %v", max)
	}
}

func setupActiveAndStandby(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, true, true)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	fx = h.openAndWarpReady(domain.SlotA)
	fx = h.vOK(domain.SlotA, fx)
	sel := firstSelect(fx)
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	fx = h.openAndWarpReady(domain.SlotB)
	fx = h.vOK(domain.SlotB, fx)
	if h.slot(domain.SlotA).State != domain.StateActive || h.slot(domain.SlotB).State != domain.StateStandby {
		t.Fatalf("setup failed: A=%s B=%s", h.slot(domain.SlotA).State, h.slot(domain.SlotB).State)
	}
	return h
}

func TestManualSwitchRejectedKeepsTrafficOnActive(t *testing.T) {
	h := setupActiveAndStandby(t)
	fx := h.apply(EvCmdSwitchToReserve{At: h.at(time.Second)})
	sel := firstSelect(fx)
	if sel == nil || sel.Slot != domain.SlotB {
		t.Fatalf("manual switch must select reserve, got %#v", fx)
	}
	if h.slot(domain.SlotB).State != domain.StateActivating {
		t.Fatalf("reserve must be Activating while selector command is in flight, got %s", h.slot(domain.SlotB).State)
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("old Active must stay Active before SelectorApplied, got %s", h.slot(domain.SlotA).State)
	}
	fx = h.apply(EvSelectorRejected{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotB, Gen: sel.Gen, Reason: "api_error"})
	if h.slot(domain.SlotB).State != domain.StateStandby || h.slot(domain.SlotB).Role != domain.RoleReserve {
		t.Fatalf("rejected selector must return reserve to Standby, got %s/%s", h.slot(domain.SlotB).State, h.slot(domain.SlotB).Role)
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("Active must stay Active after rejected switch, got %s", h.slot(domain.SlotA).State)
	}
	if len(effectsOfType[EffectDrain](fx)) != 0 {
		t.Fatalf("rejected switch must not drain anything")
	}
}

func TestRotationRollsBackToPreviousProfileOnFailure(t *testing.T) {
	h := setupActiveAndStandby(t)
	epB := h.slot(domain.SlotB).Endpoint
	oldGen := h.slot(domain.SlotB).ProfileGeneration
	fx := h.apply(EvCmdRefreshProfiles{At: h.at(time.Second)})
	var opB uint64
	for _, p := range effectsOfType[EffectProvisionProfile](fx) {
		if p.Role == domain.ProfileSlotB {
			opB = p.OpID
		}
	}
	if opB == 0 {
		t.Fatalf("refresh must request a new profile for slot-b, got %#v", fx)
	}
	newProf := testProfile(domain.ProfileSlotB, 2)
	fx = h.apply(EvProvisionResult{OpID: opB, Role: domain.ProfileSlotB, OK: true, Profile: &newProf, StrategyID: "test", At: h.at(time.Second)})
	if h.m.PendingProfile(domain.ProfileSlotB) == nil || h.m.PendingProfile(domain.ProfileSlotB).Generation != 2 {
		t.Fatalf("new profile must be pending until proven")
	}
	if h.m.Profile(domain.ProfileSlotB).Generation != 1 {
		t.Fatalf("current valid profile must remain generation 1 while rotation runs")
	}
	// Standby B is closed gracefully for rotation (no quarantine).
	closeFx := effectsOfType[EffectCloseSession](fx)
	var closeB *EffectCloseSession
	for i := range closeFx {
		if closeFx[i].Slot == domain.SlotB {
			closeB = &closeFx[i]
		}
	}
	if closeB == nil {
		t.Fatalf("rotation of Standby must close it for recreation, got %#v", fx)
	}
	if h.m.endpoints[epB].Quarantined(h.now) {
		t.Fatalf("planned rotation must not quarantine endpoint")
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeB.OpID, Slot: domain.SlotB, Gen: closeB.Gen})
	openB := firstOpen(fx, domain.SlotB)
	if openB == nil {
		t.Fatalf("freed slot must reopen with pending profile, got %#v", fx)
	}
	if openB.Profile.Generation != 2 || openB.Endpoint != epB {
		t.Fatalf("rotation must open same endpoint with new profile generation, got gen=%d ep=%s", openB.Profile.Generation, openB.Endpoint)
	}
	fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openB.OpID, Slot: domain.SlotB, Gen: openB.Gen})
	w := firstVerify(fx, domain.SlotB)
	// New profile fails W verification.
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotB, Gen: w.Gen, OK: false, Reason: "timeout", TargetID: "probe"})
	if h.m.PendingProfile(domain.ProfileSlotB) != nil {
		t.Fatalf("failed new profile must be discarded")
	}
	if h.m.Profile(domain.ProfileSlotB) == nil || h.m.Profile(domain.ProfileSlotB).Generation != 1 {
		t.Fatalf("rollback must keep previous valid profile generation 1")
	}
	if h.m.endpoints[epB].Quarantined(h.now) {
		t.Fatalf("failure of a candidate profile must not quarantine the endpoint")
	}
	if h.slot(domain.SlotB).State != domain.StateClosing {
		t.Fatalf("failed rotation session must close, got %s", h.slot(domain.SlotB).State)
	}
	closeFx = effectsOfType[EffectCloseSession](fx)
	if len(closeFx) == 0 {
		t.Fatalf("expected CloseSession on rollback")
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeFx[0].OpID, Slot: domain.SlotB, Gen: closeFx[0].Gen})
	openB = firstOpen(fx, domain.SlotB)
	if openB == nil {
		t.Fatalf("after rollback slot must reopen with previous profile, got %#v", fx)
	}
	if openB.Profile.Generation != 1 || openB.Endpoint != epB {
		t.Fatalf("rollback must reopen old profile gen=%d oldGen=%d endpoint=%s want %s", openB.Profile.Generation, oldGen, openB.Endpoint, epB)
	}
}

func TestTargetUnavailableIsNotAnEndpointFailure(t *testing.T) {
	h := setupActiveAndStandby(t)
	fx := h.tick(10 * time.Second)
	w := firstVerify(fx, domain.SlotA)
	if w == nil {
		t.Fatalf("expected W probe for Active slot, got %#v", fx)
	}
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: false, Reason: "target_unavailable", TargetID: "none"})
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("target failure must not change Active state, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotA).WFails != 0 {
		t.Fatalf("target failure must not count toward W threshold, got %d", h.slot(domain.SlotA).WFails)
	}
	if h.m.endpoints[h.slot(domain.SlotA).Endpoint].Quarantined(h.now) {
		t.Fatalf("target failure must not quarantine endpoint")
	}
	if len(effectsOfType[EffectSelectSlot](fx)) != 0 {
		t.Fatalf("target failure must not trigger selector change")
	}
}

func TestProbeTargetUnavailableDoesNotQuarantineCandidate(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.take()
	if firstPlan(fx) == nil {
		fx = h.apply(EvTick{Now: h.at(time.Second)})
	}
	plan := firstPlan(fx)
	fx = h.apply(EvCandidatesPlanned{SearchID: plan.SearchID, Endpoints: []string{"ep1:2408", "ep2:2408"}})
	probe := firstProbe(fx)
	fx = h.apply(EvCandidateFailed{OpID: probe.OpID, SearchID: probe.SearchID, Endpoint: probe.Endpoint, Reason: "target_unavailable", At: h.at(time.Second)})
	if len(h.m.endpoints) != 0 {
		t.Fatalf("target_unavailable must not quarantine the endpoint: %#v", h.m.endpoints)
	}
	if len(h.m.pool) != 0 {
		t.Fatalf("target_unavailable must not add candidate to pool")
	}
	if next := firstProbe(fx); next == nil || next.Endpoint != "ep2:2408" {
		t.Fatalf("search must continue with next candidate after target_unavailable, got %#v", fx)
	}
}

func TestActiveProfileRotationUsesHealthyReserveAndRebuildsOldSlot(t *testing.T) {
	h := setupActiveAndStandby(t)
	oldEpA := h.slot(domain.SlotA).Endpoint
	oldGenA := h.slot(domain.SlotA).Generation
	fx := h.apply(EvCmdRefreshProfiles{At: h.at(time.Second)})
	var opA uint64
	for _, p := range effectsOfType[EffectProvisionProfile](fx) {
		if p.Role == domain.ProfileSlotA {
			opA = p.OpID
		}
	}
	if opA == 0 {
		t.Fatalf("refresh must request a new profile for slot-a")
	}
	newProf := testProfile(domain.ProfileSlotA, 2)
	fx = h.apply(EvProvisionResult{OpID: opA, Role: domain.ProfileSlotA, OK: true, Profile: &newProf, StrategyID: "test", At: h.at(time.Second)})
	if h.m.PendingProfile(domain.ProfileSlotA) == nil {
		t.Fatalf("new profile must become pending until proven in a new session")
	}
	sel := firstSelect(fx)
	if sel == nil || sel.Slot != domain.SlotB {
		t.Fatalf("rotating an active slot must switch traffic to the healthy reserve first, got %#v", fx)
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("old Active must stay in service until selector applied, got %s", h.slot(domain.SlotA).State)
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: sel.Slot, Gen: sel.Gen})
	if h.slot(domain.SlotB).State != domain.StateActive {
		t.Fatalf("reserve must become Active after selector applied, got %s", h.slot(domain.SlotB).State)
	}
	if h.slot(domain.SlotA).State != domain.StateDraining {
		t.Fatalf("old slot must drain gracefully during rotation, got %s", h.slot(domain.SlotA).State)
	}
	dr := effectsOfType[EffectDrain](fx)
	if len(dr) == 0 || dr[0].Slot != domain.SlotA || dr[0].Mode != domain.DrainGraceful {
		t.Fatalf("expected graceful drain of old Active, got %#v", fx)
	}
	fx = h.apply(EvDrainCompleted{At: h.at(time.Second), Slot: domain.SlotA, Gen: oldGenA, Mode: domain.DrainGraceful})
	closeFx := effectsOfType[EffectCloseSession](fx)
	var closeA *EffectCloseSession
	for i := range closeFx {
		if closeFx[i].Slot == domain.SlotA {
			closeA = &closeFx[i]
		}
	}
	if closeA == nil {
		t.Fatalf("expected CloseSession for rotated slot A")
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeA.OpID, Slot: domain.SlotA, Gen: closeA.Gen})
	openA := firstOpen(fx, domain.SlotA)
	if openA == nil {
		t.Fatalf("rotated slot must be recreated with the pending profile, got %#v", fx)
	}
	if openA.Profile.Generation != 2 {
		t.Fatalf("new session must use pending profile generation 2, got %d", openA.Profile.Generation)
	}
	if openA.Endpoint != oldEpA {
		t.Fatalf("profile rotation must reuse the endpoint, got %s want %s", openA.Endpoint, oldEpA)
	}
	fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openA.OpID, Slot: domain.SlotA, Gen: openA.Gen})
	w := firstVerify(fx, domain.SlotA)
	if w == nil {
		t.Fatalf("expected W verification of rotated slot")
	}
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: w.OpID, Slot: domain.SlotA, Gen: w.Gen, OK: true, LatencyMS: 150, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})
	if h.m.PendingProfile(domain.ProfileSlotA) != nil {
		t.Fatalf("pending profile must be committed after successful W verification")
	}
	cur := h.m.Profile(domain.ProfileSlotA)
	if cur == nil || cur.Generation != 2 {
		t.Fatalf("current profile must be generation 2 after rotation, got %#v", cur)
	}
	fx = h.vOK(domain.SlotA, fx)
	if h.slot(domain.SlotA).State != domain.StateStandby {
		t.Fatalf("rotated slot must become Standby after V=OK, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotB).State != domain.StateActive {
		t.Fatalf("former reserve must remain Active after rotation, got %s", h.slot(domain.SlotB).State)
	}
	if len(effectsOfType[EffectSelectSlot](fx)) != 0 {
		t.Fatalf("completed rotation must not cause another selector switch")
	}
}

func TestStopCancelsSearchAndLateProbeResultIsIgnored(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.take()
	if firstPlan(fx) == nil {
		fx = h.apply(EvTick{Now: h.at(time.Second)})
	}
	plan := firstPlan(fx)
	fx = h.apply(EvCandidatesPlanned{SearchID: plan.SearchID, Endpoints: []string{"ep1:2408", "ep2:2408"}})
	probe := firstProbe(fx)
	if probe == nil {
		t.Fatalf("expected probe in flight")
	}
	fx = h.apply(EvCmdStop{At: h.at(time.Second)})
	cancels := effectsOfType[EffectCancelSearch](fx)
	if len(cancels) == 0 || cancels[0].SearchID != probe.SearchID {
		t.Fatalf("stop with probe in flight must cancel the search, got %#v", fx)
	}
	if h.m.Search() != nil {
		t.Fatalf("search must be cleared after stop")
	}
	// A late observation from the cancelled probe must be discarded.
	h.apply(EvCandidateVerified{OpID: probe.OpID, SearchID: probe.SearchID, Endpoint: probe.Endpoint, LatencyMS: 100, At: h.at(time.Second)})
	if len(h.m.pool) != 0 {
		t.Fatalf("late probe result after cancel must not enter pool: %#v", h.m.pool)
	}
	if h.m.Running() {
		t.Fatalf("machine must be stopped")
	}
}

func TestStopDuringOpeningClosesPartiallyOpenedSession(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	openA := firstOpen(fx, domain.SlotA)
	if openA == nil {
		t.Fatalf("expected open for slot A after bootstrap")
	}
	if h.slot(domain.SlotA).State != domain.StateOpening {
		t.Fatalf("precondition: A must be Opening, got %s", h.slot(domain.SlotA).State)
	}
	fx = h.apply(EvCmdStop{At: h.at(time.Second)})
	closeFx := effectsOfType[EffectCloseSession](fx)
	var closeA *EffectCloseSession
	for i := range closeFx {
		if closeFx[i].Slot == domain.SlotA {
			closeA = &closeFx[i]
		}
	}
	if closeA == nil {
		t.Fatalf("stop during Opening must request CloseSession, got %#v", fx)
	}
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("A must be Closing after stop during Opening, got %s", h.slot(domain.SlotA).State)
	}
	// A late SlotOpened from the abandoned open must be ignored.
	h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openA.OpID, Slot: domain.SlotA, Gen: openA.Gen})
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("late SlotOpened must not resurrect a closing slot, got %s", h.slot(domain.SlotA).State)
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeA.OpID, Slot: domain.SlotA, Gen: closeA.Gen})
	if h.slot(domain.SlotA).State != domain.StateEmpty {
		t.Fatalf("confirmed close must reach Empty, got %s", h.slot(domain.SlotA).State)
	}
}

func TestOpenFailedGoesThroughClosingToEmpty(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	openA := firstOpen(fx, domain.SlotA)
	if openA == nil {
		t.Fatalf("expected open for A")
	}
	fx = h.apply(EvSlotOpenFailed{At: h.at(time.Second), OpID: openA.OpID, Slot: domain.SlotA, Gen: openA.Gen, Reason: "open_failed"})
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("OpenFailed must go to Closing, got %s", h.slot(domain.SlotA).State)
	}
	closeFx := effectsOfType[EffectCloseSession](fx)
	if len(closeFx) == 0 || closeFx[0].Slot != domain.SlotA {
		t.Fatalf("OpenFailed must request CloseSession for cleanup")
	}
	if h.m.endpoints[openA.Endpoint] == nil || h.m.endpoints[openA.Endpoint].WFails == 0 {
		t.Fatalf("failed endpoint must be recorded in quarantine")
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeFx[0].OpID, Slot: domain.SlotA, Gen: closeFx[0].Gen})
	if h.slot(domain.SlotA).State == domain.StateEmpty {
		// No pooled lead available: fully settled in Empty.
	} else if h.slot(domain.SlotA).State == domain.StateOpening {
		// A different pooled lead may start immediately; it must not reuse the failed endpoint.
		open2 := firstOpen(fx, domain.SlotA)
		if open2 == nil || open2.Endpoint == openA.Endpoint {
			t.Fatalf("reopened slot must use a different endpoint than the failed one, got %#v", fx)
		}
	} else {
		t.Fatalf("after OpenFailed cleanup slot must be Empty or Opening a new lead, got %s", h.slot(domain.SlotA).State)
	}
}

func TestCloseFailureRetriesAfterBackoff(t *testing.T) {
	h := setupActiveAndStandby(t)
	fx := h.apply(EvCmdDeletePrimary{At: h.at(time.Second)})
	sel := firstSelect(fx)
	if sel == nil {
		t.Fatalf("delete primary must start selector switch")
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: sel.Slot, Gen: sel.Gen})
	// Old active A is now draining; complete drain to Closing.
	genA := h.slot(domain.SlotA).Generation
	fx = h.apply(EvDrainCompleted{At: h.at(time.Second), Slot: domain.SlotA, Gen: genA, Mode: domain.DrainGraceful})
	closeFx := effectsOfType[EffectCloseSession](fx)
	if len(closeFx) == 0 {
		t.Fatalf("expected CloseSession after drain")
	}
	firstOp := closeFx[0].OpID
	fx = h.apply(EvSlotCloseFailed{At: h.at(time.Second), OpID: firstOp, Slot: domain.SlotA, Gen: genA, Reason: "busy"})
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("CloseFailed must stay Closing, got %s", h.slot(domain.SlotA).State)
	}
	if len(effectsOfType[EffectCloseSession](fx)) != 0 {
		t.Fatalf("retry must wait for backoff, not loop immediately")
	}
	// Tick before the retry period: still no new close attempt.
	fx = h.apply(EvTick{Now: h.at(time.Second)})
	if len(effectsOfType[EffectCloseSession](fx)) != 0 {
		t.Fatalf("close retry fired before backoff elapsed")
	}
	// Tick after CloseRetry (2s in test params): a new CloseSession attempt.
	fx = h.apply(EvTick{Now: h.at(3 * time.Second)})
	retries := effectsOfType[EffectCloseSession](fx)
	var retry *EffectCloseSession
	for i := range retries {
		if retries[i].Slot == domain.SlotA {
			retry = &retries[i]
		}
	}
	if retry == nil {
		t.Fatalf("closing slot must retry CloseSession after backoff, got %#v", fx)
	}
	if retry.OpID == firstOp {
		t.Fatalf("retry must be a new operation")
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: retry.OpID, Slot: domain.SlotA, Gen: retry.Gen})
	if h.slot(domain.SlotA).State == domain.StateClosing {
		t.Fatalf("successful retry must leave Closing, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotA).State != domain.StateEmpty && h.slot(domain.SlotA).State != domain.StateOpening {
		t.Fatalf("after cleanup slot must be Empty or Opening a replacement, got %s", h.slot(domain.SlotA).State)
	}
}

func TestScheduledRefreshFiresOnTimeAndRetriesAfterFailure(t *testing.T) {
	h := setupActiveAndStandby(t)
	fx := h.tick(time.Second)
	if len(effectsOfType[EffectProvisionProfile](fx)) != 0 {
		t.Fatalf("refresh must not start before its schedule")
	}
	at, _, _ := h.m.RefreshState()
	if at.IsZero() {
		t.Fatalf("refresh schedule was not armed")
	}
	// Nothing may be provisioned one second before the scheduled moment.
	fx = h.tick(at.Sub(h.now) - time.Second)
	if len(effectsOfType[EffectProvisionProfile](fx)) != 0 {
		t.Fatalf("refresh started early")
	}
	fx = h.tick(2 * time.Second)
	provs := effectsOfType[EffectProvisionProfile](fx)
	if len(provs) != 3 {
		t.Fatalf("scheduled refresh must provision all three roles, got %d", len(provs))
	}
	for _, p := range provs {
		if p.Reason != "scheduled_refresh" {
			t.Fatalf("unexpected provision reason %q", p.Reason)
		}
	}
	// While a refresh is in flight, ticks must not start a second one.
	fx = h.tick(time.Second)
	if len(effectsOfType[EffectProvisionProfile](fx)) != 0 {
		t.Fatalf("refresh must not duplicate while in flight")
	}
	// A failed refresh is reported and rescheduled for retry.
	p := provs[0]
	h.apply(EvProvisionResult{At: h.at(time.Second), OpID: p.OpID, Role: p.Role, OK: false, Err: "control_plane_unavailable"})
	_, _, rerr := h.m.RefreshState()
	if rerr != "control_plane_unavailable" {
		t.Fatalf("refresh error not reported: %q", rerr)
	}
	// A successful registration via the own tunnel reports the tunnel path.
	q := provs[2]
	h.apply(EvProvisionResult{At: h.at(time.Second), OpID: q.OpID, Role: q.Role, OK: true, StrategyID: "own-tunnel-api", Profile: &domain.Profile{
		Role: q.Role, Generation: 9, SchemaVersion: domain.SchemaVersion, PrivateKey: "k", PeerPublicKey: "p",
		Addresses: []string{"172.16.0.2/32"}, MTU: 1280,
	}})
	_, path, _ := h.m.RefreshState()
	if path != "tunnel" {
		t.Fatalf("refresh path must be tunnel for own-tunnel strategy, got %q", path)
	}
}

func TestMultiLinkFailoverAndRecovery(t *testing.T) {
	links := []domain.VLESSLink{{ID: "l1", URL: "vless://l1"}, {ID: "l2", URL: "vless://l2"}}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	m := NewMachine(testParams(), Seed{Epoch: 1, Vless: links}, testBundle(), now)
	m.Apply(EvCoreReady{At: now, Pid: 100})
	h := &harness{t: t, m: m, now: now}
	h.buf = append(h.buf, m.Apply(EvCmdStart{At: now})...)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{100, 100, 100})
	fx = h.openAndWarpReady(domain.SlotA)
	v := firstVerifyV(fx, domain.SlotA)
	if v == nil || v.LinkID != "l1" {
		t.Fatalf("first probe must use primary link l1, got %#v", v)
	}
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l1", OK: false, Reason: "vless_unreachable"})
	v = firstVerifyV(fx, domain.SlotA)
	if v == nil || v.LinkID != "l2" {
		t.Fatalf("after l1 miss the round must probe l2, got %#v", v)
	}
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l2", OK: true, LatencyMS: 120, Reason: "ok"})
	if h.slot(domain.SlotA).State != domain.StateVerifyingV {
		t.Fatalf("one miss must not fail the slot over, state=%s", h.slot(domain.SlotA).State)
	}
	// Second round: l1 reaches the fail threshold; the slot fails over to l2.
	fx = h.tick(10 * time.Second)
	v = firstVerifyV(fx, domain.SlotA)
	if v == nil || v.LinkID != "l1" {
		t.Fatalf("next round must probe l1 first, got %#v", v)
	}
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l1", OK: false, Reason: "vless_unreachable"})
	var promotion []Effect
	promotion = append(promotion, fx...)
	v = firstVerifyV(fx, domain.SlotA)
	if v == nil || v.LinkID != "l2" {
		t.Fatalf("after failover the round continues with l2, got %#v", v)
	}
	fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l2", OK: true, LatencyMS: 120, Reason: "ok"})
	promotion = append(promotion, fx...)
	var sel *EffectSelectSlot
	for _, e := range effectsOfType[EffectSelectSlot](promotion) {
		if e.Slot == domain.SlotA {
			c := e
			sel = &c
		}
	}
	if sel == nil || sel.LinkID != "l2" {
		t.Fatalf("promotion must select the l2 tag, got %#v", fx)
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: domain.SlotA, Gen: sel.Gen})
	// Recovery: two consecutive OK rounds of l1 win the exit back from l2.
	var recoveryFx []Effect
	for round := 0; round < 2; round++ {
		fx = h.tick(10 * time.Second)
		v = firstVerifyV(fx, domain.SlotA)
		if v == nil || v.LinkID != "l1" {
			t.Fatalf("round %d must probe l1, got %#v", round, v)
		}
		fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l1", OK: true, LatencyMS: 110, Reason: "ok"})
		if round == 0 && m.linkForSlot(domain.SlotA) != "l2" {
			t.Fatalf("one success is not enough to win back, chosen=%s", m.linkForSlot(domain.SlotA))
		}
		if round == 1 {
			recoveryFx = fx
		}
		v = firstVerifyV(fx, domain.SlotA)
		if v == nil || v.LinkID != "l2" {
			t.Fatalf("round %d must still probe l2, got %#v", round, v)
		}
		fx = h.apply(EvVlessObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, LinkID: "l2", OK: true, LatencyMS: 120, Reason: "ok"})
	}
	if m.linkForSlot(domain.SlotA) != "l1" {
		t.Fatalf("l1 must win back after the threshold streak, chosen=%s", m.linkForSlot(domain.SlotA))
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("active slot must stay Active during a link switch, got %s", h.slot(domain.SlotA).State)
	}
	found := false
	for _, e := range effectsOfType[EffectSelectSlot](recoveryFx) {
		if e.Slot == domain.SlotA && e.LinkID == "l1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("recovery must re-apply the selector with the l1 tag, got %#v", recoveryFx)
	}
	health, active := m.VlessLinkStatus()
	if active != "l1" || !health["l1"] || !health["l2"] {
		t.Fatalf("unexpected link status active=%s health=%v", active, health)
	}
}

func TestBootstrapVerificationFailuresRestartSearchWithoutVless(t *testing.T) {
	h := newHarness(t, false, false)
	fx := h.driveBootstrap([]string{"ep1:2408", "ep2:2408", "ep3:2408"}, []int{120, 80, 100})
	openA := firstOpen(fx, domain.SlotA)
	openB := firstOpen(fx, domain.SlotB)
	if openA == nil || openB == nil {
		t.Fatalf("expected open for both slots, got %#v", fx)
	}
	// Slot B verifies fine.
	fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: openB.OpID, Slot: domain.SlotB, Gen: openB.Gen})
	vb := firstVerify(fx, domain.SlotB)
	if vb == nil {
		t.Fatalf("expected W verify for slot B")
	}
	fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: vb.OpID, Slot: domain.SlotB, Gen: vb.Gen, OK: true, LatencyMS: 110, HTTPStatus: 204, Reason: "ok", TargetID: "probe"})

	failSlotA := func(open *EffectOpenSession) []Effect {
		h.t.Helper()
		if open == nil {
			h.t.Fatalf("expected open for slot A, got %#v", fx)
		}
		fx = h.apply(EvSlotOpened{At: h.at(time.Second), OpID: open.OpID, Slot: domain.SlotA, Gen: open.Gen})
		v := firstVerify(fx, domain.SlotA)
		if v == nil {
			h.t.Fatalf("expected W verify for slot A")
		}
		fx = h.apply(EvWarpObserved{At: h.at(time.Second), OpID: v.OpID, Slot: domain.SlotA, Gen: v.Gen, OK: false, Reason: "timeout", TargetID: "probe"})
		var close *EffectCloseSession
		for _, c := range effectsOfType[EffectCloseSession](fx) {
			if c.Slot == domain.SlotA {
				cc := c
				close = &cc
			}
		}
		if close == nil {
			h.t.Fatalf("expected CloseSession for slot A, got %#v", fx)
		}
		fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: close.OpID, Slot: domain.SlotA, Gen: close.Gen})
		return fx
	}
	// First pooled candidate fails on the real slot; the second pooled
	// candidate is assigned, fails, and then the pool is empty while slot B
	// is only WarpReady (no VLESS): the empty slot must trigger a new search.
	fx = failSlotA(openA)
	fx = failSlotA(firstOpen(fx, domain.SlotA))
	if h.slot(domain.SlotA).State != domain.StateEmpty {
		t.Fatalf("slot A must be Empty after both candidates failed, got %s", h.slot(domain.SlotA).State)
	}
	if len(h.m.pool) != 0 {
		t.Fatalf("pool must be empty after both candidates failed, got %#v", h.m.pool)
	}
	if h.slot(domain.SlotB).State != domain.StateWarpReady {
		t.Fatalf("slot B must remain WarpReady, got %s", h.slot(domain.SlotB).State)
	}
	search := h.m.Search()
	if search == nil || search.Mode != domain.SearchEmergency {
		t.Fatalf("empty slot without W backfill must start emergency search, got search=%#v effects=%#v", search, fx)
	}
	if firstPlan(fx) == nil {
		t.Fatalf("emergency search must request a candidate plan, got %#v", fx)
	}
	// A tick must keep the search alive without needing a new event.
	fx = h.tick(10 * time.Second)
	if h.m.Search() == nil {
		t.Fatalf("emergency search must still be active until candidates are produced")
	}
}

func closeEffectFor(fx []Effect, slot domain.SlotID) *EffectCloseSession {
	for _, e := range effectsOfType[EffectCloseSession](fx) {
		if e.Slot == slot {
			c := e
			return &c
		}
	}
	return nil
}

func TestStopDrainsActiveGracefullyAndClosesBothSlots(t *testing.T) {
	h := setupActiveAndStandby(t)
	fx := h.apply(EvCmdStop{At: h.at(time.Second)})
	if h.m.Running() {
		t.Fatalf("machine must be stopped after EvCmdStop")
	}
	if h.slot(domain.SlotA).State != domain.StateActive {
		t.Fatalf("Active must stay selected until the selector clear is applied, got %s", h.slot(domain.SlotA).State)
	}
	if h.slot(domain.SlotB).State != domain.StateClosing {
		t.Fatalf("Standby must enter Closing on stop, got %s", h.slot(domain.SlotB).State)
	}
	closeB := closeEffectFor(fx, domain.SlotB)
	if closeB == nil {
		t.Fatalf("Standby close effect missing on stop: %#v", fx)
	}
	var clear *EffectSelectSlot
	for _, e := range effectsOfType[EffectSelectSlot](fx) {
		if e.Slot == "" {
			c := e
			clear = &c
		}
	}
	if clear == nil {
		t.Fatalf("stop must clear the engine selector: %#v", fx)
	}
	fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: clear.OpID, Slot: "", Gen: 0})
	if h.slot(domain.SlotA).State != domain.StateDraining {
		t.Fatalf("old Active must be Draining after selector clear, got %s", h.slot(domain.SlotA).State)
	}
	drains := effectsOfType[EffectDrain](fx)
	if len(drains) != 1 || drains[0].Slot != domain.SlotA || drains[0].Mode != domain.DrainGraceful {
		t.Fatalf("stop must drain old Active gracefully, got %#v", drains)
	}
	// While draining, the slot is still Closing only after DrainCompleted.
	fx = h.apply(EvDrainCompleted{At: h.at(time.Second), OpID: drains[0].OpID, Slot: domain.SlotA, Gen: drains[0].Gen, Mode: domain.DrainGraceful})
	if h.slot(domain.SlotA).State != domain.StateClosing {
		t.Fatalf("slot A must be Closing after drain completion, got %s", h.slot(domain.SlotA).State)
	}
	closeA := closeEffectFor(fx, domain.SlotA)
	if closeA == nil {
		t.Fatalf("CloseSession effect for slot A missing after drain: %#v", fx)
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeB.OpID, Slot: domain.SlotB, Gen: closeB.Gen})
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closeA.OpID, Slot: domain.SlotA, Gen: closeA.Gen})
	if h.slot(domain.SlotA).State != domain.StateEmpty || h.slot(domain.SlotB).State != domain.StateEmpty {
		t.Fatalf("both slots must be Empty after close confirmations, got A=%s B=%s", h.slot(domain.SlotA).State, h.slot(domain.SlotB).State)
	}
	// A second Stop and later ticks must be no-ops while stopped.
	if fx = h.apply(EvCmdStop{At: h.at(time.Second)}); len(fx) != 0 {
		t.Fatalf("repeated stop must emit no effects, got %#v", fx)
	}
	if fx = h.tick(10 * time.Second); len(fx) != 0 {
		t.Fatalf("ticks after stop must emit no effects, got %#v", fx)
	}
}

func TestPartialProvisionFailureKeepsOldServiceProfiles(t *testing.T) {
	h := setupActiveAndStandby(t)
	// Arm and trigger the scheduled refresh for all three roles.
	h.tick(time.Second)
	at, _, _ := h.m.RefreshState()
	if at.IsZero() {
		t.Fatalf("refresh schedule was not armed")
	}
	var collected []Effect
	collected = append(collected, h.tick(at.Sub(h.now)-time.Second)...)
	fx := h.tick(2 * time.Second)
	collected = append(collected, fx...)
	provs := effectsOfType[EffectProvisionProfile](fx)
	if len(provs) != 3 {
		t.Fatalf("scheduled refresh must provision all three roles, got %#v", provs)
	}
	byRole := map[domain.ProfileRole]EffectProvisionProfile{}
	for _, p := range provs {
		byRole[p.Role] = p
	}
	// Probe succeeds and is replaced immediately; it is not a service profile.
	probe := byRole[domain.ProfileProbe]
	probeProfile := testProfile(domain.ProfileProbe, 9)
	collected = append(collected, h.apply(EvProvisionResult{At: h.at(time.Second), OpID: probe.OpID, Role: probe.Role, OK: true, StrategyID: "alternate-zero-trust-443", Profile: &probeProfile})...)
	if got := h.m.profiles[domain.ProfileProbe]; got == nil || got.Generation != 9 {
		t.Fatalf("probe profile must be replaced after success, got %#v", got)
	}
	// Both service-role registrations fail.
	for _, role := range []domain.ProfileRole{domain.ProfileSlotA, domain.ProfileSlotB} {
		p := byRole[role]
		collected = append(collected, h.apply(EvProvisionResult{At: h.at(time.Second), OpID: p.OpID, Role: p.Role, OK: false, Err: "control_plane_unavailable"})...)
	}
	_, _, rerr := h.m.RefreshState()
	if rerr != "control_plane_unavailable" {
		t.Fatalf("refresh error must be reported for failed service roles, got %q", rerr)
	}
	// Old service profiles remain current and both slots keep their service states.
	if h.m.profiles[domain.ProfileSlotA].Generation != 1 || h.m.profiles[domain.ProfileSlotB].Generation != 1 {
		t.Fatalf("failed roles must keep old profiles: A=%#v B=%#v", h.m.profiles[domain.ProfileSlotA], h.m.profiles[domain.ProfileSlotB])
	}
	if len(h.m.pending) != 0 {
		t.Fatalf("failed registrations must not leave pending profiles: %#v", h.m.pending)
	}
	if h.slot(domain.SlotA).State != domain.StateActive || h.slot(domain.SlotB).State != domain.StateStandby {
		t.Fatalf("service slots must remain Active/Standby, got A=%s B=%s", h.slot(domain.SlotA).State, h.slot(domain.SlotB).State)
	}
	// The Active slot must have started a V probe bound to its old generation.
	found := false
	for _, raw := range collected {
		if v, ok := raw.(EffectVerifyVless); ok && v.Slot == domain.SlotA && v.Gen == 1 && v.LinkID != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Active slot must be probed with its old generation: vOps=%v cursor=%d canVerifyV=%v links=%d collected=%#v",
			h.m.vOps[domain.SlotA], h.m.vCursor[domain.SlotA], h.m.canVerifyV(), len(h.m.vless), collected)
	}
}

func (h *harness) observeV(slot domain.SlotID, ms int) []Effect {
	h.t.Helper()
	sl := h.slot(slot)
	if h.m.vOps[slot] == 0 {
		h.m.startV(slot, &h.buf)
	}
	reason := "ok"
	if ms == 0 {
		reason = reasonVlessUnreachable
	}
	return h.apply(EvVlessObserved{At: h.at(time.Second), Slot: slot, Gen: sl.Generation,
		OpID: h.m.vOps[slot], LinkID: "l1", OK: ms > 0, LatencyMS: ms, Reason: reason})
}

func TestQualitySwitchRequiresFreshEvidenceAfterFailover(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.observeV(domain.SlotB, 4319)
	h.observeV(domain.SlotB, 4943)
	h.observeV(domain.SlotA, 0)
	fx := h.observeV(domain.SlotA, 0)
	sel := firstSelect(fx)
	if sel == nil || sel.Slot != domain.SlotB {
		t.Fatal("emergency must use the reachable reserve")
	}
	h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: sel.Slot, Gen: sel.Gen})
	if h.slot(domain.SlotB).VSlowStreak != 0 {
		t.Fatal("old reserve observations survived promotion")
	}
	a := h.slot(domain.SlotA)
	a.State, a.W, a.V = domain.StateStandby, domain.CheckOK, domain.CheckOK
	a.VFails = 0
	h.m.resetQuality(domain.SlotA)
	if firstSelect(h.observeV(domain.SlotA, 1102)) != nil || h.m.ReserveReady(domain.SlotA) {
		t.Fatal("one good probe must not cause a reversal")
	}
	h.observeV(domain.SlotA, 300)
	if !h.m.ReserveReady(domain.SlotA) {
		t.Fatal("two fresh successes must qualify the reserve")
	}
	if firstSelect(h.observeV(domain.SlotB, 2200)) != nil {
		t.Fatal("a single slow probe must not switch")
	}
	if firstSelect(h.observeV(domain.SlotB, 2100)) == nil {
		t.Fatal("sustained degradation must choose the qualified reserve")
	}
}

func TestSlowReservePreservedUntilCandidatePassesVless(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	for i := 0; i < 30; i++ {
		h.observeV(domain.SlotB, 1705)
		h.at(9 * time.Second)
	}
	fx := h.observeV(domain.SlotB, 1847)
	plans := effectsOfType[EffectPlanCandidates](fx)
	if len(plans) != 1 || firstSelect(fx) != nil {
		t.Fatalf("expected background search, got %#v", fx)
	}
	plan := plans[0]
	fx = h.apply(EvCandidatesPlanned{SearchID: plan.SearchID, Endpoints: []string{"ep4:1701", "ep5:1701"}})
	probe := firstProbe(fx)
	if probe == nil || !probe.VerifyV || probe.Checks != 3 {
		t.Fatalf("missing VLESS verification: %#v", fx)
	}
	fx = h.apply(EvCandidateFailed{At: h.at(time.Second), SearchID: probe.SearchID, OpID: probe.OpID, Endpoint: probe.Endpoint, Reason: "probe_v_unhealthy"})
	if h.slot(domain.SlotB).State != domain.StateStandby || len(effectsOfType[EffectCloseSession](fx)) != 0 {
		t.Fatal("failed candidate must preserve the old reserve")
	}
	probe = firstProbe(fx)
	fx = h.apply(EvCandidateVerified{At: h.at(time.Second), SearchID: probe.SearchID, OpID: probe.OpID, Endpoint: probe.Endpoint, LatencyMS: 125, VLatencyMS: 327})
	closed := effectsOfType[EffectCloseSession](fx)
	if len(closed) != 1 || closed[0].Slot != domain.SlotB || firstSelect(fx) != nil {
		t.Fatalf("expected only the old reserve to close: %#v", fx)
	}
	fx = h.apply(EvSlotClosed{At: h.at(time.Second), OpID: closed[0].OpID, Slot: closed[0].Slot, Gen: closed[0].Gen})
	if opened := firstOpen(fx, domain.SlotB); opened == nil || opened.Endpoint != probe.Endpoint {
		t.Fatalf("verified replacement must be opened first: %#v", fx)
	}
}

func TestEndpointHistorySurvivesSuccessfulProbe(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.observeV(domain.SlotB, 2000)
	h.observeV(domain.SlotB, 300)
	rec := h.m.Persisted().Endpoints[h.slot(domain.SlotB).Endpoint]
	if rec == nil || rec.VBad != 1 || rec.VChecks != 3 || rec.Quarantined(h.now) {
		t.Fatalf("unexpected history: %#v", rec)
	}
}

func TestConsecutiveSlowProbesIncludeDialDuration(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.ProbePeriod = 3 * time.Second
	h.m.params.VProbeTimeout = 6 * time.Second
	h.m.params.VMaxLatencyMS = 1500
	h.observeV(domain.SlotB, 5671)
	h.at(7 * time.Second)
	h.observeV(domain.SlotB, 4958)
	if h.slot(domain.SlotB).VSlowStreak != 2 || h.m.search != nil {
		t.Fatal("two slow responses count as degradation but must not replace a reserve")
	}
}

func TestCooldownAllowsConfirmedRegressionOnNewPrimary(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.m.params.VSwitchCooldown = 120 * time.Second
	h.m.lastQualitySwitch = h.now
	for i, ms := range []int{1737, 2373, 2702} {
		h.observeV(domain.SlotB, []int{268, 342, 247}[i])
		fx := h.observeV(domain.SlotA, ms)
		sel := firstSelect(fx)
		if i < 2 && sel != nil {
			t.Fatal("cooldown must suppress an early reversal")
		}
		if i == 2 && (sel == nil || sel.Slot != domain.SlotB) {
			t.Fatal("three slow observations and a consistently fast reserve must override cooldown")
		}
	}
}

func TestQualitySwitchKeepsBothSessions(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.m.params.VSwitchCooldown = 120 * time.Second
	a := h.slot(domain.SlotA)
	b := h.slot(domain.SlotB)
	epA, epB, genA, genB := a.Endpoint, b.Endpoint, a.Generation, b.Generation
	for i := 0; i < 4; i++ {
		from, to := domain.SlotA, domain.SlotB
		if i%2 == 1 {
			from, to = to, from
		}
		h.at(2 * time.Minute)
		h.observeV(to, 320)
		h.observeV(to, 315)
		h.observeV(from, 1705)
		fx := h.observeV(from, 1950)
		sel := firstSelect(fx)
		if sel == nil || sel.Slot != to {
			t.Fatalf("expected quality switch to %s, got %#v", to, fx)
		}
		fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: to, Gen: sel.Gen})
		if h.slot(to).State != domain.StateActive || h.slot(from).State != domain.StateStandby ||
			h.slot(from).Role != domain.RoleReserve || len(effectsOfType[EffectDrain](fx)) != 0 ||
			len(effectsOfType[EffectCloseSession](fx)) != 0 {
			t.Fatalf("expected a role change without session teardown: %#v", fx)
		}
		if a.Endpoint != epA || b.Endpoint != epB || a.Generation != genA || b.Generation != genB {
			t.Fatal("quality switch changed an endpoint or its generation")
		}
		if h.m.ReserveReady(from) {
			t.Fatal("demoted channel must establish fresh quality evidence")
		}
	}
}

func TestReserveReplacementUsesElapsedTime(t *testing.T) {
	for _, tc := range []struct {
		name          string
		fastIntervals int
		wantSearch    bool
	}{
		{"four minutes slow", 6, true},
		{"less than four minutes slow", 7, false},
		{"brief slowdown", 25, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setupActiveAndStandby(t)
			h.m.params.VMaxLatencyMS = 1500
			h.m.resetQuality(domain.SlotB)
			for i := 0; i <= 30; i++ {
				delay := 2500
				if i < tc.fastIntervals {
					delay = 300
				}
				h.observeV(domain.SlotB, delay)
				if i < 30 && h.m.search != nil {
					t.Fatal("premature replacement before the full observation window")
				}
				h.at(9 * time.Second)
			}
			if (h.m.search != nil) != tc.wantSearch {
				t.Fatalf("search=%v, want %v", h.m.search, tc.wantSearch)
			}
			if tc.wantSearch {
				id := h.m.search.id
				probe := firstProbe(h.apply(EvCandidatesPlanned{SearchID: id, Endpoints: []string{"ep4:1701"}}))
				fx := h.observeV(domain.SlotB, 300)
				if h.m.search != nil || len(effectsOfType[EffectCancelSearch](fx)) != 1 {
					t.Fatal("a recovered reserve must cancel its replacement")
				}
				fx = h.apply(EvCandidateVerified{At: h.at(time.Second), SearchID: id, OpID: probe.OpID, Endpoint: probe.Endpoint, VLatencyMS: 320})
				if len(effectsOfType[EffectCloseSession](fx)) != 0 {
					t.Fatal("a late candidate must not replace a recovered reserve")
				}
			}
		})
	}
}

func TestReserveFailureDoesNotWaitForQualityWindow(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.observeV(domain.SlotB, 0)
	fx := h.observeV(domain.SlotB, 0)
	if closeEffectFor(fx, domain.SlotB) == nil || !h.m.endpoints[h.slot(domain.SlotB).Endpoint].Quarantined(h.now) {
		t.Fatal("confirmed failure must close the reserve immediately")
	}
}

func TestIntermittentLatencyPreservesEndpointsForHours(t *testing.T) {
	h := setupActiveAndStandby(t)
	h.m.params.VMaxLatencyMS = 1500
	h.m.params.VSwitchCooldown = 120 * time.Second
	h.m.params.ProbePeriod = 3 * time.Second
	h.m.params.VProbeTimeout = 6 * time.Second
	a, b := h.slot(domain.SlotA), h.slot(domain.SlotB)
	epA, epB, genA, genB := a.Endpoint, b.Endpoint, a.Generation, b.Generation
	start := h.now
	switches := 0
	for h.now.Sub(start) < 3*time.Hour {
		phase := int(h.now.Sub(start) / (3 * time.Minute))
		slow := domain.SlotA
		if phase%2 == 1 {
			slow = domain.SlotB
		}
		for _, slot := range domain.Slots() {
			delay := 320
			if slot == slow && h.now.Sub(start)%(3*time.Minute) < time.Minute {
				delay = 2100
			}
			fx := h.observeV(slot, delay)
			if sel := firstSelect(fx); sel != nil {
				switches++
				fx = h.apply(EvSelectorApplied{At: h.at(time.Second), OpID: sel.OpID, Slot: sel.Slot, Gen: sel.Gen})
			}
			if len(effectsOfType[EffectCloseSession](fx)) > 0 || len(effectsOfType[EffectDrain](fx)) > 0 {
				t.Fatalf("unexpected teardown after %s", h.now.Sub(start))
			}
		}
		h.at(2 * time.Second)
		h.take()
	}
	if switches == 0 || a.Endpoint != epA || b.Endpoint != epB || a.Generation != genA || b.Generation != genB {
		t.Fatalf("switches=%d, endpoints=%s/%s, generations=%d/%d", switches, a.Endpoint, b.Endpoint, a.Generation, b.Generation)
	}
	t.Logf("elapsed=%s, switches=%d, both generations retained", h.now.Sub(start), switches)
}
