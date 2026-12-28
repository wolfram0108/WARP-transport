package orchestrator

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

func TestSnapshotContractShapeAndProvisioningReady(t *testing.T) {
	s := settings.Settings{ProxyPort: 10810, DNSListen: "127.0.0.53", DNSListenPort: 53, CheckIntervalSeconds: 3, FailThreshold: 2}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	issued := now.Add(-time.Hour)
	expires := now.Add(24 * time.Hour)
	pb := domain.ProfileBundle{
		SchemaVersion: 1,
		Current: map[domain.ProfileRole]*domain.Profile{
			domain.ProfileSlotA: {Role: domain.ProfileSlotA, Generation: 1, IssuedAt: issued, ExpiresAt: expires, MTU: 1280},
			domain.ProfileSlotB: {Role: domain.ProfileSlotB, Generation: 1, IssuedAt: issued, ExpiresAt: expires, MTU: 1280},
			domain.ProfileProbe: {Role: domain.ProfileProbe, Generation: 1, IssuedAt: issued, ExpiresAt: expires, MTU: 1280},
		},
		Pending: map[domain.ProfileRole]*domain.Profile{},
	}
	seed := core.Seed{Running: true, Vless: []domain.VLESSLink{{ID: "l1", URL: "vless://11111111-1111-4111-8111-111111111111@vds.example:443?encryption=none&security=reality&sni=www.example.com&fp=chrome&pbk=PUB&sid=ab&type=tcp&flow=xtls-rprx-vision"}}}
	m := core.NewMachine(paramsFromSettings(s), seed, pb, now)
	o := &Orchestrator{version: "test-version", settings: s, machine: m, historyRev: 5}
	snap := o.buildSnapshotLocked(now)
	if snap.Version != "test-version" || snap.HistoryRev != 5 {
		t.Fatalf("version/history rev wrong: %+v", snap)
	}
	if snap.Provisioning.State != "ready" || snap.Provisioning.IssuedAt == "" || snap.Provisioning.ExpiresAt == "" {
		t.Fatalf("provisioning must be ready with profile dates: %+v", snap.Provisioning)
	}
	if snap.Connection.ProxyURL != "socks5://127.0.0.1:10810" || snap.Connection.DNSAddress != "127.0.0.53" || snap.Connection.DNSPort != 53 || snap.Connection.ProxyType != "socks5" {
		t.Fatalf("connection contract wrong: %+v", snap.Connection)
	}
	if len(snap.Vless) != 1 || snap.Vless[0].Host != "vds.example" || snap.Vless[0].Port != 443 || snap.Vless[0].Flow != "xtls-rprx-vision" || snap.Vless[0].Security != "reality" || snap.Vless[0].Insecure || !snap.Vless[0].Primary || !snap.Vless[0].Active || !snap.Vless[0].Healthy {
		t.Fatalf("vless view wrong: %+v", snap.Vless)
	}
	if snap.Transport.Enabled != true || snap.Transport.Autostart != false || snap.Transport.State == "" {
		t.Fatalf("transport view wrong: %+v", snap.Transport)
	}
	// JSON must keep the old frontend shape.
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "transport", "provisioning", "warp", "vless", "connection", "history_rev", "watchdog", "selfcheck"} {
		if _, ok := obj[key]; !ok {
			t.Fatalf("snapshot JSON missing key %q: %s", key, raw)
		}
	}
	if _, ok := obj["vless"].([]any); !ok {
		t.Fatalf("vless must be a JSON array")
	}
	tr := obj["transport"].(map[string]any)
	for _, key := range []string{"state", "checked", "enabled", "autostart"} {
		if _, ok := tr[key]; !ok {
			t.Fatalf("transport JSON missing %q", key)
		}
	}
	warp := obj["warp"].(map[string]any)
	for _, key := range []string{"primary", "reserve", "searching", "can_restore"} {
		if _, ok := warp[key]; !ok {
			t.Fatalf("warp JSON missing %q", key)
		}
	}
}

