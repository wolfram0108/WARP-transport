package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

const clashAPI = "http://127.0.0.1:19090"

func clashDelay(ctx context.Context, tag string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, clashAPI+"/proxies/"+url.PathEscape(tag)+"/delay?timeout=5000&url=http%3A%2F%2Fcp.cloudflare.com%2Fgenerate_204", nil)
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 7 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var out struct {
		Delay int `json:"delay"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil {
		return false
	}
	return out.Delay > 0
}

func selectorSet(ctx context.Context, tag string) error {
	body := strings.NewReader(fmt.Sprintf(`{"name":%q}`, tag))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, clashAPI+"/proxies/auto", body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("clash api: %s", resp.Status)
	}
	return nil
}

func waitTCPPort(ctx context.Context, addr string, limit time.Duration, done <-chan error) error {
	deadline := time.Now().Add(limit)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-done:
			if err != nil {
				return err
			}
			return fmt.Errorf("процесс завершился до открытия порта")
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("порт %s не открылся", addr)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func killProcess(cmd *exec.Cmd, done <-chan error) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func measureEndpoint(ctx context.Context, w *WarpFile, endpoint string, v *VLESS) model.ChannelResult {
	res := model.ChannelResult{Endpoint: endpoint, Checked: time.Now().UTC().Format(time.RFC3339)}
	cfg, err := renderRankConfig(w, endpoint, v)
	if err != nil {
		res.Error = "config"
		return res
	}
	_ = os.MkdirAll(store.RunDir, 0700)
	rankPath := filepath.Join(store.RunDir, "rank.json")
	if err := os.WriteFile(rankPath, cfg, 0600); err != nil {
		res.Error = "config"
		return res
	}
	defer os.Remove(rankPath)
	cmd := exec.Command("/usr/bin/sing-box", "run", "-c", rankPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		res.Error = "start"
		return res
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := false
	defer func() {
		if !stopped {
			killProcess(cmd, done)
		}
	}()
	if err := waitTCPPort(ctx, "127.0.0.1:18083", 10*time.Second, done); err != nil {
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "startup"
		}
		return res
	}
	proxyURL, _ := url.Parse("socks5://127.0.0.1:18083")
	transport := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		TLSHandshakeTimeout: 3 * time.Second,
		DisableKeepAlives:   true,
	}
	client := &http.Client{Transport: transport}
	defer transport.CloseIdleConnections()

	// Latency: small trace request through the temporary WARP probe.
	latOK := false
	for attempt := 0; attempt < 2; attempt++ {
		reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://1.1.1.1/cdn-cgi/trace", nil)
		start := time.Now()
		resp, err := client.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				res.LatencyMS = int(time.Since(start).Milliseconds())
				latOK = true
				cancel()
				break
			}
		}
		cancel()
		select {
		case <-ctx.Done():
			res.Error = "canceled"
			return res
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !latOK {
		res.Error = "timeout"
		return res
	}

	// Warm-up, then steady-state 8 MiB download measured in Mbps.
	warmCtx, warmCancel := context.WithTimeout(ctx, 8*time.Second)
	warmReq, _ := http.NewRequestWithContext(warmCtx, http.MethodGet, "https://speed.cloudflare.com/__down?bytes=262144", nil)
	if warmResp, err := client.Do(warmReq); err == nil {
		_, _ = io.Copy(io.Discard, warmResp.Body)
		warmResp.Body.Close()
	}
	warmCancel()

	speedCtx, speedCancel := context.WithTimeout(ctx, 25*time.Second)
	defer speedCancel()
	speedReq, _ := http.NewRequestWithContext(speedCtx, http.MethodGet, "https://speed.cloudflare.com/__down?bytes=8388608", nil)
	start := time.Now()
	speedResp, err := client.Do(speedReq)
	if err != nil {
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "speed-timeout"
		}
		return res
	}
	n, copyErr := io.Copy(io.Discard, speedResp.Body)
	speedResp.Body.Close()
	elapsed := time.Since(start).Seconds()
	if speedResp.StatusCode != 200 || copyErr != nil || n < 4000000 {
		if copyErr != nil && ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "speed-short"
		}
		return res
	}
	if elapsed <= 0 {
		elapsed = 0.001
	}
	res.OK = true
	res.SpeedBytes = float64(n) / elapsed
	res.SpeedMbps = float64(n) * 8 / 1000000 / elapsed
	stopped = true
	killProcess(cmd, done)
	return res
}
