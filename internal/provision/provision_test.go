package provision

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

func testSettings() settings.Settings {
	return settings.Settings{
		ProxyPort: 10810, MTU: 1280, ProvisionTimeoutSeconds: 2, ProvisionAttempts: 1,
		AmneziaJC: 6, AmneziaJmin: 10, AmneziaJmax: 50, AmneziaH1: 1, AmneziaH2: 2, AmneziaH3: 3, AmneziaH4: 4, AmneziaI1: "<b 0x01>",
		CFUserAgent: "1.1.1.1/6.38.9-5641 (Android 16.0.0)", CFClientVersion: "a-6.38.9-5641",
	}
}

func TestParseRegistration(t *testing.T) {
	raw := []byte(`{
		"account":{"ttl":"2027-01-26T12:00:00Z"},
		"config":{
			"interface":{"addresses":{"v4":"172.16.0.2","v6":"2606:4700:110:8a36::2"}},
			"peers":[{"public_key":"peer-key","endpoint":{"v4":"162.159.192.1:0","v6":"[2606:4700:103::1]:0","ports":[2408,1701]}}]
		}
	}`)
	res, err := parseRegistration(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if res.PeerPublicKey != "peer-key" {
		t.Fatalf("peer key lost")
	}
	if len(res.Addresses) != 2 || res.Addresses[0] != "172.16.0.2/32" || res.Addresses[1] != "2606:4700:110:8a36::2/128" {
		t.Fatalf("addresses: %#v", res.Addresses)
	}
	if res.EndpointHint != "162.159.192.1:2408" {
		t.Fatalf("endpoint hint: %q", res.EndpointHint)
	}
	if res.ExpiresAt.IsZero() {
		t.Fatalf("ttl not parsed")
	}
	if _, err := parseRegistration([]byte(`{"config":{"interface":{"addresses":{"v4":"172.16.0.2"}},"peers":[]}}`)); err == nil {
		t.Fatalf("incomplete response must be rejected")
	} else {
		var pe *Error
		if !errors.As(err, &pe) || pe.Class != ClassBadResponse {
			t.Fatalf("expected bad_response error, got %v", err)
		}
	}
}

func TestRegistryUsesOnlyOfficialCloudflareHosts(t *testing.T) {
	list := DefaultStrategies(10810)
	if len(list) < 5 {
		t.Fatalf("strategy registry unexpectedly small: %d", len(list))
	}
	if list[0].Family != FamilyDirect || list[0].HTTPHost != primaryHost || list[0].Path != RegistrationPath {
		t.Fatalf("first strategy must be direct official API, got %#v", list[0])
	}
	sawSNI, sawAltPort, sawOwnTunnel := false, false, false
	for _, s := range list {
		if s.UseOwnProxy {
			sawOwnTunnel = true
			if s.HTTPHost != primaryHost && s.HTTPHost != alternateHost {
				t.Fatalf("own-tunnel strategy points to unexpected host %q", s.HTTPHost)
			}
			continue
		}
		for _, host := range append([]string{s.HTTPHost, s.Host}, s.DialIPs...) {
			if host == "" {
				continue
			}
			if strings.HasPrefix(s.Family, "edge") || s.Family == FamilyDirect || s.Family == FamilyAlternateHost || s.Family == FamilySNIHost {
				if !strings.HasSuffix(host, "cloudflareclient.com") && net.ParseIP(host) == nil {
					t.Fatalf("strategy %s uses non-Cloudflare host %q", s.ID, host)
				}
			}
		}
		if s.Family == FamilySNIHost {
			sawSNI = true
			if !s.MinTLS13 {
				t.Fatalf("fronted SNI strategy %s must require TLS 1.3", s.ID)
			}
			if s.SNI == s.HTTPHost {
				t.Fatalf("fronted strategy must separate SNI from HTTP Host")
			}
		}
		if s.Port != 443 && s.Family == FamilyEdgeIP {
			sawAltPort = true
		}
	}
	if !sawSNI || !sawAltPort || !sawOwnTunnel {
		t.Fatalf("registry must contain sni-host, edge-ip alt port and own-tunnel families")
	}
	if list[len(list)-1].Family != FamilyOwnTunnel {
		t.Fatalf("own-tunnel must be the last resort")
	}
}

func TestPublicAddressFilter(t *testing.T) {
	cases := map[string]bool{
		"162.159.143.174": true,
		"8.47.69.0":       true,
		"198.18.0.1":      false,
		"198.19.255.1":    false,
		"192.168.1.1":     false,
		"10.0.0.1":        false,
		"172.16.0.2":      false,
		"127.0.0.1":       false,
	}
	for raw, want := range cases {
		ip := net.ParseIP(raw).To4()
		if got := usablePublicIPv4(ip); got != want {
			t.Fatalf("usablePublicIPv4(%s)=%v want %v", raw, got, want)
		}
	}
}

func TestProvisionAttemptOverTLSAndNoSecretsLeaked(t *testing.T) {
	var mu sync.Mutex
	var gotPath, gotHost, gotUA, gotCF, gotCT, gotBody string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		gotPath, gotHost, gotUA, gotCF, gotCT, gotBody = r.URL.Path, r.Host, r.Header.Get("User-Agent"), r.Header.Get("CF-Client-Version"), r.Header.Get("Content-Type"), string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"account":{"ttl":"2027-01-26T12:00:00Z"},"config":{"interface":{"addresses":{"v4":"172.16.0.9","v6":"2606:4700:110::9"}},"peers":[{"public_key":"peer-pub","endpoint":{"v4":"162.159.192.7:0","ports":[2408]}}]}}`))
	}))
	defer srv.Close()

	p := NewProvider(testSettings())
	p.Strategies = []Strategy{{ID: "test-tls", Family: FamilyDirect, Host: "api.cloudflareclient.com", Port: 443, SNI: "api.cloudflareclient.com", HTTPHost: "api.cloudflareclient.com", Path: RegistrationPath}}
	p.TransportOverride = func(s Strategy) *http.Transport {
		return &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: s.SNI, NextProtos: []string{"http/1.1"}},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, srv.Listener.Addr().String())
			},
			ForceAttemptHTTP2: false,
		}
	}
	prof, strategyID, err := p.Provision(context.Background(), domain.ProfileSlotA, 7)
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if strategyID != "test-tls" {
		t.Fatalf("strategy id: %s", strategyID)
	}
	if prof.Role != domain.ProfileSlotA || prof.ConfigVersion != 7 || prof.SchemaVersion != domain.SchemaVersion {
		t.Fatalf("profile metadata wrong: %#v", prof)
	}
	if len(prof.Addresses) != 2 || prof.Addresses[0] != "172.16.0.9/32" || prof.Addresses[1] != "2606:4700:110::9/128" {
		t.Fatalf("profile addresses: %#v", prof.Addresses)
	}
	if prof.PeerPublicKey != "peer-pub" || prof.EndpointHint != "162.159.192.7:2408" {
		t.Fatalf("peer info wrong: %#v", prof)
	}
	if prof.Amnezia.Jc != 6 || prof.Amnezia.I1 != "<b 0x01>" || prof.MTU != 1280 {
		t.Fatalf("amnezia params not frozen into profile: %#v", prof.Amnezia)
	}
	if prof.PrivateKey == "" || prof.PublicKey == "" {
		t.Fatalf("keypair missing")
	}
	privRaw, err := base64.StdEncoding.DecodeString(prof.PrivateKey)
	if err != nil || len(privRaw) != 32 {
		t.Fatalf("private key must be base64 of 32 bytes")
	}
	pubRaw, _ := base64.StdEncoding.DecodeString(prof.PublicKey)
	if len(pubRaw) != 32 || prof.PublicKey == prof.PrivateKey {
		t.Fatalf("public key invalid")
	}
	mu.Lock()
	if gotPath != RegistrationPath || gotHost != "api.cloudflareclient.com" || gotCT != "application/json" {
		mu.Unlock()
		t.Fatalf("request shape wrong: path=%s host=%s ct=%s", gotPath, gotHost, gotCT)
	}
	if gotUA != testSettings().CFUserAgent || gotCF != testSettings().CFClientVersion {
		mu.Unlock()
		t.Fatalf("client headers wrong: ua=%q cf=%q", gotUA, gotCF)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		mu.Unlock()
		t.Fatalf("body not JSON: %v", err)
	}
	if body["key"] != prof.PublicKey || body["type"] != "Linux" || body["model"] != "PC" || body["locale"] != "en_US" {
		mu.Unlock()
		t.Fatalf("registration body wrong: fields=%v", body["type"])
	}
	mu.Unlock()
	// Each registration must use a fresh keypair.
	prof2, _, err := p.Provision(context.Background(), domain.ProfileSlotB, 8)
	if err != nil {
		t.Fatalf("second provision: %v", err)
	}
	if prof2.PublicKey == prof.PublicKey {
		t.Fatalf("re-registration reused public key")
	}
}

func TestProvisionFallsBackToNextStrategyAndSanitizesFailure(t *testing.T) {
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal secret-looking echo"))
	}))
	defer bad.Close()
	good := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"account":{"ttl":"2027-01-26T12:00:00Z"},"config":{"interface":{"addresses":{"v4":"172.16.0.9","v6":"2606:4700:110::9"}},"peers":[{"public_key":"peer-pub"}]}}`))
	}))
	defer good.Close()
	p := NewProvider(testSettings())
	p.Strategies = []Strategy{
		{ID: "bad-first", Family: FamilyDirect, Host: "api.cloudflareclient.com", HTTPHost: "api.cloudflareclient.com", SNI: "api.cloudflareclient.com", Path: RegistrationPath},
		{ID: "good-second", Family: FamilySNIHost, Host: "api.cloudflareclient.com", HTTPHost: "api.cloudflareclient.com", SNI: "www.cloudflareclient.com", Path: RegistrationPath},
	}
	p.TransportOverride = func(s Strategy) *http.Transport {
		addr := good.Listener.Addr().String()
		if s.ID == "bad-first" {
			addr = bad.Listener.Addr().String()
		}
		return &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: s.SNI, NextProtos: []string{"http/1.1"}},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, addr)
			},
			ForceAttemptHTTP2: false,
		}
	}
	prof, id, err := p.Provision(context.Background(), domain.ProfileProbe, 1)
	if err != nil {
		t.Fatalf("expected fallback success, got %v", err)
	}
	if id != "good-second" || prof.Role != domain.ProfileProbe {
		t.Fatalf("fallback result wrong: id=%s role=%s", id, prof.Role)
	}
	// All strategies fail: sanitized error class, no response body, no keys.
	p.Strategies = []Strategy{{ID: "only-bad", Family: FamilyDirect, Host: "api.cloudflareclient.com", HTTPHost: "api.cloudflareclient.com", SNI: "api.cloudflareclient.com", Path: RegistrationPath}}
	p.TransportOverride = func(s Strategy) *http.Transport {
		return &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: s.SNI, NextProtos: []string{"http/1.1"}},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, bad.Listener.Addr().String())
			},
			ForceAttemptHTTP2: false,
		}
	}
	_, _, err = p.Provision(context.Background(), domain.ProfileSlotA, 1)
	if err == nil {
		t.Fatalf("expected failure")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.Class != ClassControlUnavailable {
		t.Fatalf("expected control_plane_unavailable, got %v", err)
	}
	if strings.Contains(err.Error(), "secret-looking") {
		t.Fatalf("error detail leaks response details: %v", err)
	}
}

