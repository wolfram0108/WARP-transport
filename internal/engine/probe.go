package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

func clashDelay(ctx context.Context, s store.Settings, tag string) (int, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		s.ClashAPIURL()+"/proxies/"+url.PathEscape(tag)+"/delay?timeout=5000&url="+url.QueryEscape(s.ProbeHealthURL), nil)
	if err != nil {
		return 0, false
	}
	client := &http.Client{Timeout: 7 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	var out struct {
		Delay int `json:"delay"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil || out.Delay <= 0 {
		return 0, false
	}
	return out.Delay, true
}

func warpProbeURL(s store.Settings) string {
	u, err := url.Parse(strings.TrimSpace(s.ProbeHealthURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

// warpSlotProbe checks the slot's existing sing-box outbound. Name resolution
// runs through sing-box's tunnel DNS, so a router-local fake-IP resolver cannot
// poison the probe target with a non-routable address.
func warpSlotProbe(ctx context.Context, s store.Settings, slot string) (int, bool) {
	return clashDelay(ctx, s, "dns-warp-"+slot)
}

// lookupDirect resolves a host through the configured upstream instead of the
// router's local resolver, which may be a fake-IP proxy.
func lookupDirect(ctx context.Context, s store.Settings, host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []string{host}, nil
	}
	resolver := net.DefaultResolver
	if s.DNSUpstream != "" {
		port := s.DNSUpstreamPort
		if port == 0 {
			port = 53
		}
		resolver = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: 4 * time.Second}
				return d.DialContext(ctx, "udp", net.JoinHostPort(s.DNSUpstream, strconv.Itoa(port)))
			},
		}
	}
	return resolver.LookupHost(ctx, host)
}

// usableWarpV4 rejects addresses that cannot be a public Cloudflare endpoint,
// including the 198.18.0.0/15 range commonly used for proxy fake-IP answers.
func usableWarpV4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		return false
	}
	return v4.IsGlobalUnicast() && !v4.IsPrivate()
}

func selectorSet(ctx context.Context, s store.Settings, tag string) error {
	body := strings.NewReader(fmt.Sprintf(`{"name":%q}`, tag))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.ClashAPIURL()+"/proxies/auto", body)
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

func speedMetrics(n int64, elapsed time.Duration) (float64, float64) {
	seconds := elapsed.Seconds()
	if seconds <= 0 {
		seconds = 0.001
	}
	bytesPerSec := float64(n) / seconds
	return bytesPerSec, float64(n) * 8 / 1000000 / seconds
}

func measureEndpoint(ctx context.Context, w *WarpFile, endpoint string, v *VLESS, s store.Settings) model.ChannelResult {
	cfg, err := renderRankConfig(w, endpoint, v, s)
	if err != nil {
		return model.ChannelResult{Endpoint: endpoint, Error: "config", Checked: time.Now().UTC().Format(time.RFC3339)}
	}
	return measureWithConfig(ctx, cfg, endpoint, s)
}

func measureLiveEndpoint(ctx context.Context, slot, endpoint string, v *VLESS, s store.Settings) model.ChannelResult {
	cfg, err := renderLiveConfig(v, slot, s)
	if err != nil {
		return model.ChannelResult{Endpoint: endpoint, Error: "config", Checked: time.Now().UTC().Format(time.RFC3339)}
	}
	return measureWithConfig(ctx, cfg, endpoint, s)
}

func measureWithConfig(ctx context.Context, cfg []byte, endpoint string, s store.Settings) (res model.ChannelResult) {
	res.Endpoint = endpoint
	defer func() {
		res.Checked = time.Now().UTC().Format(time.RFC3339)
	}()
	_ = os.MkdirAll(store.RunDir, 0700)
	rankPath := filepath.Join(store.RunDir, "rank.json")
	if err := os.WriteFile(rankPath, cfg, 0600); err != nil {
		res.Error = "config"
		return res
	}
	defer os.Remove(rankPath)
	// Measurement must never starve the main sing-box that carries live traffic.
	cmd := exec.Command(s.SingBoxBin, "run", "-c", rankPath)
	if niceBin, err := exec.LookPath("nice"); err == nil {
		cmd = exec.Command(niceBin, "-n", "19", s.SingBoxBin, "run", "-c", rankPath)
	}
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
	if err := waitTCPPort(ctx, fmt.Sprintf("127.0.0.1:%d", s.MeasurePort), 10*time.Second, done); err != nil {
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "startup"
		}
		return res
	}
	proxyURL, _ := url.Parse(fmt.Sprintf("socks5://127.0.0.1:%d", s.MeasurePort))
	transport := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		TLSHandshakeTimeout: 3 * time.Second,
		DisableKeepAlives:   false,
		ForceAttemptHTTP2:   false,
	}
	client := &http.Client{Transport: transport}
	defer transport.CloseIdleConnections()

	warmCtx, warmCancel := context.WithTimeout(ctx, 6*time.Second)
	warmURL := fmt.Sprintf(s.ProbeSpeedURL, model.SpeedWarmupBytes)
	warmReq, err := http.NewRequestWithContext(warmCtx, http.MethodGet, warmURL, nil)
	if err != nil {
		warmCancel()
		res.Error = "request"
		return res
	}
	var wroteAt, firstByteAt time.Time
	warmReq = warmReq.WithContext(httptrace.WithClientTrace(warmCtx, &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil && wroteAt.IsZero() {
				wroteAt = time.Now()
			}
		},
		GotFirstResponseByte: func() {
			if firstByteAt.IsZero() {
				firstByteAt = time.Now()
			}
		},
	}))
	warmResp, err := client.Do(warmReq)
	if err != nil {
		warmCancel()
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "timeout"
		}
		return res
	}
	if warmResp.StatusCode != http.StatusOK {
		warmResp.Body.Close()
		warmCancel()
		res.Error = "timeout"
		return res
	}
	if !wroteAt.IsZero() && !firstByteAt.IsZero() && firstByteAt.After(wroteAt) {
		res.LatencyMS = int(firstByteAt.Sub(wroteAt).Milliseconds())
		if res.LatencyMS < 1 {
			res.LatencyMS = 1
		}
	}
	nWarm, warmCopyErr := io.Copy(io.Discard, warmResp.Body)
	warmResp.Body.Close()
	warmCancel()
	if warmCopyErr != nil || nWarm < int64(model.SpeedWarmupBytes) {
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "warmup"
		}
		return res
	}

	speedCtx, speedCancel := context.WithTimeout(ctx, 15*time.Second)
	speedURL := fmt.Sprintf(s.ProbeSpeedURL, model.SpeedTestBytes)
	speedReq, err := http.NewRequestWithContext(speedCtx, http.MethodGet, speedURL, nil)
	if err != nil {
		speedCancel()
		res.Error = "request"
		return res
	}
	var speedFirstByte time.Time
	speedReq = speedReq.WithContext(httptrace.WithClientTrace(speedCtx, &httptrace.ClientTrace{
		GotFirstResponseByte: func() {
			if speedFirstByte.IsZero() {
				speedFirstByte = time.Now()
			}
		},
	}))
	speedResp, err := client.Do(speedReq)
	if err != nil {
		speedCancel()
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "speed-timeout"
		}
		return res
	}
	if speedResp.StatusCode != http.StatusOK {
		speedResp.Body.Close()
		speedCancel()
		res.Error = "speed-status"
		return res
	}
	n, copyErr := io.Copy(io.Discard, speedResp.Body)
	bodyDone := time.Now()
	speedResp.Body.Close()
	speedCancel()
	if speedFirstByte.IsZero() {
		speedFirstByte = bodyDone
	}
	elapsed := bodyDone.Sub(speedFirstByte)
	if copyErr != nil {
		if ctx.Err() != nil {
			res.Error = "canceled"
		} else {
			res.Error = "speed-read"
		}
		return res
	}
	if n < int64(model.SpeedTestBytes) {
		res.Error = "speed-short"
		return res
	}
	res.OK = true
	res.SpeedBytes, res.SpeedMbps = speedMetrics(n, elapsed)
	stopped = true
	killProcess(cmd, done)
	return res
}
