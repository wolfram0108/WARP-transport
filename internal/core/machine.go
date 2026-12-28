package core

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"warp-transport/internal/domain"
)

const reasonVlessUnreachable = "vless_unreachable"
const reasonVSlow = "v_slow"

type selectorIntent struct {
	kind      string // promote | clear | reapply
	target    domain.SlotID
	gen       uint64
	oldActive domain.SlotID
	mode      domain.DrainMode
	reason    string
	linkID    string
}

// linkRuntime is the runtime-only probe state of one VLESS link on one slot.
type linkRuntime struct {
	reserve   []qualitySample
	hasResult bool
	ok        bool
	fails     int
	oks       int
	latencyMS int
}

type searchRuntime struct {
	replaceSlot domain.SlotID
	replaceGen  uint64
	id          string
	mode        domain.SearchMode
	round       int
	done        int
	total       int
	queue       []string
	tried       map[string]bool
	found       []domain.Candidate
	inFlight    bool
	probeOp     uint64
	current     string
	startedAt   time.Time
	deadline    time.Time
}

// Machine is the pure decision core: no I/O, no wall-clock reads, no network.
type Machine struct {
	params Params
	now    time.Time

	epoch      uint64
	running    bool
	autostart  bool
	slots      map[domain.SlotID]*domain.Slot
	pool       []domain.Candidate
	endpoints  map[string]*domain.EndpointRecord
	vless      []domain.VLESSLink
	linkProbes map[domain.SlotID]map[string]*linkRuntime
	slotLink   map[domain.SlotID]string
	vCursor    map[domain.SlotID]int
	profiles   map[domain.ProfileRole]*domain.Profile
	pending    map[domain.ProfileRole]*domain.Profile
	retired    map[domain.ProfileRole][]domain.Profile
	coreReady  bool
	coreGen    uint64
	nextOp     uint64
	nextSearch uint64

	openOps           map[domain.SlotID]uint64
	closeOps          map[domain.SlotID]uint64
	wOps              map[domain.SlotID]uint64
	vOps              map[domain.SlotID]uint64
	lastQualitySwitch time.Time
	drainOps          map[domain.SlotID]uint64
	selectorOps       map[uint64]selectorIntent

	nextW           map[domain.SlotID]time.Time
	nextV           map[domain.SlotID]time.Time
	closeRetryAt    map[domain.SlotID]time.Time
	selectorRetryAt time.Time

	provOps      map[uint64]domain.ProfileRole
	provInFlight map[domain.ProfileRole]bool
	provReason   map[domain.ProfileRole]string
	provRetryAt  map[domain.ProfileRole]time.Time
	provFails    map[domain.ProfileRole]int
	provErr      map[domain.ProfileRole]string
	refreshAt    time.Time
	refreshPath  string
	refreshErr   string

	search         *searchRuntime
	bootstrapped   bool
	searchError    string
	searchRetryAt  time.Time
	candidateOrder []string

	rotationEndpoint  map[domain.SlotID]string
	openingProfileGen map[domain.SlotID]uint64

	journal []JournalEntry
}

// NewMachine builds a fresh machine from persisted state. Transient sessions
// never survive a restart: slots start Empty, generations continue, and pool
// entries become Stale until re-verified.
func NewMachine(p Params, seed Seed, profiles domain.ProfileBundle, now time.Time) *Machine {
	p = p.withDefaults()
	m := &Machine{
		params: p, now: now,
		epoch: seed.Epoch, running: seed.Running, autostart: seed.Autostart,
		slots: map[domain.SlotID]*domain.Slot{}, endpoints: map[string]*domain.EndpointRecord{},
		vless:    append([]domain.VLESSLink(nil), seed.Vless...),
		profiles: map[domain.ProfileRole]*domain.Profile{}, pending: map[domain.ProfileRole]*domain.Profile{},
		retired: map[domain.ProfileRole][]domain.Profile{},
		openOps: map[domain.SlotID]uint64{}, closeOps: map[domain.SlotID]uint64{},
		wOps: map[domain.SlotID]uint64{}, vOps: map[domain.SlotID]uint64{}, drainOps: map[domain.SlotID]uint64{},
		selectorOps: map[uint64]selectorIntent{},
		nextW:       map[domain.SlotID]time.Time{}, nextV: map[domain.SlotID]time.Time{},
		closeRetryAt: map[domain.SlotID]time.Time{},
		provOps:      map[uint64]domain.ProfileRole{}, provInFlight: map[domain.ProfileRole]bool{},
		provReason: map[domain.ProfileRole]string{}, provRetryAt: map[domain.ProfileRole]time.Time{},
		provFails: map[domain.ProfileRole]int{}, provErr: map[domain.ProfileRole]string{},
		linkProbes: map[domain.SlotID]map[string]*linkRuntime{}, slotLink: map[domain.SlotID]string{},
		vCursor:          map[domain.SlotID]int{},
		rotationEndpoint: map[domain.SlotID]string{}, openingProfileGen: map[domain.SlotID]uint64{},
	}
	for _, role := range domain.ProfileRoles() {
		if prof := profiles.Current[role]; prof != nil {
			cp := *prof
			m.profiles[role] = &cp
		}
		if prof := profiles.Pending[role]; prof != nil {
			cp := *prof
			m.pending[role] = &cp
		}
		for _, pr := range profiles.Retired[role] {
			m.retired[role] = append(m.retired[role], pr)
		}
	}
	for ep, rec := range seed.Endpoints {
		if rec != nil {
			cp := *rec
			m.endpoints[ep] = &cp
		}
	}
	for _, s := range domain.Slots() {
		old := seed.Slots[s]
		sl := &domain.Slot{State: domain.StateEmpty, W: domain.CheckUnknown, V: domain.CheckUnknown}
		if old != nil {
			sl.Generation = old.Generation
			if old.Endpoint != "" {
				// Previous endpoint stays known only as a stale lead.
				m.addPoolCandidateLocked(old.Endpoint, old.WLatencyMS, old.LastChecked, domain.CandidateStale)
			}
		}
		m.slots[s] = sl
	}
	for _, c := range seed.Pool {
		if c.Endpoint == "" {
			continue
		}
		m.addPoolCandidateLocked(c.Endpoint, c.WLatencyMS, c.VerifiedAt, domain.CandidateStale)
	}
	return m
}

// ---- accessors ----

func (m *Machine) Params() Params { return m.params }
func (m *Machine) SetParams(p Params) {
	if m.params.VMaxLatencyMS != p.VMaxLatencyMS || m.params.FailThresholdV != p.FailThresholdV ||
		m.params.VReserveWindow != p.VReserveWindow {
		for _, slot := range domain.Slots() {
			m.resetQuality(slot)
		}
	}
	m.params = p.withDefaults()
}
func (m *Machine) Now() time.Time      { return m.now }
func (m *Machine) Running() bool       { return m.running }
func (m *Machine) Autostart() bool     { return m.autostart }
func (m *Machine) SetAutostart(v bool) { m.autostart = v }
func (m *Machine) CoreReady() bool     { return m.coreReady }
func (m *Machine) Epoch() uint64       { return m.epoch }
func (m *Machine) SearchError() string { return m.searchError }
func (m *Machine) Bootstrapped() bool  { return m.bootstrapped }

// CanRestore reports whether any role has a retired profile to roll back to.
func (m *Machine) CanRestore() bool {
	for _, role := range domain.ProfileRoles() {
		if len(m.retired[role]) > 0 {
			return true
		}
	}
	return false
}

// Persisted returns an immutable copy of restart-relevant state.
func (m *Machine) Persisted() Persisted {
	out := Persisted{Epoch: m.epoch, Running: m.running, Autostart: m.autostart,
		Slots: map[domain.SlotID]*domain.Slot{}, Pool: append([]domain.Candidate(nil), m.pool...),
		Endpoints: map[string]*domain.EndpointRecord{}, Vless: append([]domain.VLESSLink(nil), m.vless...)}
	for s, sl := range m.slots {
		cp := *sl
		out.Slots[s] = &cp
	}
	for ep, rec := range m.endpoints {
		cp := *rec
		out.Endpoints[ep] = &cp
	}
	return out
}

// ProfileBundle returns an immutable copy of the current profile set.
func (m *Machine) ProfileBundle() domain.ProfileBundle {
	pb := domain.ProfileBundle{SchemaVersion: domain.SchemaVersion,
		Current: map[domain.ProfileRole]*domain.Profile{}, Pending: map[domain.ProfileRole]*domain.Profile{},
		Retired: map[domain.ProfileRole][]domain.Profile{}}
	for role, p := range m.profiles {
		cp := *p
		cp.Addresses = append([]string(nil), p.Addresses...)
		pb.Current[role] = &cp
	}
	for role, p := range m.pending {
		cp := *p
		cp.Addresses = append([]string(nil), p.Addresses...)
		pb.Pending[role] = &cp
	}
	for role, list := range m.retired {
		pb.Retired[role] = append([]domain.Profile(nil), list...)
	}
	return pb
}

