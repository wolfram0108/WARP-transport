package vless

import "testing"

func TestParseVLESSTLSPanelLink(t *testing.T) {
	raw := "vless://11111111-1111-4111-8111-111111111111@213.193.199.99:24451?alpn=h2%2Chttp%2F1.1&flow=xtls-rprx-vision&fp=chrome&pcs=f847a0c7a3e3a3a352a0eb9b98aad802273bfd4b1eeb6211e55daa9f235aca8f&security=tls&sni=git.s38.dev&type=tcp&vcn=git.s38.dev#vless-tls-vision-owner"
	got, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse VLESS TLS panel link: %v", err)
	}
	if got.Protocol != "vless" || got.Security != "tls" || !got.Insecure || got.PBK != "" || got.Port != 24451 || got.Flow != "xtls-rprx-vision" || got.FP != "chrome" || got.UUID == "" {
		t.Fatalf("unexpected VLESS TLS link: %+v", got.Public())
	}
}

func TestParseTrojanTLSPanelLink(t *testing.T) {
	raw := "trojan://trojan-password-test@213.193.199.99:24452?alpn=h2%2Chttp%2F1.1&fp=chrome&pcs=f847a0c7a3e3a3a352a0eb9b98aad802273bfd4b1eeb6211e55daa9f235aca8f&security=tls&sni=git.s38.dev&type=tcp&vcn=git.s38.dev#trojan-tls-owner"
	got, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse Trojan TLS panel link: %v", err)
	}
	if got.Protocol != "trojan" || got.Security != "tls" || !got.Insecure || got.Password != "trojan-password-test" || got.UUID != "" || got.Port != 24452 || got.Flow != "" || got.FP != "chrome" {
		t.Fatalf("unexpected Trojan TLS link: %+v", got.Public())
	}
}

func TestParseRealityRequiresPBK(t *testing.T) {
	raw := "vless://11111111-1111-4111-8111-111111111111@vds.example:443?type=tcp&security=reality&sni=git.s38.dev#bad"
	if _, err := Parse(raw); err == nil {
		t.Fatal("Reality link without pbk must be rejected")
	}
}

func TestParseTrojanRejectsReality(t *testing.T) {
	raw := "trojan://pass@vds.example:443?type=tcp&security=reality&sni=git.s38.dev#bad"
	if _, err := Parse(raw); err == nil {
		t.Fatal("Trojan link without security=tls must be rejected")
	}
}

func TestParseVLESSTCPWithoutTLS(t *testing.T) {
	raw := "vless://11111111-1111-4111-8111-111111111111@213.193.199.99:24453?type=tcp&encryption=none&security=none#vless-tcp-owner"
	got, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse VLESS TCP without TLS: %v", err)
	}
	if got.Protocol != "vless" || got.Security != "none" || got.Insecure || got.SNI != "" || got.Flow != "" || got.Port != 24453 {
		t.Fatalf("unexpected plain VLESS link: %+v", got.Public())
	}
}