func TestNewProviderUsesConfiguredControlPlane(t *testing.T) {
	s := testSettings()
	s.ControlPlane = []string{"https://custom.example:8443/v9/reg"}
	p := NewProvider(s)
	if len(p.Strategies) == 0 {
		t.Fatalf("registry is empty")
	}
	first := p.Strategies[0]
	if first.Family != FamilyDirect || first.Host != "custom.example" || first.Port != 8443 ||
		first.SNI != "custom.example" || first.HTTPHost != "custom.example:8443" || first.Path != "/v9/reg" {
		t.Fatalf("configured control-plane must be the first direct strategy, got %#v", first)
	}
	for _, st := range p.Strategies {
		for _, h := range []string{st.Host, st.HTTPHost} {
			if h == primaryHost || h == alternateHost {
				t.Fatalf("strategy %s still uses a host removed from control_plane: %q", st.ID, h)
			}
		}
	}
	// An empty list keeps the official built-in registry.
	def := NewProvider(testSettings())
	if len(def.Strategies) == 0 || def.Strategies[0].ID != "direct-api-443" {
		t.Fatalf("empty control_plane must fall back to official defaults, got %#v", def.Strategies)
	}
}

func TestProvisionRetriesConfiguredAttempts(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"account":{"ttl":"2027-01-26T12:00:00Z"},"config":{"interface":{"addresses":{"v4":"172.16.0.9","v6":"2606:4700:110::9"}},"peers":[{"public_key":"peer-pub","endpoint":{"v4":"162.159.192.7:0","ports":[2408]}}]}}`))
	}))
	defer srv.Close()
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()

	s := testSettings()
	s.ProvisionAttempts = 3
	p := NewProvider(s)
	p.Strategies = []Strategy{{ID: "only", Family: FamilyDirect, Host: "api.cloudflareclient.com", Port: 443, SNI: "api.cloudflareclient.com", HTTPHost: "api.cloudflareclient.com", Path: RegistrationPath}}
	override := func(addr string) func(Strategy) *http.Transport {
		return func(s Strategy) *http.Transport {
			return &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: s.SNI, NextProtos: []string{"http/1.1"}},
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, network, addr)
				},
				ForceAttemptHTTP2: false,
			}
		}
	}
	p.TransportOverride = override(srv.Listener.Addr().String())
	if _, id, err := p.Provision(context.Background(), domain.ProfileProbe, 1); err != nil || id != "only" {
		t.Fatalf("expected success on the third attempt, err=%v id=%q", err, id)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 3 {
		t.Fatalf("expected 3 registration calls, got %d", got)
	}

	// Exhausting the configured attempts returns the sanitized class.
	s.ProvisionAttempts = 2
	p.Settings.ProvisionAttempts = 2
	p.TransportOverride = override(bad.Listener.Addr().String())
	_, _, err := p.Provision(context.Background(), domain.ProfileSlotA, 1)
	var pe *Error
	if !errors.As(err, &pe) || pe.Class != ClassControlUnavailable {
		t.Fatalf("expected control_plane_unavailable, got %v", err)
	}
	mu.Lock()
	got = calls
	mu.Unlock()
	if got != 5 {
		t.Fatalf("expected 3+2 registration calls, got %d", got)
	}
}