// Profile returns the current valid profile of a role (copy) or nil.
func (m *Machine) Profile(role domain.ProfileRole) *domain.Profile {
	p := m.profiles[role]
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

// PendingProfile returns the pending profile of a role (copy) or nil.
func (m *Machine) PendingProfile(role domain.ProfileRole) *domain.Profile {
	p := m.pending[role]
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

// Vless returns a copy of configured links.
func (m *Machine) Vless() []domain.VLESSLink {
	return append([]domain.VLESSLink(nil), m.vless...)
}

// ProvisionError returns the last provisioning error for a role.
func (m *Machine) ProvisionError(role domain.ProfileRole) string { return m.provErr[role] }

// RefreshState returns the next scheduled profile refresh time, the strategy
// path of the last successful refresh and the last refresh error.
func (m *Machine) RefreshState() (time.Time, string, string) {
	return m.refreshAt, m.refreshPath, m.refreshErr
}

func (m *Machine) profilesReady() bool {
	for _, role := range domain.ProfileRoles() {
		if m.profiles[role] == nil {
			return false
		}
	}
	return true
}

func (m *Machine) provisionInFlightAny() bool {
	for _, role := range domain.ProfileRoles() {
		if m.provInFlight[role] {
			return true
		}
	}
	return false
}

// refreshPathFor maps a provisioning strategy to the public refresh path:
// updates through our own working transport are reported as "tunnel".
func refreshPathFor(strategyID string) string {
	if strings.HasPrefix(strategyID, "own-tunnel") {
		return "tunnel"
	}
	return "direct"
}

// nextRefreshAt mirrors the profile expiry policy: a profile with an expiry
// time is refreshed halfway to it; otherwise the configured refresh interval
// after issuance (or from now) applies.
func (m *Machine) nextRefreshAt() time.Time {
	interval := m.params.ProvisionRefresh
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	var earliestExpiry, latestIssued time.Time
	for _, role := range domain.ProfileRoles() {
		p := m.profiles[role]
		if p == nil {
			continue
		}
		if !p.ExpiresAt.IsZero() && (earliestExpiry.IsZero() || p.ExpiresAt.Before(earliestExpiry)) {
			earliestExpiry = p.ExpiresAt
		}
		if p.IssuedAt.After(latestIssued) {
			latestIssued = p.IssuedAt
		}
	}
	if !earliestExpiry.IsZero() {
		if remaining := earliestExpiry.Sub(m.now); remaining > 0 {
			return m.now.Add(remaining / 2)
		}
		return m.now.Add(time.Minute)
	}
	if !latestIssued.IsZero() {
		return latestIssued.Add(interval)
	}
	return m.now.Add(interval)
}

// ProvisioningInFlight reports whether a role is currently being registered.
func (m *Machine) ProvisioningInFlight(role domain.ProfileRole) bool { return m.provInFlight[role] }

// Search returns an immutable view of the running search or nil.
func (m *Machine) Search() *domain.SearchRun {
	if m.search == nil {
		return nil
	}
	return &domain.SearchRun{
		ID: m.search.id, Mode: m.search.mode, Round: m.search.round,
		Done: m.search.done, Total: m.search.total, Current: m.search.current,
		StartedAt: m.search.startedAt, Deadline: m.search.deadline,
		Note: m.searchNote(), Error: m.searchError,
	}
}

func (m *Machine) searchNote() string {
	if m.search == nil {
		return ""
	}
	switch m.search.mode {
	case domain.SearchBootstrap:
		return "Первичный поиск: три проверенных по W эндпоинта"
	case domain.SearchEmergency:
		return "Аварийный поиск: сервисного канала нет"
	case domain.SearchBackground:
		return "Фоновый поиск резерва; активный канал не затрагивается"
	}
	return ""
}

// TakeJournal returns and clears accumulated journal entries.
func (m *Machine) TakeJournal() []JournalEntry {
	if len(m.journal) == 0 {
		return nil
	}
	out := m.journal
	m.journal = nil
	return out
}

func (m *Machine) journalEvent(kind string, fields map[string]any) {
	m.journal = append(m.journal, JournalEntry{Kind: kind, Fields: fields})
}

func (m *Machine) nextOpID() uint64 {
	m.nextOp++
	return m.nextOp
}

func (m *Machine) other(s domain.SlotID) domain.SlotID {
	if s == domain.SlotA {
		return domain.SlotB
	}
	return domain.SlotA
}

func (m *Machine) canVerifyV() bool {
	return m.coreReady && m.firstLinkID() != ""
}

func (m *Machine) firstLinkID() string {
	for _, l := range m.vless {
		if l.ID != "" {
			return l.ID
		}
	}
	return ""
}

func (m *Machine) vlessIndex(id string) int {
	for i, l := range m.vless {
		if l.ID == id {
			return i
		}
	}
	return -1
}

// linkForSlot returns the link currently selected for a slot's exit.
func (m *Machine) linkForSlot(s domain.SlotID) string {
	if m.slotLink == nil {
		m.slotLink = map[domain.SlotID]string{}
	}
	if id := m.slotLink[s]; id != "" && m.vlessIndex(id) >= 0 {
		return id
	}
	id := m.firstLinkID()
	if id != "" {
		m.slotLink[s] = id
	}
	return id
}

func (m *Machine) linkRuntimeFor(s domain.SlotID, id string) *linkRuntime {
	if m.linkProbes == nil {
		m.linkProbes = map[domain.SlotID]map[string]*linkRuntime{}
	}
	byID := m.linkProbes[s]
	if byID == nil {
		byID = map[string]*linkRuntime{}
		m.linkProbes[s] = byID
	}
	lr := byID[id]
	if lr == nil {
		lr = &linkRuntime{}
		byID[id] = lr
	}
	return lr
}

func (m *Machine) lookupLinkRuntime(s domain.SlotID, id string) *linkRuntime {
	if m.linkProbes == nil {
		return nil
	}
	byID := m.linkProbes[s]
	if byID == nil {
		return nil
	}
	return byID[id]
}

// findAlternativeLink returns the highest-priority link other than the chosen
// one whose last probe through the slot succeeded.
func (m *Machine) findAlternativeLink(s domain.SlotID, chosen string) string {
	for _, l := range m.vless {
		if l.ID == "" || l.ID == chosen {
			continue
		}
		if lr := m.lookupLinkRuntime(s, l.ID); lr != nil && lr.hasResult && lr.ok {
			return l.ID
		}
	}
	return ""
}

// switchSlotLink changes the exit link of a slot. Traffic of the active (or
// activating) slot is moved by re-applying the selector with the new tag.
func (m *Machine) switchSlotLink(s domain.SlotID, linkID, reason string, effects *[]Effect) {
	m.resetQuality(s)
	m.slotLink[s] = linkID
	sl := m.slots[s]
	m.journalEvent("vless_switch", map[string]any{"slot": string(s), "generation": sl.Generation, "link_id": linkID, "reason": reason})
	if (sl.State == domain.StateActive || sl.State == domain.StateActivating) && m.coreReady {
		op := m.nextOpID()
		m.selectorOps[op] = selectorIntent{kind: "reapply", target: s, gen: sl.Generation, oldActive: s, reason: reason, linkID: linkID}
		*effects = append(*effects, EffectSelectSlot{OpID: op, Slot: s, Gen: sl.Generation, Reapply: true, LinkID: linkID})
	}
}

// resetSlotLinks forgets runtime link health of a slot (new session or link
// list change) and starts over from the highest-priority link.
func (m *Machine) resetSlotLinks(s domain.SlotID) {
	m.resetQuality(s)
	delete(m.linkProbes, s)
	delete(m.slotLink, s)
	if m.vCursor != nil {
		m.vCursor[s] = 0
	}
}

// VlessLinkStatus returns per-link health as last observed through the slots
// (the active slot wins) and the link selected for the active slot.
func (m *Machine) VlessLinkStatus() (map[string]bool, string) {
	health := map[string]bool{}
	activeSlot, _ := m.activeSlot()
	for _, l := range m.vless {
		if l.ID == "" {
			continue
		}
		if activeSlot != "" {
			if lr := m.lookupLinkRuntime(activeSlot, l.ID); lr != nil && lr.hasResult {
				health[l.ID] = lr.ok
				continue
			}
		}
		for _, s := range domain.Slots() {
			if lr := m.lookupLinkRuntime(s, l.ID); lr != nil && lr.hasResult {
				health[l.ID] = lr.ok
				break
			}
		}
	}
	active := ""
	if activeSlot != "" {
		active = m.linkForSlot(activeSlot)
	}
	if active == "" {
		active = m.firstLinkID()
	}
	return health, active
}

// ---- Apply ----

// Apply feeds one immutable event and returns the effects to execute.
func (m *Machine) Apply(ev Event) []Effect {
	effects := &[]Effect{}
	t := m.eventTime(ev)
	if !t.IsZero() {
		m.now = t
	}
	switch e := ev.(type) {
	case EvCmdStart:
		m.running = true
		m.bootstrapped = false
		m.searchError = ""
		m.reconcile(effects)
	case EvCmdStop:
		m.running = false
		m.stopAll(effects)
	case EvCmdSwitchToReserve:
		m.cmdSwitchToReserve(effects)
	case EvCmdDeletePrimary:
		m.cmdDeletePrimary(effects)
	case EvCmdDeleteReserve:
		m.cmdDeleteReserve(effects)
	case EvCmdReplaceReserve:
		m.cmdReplaceReserve(effects)
	case EvCmdRefreshProfiles:
		m.cmdRefreshProfiles(effects)
	case EvCmdRestoreProfiles:
		m.cmdRestoreProfiles(effects)
	case EvVlessLinksChanged:
		m.applyVlessChange(e.Links, effects)
	case EvTick:
		m.tick(effects)
	case EvCoreReady:
		m.coreReady = true
		m.coreGen++
		m.journalEvent("engine_state", map[string]any{"result": "ready", "pid": e.Pid})
		m.onCoreReady(effects)
	case EvCoreExit:
		m.coreReady = false
		m.onCoreExit(e)
	case EvSlotOpened:
		m.onSlotOpened(e, effects)
	case EvSlotOpenFailed:
		m.onSlotOpenFailed(e, effects)
	case EvSlotClosed:
		m.onSlotClosed(e, effects)
	case EvSlotCloseFailed:
		m.onSlotCloseFailed(e, effects)
	case EvWarpObserved:
		m.onWarpObserved(e, effects)
	case EvVlessObserved:
		m.onVlessObserved(e, effects)
	case EvSelectorApplied:
		m.onSelectorApplied(e, effects)
	case EvSelectorRejected:
		m.onSelectorRejected(e, effects)
	case EvDrainStarted:
		// drain_started is journaled when the command is issued
	case EvDrainCompleted:
		m.onDrainCompleted(e, effects)
	case EvCandidatesPlanned:
		m.onCandidatesPlanned(e, effects)
	case EvCandidateVerified:
		m.onCandidateVerified(e, effects)
	case EvCandidateFailed:
		m.onCandidateFailed(e, effects)
	case EvProvisionResult:
		m.onProvisionResult(e, effects)
	case EvOwnershipConflict:
		m.journalEvent("error", map[string]any{"class": "ownership_conflict", "object": e.Object, "detail": e.Detail})
	}
	return *effects
}

func (m *Machine) eventTime(ev Event) time.Time {
	switch e := ev.(type) {
	case EvCmdStart:
		return e.At
	case EvCmdStop:
		return e.At
	case EvCmdSwitchToReserve:
		return e.At
	case EvCmdDeletePrimary:
		return e.At
	case EvCmdDeleteReserve:
		return e.At
	case EvCmdReplaceReserve:
		return e.At
	case EvCmdRefreshProfiles:
		return e.At
	case EvCmdRestoreProfiles:
		return e.At
	case EvVlessLinksChanged:
		return e.At
	case EvTick:
		return e.Now
	case EvCoreReady:
		return e.At
	case EvCoreExit:
		return e.At
	case EvSlotOpened:
		return e.At
	case EvSlotOpenFailed:
		return e.At
	case EvSlotClosed:
		return e.At
	case EvSlotCloseFailed:
		return e.At
	case EvWarpObserved:
		return e.At
	case EvVlessObserved:
		return e.At
	case EvSelectorApplied:
		return e.At
	case EvSelectorRejected:
		return e.At
	case EvDrainStarted:
		return e.At
	case EvDrainCompleted:
		return e.At
	case EvCandidateVerified:
		return e.At
	case EvCandidateFailed:
		return e.At
	case EvProvisionResult:
		return e.At
	}
	return time.Time{}
}

// ---- transitions and journal ----

func (m *Machine) transition(sl *domain.Slot, slot domain.SlotID, to domain.SessionState, reason string) {
	from := sl.State
	if from == to {
		return
	}
	sl.State = to
	sl.Since = m.now
	if from != domain.StateEmpty || to != domain.StateEmpty {
		fields := map[string]any{"slot": string(slot), "generation": sl.Generation, "from": string(from), "to": string(to), "reason": reason, "role": string(sl.Role)}
		m.journalEvent("state_transition", fields)
	}
}

func (m *Machine) activeSlot() (domain.SlotID, *domain.Slot) {
	for _, s := range domain.Slots() {
		if sl := m.slots[s]; sl != nil && sl.State == domain.StateActive {
			return s, sl
		}
	}
	return "", nil
}

func (m *Machine) findStandbyHealthy() (domain.SlotID, *domain.Slot) {
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		if m.canServeReserve(s) {
			return s, sl
		}
	}
	return "", nil
}

func (m *Machine) resetQuality(s domain.SlotID) {
	sl := m.slots[s]
	sl.VFastStreak, sl.VSlowStreak = 0, 0
	sl.VChecked = time.Time{}
	for _, link := range m.linkProbes[s] {
		link.reserve = nil
	}
}

func (m *Machine) ReserveReady(s domain.SlotID) bool {
	return m.params.ReserveReady(m.slots[s], m.now)
}

func (p Params) ReserveReady(sl *domain.Slot, now time.Time) bool {
	return usableReserve(sl) && (p.VMaxLatencyMS <= 0 ||
		(sl.VFastStreak >= p.FailThresholdV && now.Sub(sl.VChecked) <= 2*p.ProbePeriod))
}

func usableReserve(sl *domain.Slot) bool {
	return sl != nil && sl.State == domain.StateStandby && sl.W == domain.CheckOK && sl.V == domain.CheckOK && sl.VFails == 0 && sl.WFails == 0
}

func (m *Machine) canServeReserve(s domain.SlotID) bool {
	return usableReserve(m.slots[s])
}

func (m *Machine) hasTransientSlot() bool {
	for _, s := range domain.Slots() {
		switch m.slots[s].State {
		case domain.StateOpening, domain.StateVerifying, domain.StateVerifyingV, domain.StateActivating,
			domain.StateDraining, domain.StateClosing:
			return true
		// WarpReady is a stable resting state when VLESS verification is not
		// available (no link or engine not ready); reconcile starts V
		// verification itself when it becomes possible, so a WarpReady slot
		// must not block search for a missing second W-ready slot.
		case domain.StateStandby:
			// healthy Standby is not transient, but an unhealthy one is handled elsewhere
			sl := m.slots[s]
			if sl.W != domain.CheckOK || sl.V != domain.CheckOK {
				return true
			}
		}
	}
	return false
}

func (m *Machine) hasEmptySlot() bool {
	for _, s := range domain.Slots() {
		if m.slots[s].State == domain.StateEmpty && m.openOps[s] == 0 {
			return true
		}
	}
	return false
}

func (m *Machine) selectorInFlight() bool {
	for _, intent := range m.selectorOps {
		if intent.kind != "reapply" {
			return true
		}
	}
	return false
}

// ---- pool and quarantine ----

func (m *Machine) addPoolCandidateLocked(ep string, latency int, verifiedAt time.Time, state domain.CandidateState) {
	if ep == "" {
		return
	}
	if m.endpoints[ep] != nil && m.endpoints[ep].Quarantined(m.now) && state != domain.CandidateStale {
		return
	}
	for i := range m.pool {
		if m.pool[i].Endpoint == ep {
			m.pool[i].WLatencyMS = latency
			m.pool[i].VerifiedAt = verifiedAt
			m.pool[i].State = state
			m.pool[i].Reason = ""
			return
		}
	}
	m.pool = append(m.pool, domain.Candidate{Endpoint: ep, WLatencyMS: latency, VerifiedAt: verifiedAt, State: state})
	m.journalEvent("pool_changed", map[string]any{"pool_count": len(m.pool), "state": string(state), "endpoint": ep, "reason": "added"})
}

func (m *Machine) removePoolEndpoint(ep string, state domain.CandidateState, reason string) {
	out := m.pool[:0]
	removed := false
	for _, c := range m.pool {
		if c.Endpoint == ep {
			removed = true
			continue
		}
		out = append(out, c)
	}
	m.pool = out
	if removed {
		m.journalEvent("pool_changed", map[string]any{"pool_count": len(m.pool), "state": string(state), "endpoint": ep, "reason": reason})
	}
}

func (m *Machine) recordQuality(ep string, bad bool) {
	rec := m.endpoints[ep]
	if rec == nil {
		rec = &domain.EndpointRecord{}
		m.endpoints[ep] = rec
	}
	rec.VChecks++
	if bad {
		rec.VBad++
	}
	rec.VLastChecked = m.now
}

func (m *Machine) clearQuarantine(ep string) {
	rec := m.endpoints[ep]
	if rec == nil || rec.VChecks == 0 {
		delete(m.endpoints, ep)
		return
	}
	rec.QuarantinedUntil = time.Time{}
	rec.Reason = ""
	rec.WFails, rec.VFails = 0, 0
}

func (m *Machine) clearQuarantineForW(ep string) {
	rec := m.endpoints[ep]
	if rec == nil {
		return
	}
	if rec.Reason == reasonVlessUnreachable || rec.Reason == reasonVSlow {
		return
	}
	m.clearQuarantine(ep)
}

// recordFailure increments failure counters and sets a growing quarantine.
func (m *Machine) recordFailure(ep, reason, kind string) {
	if ep == "" {
		return
	}
	rec := m.endpoints[ep]
	if rec == nil {
		rec = &domain.EndpointRecord{}
		m.endpoints[ep] = rec
	}
	if kind == "v" {
		rec.VFails++
	} else {
		rec.WFails++
	}
	total := rec.WFails + rec.VFails
	shift := total - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 20 {
		shift = 20
	}
	d := m.params.QuarantineBase
	for i := 0; i < shift; i++ {
		if d >= m.params.QuarantineMax/2 {
			d = m.params.QuarantineMax
			break
		}
		d *= 2
	}
	if d > m.params.QuarantineMax {
		d = m.params.QuarantineMax
	}
	rec.QuarantinedUntil = m.now.Add(d)
	rec.Reason = reason
	rec.LastFailureAt = m.now
	m.journalEvent("candidate_quarantined", map[string]any{"endpoint": ep, "reason": reason, "cooldown_ms": d.Milliseconds()})
}

func (m *Machine) qualityPenalty(ep string) float64 {
	rec := m.endpoints[ep]
	if rec == nil || rec.VChecks == 0 {
		return 0.5
	}
	return float64(rec.VBad) / float64(rec.VChecks)
}

func (m *Machine) pickBestCandidate() (domain.Candidate, bool) {
	// bootstrap priority order first
	for _, ep := range m.candidateOrder {
		for _, c := range m.pool {
			if c.Endpoint == ep {
				return c, true
			}
		}
	}
	type ranked struct {
		c     domain.Candidate
		fresh bool
	}
	var list []ranked
	for _, c := range m.pool {
		if c.State != domain.CandidateVerified && c.State != domain.CandidateStale {
			continue
		}
		if rec := m.endpoints[c.Endpoint]; rec != nil && rec.Quarantined(m.now) {
			continue
		}
		fresh := c.State == domain.CandidateVerified
		if fresh && m.params.CandidateTTL > 0 && m.now.Sub(c.VerifiedAt) > m.params.CandidateTTL {
			fresh = false
		}
		list = append(list, ranked{c: c, fresh: fresh})
	}
	if len(list) == 0 {
		return domain.Candidate{}, false
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].fresh != list[j].fresh {
			return list[i].fresh
		}
		left, right := m.qualityPenalty(list[i].c.Endpoint), m.qualityPenalty(list[j].c.Endpoint)
		if left != right {
			return left < right
		}
		if list[i].c.WLatencyMS != list[j].c.WLatencyMS {
			return list[i].c.WLatencyMS < list[j].c.WLatencyMS
		}
		return list[i].c.VerifiedAt.After(list[j].c.VerifiedAt)
	})
	return list[0].c, true
}

