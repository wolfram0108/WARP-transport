// Package netresolve obtains real public IPv4 addresses for host names without
// relying on fake-IP DNS: system resolver, public UDP DNS, then DoH.
package netresolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// DNS/DoH sources from PROVISIONING.md research facts.
var (
	publicDNSServers = []string{"77.88.8.8:53", "1.1.1.1:53", "8.8.8.8:53"}
	dohEndpoints     = []string{"https://1.1.1.1/dns-query", "https://cloudflare-dns.com/dns-query"}
)

// Resolver finds public IPv4 addresses through multiple sources.
type Resolver struct {
	Timeout time.Duration
}

func New(timeout time.Duration) *Resolver {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Resolver{Timeout: timeout}
}

// LookupIPv4 returns public IPv4 addresses for host.
func (r *Resolver) LookupIPv4(ctx context.Context, host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil && UsablePublicIPv4(ip4) {
			return []string{ip4.String()}, nil
		}
		return nil, fmt.Errorf("address %s is not a public IPv4", host)
	}
	var lastErr error
	sctx, cancel := context.WithTimeout(ctx, r.Timeout)
	addrs, err := net.DefaultResolver.LookupIPAddr(sctx, host)
	cancel()
	if err == nil {
		if got := filterPublic(addrs); len(got) > 0 {
			return got, nil
		}
		lastErr = fmt.Errorf("system resolver returned no public IPv4")
	} else {
		lastErr = err
	}
	for _, server := range publicDNSServers {
		sctx, cancel := context.WithTimeout(ctx, r.Timeout)
		serverAddr := server
		res := &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: r.Timeout}
				return d.DialContext(ctx, network, serverAddr)
			},
		}
		ips, err := res.LookupIPAddr(sctx, host)
		cancel()
		if err == nil {
			if got := filterPublic(ips); len(got) > 0 {
				return got, nil
			}
		} else {
			lastErr = err
		}
	}
	for _, ep := range dohEndpoints {
		ips, err := r.lookupDoH(ctx, ep, host)
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no public IPv4 addresses")
	}
	return nil, lastErr
}

func (r *Resolver) lookupDoH(ctx context.Context, endpoint, host string) ([]string, error) {
	dctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(dctx, http.MethodGet, endpoint+"?name="+host+"&type=A", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")
	client := &http.Client{Timeout: r.Timeout, Transport: &http.Transport{
		ForceAttemptHTTP2:   false,
		TLSHandshakeTimeout: r.Timeout,
		DialContext:         (&net.Dialer{Timeout: r.Timeout}).DialContext,
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH %s: HTTP %d", endpoint, resp.StatusCode)
	}
	var out struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	var ips []string
	for _, a := range out.Answer {
		if a.Type != 1 {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(a.Data))
		if ip != nil && ip.To4() != nil && UsablePublicIPv4(ip.To4()) {
			ips = appendUnique(ips, ip.To4().String())
		}
	}
	return ips, nil
}

func filterPublic(addrs []net.IPAddr) []string {
	var out []string
	for _, a := range addrs {
		if a.IP == nil {
			continue
		}
		ip4 := a.IP.To4()
		if ip4 == nil || !UsablePublicIPv4(ip4) {
			continue
		}
		out = appendUnique(out, ip4.String())
	}
	return out
}

// UsablePublicIPv4 rejects fake-IP, private and reserved addresses.
func UsablePublicIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
		return false
	}
	return v4.IsGlobalUnicast() && !v4.IsPrivate()
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
