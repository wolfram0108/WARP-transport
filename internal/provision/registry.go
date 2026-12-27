package provision

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// RegistryVersion identifies the built-in strategy registry. The concrete set
// and order of access strategies are research data: they are verified on VM
// and client1/client2, and this registry is the single place to update them.
const RegistryVersion = 1

// Strategy families (allowed classes of reaching official Cloudflare control-plane).
const (
	FamilyDirect        = "direct"
	FamilySNIHost       = "sni-host"
	FamilyAlternateHost = "alternate-host"
	FamilyEdgeIP        = "edge-ip"
	FamilyOwnTunnel     = "own-tunnel"
)

// Strategy describes one way to reach the Cloudflare registration endpoint.
type Strategy struct {
	ID          string   `json:"id"`
	Family      string   `json:"family"`
	Host        string   `json:"host"` // TCP dial host when no explicit DialIPs
	Port        int      `json:"port"`
	DialIPs     []string `json:"dial_ips,omitempty"`
	SNI         string   `json:"sni"`
	HTTPHost    string   `json:"http_host"`
	Path        string   `json:"path"`
	MinTLS13    bool     `json:"min_tls13,omitempty"`
	UseOwnProxy bool     `json:"use_own_proxy,omitempty"`
}

// RegistrationPath is the API path from the researched protocol profile.
const RegistrationPath = "/v0a5641/reg"

// Alternate hosts and edge addresses from the 2026-12-27 research facts in
// PROVISIONING.md. They are data, not behavior hidden in code.
var (
	primaryHost   = "api.cloudflareclient.com"
	alternateHost = "zero-trust-client.cloudflareclient.com"
	frontedSNIs   = []string{"www.cloudflareclient.com", "cloudflareclient.com"}
	observedEdges = []string{"162.159.143.174", "172.66.3.170", "8.47.69.0", "8.6.112.0"}
	edgePorts     = []int{443, 8443, 2053, 2083, 2087, 2096}
)

type controlPlane struct {
	host string
	path string
	port int
}

// DefaultStrategies returns the ordered strategy registry for the built-in
// official control-plane URLs.
func DefaultStrategies(ownProxyPort int) []Strategy {
	return StrategiesForControlPlane([]string{
		"https://" + primaryHost + RegistrationPath,
		"https://" + alternateHost + RegistrationPath,
	}, ownProxyPort)
}

// StrategiesForControlPlane builds the ordered registry from the configured
// registration URLs: each URL is tried directly first, then fronted SNI/Host
// edge variants, alternate HTTPS ports, and finally the optional own
// WARP->VLESS tunnel. An empty list falls back to the official defaults.
func StrategiesForControlPlane(urls []string, ownProxyPort int) []Strategy {
	cps := parseControlPlane(urls)
	var out []Strategy
	add := func(s Strategy) {
		if s.Path == "" {
			s.Path = RegistrationPath
		}
		out = append(out, s)
	}
	authority := func(cp controlPlane) string {
		if cp.port == 443 {
			return cp.host
		}
		return net.JoinHostPort(cp.host, strconv.Itoa(cp.port))
	}
	// 1. Direct official control-plane URLs from settings, in configured order.
	for i, cp := range cps {
		add(Strategy{
			ID: directStrategyID(cp, i), Family: FamilyDirect, Host: cp.host, Port: cp.port,
			SNI: cp.host, HTTPHost: authority(cp), Path: cp.path,
		})
	}
	// 2. Fronted SNI/Host on 443: HTTP/1.1 + TLS 1.3, valid certificate.
	for _, cp := range cps {
		for ei, ip := range observedEdges {
			for si, sni := range frontedSNIs {
				id := "sni-" + sniHostLabel(si) + hostIDSuffix(cp.host) + "-edge" + itoa(ei) + "-443"
				add(Strategy{
					ID: id, Family: FamilySNIHost, Port: 443, DialIPs: []string{ip},
					SNI: sni, HTTPHost: cp.host, Path: cp.path, MinTLS13: true,
				})
			}
		}
	}
	// 3. Edge IP + alternative HTTPS ports for the first configured host.
	first := cps[0]
	primarySNI := frontedSNIs[0]
	for pi, port := range edgePorts {
		if port == 443 {
			continue
		}
		for ei, ip := range observedEdges {
			id := "edge" + itoa(ei) + "-port" + itoa(pi)
			if first.host != primaryHost {
				id += hostIDSuffix(first.host)
			}
			add(Strategy{
				ID: id, Family: FamilyEdgeIP, Port: port, DialIPs: []string{ip},
				SNI: primarySNI, HTTPHost: first.host, Path: first.path, MinTLS13: true,
			})
		}
	}
	// 4. Own already-working WARP->VLESS mixed proxy. Never used as cold-start
	// fallback to third-party proxies; it is our own local listener.
	if ownProxyPort > 0 {
		for i, cp := range cps {
			id := "own-tunnel-" + strconv.Itoa(i)
			dupHost := false
			for j, other := range cps {
				if j != i && other.host == cp.host {
					dupHost = true
				}
			}
			switch cp.host {
			case primaryHost:
				id = "own-tunnel-api"
			case alternateHost:
				id = "own-tunnel-zero-trust"
			}
			if dupHost {
				id += "-" + strconv.Itoa(i)
			}
			add(Strategy{
				ID: id, Family: FamilyOwnTunnel, Host: cp.host, Port: cp.port,
				SNI: cp.host, HTTPHost: authority(cp), Path: cp.path, UseOwnProxy: true,
			})
		}
	}
	return out
}

func parseControlPlane(urls []string) []controlPlane {
	var out []controlPlane
	seen := map[string]bool{}
	for _, raw := range urls {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			continue
		}
		port := 443
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 || n > 65535 {
				continue
			}
			port = n
		}
		path := u.Path
		if path == "" {
			path = RegistrationPath
		}
		key := u.Hostname() + "|" + strconv.Itoa(port) + "|" + path
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, controlPlane{host: u.Hostname(), path: path, port: port})
	}
	if len(out) == 0 {
		out = []controlPlane{
			{host: primaryHost, path: RegistrationPath, port: 443},
			{host: alternateHost, path: RegistrationPath, port: 443},
		}
	}
	return out
}

func directStrategyID(cp controlPlane, index int) string {
	switch {
	case cp.host == primaryHost && cp.port == 443 && cp.path == RegistrationPath:
		return "direct-api-443"
	case cp.host == alternateHost && cp.port == 443 && cp.path == RegistrationPath:
		return "alternate-zero-trust-443"
	}
	return "direct-" + sanitizeHost(cp.host) + "-" + strconv.Itoa(cp.port) + "-" + strconv.Itoa(index)
}

func hostIDSuffix(host string) string {
	switch host {
	case primaryHost:
		return ""
	case alternateHost:
		return "-zt"
	}
	return "-" + sanitizeHost(host)
}

func sanitizeHost(host string) string {
	return strings.NewReplacer(".", "-", ":", "-").Replace(host)
}

func sniHostLabel(i int) string {
	if i == 0 {
		return "www"
	}
	return "apex"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
