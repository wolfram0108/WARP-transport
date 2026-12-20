package engine

import (
	"encoding/json"
	"testing"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

const testVLESS = "vless://11111111-1111-1111-1111-111111111111@example.com:443?type=tcp&security=reality&encryption=none&flow=xtls-rprx-vision&sni=example.com&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=00&fp=firefox#test"

func TestRenderConfigDefaultsToBlock(t *testing.T) {
	st := &model.State{
		Primary: "b",
		Slots:   map[string]model.SlotState{"a": {Endpoint: "192.0.2.1:1701"}, "b": {Endpoint: "192.0.2.2:1701"}},
		Vless:   []model.VLESSEntry{{ID: "eu", URL: testVLESS}},
	}
	raw, err := renderConfig(st, store.DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Inbounds  []map[string]any `json:"inbounds"`
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	var selector map[string]any
	hasBlock := false
	marks := map[string]float64{}
	for _, out := range cfg.Outbounds {
		tag, _ := out["tag"].(string)
		if out["type"] == "block" && tag == "block" {
			hasBlock = true
		}
		if out["type"] == "selector" && tag == "auto" {
			selector = out
		}
		if out["type"] == "vless" {
			marks[tag], _ = out["routing_mark"].(float64)
		}
	}
	if !hasBlock || selector == nil {
		t.Fatalf("missing block outbound or selector: %s", raw)
	}
	if selector["default"] != "block" {
		t.Fatalf("selector default = %v, want block", selector["default"])
	}
	list, _ := selector["outbounds"].([]any)
	foundBlock := false
	for _, item := range list {
		if item == "block" {
			foundBlock = true
		}
	}
	if !foundBlock {
		t.Fatalf("selector does not include block: %v", list)
	}
	settings := store.DefaultSettings()
	if marks["vless-eu-a"] != float64(settings.RouteMarkA) || marks["vless-eu-b"] != float64(settings.RouteMarkB) {
		t.Fatalf("unexpected routing marks: %v", marks)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["dns"]; ok {
		t.Fatalf("DNS section must not be rendered: %s", raw)
	}
	if len(cfg.Inbounds) != 2 || cfg.Inbounds[0]["tag"] != "mixed-in" || cfg.Inbounds[0]["type"] != "mixed" {
		t.Fatalf("unexpected inbounds: %v", cfg.Inbounds)
	}
	if cfg.Inbounds[0]["listen_port"] != float64(10810) {
		t.Fatalf("unexpected proxy port: %v", cfg.Inbounds[0])
	}
	dns := cfg.Inbounds[1]
	if dns["tag"] != "dns-in" || dns["type"] != "direct" {
		t.Fatalf("unexpected DNS inbound: %v", dns)
	}
	if dns["listen"] != "127.0.0.53" || dns["listen_port"] != float64(53) {
		t.Fatalf("unexpected DNS listen address: %v", dns)
	}
	if dns["network"] != "udp" || dns["override_address"] != "127.0.0.53" || dns["override_port"] != float64(53) {
		t.Fatalf("unexpected DNS forwarding target: %v", dns)
	}
}

func TestRenderLiveConfigUsesKernelSlot(t *testing.T) {
	v, err := ParseVLESS(testVLESS)
	if err != nil {
		t.Fatal(err)
	}
	settings := store.DefaultSettings()
	raw, err := renderLiveConfig(v, "b", settings)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Endpoints []any            `json:"endpoints"`
		Inbounds  []map[string]any `json:"inbounds"`
		Outbounds []map[string]any `json:"outbounds"`
		Route     map[string]any   `json:"route"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Endpoints) != 0 {
		t.Fatalf("live telemetry must not start a userspace WARP endpoint: %s", raw)
	}
	if len(cfg.Inbounds) != 1 || cfg.Inbounds[0]["listen_port"] != float64(settings.MeasurePort) {
		t.Fatalf("unexpected live telemetry inbound: %v", cfg.Inbounds)
	}
	if cfg.Route["final"] != "vless-probe" {
		t.Fatalf("unexpected live telemetry route: %v", cfg.Route)
	}
	mark := 0.0
	for _, out := range cfg.Outbounds {
		if out["type"] == "vless" {
			mark, _ = out["routing_mark"].(float64)
		}
	}
	if mark != float64(settings.RouteMarkB) {
		t.Fatalf("live telemetry routing mark = %v, want %v", mark, settings.RouteMarkB)
	}
	if _, err := renderLiveConfig(v, "c", settings); err == nil {
		t.Fatal("expected error for unknown slot")
	}
}