func TestChannelPresentationStates(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	slots := map[domain.SlotID]*domain.Slot{
		domain.SlotA: {State: domain.StateActive, Role: domain.RolePrimary, Endpoint: "162.159.192.1:2408", W: domain.CheckOK, V: domain.CheckOK, WLatencyMS: 120, LastChecked: now},
		domain.SlotB: {State: domain.StateStandby, Role: domain.RoleReserve, Endpoint: "162.159.192.2:2408", W: domain.CheckOK, V: domain.CheckOK, WLatencyMS: 200},
	}
	primarySlot, primary := pickPrimary(slots)
	if primarySlot != domain.SlotA || primary == nil || primary.State != domain.StateActive {
		t.Fatalf("Active must be primary: %v %#v", primarySlot, primary)
	}
	reserveSlot, reserve := pickReserve(slots, primarySlot, primary)
	if reserveSlot != domain.SlotB || reserve == nil || reserve.State != domain.StateStandby {
		t.Fatalf("Standby must be reserve: %v %#v", reserveSlot, reserve)
	}
	m := core.NewMachine(core.Params{}, core.Seed{}, domain.ProfileBundle{}, now)
	o := &Orchestrator{machine: m}
	pb := domain.ProfileBundle{Current: map[domain.ProfileRole]*domain.Profile{
		domain.ProfileSlotA: {Role: domain.ProfileSlotA, Generation: 1, IssuedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour)},
	}}
	a := o.channelInfo(domain.SlotA, primary, pb, true, now)
	if a.State != "working" || a.Slot != "a" || a.Endpoint != "162.159.192.1:2408" || a.LatencyMS == nil || *a.LatencyMS != 120 || a.IssuedAt == "" || a.ExpiresAt == "" {
		t.Fatalf("primary channel info wrong: %+v", a)
	}
	b := o.channelInfo(domain.SlotB, reserve, pb, true, now)
	if b.State != "ready" || b.LatencyMS == nil || *b.LatencyMS != 200 {
		t.Fatalf("reserve channel info wrong: %+v", b)
	}
	if stopped := o.channelInfo(domain.SlotA, primary, pb, false, now); stopped.State != "stopped" {
		t.Fatalf("stopped transport must present channel as stopped, got %s", stopped.State)
	}
	// While a reserve is Activating the old Active remains visible as primary.
	slots[domain.SlotB].State = domain.StateActivating
	primarySlot, primary = pickPrimary(slots)
	reserveSlot, reserve = pickReserve(slots, primarySlot, primary)
	if primarySlot != domain.SlotA || primary.State != domain.StateActive {
		t.Fatalf("old Active must stay primary during handover, got %v %s", primarySlot, primary.State)
	}
	if reserveSlot != domain.SlotB || reserve.State != domain.StateActivating {
		t.Fatalf("activating reserve must be shown as reserve during handover, got %v", reserveSlot)
	}
	if ci := o.channelInfo(domain.SlotB, reserve, pb, true, now); ci.State != "working" {
		t.Fatalf("activating channel presented as %s", ci.State)
	}
}

func TestValidateSettingsRejectsBadValues(t *testing.T) {
	good := SettingsPayload{
		ProxyPort: 10810, DNSListen: "127.0.0.53", DNSListenPort: 53, MTU: 1280,
		CheckInterval: 3, FailThreshold: 2, ProvisionRetrySeconds: 30, ProvisionAttempts: 3,
		WarpEndpointHost: "engage.cloudflareclient.com", WarpEndpointPorts: "2408 1701",
		ProbeHealthURL: "http://cp.cloudflare.com/generate_204", ProbeSpeedURL: "https://speed.cloudflare.com/__down?bytes=%d",
		LogMaxBytes: 524288, LogKeep: 3, AvailabilityMaxBytes: 524288, AvailabilityKeep: 3,
		AmneziaJC: 6, AmneziaJmin: 10, AmneziaJmax: 50, AmneziaH1: 1, AmneziaH2: 2, AmneziaH3: 3, AmneziaH4: 4, AmneziaI1: "<r 2>",
		ControlPlane: []string{"https://api.cloudflareclient.com/v0a5641/reg"},
	}
	if err := validateSettings(good); err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
	bad := good
	bad.ProxyPort = 0
	if err := validateSettings(bad); err == nil {
		t.Fatalf("port 0 must be rejected")
	}
	bad = good
	bad.ControlPlane = []string{"http://insecure/v0a5641/reg"}
	if err := validateSettings(bad); err == nil {
		t.Fatalf("non-https control plane must be rejected")
	}
	bad = good
	bad.AmneziaH2 = bad.AmneziaH1
	if err := validateSettings(bad); err == nil {
		t.Fatalf("duplicate H headers must be rejected")
	}
}

