package provision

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
	Host        string   `json:"host"`        // TCP dial host when no explicit DialIPs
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

// DefaultStrategies returns the ordered strategy registry. Direct official
// hosts go first; then fronted SNI/Host against observed edge IPs; then
// alternate HTTPS ports; finally the optional own WARP->VLESS tunnel.
func DefaultStrategies(ownProxyPort int) []Strategy {
	var out []Strategy
	add := func(s Strategy) {
		s.Path = RegistrationPath
		out = append(out, s)
	}
	// 1. Direct official host names (resolved to real public IPs).
	add(Strategy{ID: "direct-api-443", Family: FamilyDirect, Host: primaryHost, Port: 443, SNI: primaryHost, HTTPHost: primaryHost})
	add(Strategy{ID: "alternate-zero-trust-443", Family: FamilyAlternateHost, Host: alternateHost, Port: 443, SNI: alternateHost, HTTPHost: alternateHost})
	// 2. Fronted SNI/Host on 443: HTTP/1.1 + TLS 1.3, valid certificate for cloudflareclient.com.
	for ei, ip := range observedEdges {
		for si, sni := range frontedSNIs {
			for hi, host := range []string{primaryHost, alternateHost} {
				id := "sni-" + sniHostLabel(si)
				if host == alternateHost {
					id += "-zt"
				}
				id += "-edge" + itoa(ei) + "-443"
				add(Strategy{ID: id, Family: FamilySNIHost, Port: 443, DialIPs: []string{ip}, SNI: sni, HTTPHost: host, MinTLS13: true})
				_ = hi
			}
		}
	}
	// 3. Edge IP + alternative HTTPS ports with fronted SNI/Host.
	primarySNI := frontedSNIs[0]
	for pi, port := range edgePorts {
		if port == 443 {
			continue
		}
		for ei, ip := range observedEdges {
			add(Strategy{
				ID: "edge" + itoa(ei) + "-port" + itoa(pi), Family: FamilyEdgeIP,
				Port: port, DialIPs: []string{ip}, SNI: primarySNI, HTTPHost: primaryHost, MinTLS13: true,
			})
		}
	}
	// 4. Own already-working WARP->VLESS mixed proxy. Never used as cold-start
	// fallback to third-party proxies; it is our own local listener.
	if ownProxyPort > 0 {
		add(Strategy{ID: "own-tunnel-api", Family: FamilyOwnTunnel, Host: primaryHost, Port: 443, SNI: primaryHost, HTTPHost: primaryHost, UseOwnProxy: true})
		add(Strategy{ID: "own-tunnel-zero-trust", Family: FamilyOwnTunnel, Host: alternateHost, Port: 443, SNI: alternateHost, HTTPHost: alternateHost, UseOwnProxy: true})
	}
	return out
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
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