func (m *Machine) poolCount() int { return len(m.pool) }

func (m *Machine) hasPoolCandidate() bool {
	for _, c := range m.pool {
		if c.State == domain.CandidateVerified || c.State == domain.CandidateStale {
			return true
		}
	}
	return false
}

func (m *Machine) wReadyCount() int {
	n := 0
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		switch sl.State {
		case domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActivating, domain.StateActive:
			if sl.W == domain.CheckOK {
				n++
			}
		}
	}
	return n
}

// ---- slot opening/closing ----

func (m *Machine) profileForSlot(s domain.SlotID) *domain.Profile {
	role := s.ProfileRole()
	if p := m.pending[role]; p != nil {
		return p
	}
	return m.profiles[role]
}

func (m *Machine) startOpen(s domain.SlotID, endpoint string, profile *domain.Profile, effects *[]Effect) {
	sl := m.slots[s]
	m.resetSlotLinks(s)
	// Any probe result from a previous generation is stale; never let an
	// abandoned in-flight op block probes of the new session.
	delete(m.wOps, s)
	delete(m.vOps, s)
	delete(m.drainOps, s)
	sl.Generation++
	sl.Endpoint = endpoint
	sl.Role = domain.RoleNone
	sl.W = domain.CheckUnknown
	sl.V = domain.CheckUnknown
	sl.WFails, sl.VFails = 0, 0
	sl.WLatencyMS, sl.VLatencyMS = 0, 0
	sl.HTTPStatus = 0
	sl.WReason, sl.VReason = "", ""
	sl.LastError = ""
	sl.ProfileGeneration = profile.Generation
	m.openingProfileGen[s] = profile.Generation
	m.transition(sl, s, domain.StateOpening, "start_session")
	op := m.nextOpID()
	m.openOps[s] = op
	*effects = append(*effects, EffectOpenSession{OpID: op, Slot: s, Gen: sl.Generation, Endpoint: endpoint, Profile: *profile})
}

// discardPendingOnFailure rolls back a pending (rotated) profile if the slot
// was opened with it.
func (m *Machine) pendingInUse(s domain.SlotID) bool {
	role := s.ProfileRole()
	p := m.pending[role]
	if p == nil {
		return false
	}
	return m.slots[s].ProfileGeneration == p.Generation
}

func (m *Machine) rollbackPending(s domain.SlotID, effects *[]Effect) {
	role := s.ProfileRole()
	if !m.pendingInUse(s) {
		return
	}
	p := m.pending[role]
	delete(m.pending, role)
	if len(m.pending) == 0 && !m.provisionInFlightAny() {
		m.refreshAt = m.nextRefreshAt()
	}
	// Retry the same endpoint with the previous valid profile: rollback is
	// about the candidate profile, not about the endpoint.
	if ep := m.slots[s].Endpoint; ep != "" {
		m.rotationEndpoint[s] = ep
	}
	m.journalEvent("provision_result", map[string]any{"role": string(role), "profile_gen": p.Generation, "result": "failed_rollback", "strategy_id": ""})
	*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
}

func (m *Machine) commitPending(s domain.SlotID, effects *[]Effect) {
	role := s.ProfileRole()
	p := m.pending[role]
	if p == nil || m.slots[s].ProfileGeneration != p.Generation {
		return
	}
	if old := m.profiles[role]; old != nil {
		m.retired[role] = append(m.retired[role], *old)
		if len(m.retired[role]) > 1 {
			m.retired[role] = m.retired[role][len(m.retired[role])-1:]
		}
	}
	m.profiles[role] = p
	delete(m.pending, role)
	delete(m.rotationEndpoint, s)
	if len(m.pending) == 0 && !m.provisionInFlightAny() {
		m.refreshErr = ""
		m.refreshAt = m.nextRefreshAt()
	}
	m.journalEvent("provision_result", map[string]any{"role": string(role), "profile_gen": p.Generation, "result": "activated", "strategy_id": ""})
	*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
}

