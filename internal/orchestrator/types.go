package orchestrator

import (
	"time"

	"warp-transport/internal/settings"
)

// Frontend contract types (JSON shape preserved from the previous backend).

type TransportInfo struct {
	State     string `json:"state"`
	Checked   string `json:"checked"`
	Message   string `json:"message,omitempty"`
	Enabled   bool   `json:"enabled"`
	Autostart bool   `json:"autostart"`
}

type ChannelInfo struct {
	Slot          string   `json:"slot"`
	Endpoint      string   `json:"endpoint"`
	State         string   `json:"state"`
	LatencyMS     *int     `json:"latency_ms,omitempty"`
	SpeedMbps     *float64 `json:"speed_mbps,omitempty"`
	Checked       string   `json:"checked,omitempty"`
	UptimeSeconds *int64   `json:"uptime_seconds,omitempty"`
	IssuedAt      string   `json:"issued_at,omitempty"`
	ExpiresAt     string   `json:"expires_at,omitempty"`
	RefreshAt     string   `json:"refresh_at,omitempty"`
	RefreshPath   string   `json:"refresh_path,omitempty"`
	RefreshError  string   `json:"refresh_error,omitempty"`
}

type SearchProgress struct {
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Endpoint  string `json:"endpoint,omitempty"`
	Note      string `json:"note,omitempty"`
	Error     string `json:"error,omitempty"`
	Candidate string `json:"candidate,omitempty"`
}

type WarpInfo struct {
	Primary    *ChannelInfo    `json:"primary"`
	Reserve    *ChannelInfo    `json:"reserve"`
	Searching  bool            `json:"searching"`
	Search     *SearchProgress `json:"search,omitempty"`
	CanRestore bool            `json:"can_restore"`
}

