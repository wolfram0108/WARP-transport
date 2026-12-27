package settings

import (
	"strings"
	"testing"
)

func TestDefaultSettingsHaveContractDefaults(t *testing.T) {
	s := Default()
	if s.PanelPort != 8090 || s.ProxyPort != 10810 || s.MTU != 1280 {
		t.Fatalf("unexpected core defaults: panel=%d proxy=%d mtu=%d", s.PanelPort, s.ProxyPort, s.MTU)
	}
	if s.CheckIntervalSeconds != 3 || s.FailThreshold != 2 || s.FailThresholdV != 2 {
		t.Fatalf("unexpected probe defaults: interval=%d w=%d v=%d", s.CheckIntervalSeconds, s.FailThreshold, s.FailThresholdV)
	}
	if s.ProvisionAttempts != 3 || s.ProvisionRetrySeconds != 30 || s.ProvisionRefreshSeconds != 21600 {
		t.Fatalf("unexpected provisioning defaults: attempts=%d retry=%d refresh=%d", s.ProvisionAttempts, s.ProvisionRetrySeconds, s.ProvisionRefreshSeconds)
	}
	if len(s.ProbeTargets) == 0 || s.ProbeHealthURL == "" {
		t.Fatalf("probe targets must have defaults")
	}
	if len(s.ControlPlane) == 0 {
		t.Fatalf("control plane list must have defaults")
	}
	for _, u := range s.ControlPlane {
		if !strings.HasPrefix(u, "https://") {
			t.Fatalf("control plane URL must be https: %q", u)
		}
	}
	if s.LogMaxBytes <= 0 || s.LogKeep <= 0 || s.AvailabilityMaxBytes <= 0 || s.AvailabilityKeep <= 0 {
		t.Fatalf("log limits must have defaults")
	}
}

func TestParseOverridesAndIgnoresInvalid(t *testing.T) {
	base := Default()
	s := parse(strings.NewReader(strings.Join([]string{
		"PROXY_PORT=12345",
		"CHECK_INTERVAL=notanumber",
		"MTU=1400",
		"AMNEZIA_I1=<b 0x01>",
		"WARP_SCAN_PORTS=1701 2408",
		"PROBE_TARGETS=http://a/1 http://b/2",
		"DNS_LISTEN=\"127.0.0.53\"",
		"UNKNOWN_KEY=1",
		"CHECK_FAIL_THRESHOLD=0",
	}, "\n")), base)
	if s.ProxyPort != 12345 {
		t.Fatalf("PROXY_PORT override lost: %d", s.ProxyPort)
	}
	if s.CheckIntervalSeconds != base.CheckIntervalSeconds {
		t.Fatalf("invalid CHECK_INTERVAL must be ignored, got %d", s.CheckIntervalSeconds)
	}
	if s.MTU != 1400 || s.AmneziaI1 != "<b 0x01>" {
		t.Fatalf("valid overrides lost: mtu=%d i1=%q", s.MTU, s.AmneziaI1)
	}
	if s.WarpScanPorts != "1701 2408" {
		t.Fatalf("WARP_SCAN_PORTS override lost: %q", s.WarpScanPorts)
	}
	if len(s.ProbeTargets) != 2 || s.ProbeTargets[0] != "http://a/1" {
		t.Fatalf("PROBE_TARGETS override lost: %v", s.ProbeTargets)
	}
	if s.DNSListen != "127.0.0.53" {
		t.Fatalf("quoted DNS_LISTEN must be unquoted, got %q", s.DNSListen)
	}
	if s.FailThreshold != base.FailThreshold {
		t.Fatalf("non-positive threshold must not override default")
	}
}

func TestPreflightEntriesIncludeCloudflareControl(t *testing.T) {
	var found bool
	for _, e := range PreflightEntries() {
		if e.Name != "cloudflare_control" {
			continue
		}
		found = true
		if e.Type != "https" || len(e.Targets) == 0 {
			t.Fatalf("cloudflare_control preflight entry malformed: %#v", e)
		}
		if e.Timeout <= 0 || e.Attempts <= 0 {
			t.Fatalf("cloudflare_control timeouts missing: %#v", e)
		}
	}
	if !found {
		t.Fatalf("preflight manifest has no cloudflare_control entry")
	}
}
