package core

import (
	"time"

	"warp-transport/internal/domain"
)

// Params are the tuning values of the pure decision core. Every value is
// supplied from configuration; none is a hidden constant in transition logic.
type Params struct {
	ProbePeriod       time.Duration
	VProbeTimeout     time.Duration
	FailThresholdW    int
	FailThresholdV    int
	QuarantineBase    time.Duration
	QuarantineMax     time.Duration
	CandidateTTL      time.Duration
	BootstrapTarget   int
	BootstrapDeadline time.Duration
	BackgroundBatch   int
	CloseRetry        time.Duration
	DrainTimeout      time.Duration
	ProvisionRetry    time.Duration
	ProvisionRefresh  time.Duration
	VMaxLatencyMS     int
	VSwitchCooldown   time.Duration
	VReserveWindow    time.Duration
}

func (p Params) withDefaults() Params {
	if p.ProbePeriod <= 0 {
		p.ProbePeriod = time.Second
	}
	if p.VProbeTimeout <= 0 {
		p.VProbeTimeout = p.ProbePeriod
	}
	if p.VReserveWindow <= 0 {
		p.VReserveWindow = 5 * time.Minute
	}
	if p.FailThresholdW <= 0 {
		p.FailThresholdW = 1
	}
	if p.FailThresholdV <= 0 {
		p.FailThresholdV = 1
	}
	if p.QuarantineBase <= 0 {
		p.QuarantineBase = 30 * time.Second
	}
	if p.QuarantineMax <= 0 {
		p.QuarantineMax = time.Hour
	}
	if p.BootstrapTarget <= 0 {
		p.BootstrapTarget = 3
	}
	if p.BootstrapDeadline <= 0 {
		p.BootstrapDeadline = 180 * time.Second
	}
	if p.BackgroundBatch <= 0 {
		p.BackgroundBatch = 10
	}
	if p.CloseRetry <= 0 {
		p.CloseRetry = 2 * time.Second
	}
	if p.DrainTimeout <= 0 {
		p.DrainTimeout = 15 * time.Second
	}
	if p.ProvisionRetry <= 0 {
		p.ProvisionRetry = 30 * time.Second
	}
	if p.ProvisionRefresh <= 0 {
		p.ProvisionRefresh = 6 * time.Hour
	}
	return p
}

// Seed is the persisted state handed to a new machine.
type Seed struct {
	Epoch     uint64
	Running   bool
	Autostart bool
	Slots     map[domain.SlotID]*domain.Slot
	Pool      []domain.Candidate
	Endpoints map[string]*domain.EndpointRecord
	Vless     []domain.VLESSLink
}

// Persisted is an immutable copy of the state that must survive a restart.
type Persisted struct {
	Epoch     uint64
	Running   bool
	Autostart bool
	Slots     map[domain.SlotID]*domain.Slot
	Pool      []domain.Candidate
	Endpoints map[string]*domain.EndpointRecord
	Vless     []domain.VLESSLink
}

// Event is an immutable input to the pure state machine.
type Event interface{ event() }

// Command events (from API/orchestrator).
type EvCmdStart struct{ At time.Time }
type EvCmdStop struct{ At time.Time }
type EvCmdSwitchToReserve struct{ At time.Time }
type EvCmdDeletePrimary struct{ At time.Time }
type EvCmdDeleteReserve struct{ At time.Time }
type EvCmdReplaceReserve struct{ At time.Time }
type EvCmdRefreshProfiles struct{ At time.Time }
type EvCmdRestoreProfiles struct{ At time.Time }

// EvVlessLinksChanged replaces the configured VLESS link list.
type EvVlessLinksChanged struct {
	At    time.Time
	Links []domain.VLESSLink
}

// EvTick is the periodic scheduler tick (probe periods, retries, deadlines).
type EvTick struct{ Now time.Time }

// EvCoreReady / EvCoreExit report engine process readiness.
type EvCoreReady struct {
	At  time.Time
	Pid int
}
type EvCoreExit struct {
	At     time.Time
	Reason string
}

// Adapter observations.
type EvSlotOpened struct {
	At   time.Time
	OpID uint64
	Slot domain.SlotID
	Gen  uint64
}
type EvSlotOpenFailed struct {
	At     time.Time
	OpID   uint64
	Slot   domain.SlotID
	Gen    uint64
	Reason string
}
type EvSlotClosed struct {
	At   time.Time
	OpID uint64
	Slot domain.SlotID
	Gen  uint64
}
type EvSlotCloseFailed struct {
	At     time.Time
	OpID   uint64
	Slot   domain.SlotID
	Gen    uint64
	Reason string
}
type EvWarpObserved struct {
	At         time.Time
	OpID       uint64
	Slot       domain.SlotID
	Gen        uint64
	OK         bool
	LatencyMS  int
	HTTPStatus int
	Reason     string
	TargetID   string
}
type EvVlessObserved struct {
	At        time.Time
	OpID      uint64
	Slot      domain.SlotID
	Gen       uint64
	LinkID    string
	Tag       string
	OK        bool
	LatencyMS int
	Reason    string
}
type EvSelectorApplied struct {
	At   time.Time
	OpID uint64
	Slot domain.SlotID
	Gen  uint64
}
type EvSelectorRejected struct {
	At     time.Time
	OpID   uint64
	Slot   domain.SlotID
	Gen    uint64
	Reason string
}
type EvDrainStarted struct {
	At   time.Time
	OpID uint64
	Slot domain.SlotID
	Gen  uint64
	Mode domain.DrainMode
}
type EvDrainCompleted struct {
	At               time.Time
	OpID             uint64
	Slot             domain.SlotID
	Gen              uint64
	Mode             domain.DrainMode
	Remaining        int
	Closed           int
	Forced           bool
	RemainingUnknown int
}

