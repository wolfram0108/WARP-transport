// Package domain holds pure domain types shared by the new WARP transport
// backend. It contains no I/O, no clock reads, and no environment lookups.
package domain

import "time"

// SchemaVersion is the version of the new persisted state/profile format.
const SchemaVersion = 1

// Fixed filesystem locations of the product (not tuning parameters).
const (
	EtcDir         = "/etc/warp-transport"
	RunDir         = "/var/run/warp-transport"
	StateFile      = "/etc/warp-transport/state-v1.json"
	ProfilesFile   = "/etc/warp-transport/profiles-v1.json"
	EventsFile     = "/var/run/warp-transport/events.ndjson"
	OwnershipFile  = "/var/run/warp-transport/ownership.json"
	MeowConfigFile = "/var/run/warp-transport/meow.yaml"
	MeowPIDFile    = "/var/run/warp-transport/meow.pid"
)

// SlotID identifies one of the two service slots.
type SlotID string

const (
	SlotA SlotID = "a"
	SlotB SlotID = "b"
)

func Slots() []SlotID { return []SlotID{SlotA, SlotB} }

func (s SlotID) Valid() bool { return s == SlotA || s == SlotB }

// Iface is the kernel interface name owned by this slot.
func (s SlotID) Iface() string {
	if s == SlotB {
		return "warpk-b"
	}
	return "warpk-a"
}

// FWMark is the per-socket routing mark of this slot (0x51a / 0x51b).
func (s SlotID) FWMark() uint32 {
	if s == SlotB {
		return 0x51b
	}
	return 0x51a
}

// Table is the private routing table of this slot.
func (s SlotID) Table() int {
	if s == SlotB {
		return 5182
	}
	return 5181
}

// RulePref is the policy-rule preference of this slot.
func (s SlotID) RulePref() int {
	if s == SlotB {
		return 121
	}
	return 120
}

// ProfileRole returns the profile role bound to this slot.
func (s SlotID) ProfileRole() ProfileRole {
	if s == SlotB {
		return ProfileSlotB
	}
	return ProfileSlotA
}

// Probe namespace: the single temporary discovery interface.
const (
	ProbeIface    = "wtprobe1"
	ProbeFWMark   = 0x51c
	ProbeTable    = 5183
	ProbeRulePref = 122
	ProbeRole     = ProfileProbe
)

// ProfileRole is one of the three independent WARP profile identities.
type ProfileRole string

const (
	ProfileSlotA ProfileRole = "slot-a"
	ProfileSlotB ProfileRole = "slot-b"
	ProfileProbe ProfileRole = "probe"
)

func ProfileRoles() []ProfileRole { return []ProfileRole{ProfileSlotA, ProfileSlotB, ProfileProbe} }

func (r ProfileRole) Valid() bool {
	return r == ProfileSlotA || r == ProfileSlotB || r == ProfileProbe
}

// Slot binds a profile role to a service slot where applicable.
func (r ProfileRole) Slot() (SlotID, bool) {
	switch r {
	case ProfileSlotA:
		return SlotA, true
	case ProfileSlotB:
		return SlotB, true
	default:
		return "", false
	}
}

// SessionState is the lifecycle state of one slot.
type SessionState string

const (
	StateEmpty      SessionState = "Empty"
	StateOpening    SessionState = "Opening"
	StateVerifying  SessionState = "Verifying"
	StateWarpReady  SessionState = "WarpReady"
	StateVerifyingV SessionState = "VerifyingV"
	StateStandby    SessionState = "Standby"
	StateActivating SessionState = "Activating"
	StateActive     SessionState = "Active"
	StateDraining   SessionState = "Draining"
	StateClosing    SessionState = "Closing"
)

// Role is the orchestrator-assigned traffic role of a slot.
type Role string

const (
	RoleNone    Role = ""
	RolePrimary Role = "primary"
	RoleReserve Role = "reserve"
)

// CheckStatus is an independent W or V status value.
type CheckStatus string

const (
	CheckUnknown CheckStatus = "Unknown"
	CheckOK      CheckStatus = "OK"
	CheckFail    CheckStatus = "FAIL"
)

// SearchMode selects candidate planning and stop rules.
type SearchMode string

const (
	SearchBootstrap  SearchMode = "bootstrap"
	SearchEmergency  SearchMode = "emergency"
	SearchBackground SearchMode = "background"
)

// CandidateState is the lifecycle state of a CandidatePool entry.
type CandidateState string

const (
	CandidateVerified    CandidateState = "Verified"
	CandidateStale       CandidateState = "Stale"
	CandidatePromoted    CandidateState = "Promoted"
	CandidateQuarantined CandidateState = "Quarantined"
	CandidateEvicted     CandidateState = "Evicted"
)

// DrainMode selects graceful or forced connection draining.
type DrainMode string

const (
	DrainGraceful DrainMode = "graceful"
	DrainForced   DrainMode = "forced"
)

// AmneziaParams are per-profile AmneziaWG parameters.
type AmneziaParams struct {
	Jc   int    `json:"jc"`
	Jmin int    `json:"jmin"`
	Jmax int    `json:"jmax"`
	H1   int    `json:"h1"`
	H2   int    `json:"h2"`
	H3   int    `json:"h3"`
	H4   int    `json:"h4"`
	I1   string `json:"i1,omitempty"`
}

