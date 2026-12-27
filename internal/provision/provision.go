// Package provision registers independent WARP profiles directly with the
// official Cloudflare control-plane. It is used by the orchestrator through
// typed commands; it owns no slot state and never logs secrets.
package provision

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

// Error classes returned to the orchestrator (safe for logs).
const (
	ClassNoStrategy        = "no_strategy"
	ClassControlUnavailable = "control_plane_unavailable"
	ClassAPIRejected       = "api_rejected"
	ClassBadResponse       = "bad_response"
	ClassCanceled          = "canceled"
)

// Error is a sanitized provisioning error: class plus non-secret detail.
type Error struct {
	Class  string
	Detail string
}

func (e *Error) Error() string { return e.Class + ": " + e.Detail }

// Provider executes profile registration attempts.
type Provider struct {
	Settings   settings.Settings
	Strategies []Strategy
	Resolver   *Resolver
	Now        func() time.Time
	// TransportOverride replaces the HTTP transport for tests only.
	TransportOverride func(s Strategy) *http.Transport
}

// NewProvider builds a provider from settings with the default registry.
func NewProvider(s settings.Settings) *Provider {
	strategies := StrategiesForControlPlane(s.ControlPlane, s.ProxyPort)
	timeout := time.Duration(s.ProvisionTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	return &Provider{
		Settings:   s,
		Strategies: strategies,
		Resolver:   NewResolver(3 * time.Second),
		Now:        func() time.Time { return time.Now().UTC() },
	}
}

// Provision tries strategies in registry order until one succeeds. It returns
// the new immutable profile and the strategy ID that worked.
func (p *Provider) Provision(ctx context.Context, role domain.ProfileRole, configVersion uint64) (domain.Profile, string, error) {
	if len(p.Strategies) == 0 {
		return domain.Profile{}, "", &Error{Class: ClassNoStrategy, Detail: "registry is empty"}
	}
	timeout := time.Duration(p.Settings.ProvisionTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	attempts := p.Settings.ProvisionAttempts
	if attempts <= 0 {
		attempts = 1
	}
	var last error
	for try := 0; try < attempts; try++ {
		allTimedOut := true
		for _, st := range p.Strategies {
			if ctx.Err() != nil {
				return domain.Profile{}, "", &Error{Class: ClassCanceled, Detail: ctx.Err().Error()}
			}
			attemptCtx, cancel := context.WithTimeout(ctx, timeout)
			profile, err := p.attempt(attemptCtx, role, configVersion, st)
			timedOut := attemptCtx.Err() == context.DeadlineExceeded
			cancel()
			if err == nil {
				return profile, st.ID, nil
			}
			if !timedOut {
				allTimedOut = false
			}
			last = err
		}
		// A pass where every strategy timed out means the path is dead right
		// now; repeating the whole registry would only multiply the wait.
		if allTimedOut {
			break
		}
	}
	if last == nil {
		last = errors.New("no strategy succeeded")
	}
	return domain.Profile{}, "", &Error{Class: ClassControlUnavailable, Detail: last.Error()}
}

func (p *Provider) attempt(ctx context.Context, role domain.ProfileRole, configVersion uint64, st Strategy) (domain.Profile, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return domain.Profile{}, err
	}
	pubB64 := base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
	privB64 := base64.StdEncoding.EncodeToString(priv.Bytes())
	issuedAt := p.Now().UTC()
	body, err := json.Marshal(map[string]any{
		"install_id": "", "fcm_token": "", "tos": issuedAt.Format("2006-01-02T15:04:05.000Z"),
		"key": pubB64, "type": "Linux", "model": "PC", "locale": "en_US",
	})
	if err != nil {
		return domain.Profile{}, err
	}

	// Resolve dial targets before issuing the request.
	var ips []string
	if st.UseOwnProxy {
		ips = []string{st.Host} // resolved by the SOCKS5 proxy itself
	} else if len(st.DialIPs) > 0 {
		ips = append([]string(nil), st.DialIPs...)
	} else {
		ips, err = p.Resolver.LookupIPv4(ctx, st.Host)
		if err != nil || len(ips) == 0 {
			return domain.Profile{}, fmt.Errorf("%s: resolve %s: %v", st.ID, st.Host, err)
		}
	}

	transport := p.transportFor(st, ips)
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 0}
	regURL := "https://" + st.HTTPHost + st.Path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, regURL, bytes.NewReader(body))
	if err != nil {
		return domain.Profile{}, err
	}
	req.Host = st.HTTPHost
	req.Header.Set("User-Agent", p.Settings.CFUserAgent)
	req.Header.Set("CF-Client-Version", p.Settings.CFClientVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return domain.Profile{}, fmt.Errorf("%s: transport error: %v", st.ID, err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if readErr != nil {
		return domain.Profile{}, fmt.Errorf("%s: read response: %v", st.ID, readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return domain.Profile{}, fmt.Errorf("%s: HTTP %d", st.ID, resp.StatusCode)
	}
	parsed, err := parseRegistration(raw)
	if err != nil {
		return domain.Profile{}, fmt.Errorf("%s: %w", st.ID, err)
	}
	prof := domain.Profile{
		Role: role, SchemaVersion: domain.SchemaVersion,
		PrivateKey: privB64, PublicKey: pubB64,
		PeerPublicKey: parsed.PeerPublicKey,
		Addresses:     parsed.Addresses,
		Amnezia: domain.AmneziaParams{
			Jc: p.Settings.AmneziaJC, Jmin: p.Settings.AmneziaJmin, Jmax: p.Settings.AmneziaJmax,
			H1: p.Settings.AmneziaH1, H2: p.Settings.AmneziaH2, H3: p.Settings.AmneziaH3, H4: p.Settings.AmneziaH4,
			I1: p.Settings.AmneziaI1,
		},
		MTU:           p.Settings.MTU,
		EndpointHint:  parsed.EndpointHint,
		IssuedAt:      issuedAt,
		ExpiresAt:     parsed.ExpiresAt,
		ConfigVersion: configVersion,
	}
	if prof.MTU <= 0 {
		return domain.Profile{}, errors.New("invalid MTU in settings")
	}
	return prof, nil
}

func (p *Provider) transportFor(st Strategy, ips []string) *http.Transport {
	if p.TransportOverride != nil {
		if tr := p.TransportOverride(st); tr != nil {
			return tr
		}
	}
	tr := &http.Transport{
		ForceAttemptHTTP2:     false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSHandshakeTimeout:   8 * time.Second,
		IdleConnTimeout:       15 * time.Second,
		ExpectContinueTimeout: time.Second,
		DisableKeepAlives:     true,
	}
	tr.TLSClientConfig = &tls.Config{
		ServerName: st.SNI,
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
	}
	if st.MinTLS13 {
		tr.TLSClientConfig.MinVersion = tls.VersionTLS13
	}
	if st.UseOwnProxy {
		proxyURL := &url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", p.Settings.ProxyPort)}
		tr.Proxy = http.ProxyURL(proxyURL)
		return tr
	}
	targets := make([]string, 0, len(ips))
	for _, ip := range ips {
		targets = append(targets, net.JoinHostPort(ip, strconv.Itoa(st.Port)))
	}
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var last error
		d := &net.Dialer{Timeout: 4 * time.Second}
		for _, target := range targets {
			c, err := d.DialContext(ctx, "tcp", target)
			if err == nil {
				return c, nil
			}
			last = err
		}
		if last == nil {
			last = errors.New("no dial targets")
		}
		return nil, last
	}
	return tr
}

type parsedRegistration struct {
	Addresses     []string
	PeerPublicKey string
	EndpointHint  string
	ExpiresAt     time.Time
}

func parseRegistration(raw []byte) (parsedRegistration, error) {
	var out struct {
		Account struct {
			TTL string `json:"ttl"`
		} `json:"account"`
		Config struct {
			Interface struct {
				Addresses struct {
					V4 string `json:"v4"`
					V6 string `json:"v6"`
				} `json:"addresses"`
			} `json:"interface"`
			Peers []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					V4    string `json:"v4"`
					V6    string `json:"v6"`
					Ports []int  `json:"ports"`
				} `json:"endpoint"`
			} `json:"peers"`
		} `json:"config"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return parsedRegistration{}, &Error{Class: ClassBadResponse, Detail: "invalid JSON"}
	}
	v4 := strings.TrimSpace(out.Config.Interface.Addresses.V4)
	v6 := strings.TrimSpace(out.Config.Interface.Addresses.V6)
	if v4 == "" || v6 == "" || len(out.Config.Peers) == 0 || strings.TrimSpace(out.Config.Peers[0].PublicKey) == "" {
		return parsedRegistration{}, &Error{Class: ClassBadResponse, Detail: "incomplete registration response"}
	}
	res := parsedRegistration{PeerPublicKey: strings.TrimSpace(out.Config.Peers[0].PublicKey)}
	res.Addresses = append(res.Addresses, withPrefix(v4, "/32"))
	if v6 != "" {
		res.Addresses = append(res.Addresses, withPrefix(v6, "/128"))
	}
	ep := out.Config.Peers[0].Endpoint
	if ep.V4 != "" && len(ep.Ports) > 0 {
		host := strings.TrimSuffix(ep.V4, ":0")
		res.EndpointHint = fmt.Sprintf("%s:%d", host, ep.Ports[0])
	}
	if ttl := strings.TrimSpace(out.Account.TTL); ttl != "" {
		if t, err := time.Parse(time.RFC3339Nano, ttl); err == nil {
			res.ExpiresAt = t.UTC()
		}
	}
	return res, nil
}

func withPrefix(addr, prefix string) string {
	if strings.Contains(addr, "/") {
		return addr
	}
	return addr + prefix
}
