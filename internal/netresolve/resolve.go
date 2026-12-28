// Package netresolve obtains real public IPv4 addresses for host names without
// relying on fake-IP DNS: system resolver, public UDP DNS, then DoH.
package netresolve

import (
	"context"
	"crypto/tls"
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
	dohEndpoints     = []dohEndpoint{
		{URL: "https://1.1.1.1/dns-query"},
		// Bootstrap IPs observed on VM142 answering DoH for cloudflare-dns.com;
		// they keep DoH-by-name usable when DNS cannot resolve its own host.
		{URL: "https://cloudflare-dns.com/dns-query", BootstrapIPs: []string{"162.159.138.105", "162.159.137.105"}},
	}
)

type dohEndpoint struct {
	URL          string
	BootstrapIPs []string
}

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
		ips, err := r.lookupDoHEndpoint(ctx, ep, host)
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
	return r.lookupDoHEndpoint(ctx, dohEndpoint{URL: endpoint}, host)
}

func (r *Resolver) lookupDoHEndpoint(ctx context.Context, ep dohEndpoint, host string) ([]string, error) {
	dctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(dctx, http.MethodGet, ep.URL+"?name="+host+"&type=A", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")
	tr := &http.Transport{
		ForceAttemptHTTP2:   false,
		TLSHandshakeTimeout: r.Timeout,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext:         dohDialContext(ep, r.Timeout),
	}
	client := &http.Client{Timeout: r.Timeout, Transport: tr}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH %s: HTTP %d", ep.URL, resp.StatusCode)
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

// dohDialContext dials bootstrap IPs first while keeping the URL host for TLS
// SNI and certificate verification; falls back to normal dialing if needed.
func dohDialContext(ep dohEndpoint, timeout time.Duration) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if len(ep.BootstrapIPs) == 0 {
		return (&net.Dialer{Timeout: timeout}).DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			port = "443"
		}
		d := &net.Dialer{Timeout: timeout}
		var last error
		for _, ip := range ep.BootstrapIPs {
			c, derr := d.DialContext(ctx, network, net.JoinHostPort(ip, port))
			if derr == nil {
				return c, nil
			}
			last = derr
		}
		if c, derr := d.DialContext(ctx, network, addr); derr == nil {
			return c, nil
		}
		if last != nil {
			return nil, last
		}
		return nil, errors.New("no DoH bootstrap addresses")
	}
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