func (m *Machine) beginClose(s domain.SlotID, reason string, quarantine bool, effects *[]Effect) {
	sl := m.slots[s]
	ep := sl.Endpoint
	if quarantine && ep != "" {
		m.recordFailure(ep, reason, "w")
		m.removePoolEndpoint(ep, domain.CandidateQuarantined, reason)
	}
	sl.Role = domain.RoleNone
	m.transition(sl, s, domain.StateClosing, reason)
	op := m.nextOpID()
	m.closeOps[s] = op
	delete(m.wOps, s)
	delete(m.vOps, s)
	*effects = append(*effects, EffectCloseSession{OpID: op, Slot: s, Gen: sl.Generation, Reason: reason})
}

func (m *Machine) emitDrain(s domain.SlotID, mode domain.DrainMode, reason string, effects *[]Effect) {
	sl := m.slots[s]
	sl.Role = domain.RoleNone
	m.transition(sl, s, domain.StateDraining, reason)
	op := m.nextOpID()
	m.drainOps[s] = op
	m.journalEvent("drain_started", map[string]any{"slot": string(s), "generation": sl.Generation, "mode": string(mode)})
	*effects = append(*effects, EffectDrain{OpID: op, Slot: s, Gen: sl.Generation, Mode: mode, Timeout: m.params.DrainTimeout})
}

// ---- selector ----

func (m *Machine) beginSwitch(target, oldActive domain.SlotID, mode domain.DrainMode, reason string, effects *[]Effect) {
	t := m.slots[target]
	m.transition(t, target, domain.StateActivating, "promote")
	t.Role = domain.RolePrimary
	op := m.nextOpID()
	linkID := m.linkForSlot(target)
	m.selectorOps[op] = selectorIntent{kind: "promote", target: target, gen: t.Generation, oldActive: oldActive, mode: mode, reason: reason, linkID: linkID}
	*effects = append(*effects, EffectSelectSlot{OpID: op, Slot: target, Gen: t.Generation, LinkID: linkID})
}

func (m *Machine) beginClear(oldActive domain.SlotID, mode domain.DrainMode, reason string, effects *[]Effect) {
	op := m.nextOpID()
	m.selectorOps[op] = selectorIntent{kind: "clear", oldActive: oldActive, mode: mode, reason: reason}
	*effects = append(*effects, EffectSelectSlot{OpID: op, Slot: "", Gen: 0})
}

func (m *Machine) onSelectorApplied(e EvSelectorApplied, effects *[]Effect) {
	intent, ok := m.selectorOps[e.OpID]
	if !ok {
		// Untracked confirmation: accept only if it matches current states.
		if e.Slot != "" {
			if sl := m.slots[e.Slot]; sl != nil && sl.Generation == e.Gen && sl.State == domain.StateActivating {
				t := sl
				m.transition(t, e.Slot, domain.StateActive, "selector_applied")
				m.resetQuality(e.Slot)
				t.Role = domain.RolePrimary
			}
		}
		m.reconcile(effects)
		return
	}
	delete(m.selectorOps, e.OpID)
	switch intent.kind {
	case "reapply":
		m.journalEvent("selector_change", map[string]any{"from_slot": string(intent.oldActive), "to_slot": string(e.Slot), "result": "reapplied", "generation": e.Gen})
	case "promote":
		t := m.slots[intent.target]
		if t != nil && t.Generation == intent.gen && t.State == domain.StateActivating {
			m.transition(t, intent.target, domain.StateActive, intent.reason)
			m.resetQuality(intent.target)
			// A probe started while in reserve cannot qualify the new primary.
			if m.vOps[intent.target] != 0 {
				delete(m.vOps, intent.target)
				m.vCursor[intent.target] = 0
				m.nextV[intent.target] = m.now
			}
			t.Role = domain.RolePrimary
			t.W = domain.CheckOK
			if t.V == domain.CheckUnknown && m.canVerifyV() {
				m.startV(intent.target, effects)
			}
		}
		if intent.oldActive != "" && intent.oldActive != intent.target {
			if old := m.slots[intent.oldActive]; old != nil && old.State == domain.StateActive {
				m.journalEvent("selector_change", map[string]any{"from_slot": string(intent.oldActive), "to_slot": string(intent.target), "result": "applied", "generation": e.Gen})
				if intent.reason == "v_latency" && old.W == domain.CheckOK && old.V == domain.CheckOK {
					// Existing connections can finish on the same interface after the selector moves.
					old.Role = domain.RoleReserve
					m.transition(old, intent.oldActive, domain.StateStandby, "quality_demote")
					m.resetQuality(intent.oldActive)
					delete(m.vOps, intent.oldActive)
					m.vCursor[intent.oldActive] = 0
					m.nextV[intent.oldActive] = m.now
				} else {
					m.emitDrain(intent.oldActive, intent.mode, intent.reason, effects)
				}
			}
		} else {
			m.journalEvent("selector_change", map[string]any{"from_slot": "", "to_slot": string(intent.target), "result": "applied", "generation": e.Gen})
		}
	case "clear":
		m.journalEvent("selector_change", map[string]any{"from_slot": string(intent.oldActive), "to_slot": "", "result": "cleared", "generation": 0})
		if old := m.slots[intent.oldActive]; old != nil && old.State == domain.StateActive {
			m.emitDrain(intent.oldActive, intent.mode, intent.reason, effects)
		}
	}
	m.reconcile(effects)
}

func (m *Machine) onSelectorRejected(e EvSelectorRejected, effects *[]Effect) {
	intent, ok := m.selectorOps[e.OpID]
	if !ok {
		m.reconcile(effects)
		return
	}
	delete(m.selectorOps, e.OpID)
	switch intent.kind {
	case "promote":
		t := m.slots[intent.target]
		if t != nil && t.Generation == intent.gen && t.State == domain.StateActivating {
			m.transition(t, intent.target, domain.StateStandby, "selector_rejected")
			t.Role = domain.RoleReserve
		}
		m.journalEvent("selector_change", map[string]any{"from_slot": string(intent.oldActive), "to_slot": string(intent.target), "result": "rejected", "reason": e.Reason, "generation": e.Gen})
	case "clear":
		m.journalEvent("selector_change", map[string]any{"from_slot": string(intent.oldActive), "to_slot": "", "result": "rejected", "reason": e.Reason})
	case "reapply":
		m.journalEvent("selector_change", map[string]any{"to_slot": string(e.Slot), "result": "reapply_rejected", "reason": e.Reason, "generation": e.Gen})
		m.selectorRetryAt = m.now.Add(m.params.ProbePeriod)
	}
	m.reconcile(effects)
}

// ---- event handlers ----

func (m *Machine) onSlotOpened(e EvSlotOpened, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen || sl.State != domain.StateOpening || m.openOps[e.Slot] != e.OpID {
		return
	}
	delete(m.openOps, e.Slot)
	delete(m.openingProfileGen, e.Slot)
	sl.W = domain.CheckUnknown
	sl.V = domain.CheckUnknown
	m.transition(sl, e.Slot, domain.StateVerifying, "slot_opened")
	m.startW(e.Slot, effects)
}

func (m *Machine) onSlotOpenFailed(e EvSlotOpenFailed, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen || sl.State != domain.StateOpening {
		return
	}
	delete(m.openOps, e.Slot)
	sl.LastError = e.Reason
	rollback := m.pendingInUse(e.Slot)
	if rollback {
		m.rollbackPending(e.Slot, effects)
	} else if sl.Endpoint != "" {
		m.recordFailure(sl.Endpoint, "open_failed", "w")
		m.removePoolEndpoint(sl.Endpoint, domain.CandidateQuarantined, "open_failed")
	}
	m.beginClose(e.Slot, "open_failed", false, effects)
	m.reconcile(effects)
}

func (m *Machine) onSlotClosed(e EvSlotClosed, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen {
		return
	}
	if m.closeOps[e.Slot] == 0 && sl.State != domain.StateClosing {
		return
	}
	delete(m.closeOps, e.Slot)
	delete(m.openOps, e.Slot)
	delete(m.wOps, e.Slot)
	delete(m.vOps, e.Slot)
	delete(m.drainOps, e.Slot)
	// A session that closes before reaching WarpReady and was using a pending
	// profile must roll back to the previous valid profile.
	if sl.State != domain.StateActive && sl.State != domain.StateStandby && sl.State != domain.StateDraining && m.pendingInUse(e.Slot) {
		m.rollbackPending(e.Slot, effects)
	}
	sl.Endpoint = ""
	sl.Role = domain.RoleNone
	sl.W = domain.CheckUnknown
	sl.V = domain.CheckUnknown
	sl.WFails, sl.VFails = 0, 0
	sl.WLatencyMS, sl.VLatencyMS = 0, 0
	sl.ProfileGeneration = 0
	m.openingProfileGen[e.Slot] = 0
	m.transition(sl, e.Slot, domain.StateEmpty, "closed")
	m.journalEvent("slot_closed", map[string]any{"slot": string(e.Slot), "generation": e.Gen})
	m.reconcile(effects)
}

func (m *Machine) onSlotCloseFailed(e EvSlotCloseFailed, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen || sl.State != domain.StateClosing {
		return
	}
	delete(m.closeOps, e.Slot)
	sl.LastError = e.Reason
	m.journalEvent("slot_close_failed", map[string]any{"slot": string(e.Slot), "generation": e.Gen, "reason": e.Reason})
	m.closeRetryAt[e.Slot] = m.now.Add(m.params.CloseRetry)
	m.journalEvent("error", map[string]any{"class": "close_failed", "slot": string(e.Slot), "reason": e.Reason})
}

func (m *Machine) startW(s domain.SlotID, effects *[]Effect) {
	sl := m.slots[s]
	if m.wOps[s] != 0 {
		return
	}
	op := m.nextOpID()
	m.wOps[s] = op
	m.nextW[s] = m.now.Add(m.params.ProbePeriod)
	*effects = append(*effects, EffectVerifySession{OpID: op, Slot: s, Gen: sl.Generation, Endpoint: sl.Endpoint})
}

func (m *Machine) startV(s domain.SlotID, effects *[]Effect) {
	sl := m.slots[s]
	if m.vOps[s] != 0 || !m.canVerifyV() {
		return
	}
	if sl.State == domain.StateWarpReady {
		m.transition(sl, s, domain.StateVerifyingV, "vless_configured_and_core_ready")
	}
	if m.vCursor == nil {
		m.vCursor = map[domain.SlotID]int{}
	}
	m.vCursor[s] = 0
	m.emitVProbe(s, effects)
}

// emitVProbe starts the next link probe of the slot's current round.
func (m *Machine) emitVProbe(s domain.SlotID, effects *[]Effect) {
	sl := m.slots[s]
	cur := m.vCursor[s]
	if cur >= len(m.vless) || m.vOps[s] != 0 {
		return
	}
	link := m.vless[cur]
	if link.ID == "" {
		return
	}
	m.vCursor[s] = cur + 1
	op := m.nextOpID()
	m.vOps[s] = op
	*effects = append(*effects, EffectVerifyVless{OpID: op, Slot: s, Gen: sl.Generation, LinkID: link.ID})
}

