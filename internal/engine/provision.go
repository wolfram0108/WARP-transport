package engine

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
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"warp-transport/internal/store"
)

func provisionRetryInterval(s store.Settings) time.Duration {
	seconds := s.ProvisionRetrySeconds
	if seconds <= 0 {
		seconds = store.DefaultSettings().ProvisionRetrySeconds
	}
	return time.Duration(seconds) * time.Second
}

type cfResponse struct {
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
		} `json:"peers"`
	} `json:"config"`
}

func ensureBaseFiles() {
	if err := os.MkdirAll(store.Dir, 0700); err != nil {
		log.Printf("каталог %s: %v", store.Dir, err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "config")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(store.Dir, "config"), []byte(store.DefaultsConfig()), 0644); err != nil {
			log.Printf("конфигурация по умолчанию: %v", err)
		}
	}
}

func newWarpRegistrationClientFor(proxyPort int) *http.Client {
	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          make(map[string]func(string, *tls.Conn) http.RoundTripper),
		IdleConnTimeout:       30 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	if proxyPort > 0 {
		transport.Proxy = http.ProxyURL(&url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", proxyPort)})
	}
	return &http.Client{Transport: transport, Timeout: 25 * time.Second}
}

func newWarpRegistrationClient() *http.Client { return newWarpRegistrationClientFor(0) }

func registerWarpSessionWith(client *http.Client, endpoint string, opts ...store.Settings) (WarpSession, error) {
	s := store.DefaultSettings()
	if len(opts) > 0 {
		s = opts[0]
	}
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return WarpSession{}, err
	}
	pubB64 := base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
	privB64 := base64.StdEncoding.EncodeToString(priv.Bytes())
	issuedAt := time.Now().UTC()
	tos := issuedAt.Format("2006-01-02T15:04:05.000Z")
	body, _ := json.Marshal(map[string]any{
		"install_id": "", "fcm_token": "", "tos": tos, "key": pubB64,
		"type": "Linux", "model": "PC", "locale": "en_US",
	})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return WarpSession{}, err
	}
	req.Header.Set("User-Agent", s.CFUserAgent)
	req.Header.Set("CF-Client-Version", s.CFClientVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return WarpSession{}, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if readErr != nil {
		return WarpSession{}, readErr
	}
	if resp.StatusCode != http.StatusOK {
		return WarpSession{}, fmt.Errorf("cloudflare reg: %s", resp.Status)
	}
	var out cfResponse
	if json.Unmarshal(raw, &out) != nil {
		return WarpSession{}, fmt.Errorf("cloudflare reg: bad response")
	}
	v4 := out.Config.Interface.Addresses.V4
	v6 := out.Config.Interface.Addresses.V6
	if v4 == "" || v6 == "" || len(out.Config.Peers) == 0 || out.Config.Peers[0].PublicKey == "" {
		return WarpSession{}, fmt.Errorf("cloudflare reg: incomplete response")
	}
	return WarpSession{
		PrivateKey: privB64, PeerPublicKey: out.Config.Peers[0].PublicKey,
		Address:   []string{v4 + "/32", v6 + "/128"},
		IssuedAt:  issuedAt.Format(time.RFC3339),
		ExpiresAt: out.Account.TTL,
	}, nil
}

