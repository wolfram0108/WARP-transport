package vless

import "testing"

func TestParseTLSDirect(t *testing.T) {
	raw := "vless://11111111-1111-4111-8111-111111111111@vds.example:24451?type=tcp&security=tls&sni=git.s38.dev&fp=android&flow=xtls-rprx-vision&allowInsecure=1&encryption=none#dev"
	got, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse TLS: %v", err)
	}
	if got.Security != "tls" || !got.Insecure || got.PBK != "" || got.Port != 24451 || got.Flow != "xtls-rprx-vision" || got.FP != "android" {
		t.Fatalf("unexpected TLS link: %+v", got.Public())
	}
}

func TestParseRealityRequiresPBK(t *testing.T) {
	raw := "vless://11111111-1111-4111-8111-111111111111@vds.example:443?type=tcp&security=reality&sni=git.s38.dev#bad"
	if _, err := Parse(raw); err == nil {
		t.Fatal("Reality link without pbk must be rejected")
	}
}
