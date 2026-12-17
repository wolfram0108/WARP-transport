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
		Outbounds []map[string]any `json:"outbounds"`
		DNS       struct {
			Servers []map[string]any `json:"servers"`
		} `json:"dns"`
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
	if marks["vless-eu-a"] != routeMarkA || marks["vless-eu-b"] != routeMarkB {
		t.Fatalf("unexpected routing marks: %v", marks)
	}
	if len(cfg.DNS.Servers) != 1 || cfg.DNS.Servers[0]["detour"] != "dns-warp-b" {
		t.Fatalf("DNS detour does not follow primary slot: %v", cfg.DNS.Servers)
	}
}
