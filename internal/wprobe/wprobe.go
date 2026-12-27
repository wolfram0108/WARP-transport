// Package wprobe performs a direct W (WARP exit) probe: a plain HTTP request
// through a marked socket, with the target resolved to a real public IP
// beforehand. It never uses VLESS, the engine, Clash URLTest or DNS through
// the slot being probed. Any valid HTTP response proves data passes.
package wprobe

import (
	"context"
	"crypto/tls"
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

// Check probes rawURL through the socket marked with mark.
func Check(ctx context.Context, mark uint32, rawURL string, timeout, dialTimeout time.Duration) Result {
	const targetID = "health"
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return Result{Reason: "bad_target", TargetID: targetID}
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
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	if dialTimeout <= 0 {
		dialTimeout = 4 * time.Second
	}
	rctx, cancel := context.WithTimeout(ctx, timeout)
	ips, err := netresolve.New(dialTimeout).LookupIPv4(rctx, host)
	cancel()
	if err != nil || len(ips) == 0 {
		if ctx.Err() != nil {
			return Result{Reason: "canceled", TargetID: targetID}
		}
		return Result{Reason: "dns_error", TargetID: targetID}
	}
	lastReason := "dial_error"
	for _, ip := range ips {
		if ctx.Err() != nil {
			return Result{Reason: "canceled", TargetID: targetID}
		}
		res := tryIP(ctx, mark, u, host, ip, port, timeout, dialTimeout)
		if res.OK {
			res.TargetID = targetID
			return res
		}
		lastReason = res.Reason
	}
	return Result{Reason: lastReason, TargetID: targetID}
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