// Profile is an immutable WARP identity bound to exactly one role.
type Profile struct {
	Role          ProfileRole   `json:"role"`
	Generation    uint64        `json:"generation"`
	SchemaVersion int           `json:"schema_version"`
	PrivateKey    string        `json:"private_key"`
	PublicKey     string        `json:"public_key,omitempty"`
	PeerPublicKey string        `json:"peer_public_key"`
	Addresses     []string      `json:"addresses"`
	Amnezia       AmneziaParams `json:"amnezia"`
	MTU           int           `json:"mtu"`
	EndpointHint  string        `json:"endpoint_hint,omitempty"`
	IssuedAt      time.Time     `json:"issued_at"`
	ExpiresAt     time.Time     `json:"expires_at,omitempty"`
	ConfigVersion uint64        `json:"config_version"`
}

// VLESSLink is one configured VLESS entry. URL is a secret and is never logged.
type VLESSLink struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// Slot is the persisted/observable state of one service slot.
type Slot struct {
	VFastStreak       int          `json:"-"`
	VSlowStreak       int          `json:"-"`
	VChecked          time.Time    `json:"-"`
	State             SessionState `json:"state"`
	Generation        uint64       `json:"generation,omitempty"`
	Endpoint          string       `json:"endpoint,omitempty"`
	Role              Role         `json:"role,omitempty"`
	ProfileGeneration uint64       `json:"profile_generation,omitempty"`
	W                 CheckStatus  `json:"w"`
	V                 CheckStatus  `json:"v"`
	WFails            int          `json:"w_fails,omitempty"`
	VFails            int          `json:"v_fails,omitempty"`
	WLatencyMS        int          `json:"w_latency_ms,omitempty"`
	VLatencyMS        int          `json:"v_latency_ms,omitempty"`
	HTTPStatus        int          `json:"http_status,omitempty"`
	WReason           string       `json:"w_reason,omitempty"`
	VReason           string       `json:"v_reason,omitempty"`
	LastChecked       time.Time    `json:"last_checked,omitempty"`
	Since             time.Time    `json:"since,omitempty"`
	LastError         string       `json:"last_error,omitempty"`
}

// Candidate is a W-verified lead in the CandidatePool. It is never a ready
// service channel: before entering a slot it is verified again in that slot.
type Candidate struct {
	Endpoint   string         `json:"endpoint"`
	WLatencyMS int            `json:"w_latency_ms"`
	VerifiedAt time.Time      `json:"verified_at"`
	State      CandidateState `json:"state"`
	Reason     string         `json:"reason,omitempty"`
}

// EndpointRecord keeps failure counters and quarantine for one endpoint.
type EndpointRecord struct {
	VChecks          int       `json:"v_checks,omitempty"`
	VBad             int       `json:"v_bad,omitempty"`
	VLastChecked     time.Time `json:"v_last_checked,omitempty"`
	WFails           int       `json:"w_fails,omitempty"`
	VFails           int       `json:"v_fails,omitempty"`
	QuarantinedUntil time.Time `json:"quarantined_until,omitempty"`
	Reason           string    `json:"reason,omitempty"`
	LastFailureAt    time.Time `json:"last_failure_at,omitempty"`
}

// SearchRun is one active search cycle owned by the orchestrator.
type SearchRun struct {
	ID        string      `json:"id"`
	Mode      SearchMode  `json:"mode"`
	Round     int         `json:"round"`
	Done      int         `json:"done"`
	Total     int         `json:"total"`
	Current   string      `json:"current,omitempty"`
	Queue     []string    `json:"-"`
	Found     []Candidate `json:"-"`
	InFlight  bool        `json:"-"`
	StartedAt time.Time   `json:"started_at"`
	Deadline  time.Time   `json:"deadline,omitempty"`
	Note      string      `json:"note,omitempty"`
	Error     string      `json:"error,omitempty"`
}

// Quarantined reports whether the endpoint is quarantined at time t.
func (r *EndpointRecord) Quarantined(t time.Time) bool {
	return r != nil && !r.QuarantinedUntil.IsZero() && t.Before(r.QuarantinedUntil)
}

// ProfileBundle is the persisted set of per-role immutable profiles. For each
// role it keeps at most one current valid profile and one pending candidate.
type ProfileBundle struct {
	SchemaVersion int                       `json:"schema_version"`
	Current       map[ProfileRole]*Profile  `json:"current,omitempty"`
	Pending       map[ProfileRole]*Profile  `json:"pending,omitempty"`
	Retired       map[ProfileRole][]Profile `json:"retired,omitempty"`
}

// NextProfileGeneration returns the next generation number for a role.
func (b *ProfileBundle) NextProfileGeneration(role ProfileRole) uint64 {
	var max uint64
	if b.Current != nil {
		if p := b.Current[role]; p != nil && p.Generation > max {
			max = p.Generation
		}
	}
	if b.Pending != nil {
		if p := b.Pending[role]; p != nil && p.Generation > max {
			max = p.Generation
		}
	}
	for _, p := range b.Retired[role] {
		if p.Generation > max {
			max = p.Generation
		}
	}
	return max + 1
}

// ProfileForRole returns the current valid profile of a role, if any.
func (b *ProfileBundle) ProfileForRole(role ProfileRole) *Profile {
	if b == nil || b.Current == nil {
		return nil
	}
	return b.Current[role]
}

// SlotProfile returns the current valid profile for the slot's role.
func (b *ProfileBundle) SlotProfile(slot SlotID) *Profile {
	return b.ProfileForRole(slot.ProfileRole())
}