// Discovery events.
type EvCandidatesPlanned struct {
	SearchID  string
	Endpoints []string
	Exhausted bool
}
type EvCandidateVerified struct {
	VLatencyMS int
	OpID       uint64
	SearchID   string
	Endpoint   string
	LatencyMS  int
	At         time.Time
}
type EvCandidateFailed struct {
	OpID     uint64
	SearchID string
	Endpoint string
	Reason   string
	At       time.Time
}

// Provisioning event.
type EvProvisionResult struct {
	OpID       uint64
	Role       domain.ProfileRole
	OK         bool
	Profile    *domain.Profile
	StrategyID string
	Err        string
	At         time.Time
}

// EvOwnershipConflict reports a foreign object occupying our namespace.
type EvOwnershipConflict struct {
	Object string
	Detail string
	At     time.Time
}

// Effect is a command emitted by the pure machine for an adapter to execute.
type Effect interface{ effect() }

type EffectOpenSession struct {
	OpID     uint64
	Slot     domain.SlotID
	Gen      uint64
	Endpoint string
	Profile  domain.Profile
}
type EffectCloseSession struct {
	OpID   uint64
	Slot   domain.SlotID
	Gen    uint64
	Reason string
}
type EffectVerifySession struct {
	OpID     uint64
	Slot     domain.SlotID
	Gen      uint64
	Endpoint string
}
type EffectVerifyVless struct {
	OpID   uint64
	Slot   domain.SlotID
	Gen    uint64
	LinkID string
}
type EffectSelectSlot struct {
	OpID    uint64
	Slot    domain.SlotID // empty means clear/block selector
	Gen     uint64
	Reapply bool
	LinkID  string // VLESS link whose exit tag must be selected
}
type EffectDrain struct {
	OpID    uint64
	Slot    domain.SlotID
	Gen     uint64
	Mode    domain.DrainMode
	Timeout time.Duration
}
type EffectPlanCandidates struct {
	OpID        uint64
	SearchID    string
	Mode        domain.SearchMode
	Count       int
	Preferred   []string
	Exclude     []string
	Quarantined map[string]time.Time
	Tried       []string
}
type EffectProbeCandidate struct {
	VerifyV  bool
	Checks   int
	LimitMS  int
	OpID     uint64
	SearchID string
	Mode     domain.SearchMode
	Endpoint string
}
type EffectCancelSearch struct {
	OpID     uint64
	SearchID string
}
type EffectProvisionProfile struct {
	OpID   uint64
	Role   domain.ProfileRole
	Reason string
}
type EffectSaveProfiles struct {
	Bundle domain.ProfileBundle
}

func (EvCmdStart) event()           {}
func (EvCmdStop) event()            {}
func (EvCmdSwitchToReserve) event() {}
func (EvCmdDeletePrimary) event()   {}
func (EvCmdDeleteReserve) event()   {}
func (EvCmdReplaceReserve) event()  {}
func (EvCmdRefreshProfiles) event() {}
func (EvCmdRestoreProfiles) event() {}
func (EvVlessLinksChanged) event()  {}
func (EvTick) event()               {}
func (EvCoreReady) event()          {}
func (EvCoreExit) event()           {}
func (EvSlotOpened) event()         {}
func (EvSlotOpenFailed) event()     {}
func (EvSlotClosed) event()         {}
func (EvSlotCloseFailed) event()    {}
func (EvWarpObserved) event()       {}
func (EvVlessObserved) event()      {}
func (EvSelectorApplied) event()    {}
func (EvSelectorRejected) event()   {}
func (EvDrainStarted) event()       {}
func (EvDrainCompleted) event()     {}
func (EvCandidatesPlanned) event()  {}
func (EvCandidateVerified) event()  {}
func (EvCandidateFailed) event()    {}
func (EvProvisionResult) event()    {}
func (EvOwnershipConflict) event()  {}

func (EffectOpenSession) effect()      {}
func (EffectCloseSession) effect()     {}
func (EffectVerifySession) effect()    {}
func (EffectVerifyVless) effect()      {}
func (EffectSelectSlot) effect()       {}
func (EffectDrain) effect()            {}
func (EffectPlanCandidates) effect()   {}
func (EffectProbeCandidate) effect()   {}
func (EffectCancelSearch) effect()     {}
func (EffectProvisionProfile) effect() {}
func (EffectSaveProfiles) effect()     {}

// JournalEntry is a structured diagnostic record produced by the core.
type JournalEntry struct {
	Kind   string
	Fields map[string]any
}