func registerWarpSession(endpoints []string, proxyPort int, opts ...store.Settings) (WarpSession, error) {
	s := store.DefaultSettings()
	if len(opts) > 0 {
		s = opts[0]
	}
	client := newWarpRegistrationClientFor(proxyPort)
	defer client.CloseIdleConnections()
	var lastErr error
	for _, endpoint := range endpoints {
		session, err := registerWarpSessionWith(client, endpoint, s)
		if err == nil {
			return session, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("не задано ни одного endpoint регистрации")
	}
	return WarpSession{}, fmt.Errorf("нет доступного control-plane endpoint: %w", lastErr)
}

func warpProfilesReady(w *WarpFile) bool {
	if w == nil {
		return false
	}
	for _, name := range []string{"a", "b", "probe"} {
		s, ok := w.Sessions[name]
		if !ok || s.PrivateKey == "" || s.PeerPublicKey == "" || len(s.Address) == 0 {
			return false
		}
	}
	return true
}

func discoverWarpEndpoints(s store.Settings) []string {
	host := strings.TrimSpace(s.WarpEndpointHost)
	if host == "" {
		return nil
	}
	ports := strings.Fields(s.WarpEndpointPorts)
	if len(ports) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err := lookupPublicHost(ctx, s, host)
	if err != nil {
		log.Printf("WARP endpoint discovery %s: %v", host, err)
		return nil
	}
	var out []string
	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if !usableWarpV4(ip) {
			continue
		}
		ipStr := ip.To4().String()
		for _, port := range ports {
			out = append(out, net.JoinHostPort(ipStr, port))
		}
	}
	return out
}

func mergeEndpoints(base, extra []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{base, extra} {
		for _, endpoint := range list {
			endpoint = strings.TrimSpace(endpoint)
			if endpoint == "" || seen[endpoint] {
				continue
			}
			seen[endpoint] = true
			out = append(out, endpoint)
		}
	}
	return out
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func registerWarpProfiles(s store.Settings, proxyPort int) (map[string]WarpSession, error) {
	sessions := map[string]WarpSession{}
	type registration struct {
		name string
		s    WarpSession
		err  error
	}
	names := []string{"a", "b", "probe"}
	results := make(chan registration, len(names))
	attempts := s.ProvisionAttempts
	if attempts <= 0 {
		attempts = store.DefaultSettings().ProvisionAttempts
	}
	for _, name := range names {
		go func(name string) {
			var session WarpSession
			var err error
			for attempt := 1; attempt <= attempts; attempt++ {
				session, err = registerWarpSession(s.ProvisionURLs, proxyPort, s)
				if err == nil || isTimeoutError(err) {
					break
				}
			}
			results <- registration{name: name, s: session, err: err}
		}(name)
	}
	var firstErr error
	for range names {
		r := <-results
		if r.err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("профиль %s: %w", r.name, r.err)
			}
			continue
		}
		sessions[r.name] = r.s
		log.Printf("WARP-профиль %s зарегистрирован", r.name)
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return sessions, nil
}

func saveWarpProfiles(s store.Settings, sessions map[string]WarpSession) (*WarpFile, error) {
	path := filepath.Join(store.Dir, "warp.json")
	amnezia := map[string]any{
		"jc": s.AmneziaJC, "jmin": s.AmneziaJmin, "jmax": s.AmneziaJmax,
		"h1": s.AmneziaH1, "h2": s.AmneziaH2, "h3": s.AmneziaH3, "h4": s.AmneziaH4,
	}
	if s.AmneziaI1 != "" {
		amnezia["i1"] = s.AmneziaI1
	}
	w := map[string]any{
		"mtu":       s.MTU,
		"amnezia":   amnezia,
		"sessions":  sessions,
		"issued_at": time.Now().UTC().Format(time.RFC3339),
	}
	var expires time.Time
	for _, session := range sessions {
		if t, err := time.Parse(time.RFC3339Nano, session.ExpiresAt); err == nil && (expires.IsZero() || t.Before(expires)) {
			expires = t
		}
	}
	if !expires.IsZero() {
		w["expires_at"] = expires.UTC().Format(time.RFC3339)
	}
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return nil, err
	}
	_ = os.Chmod(tmp, 0600)
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	log.Printf("WARP-профили сохранены в %s (0600)", path)
	return LoadWarpFile()
}

func writeWarpFile(w *WarpFile) error {
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(store.Dir, "warp.json.rollback")
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(store.Dir, "warp.json"))
}

func ensureWarpProfiles(s store.Settings) error {
	path := filepath.Join(store.Dir, "warp.json")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	log.Printf("warp.json отсутствует: регистрируем WARP-профили a, b, probe")
	sessions, err := registerWarpProfiles(s, 0)
	if err != nil {
		return err
	}
	_, err = saveWarpProfiles(s, sessions)
	return err
}