// continueV probes the remaining links of the round back-to-back; only the
// end of a full round schedules the next periodic probe.
func (m *Machine) continueV(s domain.SlotID, effects *[]Effect) {
	sl := m.slots[s]
	switch sl.State {
	case domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActivating, domain.StateActive:
	default:
		m.vCursor[s] = 0
		return
	}
	if m.vOps[s] != 0 {
		return
	}
	if !m.canVerifyV() {
		m.vCursor[s] = 0
		return
	}
	for m.vCursor[s] < len(m.vless) && m.vless[m.vCursor[s]].ID == "" {
		m.vCursor[s]++
	}
	if m.vCursor[s] < len(m.vless) {
		m.emitVProbe(s, effects)
		return
	}
	m.vCursor[s] = 0
	m.nextV[s] = m.now.Add(m.params.ProbePeriod)
}

func (m *Machine) onWarpObserved(e EvWarpObserved, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen || m.wOps[e.Slot] != e.OpID {
		return
	}
	delete(m.wOps, e.Slot)
	if e.LatencyMS < 0 {
		e.LatencyMS = 0
	}
	sl.LastChecked = m.now
	sl.WLatencyMS = e.LatencyMS
	sl.HTTPStatus = e.HTTPStatus
	sl.WReason = e.Reason
	fields := map[string]any{"slot": string(e.Slot), "generation": e.Gen, "ok": e.OK, "latency_ms": e.LatencyMS, "http_code": e.HTTPStatus, "reason": e.Reason, "target_id": e.TargetID}
	m.journalEvent("w_check", fields)
	isProbeSlot := false
	_ = isProbeSlot

	switch sl.State {
	case domain.StateVerifying, domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActivating, domain.StateActive:
	default:
		return
	}
	if !e.OK && e.Reason == "target_unavailable" {
		// The probe target or its DNS is unavailable, not the endpoint.
		// Never count it as an endpoint failure; retry on the next period.
		sl.WReason = e.Reason
		m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
		m.reconcile(effects)
		return
	}
	if e.OK {
		sl.W = domain.CheckOK
		sl.WFails = 0
		m.clearQuarantineForW(sl.Endpoint)
		switch sl.State {
		case domain.StateVerifying:
			m.transition(sl, e.Slot, domain.StateWarpReady, "w_verified")
			m.commitPending(e.Slot, effects)
			if m.canVerifyV() {
				m.startV(e.Slot, effects)
			} else {
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			}
		case domain.StateWarpReady:
			if m.canVerifyV() {
				m.startV(e.Slot, effects)
			} else {
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			}
		case domain.StateVerifyingV, domain.StateStandby, domain.StateActivating, domain.StateActive:
			m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
		}
	} else {
		sl.WFails++
		switch sl.State {
		case domain.StateVerifying:
			rollback := m.pendingInUse(e.Slot)
			sl.W = domain.CheckFail
			if rollback {
				m.rollbackPending(e.Slot, effects)
			} else {
				m.recordFailure(sl.Endpoint, "w_failed", "w")
				m.removePoolEndpoint(sl.Endpoint, domain.CandidateQuarantined, "w_failed")
			}
			m.beginClose(e.Slot, "w_failed", false, effects)
		case domain.StateWarpReady, domain.StateVerifyingV:
			if sl.WFails >= m.params.FailThresholdW {
				sl.W = domain.CheckFail
				m.serviceFailure(e.Slot, "w_failed", "w", effects)
			} else {
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			}
		case domain.StateStandby:
			if sl.WFails >= m.params.FailThresholdW {
				sl.W = domain.CheckFail
				m.serviceFailure(e.Slot, "w_failed", "w", effects)
			} else {
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			}
		case domain.StateActive, domain.StateActivating:
			if sl.WFails >= m.params.FailThresholdW {
				sl.W = domain.CheckFail
				m.handleActiveFailure(e.Slot, "w_failed", effects)
			} else {
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			}
		}
	}
	m.reconcile(effects)
}

func (m *Machine) onVlessObserved(e EvVlessObserved, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen || m.vOps[e.Slot] != e.OpID {
		return
	}
	delete(m.vOps, e.Slot)
	sl.LastChecked = m.now
	sl.VLatencyMS = e.LatencyMS
	sl.VReason = e.Reason
	if e.OK && m.params.VMaxLatencyMS > 0 && e.LatencyMS > m.params.VMaxLatencyMS {
		sl.VReason = reasonVSlow
		e.Reason = reasonVSlow
	}
	// Journal and transitions must reflect the effective result after quality filtering.
	m.journalEvent("v_check", map[string]any{"slot": string(e.Slot), "generation": e.Gen, "ok": e.OK, "latency_ms": e.LatencyMS, "reason": e.Reason, "link_id": e.LinkID})

	switch sl.State {
	case domain.StateVerifyingV, domain.StateWarpReady, domain.StateStandby, domain.StateActivating, domain.StateActive:
	default:
		m.vCursor[e.Slot] = 0
		return
	}

	// Unknown (engine not ready or link not configured) is never a failure.
	if !e.OK && (e.Reason == "not_configured" || e.Reason == "core_not_ready" || e.Reason == "unknown" || e.Reason == "") {
		sl.V = domain.CheckUnknown
		m.resetQuality(e.Slot)
		if sl.State == domain.StateVerifyingV {
			m.transition(sl, e.Slot, domain.StateWarpReady, "v_unknown")
		}
		if m.canVerifyV() && sl.State == domain.StateWarpReady {
			m.nextV[e.Slot] = m.now.Add(m.params.ProbePeriod)
		}
		m.vCursor[e.Slot] = 0
		m.reconcile(effects)
		return
	}

	chosen := m.linkForSlot(e.Slot)
	if e.LinkID == "" {
		// Untagged observations belong to the currently selected link.
		e.LinkID = chosen
	}
	lr := m.linkRuntimeFor(e.Slot, e.LinkID)
	lr.hasResult = true
	lr.latencyMS = e.LatencyMS
	if e.OK {
		lr.ok = true
		lr.fails = 0
		lr.oks++
	} else {
		lr.ok = false
		lr.oks = 0
		lr.fails++
	}

	if e.LinkID == chosen {
		m.recordQuality(sl.Endpoint, !e.OK || e.Reason == reasonVSlow)
		if e.OK {
			// The next observation includes the probe interval and its own dial time.
			if m.now.Sub(sl.VChecked) > 2*m.params.ProbePeriod+m.params.VProbeTimeout {
				m.resetQuality(e.Slot)
			}
			sl.VChecked = m.now
			if sl.State == domain.StateStandby || sl.State == domain.StateVerifyingV || sl.State == domain.StateWarpReady {
				lr.observeReserve(m.now, m.params.VReserveWindow, e.Reason == reasonVSlow)
			}
			if e.Reason == reasonVSlow {
				sl.VSlowStreak++
				sl.VFastStreak = 0
			} else {
				sl.VSlowStreak = 0
				sl.VFastStreak++
			}
			sl.V = domain.CheckOK
			sl.VFails = 0
			m.clearQuarantine(sl.Endpoint)
			switch sl.State {
			case domain.StateVerifyingV:
				m.transition(sl, e.Slot, domain.StateStandby, "v_verified")
				sl.Role = domain.RoleReserve
				m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
			case domain.StateWarpReady:
				// Late success after returning to WarpReady.
				m.transition(sl, e.Slot, domain.StateStandby, "v_verified")
				sl.Role = domain.RoleReserve
			}
		} else {
			m.resetQuality(e.Slot)
			sl.VFails = lr.fails
			sl.VReason = e.Reason
			if sl.VFails >= m.params.FailThresholdV {
				if alt := m.findAlternativeLink(e.Slot, chosen); alt != "" {
					m.switchSlotLink(e.Slot, alt, "vless_link_failover", effects)
					sl.V = domain.CheckOK
					sl.VFails = 0
					sl.VReason = ""
					m.resetQuality(e.Slot)
					if alr := m.lookupLinkRuntime(e.Slot, alt); alr != nil {
						sl.VLatencyMS = alr.latencyMS
					}
					if sl.State == domain.StateVerifyingV || sl.State == domain.StateWarpReady {
						m.transition(sl, e.Slot, domain.StateStandby, "v_verified")
						sl.Role = domain.RoleReserve
						m.nextW[e.Slot] = m.now.Add(m.params.ProbePeriod)
					}
				} else {
					sl.V = domain.CheckFail
					switch sl.State {
					case domain.StateVerifyingV, domain.StateWarpReady, domain.StateStandby:
						m.serviceFailure(e.Slot, reasonVlessUnreachable, "v", effects)
					case domain.StateActive, domain.StateActivating:
						m.handleActiveFailure(e.Slot, reasonVlessUnreachable, effects)
					}
				}
			}
		}
	} else if e.OK {
		// A working higher-priority link wins back only after a streak of
		// successes while the currently selected link is still working.
		chosenIdx := m.vlessIndex(chosen)
		linkIdx := m.vlessIndex(e.LinkID)
		cur := m.lookupLinkRuntime(e.Slot, chosen)
		if linkIdx >= 0 && linkIdx < chosenIdx && lr.oks >= m.params.FailThresholdV && cur != nil && cur.hasResult && cur.ok {
			m.switchSlotLink(e.Slot, e.LinkID, "vless_link_recover", effects)
			sl.V = domain.CheckOK
			sl.VFails = 0
			sl.VReason = e.Reason
			sl.VLatencyMS = e.LatencyMS
			m.resetQuality(e.Slot)
		}
	}
	m.continueV(e.Slot, effects)
	m.reconcile(effects)
}

// serviceFailure handles threshold failures for WarpReady/VerifyingV/Standby.
func (m *Machine) serviceFailure(s domain.SlotID, reason, kind string, effects *[]Effect) {
	sl := m.slots[s]
	ep := sl.Endpoint
	m.recordFailure(ep, reason, kind)
	m.removePoolEndpoint(ep, domain.CandidateQuarantined, reason)
	m.journalEvent("candidate_quarantined", map[string]any{"endpoint": ep, "slot": string(s), "reason": reason})
	m.beginClose(s, reason, false, effects)
}

// handleActiveFailure handles threshold W or V failure of the Active slot.
func (m *Machine) handleActiveFailure(s domain.SlotID, reason string, effects *[]Effect) {
	sl := m.slots[s]
	if sl.State != domain.StateActive && sl.State != domain.StateActivating {
		return
	}
	ep := sl.Endpoint
	m.recordFailure(ep, reason, failKindOf(reason))
	m.removePoolEndpoint(ep, domain.CandidateQuarantined, reason)
	if m.selectorInFlight() {
		// A switch is already in flight; the new active slot will take over.
		m.reconcile(effects)
		return
	}
	other := m.other(s)
	if m.canServeReserve(other) {
		m.beginSwitch(other, s, domain.DrainForced, reason, effects)
	} else {
		m.beginClear(s, domain.DrainForced, reason, effects)
	}
	m.reconcile(effects)
}

func failKindOf(reason string) string {
	if reason == reasonVlessUnreachable || reason == reasonVSlow {
		return "v"
	}
	return "w"
}

func (m *Machine) onDrainCompleted(e EvDrainCompleted, effects *[]Effect) {
	sl := m.slots[e.Slot]
	if sl == nil || sl.Generation != e.Gen {
		return
	}
	if sl.State != domain.StateDraining {
		return
	}
	op := m.drainOps[e.Slot]
	m.journalEvent("drain_completed", map[string]any{"slot": string(e.Slot), "generation": e.Gen, "mode": string(e.Mode), "remaining": e.Remaining, "closed": e.Closed, "forced": e.Forced, "remaining_unknown": e.RemainingUnknown})
	delete(m.drainOps, e.Slot)
	_ = op
	sl.Role = domain.RoleNone
	m.transition(sl, e.Slot, domain.StateClosing, "drain_completed")
	opID := m.nextOpID()
	m.closeOps[e.Slot] = opID
	*effects = append(*effects, EffectCloseSession{OpID: opID, Slot: e.Slot, Gen: sl.Generation, Reason: "drain_completed"})
	m.reconcile(effects)
}