func TestApplyPayloadReplacesProbeHealthTargetWithoutDuplicates(t *testing.T) {
	base := settings.Settings{
		ProbeHealthURL: "http://old.example/204",
		ProbeTargets:   []string{"http://old.example/204", "http://fallback1.example/204", "http://fallback2.example/204"},
	}
	p := payloadFromSettings(base)
	// Saving without a health URL change must not duplicate the primary target.
	same := applyPayload(base, p)
	if len(same.ProbeTargets) != 3 || same.ProbeTargets[0] != "http://old.example/204" {
		t.Fatalf("unchanged save changed probe targets: %v", same.ProbeTargets)
	}
	// Changing the primary replaces it and keeps the fallbacks.
	p.ProbeHealthURL = "http://new.example/204"
	changed := applyPayload(base, p)
	want := []string{"http://new.example/204", "http://fallback1.example/204", "http://fallback2.example/204"}
	if strings.Join(changed.ProbeTargets, "|") != strings.Join(want, "|") {
		t.Fatalf("changed primary targets = %v, want %v", changed.ProbeTargets, want)
	}
	// Restoring the old primary removes the temporary one and adds no duplicates.
	p.ProbeHealthURL = "http://old.example/204"
	restored := applyPayload(changed, p)
	if strings.Join(restored.ProbeTargets, "|") != strings.Join(base.ProbeTargets, "|") {
		t.Fatalf("restored primary targets = %v, want %v", restored.ProbeTargets, base.ProbeTargets)
	}
}

func TestSnapshotVlessExposesTLSInsecureWithoutCredentials(t *testing.T) {
	s := settings.Settings{ProxyPort: 10810, DNSListen: "127.0.0.53", DNSListenPort: 53, CheckIntervalSeconds: 3, FailThreshold: 2}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	pb := domain.ProfileBundle{SchemaVersion: 1, Current: map[domain.ProfileRole]*domain.Profile{}, Pending: map[domain.ProfileRole]*domain.Profile{}}
	secretUUID := "11111111-1111-4111-8111-111111111111"
	link := "vless://" + secretUUID + "@vds.example:24451?type=tcp&security=tls&sni=git.s38.dev&fp=chrome&flow=xtls-rprx-vision&allowInsecure=1&encryption=none#dev"
	seed := core.Seed{Running: true, Vless: []domain.VLESSLink{{ID: "l1", URL: link}}}
	m := core.NewMachine(paramsFromSettings(s), seed, pb, now)
	o := &Orchestrator{version: "test-version", settings: s, machine: m, historyRev: 1}
	snap := o.buildSnapshotLocked(now)
	if len(snap.Vless) != 1 {
		t.Fatalf("vless view count = %d, want 1", len(snap.Vless))
	}
	v := snap.Vless[0]
	if v.Host != "vds.example" || v.Port != 24451 || v.Flow != "xtls-rprx-vision" || v.Security != "tls" || !v.Insecure {
		t.Fatalf("TLS insecure view wrong: %+v", v)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{secretUUID, "allowInsecure", "vless://"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("snapshot JSON leaked credential/URL material %q: %s", secret, raw)
		}
	}
}
