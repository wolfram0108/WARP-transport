package engine

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"warp-transport/internal/store"
)

const defaultEndpoints = `188.114.97.250:1701
8.47.69.240:1701
188.114.96.93:1701
162.159.192.67:1701
188.114.97.35:1701
8.39.125.226:1701
188.114.96.109:1701
188.114.97.247:1701
8.47.69.82:1701
162.159.192.40:1701
8.39.125.11:1701
8.39.125.32:1701
8.47.69.11:1701
188.114.96.28:1701
162.159.192.201:1701
`

const defaultConfig = `PROXY_PORT=10810
DNS_LISTEN=127.0.0.53
DNS_PORT=53
CHECK_INTERVAL=3
CHECK_FAIL_THRESHOLD=2
LOG_MAX_BYTES=524288
LOG_KEEP=3
AVAIL_LOG_MAX_BYTES=524288
AVAIL_LOG_KEEP=3
`

const awgI1 = "<r 2><b 0x858000010001000000000669636c6f756403636f6d0000010001c00c000100010000105a00044d583737>"

type cfResponse struct {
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
	_ = os.MkdirAll(store.Dir, 0700)
	if _, err := os.Stat(filepath.Join(store.Dir, "endpoints")); os.IsNotExist(err) {
		_ = os.WriteFile(filepath.Join(store.Dir, "endpoints"), []byte(defaultEndpoints), 0644)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "config")); os.IsNotExist(err) {
		_ = os.WriteFile(filepath.Join(store.Dir, "config"), []byte(defaultConfig), 0644)
	}
}

func registerWarpSession() (WarpSession, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return WarpSession{}, err
	}
	pubB64 := base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
	privB64 := base64.StdEncoding.EncodeToString(priv.Bytes())
	tos := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	body, _ := json.Marshal(map[string]any{
		"install_id": "", "fcm_token": "", "tos": tos, "key": pubB64,
		"type": "Linux", "model": "PC", "locale": "en_US",
	})
	var lastErr error
	for _, ip := range []string{"8.47.69.0", "8.6.112.0"} {
		edge := ip
		dialer := &net.Dialer{Timeout: 8 * time.Second}
		tr := &http.Transport{
			TLSHandshakeTimeout: 8 * time.Second,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, net.JoinHostPort(edge, "443"))
			},
		}
		client := &http.Client{Transport: tr, Timeout: 25 * time.Second}
		req, err := http.NewRequest(http.MethodPost, "https://api.cloudflareclient.com/v0a5641/reg", bytes.NewReader(body))
		if err != nil {
			tr.CloseIdleConnections()
			return WarpSession{}, err
		}
		req.Header.Set("User-Agent", "1.1.1.1/6.38.9-5641 (Android 16.0.0)")
		req.Header.Set("CF-Client-Version", "a-6.38.9-5641")
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			tr.CloseIdleConnections()
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		tr.CloseIdleConnections()
		if readErr != nil || resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("cloudflare reg: %s", resp.Status)
			continue
		}
		var out cfResponse
		if json.Unmarshal(raw, &out) != nil {
			lastErr = fmt.Errorf("cloudflare reg: bad response")
			continue
		}
		v4 := out.Config.Interface.Addresses.V4
		v6 := out.Config.Interface.Addresses.V6
		if v4 == "" || v6 == "" || len(out.Config.Peers) == 0 || out.Config.Peers[0].PublicKey == "" {
			lastErr = fmt.Errorf("cloudflare reg: incomplete response")
			continue
		}
		return WarpSession{
			PrivateKey: privB64, PeerPublicKey: out.Config.Peers[0].PublicKey,
			Address: []string{v4 + "/32", v6 + "/128"},
		}, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("cloudflare reg: no reachable edge")
	}
	return WarpSession{}, lastErr
}

func ensureWarpProfiles() error {
	path := filepath.Join(store.Dir, "warp.json")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	log.Printf("warp.json отсутствует: регистрируем WARP-профили a, b, probe")
	sessions := map[string]WarpSession{}
	type registration struct {
		name string
		s    WarpSession
		err  error
	}
	names := []string{"a", "b", "probe"}
	results := make(chan registration, len(names))
	for _, name := range names {
		go func(name string) {
			s, err := registerWarpSession()
			results <- registration{name: name, s: s, err: err}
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
		return firstErr
	}
	i1 := ""
	if _, err := exec.LookPath("awg"); err == nil {
		i1 = awgI1
	}
	w := map[string]any{
		"mtu": 1280,
		"amnezia": map[string]any{
			"jc": 6, "jmin": 10, "jmax": 50,
			"h1": 1, "h2": 2, "h3": 3, "h4": 4, "i1": i1,
		},
		"sessions": sessions,
	}
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0600)
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	log.Printf("WARP-профили сохранены в %s (0600)", path)
	return nil
}