type VlessInfo struct {
	ID       string `json:"id"`
	Protocol string `json:"protocol,omitempty"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Flow     string `json:"flow"`
	Security string `json:"security"`
	Insecure bool   `json:"insecure"`
	Primary  bool   `json:"primary"`
	Active   bool   `json:"active"`
	Healthy  bool   `json:"healthy"`
}

type ConnectionInfo struct {
	ProxyType    string `json:"proxy_type"`
	ProxyURL     string `json:"proxy_url"`
	ProxyAddress string `json:"proxy_address"`
	DNSType      string `json:"dns_type"`
	DNSAddress   string `json:"dns_address"`
	DNSPort      int    `json:"dns_port"`
	Raw          string `json:"raw"`
}

type ProvisionInfo struct {
	State        string `json:"state"`
	Message      string `json:"message,omitempty"`
	IssuedAt     string `json:"issued_at,omitempty"`
	ExpiresAt    string `json:"expires_at,omitempty"`
	RefreshAt    string `json:"refresh_at,omitempty"`
	RefreshPath  string `json:"refresh_path,omitempty"`
	RefreshError string `json:"refresh_error,omitempty"`
}

type Snapshot struct {
	Version      string         `json:"version"`
	Transport    TransportInfo  `json:"transport"`
	Provisioning ProvisionInfo  `json:"provisioning"`
	Warp         WarpInfo       `json:"warp"`
	Vless        []VlessInfo    `json:"vless"`
	Connection   ConnectionInfo `json:"connection"`
	HistoryRev   uint64         `json:"history_rev"`
	Watchdog     struct{}       `json:"watchdog"`
	SelfCheck    struct{}       `json:"selfcheck"`
}

// SettingsPayload is the public frontend contract for the Settings screen.
type SettingsPayload struct {
	ProxyPort             int      `json:"PROXY_PORT"`
	DNSListen             string   `json:"DNS_LISTEN"`
	DNSListenPort         int      `json:"DNS_PORT"`
	MTU                   int      `json:"MTU"`
	CheckInterval         int      `json:"CHECK_INTERVAL"`
	FailThreshold         int      `json:"CHECK_FAIL_THRESHOLD"`
	ProvisionRetrySeconds int      `json:"PROVISION_RETRY_SECONDS"`
	ProvisionAttempts     int      `json:"PROVISION_ATTEMPTS"`
	WarpEndpointHost      string   `json:"WARP_ENDPOINT_HOST"`
	WarpEndpointPorts     string   `json:"WARP_ENDPOINT_PORTS"`
	ProbeHealthURL        string   `json:"PROBE_HEALTH_URL"`
	ProbeSpeedURL         string   `json:"PROBE_SPEED_URL"`
	LogMaxBytes           int64    `json:"LOG_MAX_BYTES"`
	LogKeep               int      `json:"LOG_KEEP"`
	AvailabilityMaxBytes  int64    `json:"AVAIL_LOG_MAX_BYTES"`
	AvailabilityKeep      int      `json:"AVAIL_LOG_KEEP"`
	AmneziaJC             int      `json:"AMNEZIA_JC"`
	AmneziaJmin           int      `json:"AMNEZIA_JMIN"`
	AmneziaJmax           int      `json:"AMNEZIA_JMAX"`
	AmneziaH1             int      `json:"AMNEZIA_H1"`
	AmneziaH2             int      `json:"AMNEZIA_H2"`
	AmneziaH3             int      `json:"AMNEZIA_H3"`
	AmneziaH4             int      `json:"AMNEZIA_H4"`
	AmneziaI1             string   `json:"AMNEZIA_I1"`
	ControlPlane          []string `json:"control_plane"`
}

func payloadFromSettings(s settings.Settings) SettingsPayload {
	return SettingsPayload{
		ProxyPort: s.ProxyPort, DNSListen: s.DNSListen, DNSListenPort: s.DNSListenPort,
		MTU: s.MTU, CheckInterval: s.CheckIntervalSeconds, FailThreshold: s.FailThreshold,
		ProvisionRetrySeconds: s.ProvisionRetrySeconds, ProvisionAttempts: s.ProvisionAttempts,
		WarpEndpointHost: s.WarpEndpointHost, WarpEndpointPorts: s.WarpEndpointPorts,
		ProbeHealthURL: s.ProbeHealthURL, ProbeSpeedURL: s.ProbeSpeedURL,
		LogMaxBytes: s.LogMaxBytes, LogKeep: s.LogKeep,
		AvailabilityMaxBytes: s.AvailabilityMaxBytes, AvailabilityKeep: s.AvailabilityKeep,
		AmneziaJC: s.AmneziaJC, AmneziaJmin: s.AmneziaJmin, AmneziaJmax: s.AmneziaJmax,
		AmneziaH1: s.AmneziaH1, AmneziaH2: s.AmneziaH2, AmneziaH3: s.AmneziaH3, AmneziaH4: s.AmneziaH4,
		AmneziaI1: s.AmneziaI1, ControlPlane: append([]string(nil), s.ControlPlane...),
	}
}

func applyPayload(base settings.Settings, p SettingsPayload) settings.Settings {
	base.ProxyPort = p.ProxyPort
	base.DNSListen = p.DNSListen
	base.DNSListenPort = p.DNSListenPort
	base.MTU = p.MTU
	base.CheckIntervalSeconds = p.CheckInterval
	base.FailThreshold = p.FailThreshold
	base.FailThresholdV = p.FailThreshold
	base.ProvisionRetrySeconds = p.ProvisionRetrySeconds
	base.ProvisionAttempts = p.ProvisionAttempts
	base.WarpEndpointHost = p.WarpEndpointHost
	base.WarpEndpointPorts = p.WarpEndpointPorts
	oldHealth := base.ProbeHealthURL
	base.ProbeHealthURL = p.ProbeHealthURL
	base.ProbeSpeedURL = p.ProbeSpeedURL
	if len(base.ProbeTargets) == 0 {
		base.ProbeTargets = []string{p.ProbeHealthURL}
	} else {
		// PROBE_HEALTH_URL is the primary target inside PROBE_TARGETS. Replace
		// the previous primary instead of prepending another copy on every save.
		targets := make([]string, 0, len(base.ProbeTargets)+1)
		for _, t := range base.ProbeTargets {
			if t != oldHealth && t != p.ProbeHealthURL {
				targets = append(targets, t)
			}
		}
		if p.ProbeHealthURL != "" {
			targets = append([]string{p.ProbeHealthURL}, targets...)
		}
		base.ProbeTargets = targets
	}
	base.LogMaxBytes = p.LogMaxBytes
	base.LogKeep = p.LogKeep
	base.AvailabilityMaxBytes = p.AvailabilityMaxBytes
	base.AvailabilityKeep = p.AvailabilityKeep
	base.AmneziaJC = p.AmneziaJC
	base.AmneziaJmin = p.AmneziaJmin
	base.AmneziaJmax = p.AmneziaJmax
	base.AmneziaH1 = p.AmneziaH1
	base.AmneziaH2 = p.AmneziaH2
	base.AmneziaH3 = p.AmneziaH3
	base.AmneziaH4 = p.AmneziaH4
	base.AmneziaI1 = p.AmneziaI1
	base.ControlPlane = append([]string(nil), p.ControlPlane...)
	return base
}

func fmtSeconds(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
