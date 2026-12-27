// Package wprobe performs a direct W (WARP exit) probe: a plain HTTP request
// through a marked socket, with the target resolved to a real public IP
// beforehand. It never uses VLESS, the engine, Clash URLTest or DNS through
// the slot being probed. Any valid HTTP response proves data passes.
package wprobe

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"warp-transport/internal/netresolve"
)

// Result of one W probe.
type Result struct {
	OK         bool
	LatencyMS  int
	HTTPStatus int
	Reason     string
	TargetID   string
}

// Check probes one rawURL through the socket marked with mark.
func Check(ctx context.Context, mark uint32, rawURL string, timeout, dialTimeout time.Duration) Result {
	return CheckTargets(ctx, mark, []string{rawURL}, timeout, dialTimeout)
}

// CheckTargets tries the configured target registry. A parse/DNS failure of a
// target is not an endpoint failure: the next target/source is tried first,
// and only when no target can be resolved at all does it report
// "target_unavailable" without blaming the endpoint. Once a target resolves
// to real public IPs, an HTTP failure through the marked socket is an
// endpoint-path failure (timeout/http_error/dial_error).
func CheckTargets(ctx context.Context, mark uint32, rawURLs []string, timeout, dialTimeout time.Duration) Result {
	if len(rawURLs) == 0 {
		return Result{Reason: "target_unavailable", TargetID: "none"}
	}
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	if dialTimeout <= 0 {
		dialTimeout = 4 * time.Second
	}
	for idx, raw := range rawURLs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		host := u.Hostname()
		port := u.Port()
		if port == "" {
			if u.Scheme == "https" {
				port = "443"
			} else {
				port = "80"
			}
		}
		rctx, cancel := context.WithTimeout(ctx, timeout)
		ips, err := netresolve.New(dialTimeout).LookupIPv4(rctx, host)
		cancel()
		if err != nil || len(ips) == 0 {
			if ctx.Err() != nil {
				return Result{Reason: "canceled", TargetID: "none"}
			}
			continue
		}
		targetID := fmt.Sprintf("target-%d", idx)
		for _, ip := range ips {
			if ctx.Err() != nil {
				return Result{Reason: "canceled", TargetID: targetID}
			}
			res := tryIP(ctx, mark, u, host, ip, port, timeout, dialTimeout)
			if res.OK {
				res.TargetID = targetID
				return res
			}
			if res.Reason == "timeout" || res.Reason == "http_error" || res.Reason == "dial_error" {
				res.TargetID = targetID
				return res
			}
		}
	}
	return Result{Reason: "target_unavailable", TargetID: "none"}
}

func tryIP(ctx context.Context, mark uint32, u *url.URL, host, ip, port string, timeout, dialTimeout time.Duration) Result {
	addr := net.JoinHostPort(ip, port)
	target := *u
	target.Host = net.JoinHostPort(host, port)
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dialer := markedDialer(mark, dialTimeout)
	transport := &http.Transport{
		DisableKeepAlives:   true,
		ForceAttemptHTTP2:   false,
		TLSHandshakeTimeout: timeout,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
	}
	if u.Scheme == "https" {
		transport.TLSClientConfig = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: timeout}
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Result{Reason: "bad_target"}
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := int(time.Since(start).Milliseconds())
	if err != nil {
		if ctx.Err() != nil {
			return Result{Reason: "canceled"}
		}
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return Result{Reason: "timeout"}
		}
		if cctx.Err() != nil {
			return Result{Reason: "timeout"}
		}
		return Result{Reason: "http_error"}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if latency < 1 {
		latency = 1
	}
	return Result{OK: true, LatencyMS: latency, HTTPStatus: resp.StatusCode, Reason: "ok"}
}
