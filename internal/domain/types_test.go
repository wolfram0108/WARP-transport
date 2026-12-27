package domain

import (
	"testing"
	"time"
)

func TestSlotNamespaceMapping(t *testing.T) {
	a, b := SlotA, SlotB
	if a.Iface() != "warpk-a" || a.FWMark() != 0x51a || a.Table() != 5181 || a.RulePref() != 120 || a.ProfileRole() != ProfileSlotA {
		t.Fatalf("slot a namespace mismatch: %s %#x %d %d %s", a.Iface(), a.FWMark(), a.Table(), a.RulePref(), a.ProfileRole())
	}
	if b.Iface() != "warpk-b" || b.FWMark() != 0x51b || b.Table() != 5182 || b.RulePref() != 121 || b.ProfileRole() != ProfileSlotB {
		t.Fatalf("slot b namespace mismatch: %s %#x %d %d %s", b.Iface(), b.FWMark(), b.Table(), b.RulePref(), b.ProfileRole())
	}
	if ProbeIface != "wtprobe1" || ProbeFWMark != 0x51c || ProbeTable != 5183 || ProbeRulePref != 122 || ProbeRole != ProfileProbe {
		t.Fatalf("probe namespace mismatch")
	}
	if !SlotA.Valid() || !SlotB.Valid() || SlotID("c").Valid() {
		t.Fatalf("slot validity mismatch")
	}
	if len(Slots()) != 2 || Slots()[0] != SlotA || Slots()[1] != SlotB {
		t.Fatalf("unexpected slot list: %v", Slots())
	}
}

func TestProfileRoleBinding(t *testing.T) {
	for _, role := range ProfileRoles() {
		if !role.Valid() {
			t.Fatalf("role %q must be valid", role)
		}
	}
	if !ProfileSlotA.Valid() || !ProfileSlotB.Valid() || !ProfileProbe.Valid() || ProfileRole("x").Valid() {
		t.Fatalf("role validity mismatch")
	}
	if slot, ok := ProfileSlotA.Slot(); !ok || slot != SlotA {
		t.Fatalf("slot-a binding mismatch: %s %v", slot, ok)
	}
	if slot, ok := ProfileSlotB.Slot(); !ok || slot != SlotB {
		t.Fatalf("slot-b binding mismatch: %s %v", slot, ok)
	}
	if _, ok := ProfileProbe.Slot(); ok {
		t.Fatalf("probe must not bind to a service slot")
	}
}

func TestEndpointRecordQuarantine(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	var nilRec *EndpointRecord
	if nilRec.Quarantined(now) {
		t.Fatalf("nil record must not be quarantined")
	}
	r := &EndpointRecord{}
	if r.Quarantined(now) {
		t.Fatalf("zero quarantine must not be active")
	}
	r.QuarantinedUntil = now.Add(time.Minute)
	if !r.Quarantined(now) {
		t.Fatalf("future quarantine must be active")
	}
	if r.Quarantined(now.Add(time.Minute)) || r.Quarantined(now.Add(2*time.Minute)) {
		t.Fatalf("quarantine must expire at QuarantinedUntil")
	}
}

func TestProfileBundleGenerationAndLookup(t *testing.T) {
	var nilBundle *ProfileBundle
	if nilBundle.ProfileForRole(ProfileSlotA) != nil {
		t.Fatalf("nil bundle must return nil profile")
	}
	b := &ProfileBundle{
		Current: map[ProfileRole]*Profile{ProfileSlotA: {Generation: 4}},
		Pending: map[ProfileRole]*Profile{ProfileSlotA: {Generation: 6}},
		Retired: map[ProfileRole][]Profile{ProfileSlotA: {{Generation: 3}}, ProfileSlotB: {{Generation: 9}}},
	}
	if got := b.NextProfileGeneration(ProfileSlotA); got != 7 {
		t.Fatalf("next generation for slot-a = %d, want 7", got)
	}
	if got := b.NextProfileGeneration(ProfileSlotB); got != 10 {
		t.Fatalf("next generation for slot-b = %d, want 10", got)
	}
	if got := b.NextProfileGeneration(ProfileProbe); got != 1 {
		t.Fatalf("next generation for probe = %d, want 1", got)
	}
	if p := b.ProfileForRole(ProfileSlotA); p == nil || p.Generation != 4 {
		t.Fatalf("ProfileForRole must return the current profile")
	}
	if p := b.ProfileForRole(ProfileSlotB); p != nil {
		t.Fatalf("missing current profile must be nil")
	}
	if p := b.SlotProfile(SlotA); p == nil || p.Generation != 4 {
		t.Fatalf("SlotProfile(a) must resolve slot-a current profile")
	}
}