// ---- provisioning ----

func (m *Machine) ensureProfiles(effects *[]Effect) {
	for _, role := range domain.ProfileRoles() {
		if m.profiles[role] != nil {
			continue
		}
		if m.provInFlight[role] {
			continue
		}
		if m.now.Before(m.provRetryAt[role]) {
			continue
		}
		m.startProvision(role, "cold_start", effects)
	}
}

func (m *Machine) startProvision(role domain.ProfileRole, reason string, effects *[]Effect) {
	op := m.nextOpID()
	m.provOps[op] = role
	m.provInFlight[role] = true
	m.provReason[role] = reason
	*effects = append(*effects, EffectProvisionProfile{OpID: op, Role: role, Reason: reason})
}

func (m *Machine) onProvisionResult(e EvProvisionResult, effects *[]Effect) {
	role, ok := m.provOps[e.OpID]
	if !ok {
		return
	}
	delete(m.provOps, e.OpID)
	m.provInFlight[role] = false
	reason := m.provReason[role]
	if !e.OK || e.Profile == nil {
		m.provFails[role]++
		m.provErr[role] = e.Err
		m.provRetryAt[role] = m.now.Add(m.params.ProvisionRetry)
		if m.profilesReady() {
			m.refreshErr = e.Err
			m.refreshAt = m.now.Add(m.params.ProvisionRetry)
		}
		m.journalEvent("provision_result", map[string]any{"role": string(role), "result": "failed", "strategy_id": e.StrategyID, "error_class": e.Err})
		m.reconcile(effects)
		return
	}
	prof := *e.Profile
	prof.Role = role
	if prof.Generation == 0 {
		prof.Generation = m.nextGeneration(role)
	}
	m.provErr[role] = ""
	m.provFails[role] = 0
	m.refreshPath = refreshPathFor(e.StrategyID)
	if !m.provisionInFlightAny() && len(m.pending) == 0 {
		m.refreshErr = ""
		m.refreshAt = m.nextRefreshAt()
	}
	m.journalEvent("provision_result", map[string]any{"role": string(role), "profile_gen": prof.Generation, "result": "ok", "strategy_id": e.StrategyID})
	if m.profiles[role] == nil {
		m.profiles[role] = &prof
		*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
		m.reconcile(effects)
		return
	}
	// Rotation: keep the current profile working until the new one is proven
	// in a new session.
	if role == domain.ProfileProbe {
		m.retireAndReplace(role, &prof)
		*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
		m.reconcile(effects)
		return
	}
	m.pending[role] = &prof
	*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
	_ = reason
	m.tryRotate(role, effects)
	m.reconcile(effects)
}

func (m *Machine) retireAndReplace(role domain.ProfileRole, prof *domain.Profile) {
	if old := m.profiles[role]; old != nil {
		m.retired[role] = append(m.retired[role], *old)
		if len(m.retired[role]) > 1 {
			m.retired[role] = m.retired[role][len(m.retired[role])-1:]
		}
	}
	m.profiles[role] = prof
	delete(m.pending, role)
}

func (m *Machine) nextGeneration(role domain.ProfileRole) uint64 {
	var max uint64
	if p := m.profiles[role]; p != nil && p.Generation > max {
		max = p.Generation
	}
	if p := m.pending[role]; p != nil && p.Generation > max {
		max = p.Generation
	}
	for _, p := range m.retired[role] {
		if p.Generation > max {
			max = p.Generation
		}
	}
	return max + 1
}

func (m *Machine) tryRotate(role domain.ProfileRole, effects *[]Effect) {
	p := m.pending[role]
	if p == nil {
		return
	}
	slot, isSlot := role.Slot()
	if !isSlot {
		return
	}
	sl := m.slots[slot]
	switch sl.State {
	case domain.StateStandby:
		if m.selectorInFlight() || m.openingProfileGen[slot] != 0 {
			return
		}
		m.rotationEndpoint[slot] = sl.Endpoint
		m.beginClose(slot, "rotate_profile", false, effects)
	case domain.StateActive:
		if m.selectorInFlight() {
			return
		}
		other := m.other(slot)
		if m.canServeReserve(other) {
			m.rotationEndpoint[slot] = sl.Endpoint
			m.beginSwitch(other, slot, domain.DrainGraceful, "rotate_profile", effects)
		}
		// Without a healthy reserve the active slot keeps serving; rotation is
		// attempted later when it becomes reserve or empty.
	}
}

func (m *Machine) cmdRefreshProfiles(effects *[]Effect) {
	for _, role := range []domain.ProfileRole{domain.ProfileSlotA, domain.ProfileSlotB, domain.ProfileProbe} {
		if m.provInFlight[role] {
			continue
		}
		m.startProvision(role, "refresh", effects)
	}
}

func (m *Machine) cmdRestoreProfiles(effects *[]Effect) {
	// Restore the last retired profile only when there is no current one or a
	// pending rotation exists; it becomes Pending and is proven in a session.
	changed := false
	for _, role := range domain.ProfileRoles() {
		if m.PendingProfile(role) != nil {
			continue
		}
		list := m.retired[role]
		if len(list) == 0 {
			continue
		}
		prof := list[len(list)-1]
		m.retired[role] = list[:len(list)-1]
		if m.profiles[role] == nil {
			m.profiles[role] = &prof
		} else {
			m.pending[role] = &prof
			if role != domain.ProfileProbe {
				m.tryRotate(role, effects)
			} else {
				m.retireAndReplace(role, &prof)
			}
		}
		changed = true
	}
	if changed {
		*effects = append(*effects, EffectSaveProfiles{Bundle: m.ProfileBundle()})
	}
	m.reconcile(effects)
}

// ---- search ----

type qualitySample struct {
	at   time.Time
	slow bool
}

func (lr *linkRuntime) observeReserve(now time.Time, window time.Duration, slow bool) {
	cutoff := now.Add(-window)
	for len(lr.reserve) >= 2 && !lr.reserve[1].at.After(cutoff) {
		lr.reserve = lr.reserve[1:]
	}
	lr.reserve = append(lr.reserve, qualitySample{at: now, slow: slow})
}

func (m *Machine) slowReserve(slot domain.SlotID) bool {
	sl := m.slots[slot]
	if m.params.VMaxLatencyMS <= 0 || sl.VSlowStreak < m.params.FailThresholdV ||
		m.now.Sub(sl.VChecked) > 2*m.params.ProbePeriod {
		return false
	}
	lr := m.lookupLinkRuntime(slot, m.linkForSlot(slot))
	if lr == nil || len(lr.reserve) < 2 {
		return false
	}
	// Weight elapsed time, since slow requests reduce the number of samples.
	cutoff := sl.VChecked.Add(-m.params.VReserveWindow)
	if lr.reserve[0].at.After(cutoff) {
		return false
	}
	var slow time.Duration
	for i, sample := range lr.reserve[:len(lr.reserve)-1] {
		if sample.slow {
			start := sample.at
			if start.Before(cutoff) {
				start = cutoff
			}
			slow += lr.reserve[i+1].at.Sub(start)
		}
	}
	return slow >= m.params.VReserveWindow*4/5
}

func (m *Machine) startSearch(mode domain.SearchMode, effects *[]Effect) {
	if m.search != nil {
		return
	}
	if m.profiles[domain.ProfileProbe] == nil {
		m.ensureProfiles(effects)
		return
	}
	m.nextSearch++
	id := fmt.Sprintf("%d-%d", m.epoch+1, m.nextSearch)
	sr := &searchRuntime{id: id, mode: mode, tried: map[string]bool{}, startedAt: m.now}
	if mode == domain.SearchBootstrap {
		sr.deadline = m.now.Add(m.params.BootstrapDeadline)
	}
	if mode == domain.SearchBackground {
		if slot, standby := m.findStandbyHealthy(); standby != nil && m.slowReserve(slot) {
			sr.replaceSlot, sr.replaceGen = slot, standby.Generation
		}
	}
	m.search = sr
	m.searchError = ""
	m.journalEvent("search_start", map[string]any{"search_id": id, "mode": string(mode)})
	m.requestPlan(effects)
}

func (m *Machine) requestPlan(effects *[]Effect) {
	sr := m.search
	if sr == nil {
		return
	}
	exclude := map[string]bool{}
	for _, s := range domain.Slots() {
		if ep := m.slots[s].Endpoint; ep != "" {
			exclude[ep] = true
		}
	}
	excl := make([]string, 0, len(exclude))
	for ep := range exclude {
		excl = append(excl, ep)
	}
	sort.Strings(excl)
	quar := map[string]time.Time{}
	for ep, rec := range m.endpoints {
		if rec.Quarantined(m.now) {
			quar[ep] = rec.QuarantinedUntil
		}
	}
	var preferred []string
	for _, c := range m.pool {
		preferred = append(preferred, c.Endpoint)
	}
	// Recheck one proven lead per batch, leaving room for new addresses.
	var best string
	for ep, rec := range m.endpoints {
		if rec.VChecks < m.params.FailThresholdV || exclude[ep] || sr.tried[ep] || rec.Quarantined(m.now) ||
			m.qualityPenalty(ep) >= 0.5 {
			continue
		}
		if best == "" || m.qualityPenalty(ep) < m.qualityPenalty(best) ||
			(m.qualityPenalty(ep) == m.qualityPenalty(best) && rec.VLastChecked.After(m.endpoints[best].VLastChecked)) {
			best = ep
		}
	}
	if best != "" {
		preferred = append(preferred, best)
	}
	tried := make([]string, 0, len(sr.tried))
	for ep := range sr.tried {
		tried = append(tried, ep)
	}
	sort.Strings(tried)
	count := m.params.BackgroundBatch
	op := m.nextOpID()
	sr.round++
	*effects = append(*effects, EffectPlanCandidates{
		OpID: op, SearchID: sr.id, Mode: sr.mode, Count: count,
		Preferred: preferred, Exclude: excl, Quarantined: quar, Tried: tried,
	})
}

func (m *Machine) onCandidatesPlanned(e EvCandidatesPlanned, effects *[]Effect) {
	sr := m.search
	if sr == nil || sr.id != e.SearchID {
		return
	}
	if e.Exhausted || len(e.Endpoints) == 0 {
		mode := domain.SearchMode("")
		if sr != nil {
			mode = sr.mode
		}
		m.finishSearch("exhausted", false, effects)
		if m.searchError == "" {
			m.searchError = "нет подходящих кандидатов"
		}
		if mode == domain.SearchBootstrap {
			m.bootstrapped = true
		} else {
			m.searchRetryAt = m.now.Add(m.params.ProbePeriod)
		}
		m.reconcile(effects)
		return
	}
	sr.queue = append([]string(nil), e.Endpoints...)
	sr.total = len(sr.queue)
	sr.done = 0
	m.nextProbe(effects)
}

