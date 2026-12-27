package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"warp-transport/internal/domain"
)

func TestFreshStateHasNoRolesOrEndpoints(t *testing.T) {
	st := FreshState()
	for _, s := range domain.Slots() {
		sl := st.Slots[s]
		if sl == nil || sl.State != domain.StateEmpty || sl.Role != domain.RoleNone || sl.Endpoint != "" {
			t.Fatalf("slot %s must be empty without role: %#v", s, sl)
		}
	}
	if len(st.Pool) != 0 {
		t.Fatalf("fresh state must not contain candidates")
	}
}

func TestSaveStateIsPureAndRoundTripsExactly(t *testing.T) {
	dir := t.TempDir()
	store := NewAt(filepath.Join(dir, "state-v1.json"), filepath.Join(dir, "profiles-v1.json"))
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	store.Now = func() time.Time { return now }
	st := FreshState()
	// Standby must never become Active or primary on save/load.
	st.Slots[domain.SlotA] = &domain.Slot{State: domain.StateActive, Role: domain.RolePrimary, Generation: 3, Endpoint: "ep1:2408", W: domain.CheckOK, V: domain.CheckOK, ProfileGeneration: 2}
	st.Slots[domain.SlotB] = &domain.Slot{State: domain.StateStandby, Role: domain.RoleReserve, Generation: 4, Endpoint: "ep2:2408", W: domain.CheckOK, V: domain.CheckOK, ProfileGeneration: 2}
	st.Pool = []domain.Candidate{{Endpoint: "ep3:2408", WLatencyMS: 90, VerifiedAt: now, State: domain.CandidateVerified}}
	st.Endpoints["bad:2408"] = &domain.EndpointRecord{WFails: 2, QuarantinedUntil: now.Add(time.Minute), Reason: "w_failed"}
	st.Vless = []domain.VLESSLink{{ID: "l1", URL: "vless://secret"}}
	st.Running = true
	st.Autostart = true
	if err := store.SaveState(st); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(store.StatePath)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("state file permissions must be 0600, got %o", info.Mode().Perm())
	}
	got, err := store.LoadState()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Slots[domain.SlotA].State != domain.StateActive || got.Slots[domain.SlotA].Role != domain.RolePrimary {
		t.Fatalf("slot A changed on round trip: %#v", got.Slots[domain.SlotA])
	}
	if got.Slots[domain.SlotB].State != domain.StateStandby || got.Slots[domain.SlotB].Role != domain.RoleReserve {
		t.Fatalf("standby must not be promoted on save/load: %#v", got.Slots[domain.SlotB])
	}
	if len(got.Pool) != 1 || got.Pool[0].State != domain.CandidateVerified {
		t.Fatalf("pool changed on round trip: %#v", got.Pool)
	}
	if got.Endpoints["bad:2408"] == nil || got.Endpoints["bad:2408"].WFails != 2 {
		t.Fatalf("endpoint record lost on round trip")
	}
	if !got.Running || !got.Autostart {
		t.Fatalf("flags lost on round trip")
	}
	// Saving must not modify the caller's structure (no hidden normalize/promote).
	if st.Slots[domain.SlotA].State != domain.StateActive || st.Slots[domain.SlotB].State != domain.StateStandby {
		t.Fatalf("SaveState mutated caller state")
	}
	if len(st.Vless) != 1 {
		t.Fatalf("SaveState mutated caller vless")
	}
}

func TestMissingStateLoadsFreshWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	store := NewAt(filepath.Join(dir, "state-v1.json"), filepath.Join(dir, "profiles-v1.json"))
	st, err := store.LoadState()
	if err != nil {
		t.Fatalf("load missing: %v", err)
	}
	if st.SchemaVersion != domain.SchemaVersion || st.Slots[domain.SlotA].State != domain.StateEmpty {
		t.Fatalf("unexpected fresh state: %#v", st)
	}
	if _, err := os.Stat(store.StatePath); !os.IsNotExist(err) {
		t.Fatalf("LoadState must not create the file")
	}
}

func TestUnknownSchemaIsRejectedWithoutLegacyParsing(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state-v1.json")
	if err := os.WriteFile(statePath, []byte(`{"schema_version":99,"primary":"a","reserve":"b"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewAt(statePath, filepath.Join(dir, "profiles-v1.json"))
	if _, err := store.LoadState(); err == nil {
		t.Fatalf("unsupported schema must be rejected")
	}
}

func TestProfilesRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	store := NewAt(filepath.Join(dir, "state-v1.json"), filepath.Join(dir, "profiles-v1.json"))
	pb := domain.ProfileBundle{
		SchemaVersion: domain.SchemaVersion,
		Current: map[domain.ProfileRole]*domain.Profile{
			domain.ProfileSlotA: {Role: domain.ProfileSlotA, Generation: 2, PrivateKey: "secret", PeerPublicKey: "peer", Addresses: []string{"172.16.0.2/32"}, SchemaVersion: 1},
		},
		Pending: map[domain.ProfileRole]*domain.Profile{},
	}
	if err := store.SaveProfiles(pb); err != nil {
		t.Fatalf("save profiles: %v", err)
	}
	info, err := os.Stat(store.ProfilesPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("profiles permissions must be 0600, got %o", info.Mode().Perm())
	}
	got, err := store.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if got.Current[domain.ProfileSlotA] == nil || got.Current[domain.ProfileSlotA].Generation != 2 || got.Current[domain.ProfileSlotA].PrivateKey != "secret" {
		t.Fatalf("profile round trip failed: %#v", got.Current)
	}
	if got.Current[domain.ProfileSlotB] != nil {
		t.Fatalf("missing role must not be invented")
	}
}

func TestProfilesMissingYieldsEmptyBundle(t *testing.T) {
	dir := t.TempDir()
	store := NewAt(filepath.Join(dir, "state-v1.json"), filepath.Join(dir, "profiles-v1.json"))
	pb, err := store.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if pb.Current == nil || len(pb.Current) != 0 {
		t.Fatalf("missing profiles must yield empty bundle, got %#v", pb)
	}
}