func (m *Machine) nextProbe(effects *[]Effect) {
	sr := m.search
	if sr == nil {
		return
	}
	for len(sr.queue) > 0 {
		ep := sr.queue[0]
		sr.queue = sr.queue[1:]
		if ep == "" || sr.tried[ep] {
			continue
		}
		sr.tried[ep] = true
		sr.current = ep
		sr.done++
		sr.inFlight = true
		op := m.nextOpID()
		sr.probeOp = op
		*effects = append(*effects, EffectProbeCandidate{OpID: op, SearchID: sr.id, Mode: sr.mode, Endpoint: ep,
			VerifyV: sr.replaceSlot != "", Checks: max(3, m.params.FailThresholdV), LimitMS: m.params.VMaxLatencyMS})
		return
	}
	// Current batch done: request another batch for this round.
	m.requestPlan(effects)
}

func (m *Machine) finishSearch(reason string, cancelled bool, effects *[]Effect) {
	sr := m.search
	if sr == nil {
		return
	}
	if sr.inFlight {
		op := m.nextOpID()
		*effects = append(*effects, EffectCancelSearch{OpID: op, SearchID: sr.id})
	}
	if cancelled {
		m.journalEvent("search_cancelled", map[string]any{"search_id": sr.id, "mode": string(sr.mode), "reason": reason, "candidates_done": sr.done})
	} else {
		m.journalEvent("search_exhausted", map[string]any{"search_id": sr.id, "mode": string(sr.mode), "round": sr.round, "registry": "search", "reason": reason, "candidates_done": sr.done})
	}
	m.search = nil
}

func (m *Machine) onCandidateVerified(e EvCandidateVerified, effects *[]Effect) {
	sr := m.search
	if sr == nil || sr.id != e.SearchID || !sr.inFlight || sr.probeOp != e.OpID || sr.current != e.Endpoint {
		return
	}
	sr.inFlight = false
	sr.current = ""
	if sr.replaceSlot != "" {
		standby := m.slots[sr.replaceSlot]
		if e.VLatencyMS <= 0 || e.VLatencyMS > m.params.VMaxLatencyMS {
			m.nextProbe(effects)
			return
		}
		_, active := m.activeSlot()
		if active == nil || active.W != domain.CheckOK || active.V != domain.CheckOK || !m.canVerifyV() ||
			standby.Generation != sr.replaceGen || !m.canServeReserve(sr.replaceSlot) || !m.slowReserve(sr.replaceSlot) {
			m.finishSearch("reserve_changed", true, effects)
			m.reconcile(effects)
			return
		}
		m.recordQuality(e.Endpoint, false)
		m.candidateOrder = append([]string{e.Endpoint}, m.candidateOrder...)
		m.journalEvent("candidate_v_verified", map[string]any{"endpoint": e.Endpoint, "latency_ms": e.VLatencyMS})
		m.recordFailure(standby.Endpoint, reasonVSlow, "v")
		m.beginClose(sr.replaceSlot, reasonVSlow, false, effects)
	}
	m.clearQuarantine(e.Endpoint)
	m.journalEvent("w_check", map[string]any{"slot": "probe", "generation": 0, "ok": true, "latency_ms": e.LatencyMS, "http_code": 204, "reason": "ok", "target_id": "probe"})
	m.addPoolCandidateLocked(e.Endpoint, e.LatencyMS, e.At, domain.CandidateVerified)
	m.journalEvent("candidate_verified", map[string]any{"endpoint": e.Endpoint, "latency_ms": e.LatencyMS, "round": sr.round, "mode": string(sr.mode)})
	cand := domain.Candidate{Endpoint: e.Endpoint, WLatencyMS: e.LatencyMS, VerifiedAt: e.At, State: domain.CandidateVerified}
	sr.found = append(sr.found, cand)

	switch sr.mode {
	case domain.SearchBootstrap:
		if len(sr.found) >= m.params.BootstrapTarget {
			ranked := append([]domain.Candidate(nil), sr.found...)
			sort.SliceStable(ranked, func(i, j int) bool {
				left, right := m.qualityPenalty(ranked[i].Endpoint), m.qualityPenalty(ranked[j].Endpoint)
				if left != right {
					return left < right
				}
				if ranked[i].WLatencyMS != ranked[j].WLatencyMS {
					return ranked[i].WLatencyMS < ranked[j].WLatencyMS
				}
				return ranked[i].VerifiedAt.After(ranked[j].VerifiedAt)
			})
			m.candidateOrder = nil
			for _, c := range ranked {
				m.candidateOrder = append(m.candidateOrder, c.Endpoint)
			}
			m.bootstrapped = true
			m.finishSearch("target_reached", false, effects)
			m.reconcile(effects)
			return
		}
		m.nextProbe(effects)
	case domain.SearchEmergency, domain.SearchBackground:
		m.bootstrapped = true
		m.finishSearch("candidate_found", false, effects)
		m.reconcile(effects)
	}
}

func (m *Machine) onCandidateFailed(e EvCandidateFailed, effects *[]Effect) {
	sr := m.search
	if sr == nil || sr.id != e.SearchID || !sr.inFlight || sr.probeOp != e.OpID || sr.current != e.Endpoint {
		return
	}
	sr.inFlight = false
	sr.current = ""
	if e.Reason == "core_not_ready" {
		m.finishSearch("core_not_ready", true, effects)
		m.searchRetryAt = m.now.Add(m.params.ProbePeriod)
		return
	}
	if e.Reason == "probe_v_unhealthy" {
		m.recordQuality(e.Endpoint, true)
		m.recordFailure(e.Endpoint, reasonVlessUnreachable, "v")
		m.removePoolEndpoint(e.Endpoint, domain.CandidateQuarantined, reasonVlessUnreachable)
		m.journalEvent("candidate_v_failed", map[string]any{"endpoint": e.Endpoint, "reason": e.Reason})
		m.nextProbe(effects)
		return
	}
	if e.Reason == "target_unavailable" {
		// Probe targets/DNS unavailable: do not blame or quarantine the
		// candidate; continue the search on the next candidate.
		m.journalEvent("w_check", map[string]any{"slot": "probe", "generation": 0, "ok": false, "latency_ms": 0, "http_code": 0, "reason": e.Reason, "target_id": "none"})
		m.nextProbe(effects)
		return
	}
	m.recordFailure(e.Endpoint, "probe_"+e.Reason, "w")
	m.removePoolEndpoint(e.Endpoint, domain.CandidateQuarantined, "probe_"+e.Reason)
	m.journalEvent("w_check", map[string]any{"slot": "probe", "generation": 0, "ok": false, "latency_ms": 0, "http_code": 0, "reason": e.Reason, "target_id": "probe"})
	m.nextProbe(effects)
}

// ---- commands ----

func (m *Machine) cmdSwitchToReserve(effects *[]Effect) {
	if m.selectorInFlight() {
		return
	}
	as, a := m.activeSlot()
	if a == nil {
		return
	}
	other := m.other(as)
	if !m.canServeReserve(other) {
		return
	}
	m.beginSwitch(other, as, domain.DrainGraceful, "manual_switch", effects)
	m.reconcile(effects)
}

func (m *Machine) cmdDeletePrimary(effects *[]Effect) {
	if m.selectorInFlight() {
		return
	}
	as, a := m.activeSlot()
	if a == nil {
		return
	}
	other := m.other(as)
	if m.canServeReserve(other) {
		m.beginSwitch(other, as, domain.DrainGraceful, "delete_primary", effects)
		return
	}
	// No working reserve: stop new traffic on the old slot and shut it down.
	m.beginClear(as, domain.DrainForced, "delete_primary", effects)
	m.reconcile(effects)
}

func (m *Machine) cmdDeleteReserve(effects *[]Effect) {
	if m.selectorInFlight() {
		return
	}
	as, _ := m.activeSlot()
	for _, s := range domain.Slots() {
		if as != "" && s == as {
			continue
		}
		sl := m.slots[s]
		if sl.State == domain.StateStandby || sl.State == domain.StateWarpReady {
			m.beginClose(s, "delete_reserve", false, effects)
		}
	}
	m.reconcile(effects)
}

func (m *Machine) cmdReplaceReserve(effects *[]Effect) {
	if m.selectorInFlight() {
		return
	}
	if m.search != nil && m.search.mode == domain.SearchBackground {
		return
	}
	as, _ := m.activeSlot()
	hadReserve := false
	for _, s := range domain.Slots() {
		if as != "" && s == as {
			continue
		}
		sl := m.slots[s]
		if sl.State == domain.StateStandby || sl.State == domain.StateWarpReady {
			hadReserve = true
			m.beginClose(s, "replace_reserve", false, effects)
		}
	}
	_ = hadReserve
	m.reconcile(effects)
}

func (m *Machine) stopAll(effects *[]Effect) {
	if m.search != nil {
		m.finishSearch("stop", true, effects)
	}
	// Clear engine selector if traffic was assigned.
	for op, intent := range m.selectorOps {
		_ = op
		if intent.kind == "promote" {
			if t := m.slots[intent.target]; t != nil && t.State == domain.StateActivating {
				m.transition(t, intent.target, domain.StateStandby, "stop")
				t.Role = domain.RoleNone
			}
		}
	}
	m.selectorOps = map[uint64]selectorIntent{}
	if as, a := m.activeSlot(); a != nil {
		m.beginClear(as, domain.DrainGraceful, "stop", effects)
	}
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		switch sl.State {
		case domain.StateOpening, domain.StateVerifying, domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActivating:
			if sl.State == domain.StateOpening && m.openOps[s] != 0 {
				// Adapter StartSession result will be handled; force close after it opens.
				m.beginClose(s, "stop", false, effects)
			} else {
				m.beginClose(s, "stop", false, effects)
			}
		case domain.StateActive:
			// handled by selector clear -> drain -> close
		case domain.StateDraining, domain.StateClosing, domain.StateEmpty:
		}
	}
}

// ---- engine events ----

func (m *Machine) onCoreReady(effects *[]Effect) {
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		switch sl.State {
		case domain.StateWarpReady:
			if m.canVerifyV() {
				m.startV(s, effects)
			}
		case domain.StateStandby, domain.StateActive:
			// V status was reset to Unknown on CoreExit; re-probe now.
			if m.vOps[s] == 0 && m.canVerifyV() {
				m.startV(s, effects)
			}
		}
	}
	// Re-apply the selector for the active slot after every engine start.
	if as, a := m.activeSlot(); a != nil && a.Generation > 0 {
		op := m.nextOpID()
		linkID := m.linkForSlot(as)
		m.selectorOps[op] = selectorIntent{kind: "reapply", target: as, gen: a.Generation, oldActive: as, reason: "core_ready", linkID: linkID}
		*effects = append(*effects, EffectSelectSlot{OpID: op, Slot: as, Gen: a.Generation, Reapply: true, LinkID: linkID})
	}
	m.reconcile(effects)
}

func (m *Machine) onCoreExit(e EvCoreExit) {
	delete(m.wOps, domain.SlotA)
	delete(m.wOps, domain.SlotB)
	delete(m.vOps, domain.SlotA)
	delete(m.vOps, domain.SlotB)
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		m.resetQuality(s)
		if sl.V == domain.CheckOK || sl.V == domain.CheckUnknown {
			sl.V = domain.CheckUnknown
		}
		if sl.State == domain.StateVerifyingV {
			m.transition(sl, s, domain.StateWarpReady, "core_exit")
		}
	}
	m.journalEvent("engine_state", map[string]any{"result": "exit", "reason": e.Reason})
}

func (m *Machine) applyVlessChange(links []domain.VLESSLink, effects *[]Effect) {
	if m.search != nil && m.search.replaceSlot != "" {
		m.finishSearch("vless_changed", true, effects)
	}
	m.vless = append([]domain.VLESSLink(nil), links...)
	m.linkProbes = map[domain.SlotID]map[string]*linkRuntime{}
	m.slotLink = map[domain.SlotID]string{}
	m.vCursor = map[domain.SlotID]int{}
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		sl.V = domain.CheckUnknown
		m.resetQuality(s)
		sl.VFails = 0
		if sl.State == domain.StateVerifyingV {
			m.transition(sl, s, domain.StateWarpReady, "vless_changed")
		}
	}
	delete(m.vOps, domain.SlotA)
	delete(m.vOps, domain.SlotB)
	if m.canVerifyV() {
		for _, s := range domain.Slots() {
			sl := m.slots[s]
			if sl.State == domain.StateWarpReady {
				m.startV(s, effects)
			}
		}
	}
	m.reconcile(effects)
}

// ---- periodic tick ----

func (m *Machine) tick(effects *[]Effect) {
	// Mark stale entries; TTL only lowers priority and never removes.
	changed := false
	for i := range m.pool {
		if m.pool[i].State == domain.CandidateVerified && m.params.CandidateTTL > 0 && m.now.Sub(m.pool[i].VerifiedAt) > m.params.CandidateTTL {
			m.pool[i].State = domain.CandidateStale
			changed = true
		}
	}
	if changed {
		m.journalEvent("pool_changed", map[string]any{"pool_count": len(m.pool), "state": "Stale", "reason": "ttl"})
	}
	// Scheduled profile refresh: fires at refreshAt, retries after a failed
	// refresh and waits until any pending rotation has been proven.
	if m.running && m.profilesReady() && !m.provisionInFlightAny() && len(m.pending) == 0 {
		if m.refreshAt.IsZero() {
			m.refreshAt = m.nextRefreshAt()
		}
		if !m.now.Before(m.refreshAt) {
			for _, role := range domain.ProfileRoles() {
				m.startProvision(role, "scheduled_refresh", effects)
			}
			m.refreshAt = m.now.Add(m.params.ProvisionRetry)
		}
	}
	// Bootstrap deadline.
	if m.search != nil && m.search.mode == domain.SearchBootstrap {
		if !m.search.deadline.IsZero() && !m.now.Before(m.search.deadline) {
			m.finishSearch("deadline", false, effects)
			m.bootstrapped = true
			m.reconcile(effects)
		}
	}
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		// Closing retries.
		if sl.State == domain.StateClosing && m.closeOps[s] == 0 && m.now.After(m.closeRetryAt[s]) {
			op := m.nextOpID()
			m.closeOps[s] = op
			*effects = append(*effects, EffectCloseSession{OpID: op, Slot: s, Gen: sl.Generation, Reason: "retry"})
		}
		if !m.running {
			continue
		}
		// W probes for states where W is meaningful.
		switch sl.State {
		case domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActivating, domain.StateActive:
			if m.wOps[s] == 0 && !m.now.Before(m.nextW[s]) {
				m.startW(s, effects)
			}
		}
		// V probes: each due period starts a sequential round over all links.
		switch sl.State {
		case domain.StateWarpReady, domain.StateVerifyingV, domain.StateStandby, domain.StateActive:
			if m.canVerifyV() && m.vOps[s] == 0 && m.vCursor[s] == 0 && !m.now.Before(m.nextV[s]) {
				m.startV(s, effects)
			}
		}
	}
	// Selector retry after rejected reapply.
	if !m.selectorRetryAt.IsZero() && !m.now.Before(m.selectorRetryAt) && !m.selectorInFlight() {
		if as, a := m.activeSlot(); a != nil && a.Generation > 0 && m.coreReady {
			m.selectorRetryAt = time.Time{}
			op := m.nextOpID()
			linkID := m.linkForSlot(as)
			m.selectorOps[op] = selectorIntent{kind: "reapply", target: as, gen: a.Generation, oldActive: as, reason: "retry", linkID: linkID}
			*effects = append(*effects, EffectSelectSlot{OpID: op, Slot: as, Gen: a.Generation, Reapply: true, LinkID: linkID})
		}
	}
	m.reconcile(effects)
}

// ---- reconcile: assignments, promotions, provisioning, search ----

func (m *Machine) reconcile(effects *[]Effect) {
	if !m.running {
		return
	}
	m.ensureProfiles(effects)
	// Move WarpReady sessions into V verification as soon as possible.
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		if sl.State == domain.StateWarpReady && m.canVerifyV() && m.vOps[s] == 0 {
			m.startV(s, effects)
		}
	}
	// Rotation attempts for pending profiles on Standby/Active slots.
	for _, role := range []domain.ProfileRole{domain.ProfileSlotA, domain.ProfileSlotB} {
		if m.pending[role] != nil {
			m.tryRotate(role, effects)
		}
	}
	// Assign verified leads to empty slots, except while bootstrap ranking is
	// still in progress.
	if m.search == nil || m.search.mode != domain.SearchBootstrap {
		m.assignPool(effects)
	}
	// Auto-promote a healthy Standby when no Active exists.
	if !m.selectorInFlight() {
		if activeID, a := m.activeSlot(); a == nil {
			if s, st := m.findStandbyHealthy(); st != nil {
				m.beginSwitch(s, "", domain.DrainForced, "auto_promote", effects)
			}
		} else if limit := m.params.VMaxLatencyMS; limit > 0 && a.W == domain.CheckOK && a.V == domain.CheckOK && a.VLatencyMS > limit &&
			a.VSlowStreak >= m.params.FailThresholdV && m.now.Sub(a.VChecked) <= 2*m.params.ProbePeriod {
			// A quality switch changes the selector while retaining both sessions.
			for _, s := range domain.Slots() {
				if s == activeID {
					continue
				}
				cand := m.slots[s]
				if m.ReserveReady(s) && cand.VLatencyMS > 0 && cand.VLatencyMS <= limit {
					// A sustained regression on the new primary outweighs the cooldown.
					if m.now.Sub(m.lastQualitySwitch) < m.params.VSwitchCooldown &&
						(a.VSlowStreak <= m.params.FailThresholdV || cand.VFastStreak <= m.params.FailThresholdV ||
							a.VLatencyMS < 2*cand.VLatencyMS) {
						continue
					}
					m.beginSwitch(s, activeID, domain.DrainGraceful, "v_latency", effects)
					m.lastQualitySwitch = m.now
					break
				}
			}
		}
	}
	// Search decisions. A background reserve search is cancelled as soon as
	// the Active channel stops being healthy: emergency takes priority.
	if m.search != nil {
		_, curActive := m.activeSlot()
		activeStillHealthy := curActive != nil && curActive.W == domain.CheckOK && curActive.V == domain.CheckOK
		if m.search.mode != domain.SearchBackground {
			return
		}
		if !activeStillHealthy {
			m.finishSearch("active_lost", true, effects)
		} else if m.search.replaceSlot != "" {
			standby := m.slots[m.search.replaceSlot]
			if m.canVerifyV() && standby.Generation == m.search.replaceGen && m.canServeReserve(m.search.replaceSlot) && m.slowReserve(m.search.replaceSlot) {
				return
			}
			m.finishSearch("reserve_changed", true, effects)
		} else if slot, standby := m.findStandbyHealthy(); standby != nil && m.slowReserve(slot) {
			m.finishSearch("reserve_slow", true, effects)
		} else {
			return
		}
	}
	if m.now.Before(m.searchRetryAt) {
		return
	}
	activeID, active := m.activeSlot()
	activeHealthy := active != nil && active.W == domain.CheckOK && active.V == domain.CheckOK
	standbyID, standby := m.findStandbyHealthy()
	standbyHealthy := standby != nil
	otherBusy := false
	for _, s := range domain.Slots() {
		if s == activeID {
			continue
		}
		sl := m.slots[s]
		if sl.Endpoint != "" && sl.State != domain.StateEmpty {
			otherBusy = true
		}
	}
	if m.profiles[domain.ProfileProbe] == nil {
		return
	}
	if !m.bootstrapped {
		if activeHealthy && standbyHealthy && m.hasPoolCandidate() {
			m.bootstrapped = true
		} else {
			m.startSearch(domain.SearchBootstrap, effects)
			return
		}
	}
	if activeHealthy {
		// Active serves traffic. Need background search if there is no healthy
		// reserve and no slot working on one, or if the pool has no backup lead
		// while both service slots are healthy.
		if !standbyHealthy && !otherBusy {
			m.startSearch(domain.SearchBackground, effects)
			return
		}
		if standbyHealthy && m.slowReserve(standbyID) && m.canVerifyV() {
			m.startSearch(domain.SearchBackground, effects)
			return
		}
		if standbyHealthy && !m.hasPoolCandidate() && !m.hasTransientSlot() {
			m.startSearch(domain.SearchBackground, effects)
			return
		}
		return
	}
	// No healthy Active: wait for in-flight transitions before emergency.
	if m.hasTransientSlot() || m.selectorInFlight() {
		return
	}
	if s, _ := m.findStandbyHealthy(); s != "" {
		return
	}
	// Without VLESS verification capability S1 is complete once enough W-ready
	// endpoints are held; there is no service channel to restore.
	if !m.canVerifyV() {
		n := m.wReadyCount()
		for _, c := range m.pool {
			if c.State == domain.CandidateVerified {
				n++
			}
		}
		if n >= m.params.BootstrapTarget {
			return
		}
	}
	if m.hasEmptySlot() {
		m.startSearch(domain.SearchEmergency, effects)
	}
}

func (m *Machine) assignPool(effects *[]Effect) {
	for _, s := range domain.Slots() {
		sl := m.slots[s]
		if sl.State != domain.StateEmpty || m.openOps[s] != 0 {
			continue
		}
		role := s.ProfileRole()
		prof := m.profileForSlot(s)
		if prof == nil {
			m.ensureProfiles(effects)
			continue
		}
		// Rotation retry uses the same endpoint with the previous valid profile.
		if ep := m.rotationEndpoint[s]; ep != "" {
			if m.pending[role] == nil && m.profiles[role] == nil {
				continue
			}
			delete(m.rotationEndpoint, s)
			m.startOpen(s, ep, prof, effects)
			continue
		}
		cand, ok := m.pickBestCandidate()
		if !ok {
			continue
		}
		m.removePoolEndpoint(cand.Endpoint, domain.CandidatePromoted, "promoted")
		// drop from bootstrap priority list
		if len(m.candidateOrder) > 0 {
			rest := m.candidateOrder[:0]
			for _, ep := range m.candidateOrder {
				if ep != cand.Endpoint {
					rest = append(rest, ep)
				}
			}
			m.candidateOrder = rest
		}
		m.journalEvent("candidate_promoted", map[string]any{"endpoint": cand.Endpoint, "slot": string(s), "reason": "assign_to_slot"})
		m.startOpen(s, cand.Endpoint, prof, effects)
	}
}
