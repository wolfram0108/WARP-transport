// Package settings loads the product configuration from /etc/warp-transport.
// Numeric values live in the config file (defaults.conf), never as hidden
// constants in decision code.
package settings

import (
	"bufio"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed defaults.conf
var defaultConfig string

//go:embed preflight.conf
var preflightConfig string

const (
	Dir              = "/etc/warp-transport"
	RunDir           = "/var/run/warp-transport"
	LogPath          = "/var/log/warp-transport.log"
	ControlPlaneFile = "/etc/warp-transport/control-plane.conf"
	UIJSON           = "/etc/warp-transport/ui.json"
)

// Settings is the effective configuration of the daemon.
type Settings struct {
	Version string

	PanelPort       int
	ProxyPort       int
	DNSListen       string
	DNSListenPort   int
	DNSUpstream     string
	DNSUpstreamPort int

	MTU                     int
	CheckIntervalSeconds    int
	FailThreshold           int
	FailThresholdV          int
	ProvisionRetrySeconds   int
	ProvisionAttempts       int
	ProvisionRefreshSeconds int
	ProvisionTimeoutSeconds int

	ProbeHealthURL          string
	ProbeSpeedURL           string
	ProbeTargets            []string
	ProbeTimeoutSeconds     int
	VProbeTimeoutSeconds    int
	VMaxLatencyMS           int
	VSwitchCooldownSeconds  int
	VReserveWindowSeconds   int
	ProbeDialTimeoutSeconds int

	WarpEndpointHost  string
	WarpEndpointPorts string
	WarpScanPools     string
	WarpScanPorts     string

	// Research parameters: start hypotheses, measured on client1/client2.
	CandidateTTLSeconds      int
	QuarantineBaseSeconds    int
	QuarantineMaxSeconds     int
	DrainTimeoutSeconds      int
	CloseRetrySeconds        int
	SearchBatchSize          int
	BootstrapTarget          int
	BootstrapDeadlineSeconds int

	LogMaxBytes          int64
	LogKeep              int
	AvailabilityMaxBytes int64
	AvailabilityKeep     int

	AmneziaJC   int
	AmneziaJmin int
	AmneziaJmax int
	AmneziaH1   int
	AmneziaH2   int
	AmneziaH3   int
	AmneziaH4   int
	AmneziaI1   string

	CFUserAgent     string
	CFClientVersion string

	MeowBinary         string
	ClashAPIController string
	MeowDir            string

	ControlPlane []string
}

// Default returns the built-in defaults.
func Default() Settings {
	s := parse(strings.NewReader(defaultConfig), Settings{})
	s.ControlPlane = defaultControlPlane()
	return s
}

func defaultControlPlane() []string {
	for _, dep := range PreflightEntries() {
		if dep.Name == "cloudflare_control" {
			return append([]string(nil), dep.Targets...)
		}
	}
	return nil
}

// Load reads the config file over defaults and the separate control-plane list.
func Load() Settings {
	s := Default()
	if f, err := os.Open(filepath.Join(Dir, "config")); err == nil {
		s = parse(f, s)
		f.Close()
	}
	if urls := readControlPlane(); len(urls) > 0 {
		s.ControlPlane = urls
	}
	if len(s.ProbeTargets) == 0 && s.ProbeHealthURL != "" {
		s.ProbeTargets = []string{s.ProbeHealthURL}
	}
	if s.MeowDir == "" {
		s.MeowDir = RunDir
	}
	return s
}

func readControlPlane() []string {
	b, err := os.ReadFile(ControlPlaneFile)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// SaveControlPlane writes the control-plane URL list atomically.
func SaveControlPlane(urls []string) error {
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	var b strings.Builder
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u != "" {
			b.WriteString(u)
			b.WriteByte('\n')
		}
	}
	tmp := ControlPlaneFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, ControlPlaneFile)
}

// Save writes the full config file atomically.
func Save(s Settings) error {
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	var b strings.Builder
	w := func(k, v string) {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(v)
		b.WriteByte('\n')
	}
	wi := func(k string, v int) { w(k, strconv.Itoa(v)) }
	wi64 := func(k string, v int64) { w(k, strconv.FormatInt(v, 10)) }
	wi("PANEL_PORT", s.PanelPort)
	wi("PROXY_PORT", s.ProxyPort)
	w("DNS_LISTEN", s.DNSListen)
	wi("DNS_PORT", s.DNSListenPort)
	w("DNS_UPSTREAM", s.DNSUpstream)
	wi("DNS_UPSTREAM_PORT", s.DNSUpstreamPort)
	wi("MTU", s.MTU)
	wi("CHECK_INTERVAL", s.CheckIntervalSeconds)
	wi("CHECK_FAIL_THRESHOLD", s.FailThreshold)
	wi("V_CHECK_FAIL_THRESHOLD", s.FailThresholdV)
	wi("PROVISION_RETRY_SECONDS", s.ProvisionRetrySeconds)
	wi("PROVISION_ATTEMPTS", s.ProvisionAttempts)
	wi("PROVISION_REFRESH_SECONDS", s.ProvisionRefreshSeconds)
	wi("PROVISION_TIMEOUT_SECONDS", s.ProvisionTimeoutSeconds)
	w("PROBE_HEALTH_URL", s.ProbeHealthURL)
	w("PROBE_SPEED_URL", s.ProbeSpeedURL)
	w("PROBE_TARGETS", strings.Join(s.ProbeTargets, " "))
	wi("PROBE_TIMEOUT_SECONDS", s.ProbeTimeoutSeconds)
	wi("V_PROBE_TIMEOUT_SECONDS", s.VProbeTimeoutSeconds)
	wi("V_MAX_LATENCY_MS", s.VMaxLatencyMS)
	wi("V_SWITCH_COOLDOWN_SECONDS", s.VSwitchCooldownSeconds)
	wi("V_RESERVE_WINDOW_SECONDS", s.VReserveWindowSeconds)
	wi("PROBE_DIAL_TIMEOUT_SECONDS", s.ProbeDialTimeoutSeconds)
	w("WARP_ENDPOINT_HOST", s.WarpEndpointHost)
	w("WARP_ENDPOINT_PORTS", s.WarpEndpointPorts)
	w("WARP_SCAN_POOLS", s.WarpScanPools)
	w("WARP_SCAN_PORTS", s.WarpScanPorts)
	wi("CANDIDATE_TTL_SECONDS", s.CandidateTTLSeconds)
	wi("QUARANTINE_BASE_SECONDS", s.QuarantineBaseSeconds)
	wi("QUARANTINE_MAX_SECONDS", s.QuarantineMaxSeconds)
	wi("DRAIN_TIMEOUT_SECONDS", s.DrainTimeoutSeconds)
	wi("CLOSE_RETRY_SECONDS", s.CloseRetrySeconds)
	wi("SEARCH_BATCH_SIZE", s.SearchBatchSize)
	wi("BOOTSTRAP_TARGET", s.BootstrapTarget)
	wi("BOOTSTRAP_DEADLINE_SECONDS", s.BootstrapDeadlineSeconds)
	wi64("LOG_MAX_BYTES", s.LogMaxBytes)
	wi("LOG_KEEP", s.LogKeep)
	wi64("AVAIL_LOG_MAX_BYTES", s.AvailabilityMaxBytes)
	wi("AVAIL_LOG_KEEP", s.AvailabilityKeep)
	wi("AMNEZIA_JC", s.AmneziaJC)
	wi("AMNEZIA_JMIN", s.AmneziaJmin)
	wi("AMNEZIA_JMAX", s.AmneziaJmax)
	wi("AMNEZIA_H1", s.AmneziaH1)
	wi("AMNEZIA_H2", s.AmneziaH2)
	wi("AMNEZIA_H3", s.AmneziaH3)
	wi("AMNEZIA_H4", s.AmneziaH4)
	w("AMNEZIA_I1", s.AmneziaI1)
	w("CF_USER_AGENT", s.CFUserAgent)
	w("CF_CLIENT_VERSION", s.CFClientVersion)
	w("MEOW_BIN", s.MeowBinary)
	w("CLASH_API_CONTROLLER", s.ClashAPIController)
	tmp := filepath.Join(Dir, "config.tmp")
	if err := os.WriteFile(tmp, []byte(b.String()), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(Dir, "config"))
}

func parse(r io.Reader, s Settings) Settings {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		s = setValue(s, strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`))
	}
	return s
}

func setValue(s Settings, k, v string) Settings {
	atoi, _ := strconv.Atoi(v)
	atoi64, _ := strconv.ParseInt(v, 10, 64)
	switch k {
	case "PANEL_PORT":
		if atoi > 0 && atoi < 65536 {
			s.PanelPort = atoi
		}
	case "PROXY_PORT":
		if atoi > 0 && atoi < 65536 {
			s.ProxyPort = atoi
		}
	case "DNS_LISTEN":
		if v != "" {
			s.DNSListen = v
		}
	case "DNS_PORT":
		if atoi > 0 && atoi < 65536 {
			s.DNSListenPort = atoi
		}
	case "DNS_UPSTREAM":
		if v != "" {
			s.DNSUpstream = v
		}
	case "DNS_UPSTREAM_PORT":
		if atoi > 0 && atoi < 65536 {
			s.DNSUpstreamPort = atoi
		}
	case "MTU":
		if atoi > 0 {
			s.MTU = atoi
		}
	case "CHECK_INTERVAL":
		if atoi > 0 {
			s.CheckIntervalSeconds = atoi
		}
	case "CHECK_FAIL_THRESHOLD":
		if atoi > 0 {
			s.FailThreshold = atoi
		}
	case "V_CHECK_FAIL_THRESHOLD":
		if atoi > 0 {
			s.FailThresholdV = atoi
		}
	case "PROVISION_RETRY_SECONDS":
		if atoi > 0 {
			s.ProvisionRetrySeconds = atoi
		}
	case "PROVISION_ATTEMPTS":
		if atoi > 0 {
			s.ProvisionAttempts = atoi
		}
	case "PROVISION_REFRESH_SECONDS":
		if atoi > 0 {
			s.ProvisionRefreshSeconds = atoi
		}
	case "PROVISION_TIMEOUT_SECONDS":
		if atoi > 0 {
			s.ProvisionTimeoutSeconds = atoi
		}
	case "PROBE_HEALTH_URL":
		if v != "" {
			s.ProbeHealthURL = v
		}
	case "PROBE_SPEED_URL":
		if v != "" {
			s.ProbeSpeedURL = v
		}
	case "PROBE_TARGETS":
		s.ProbeTargets = strings.Fields(v)
	case "PROBE_TIMEOUT_SECONDS":
		if atoi > 0 {
			s.ProbeTimeoutSeconds = atoi
		}
	case "V_PROBE_TIMEOUT_SECONDS":
		if atoi > 0 {
			s.VProbeTimeoutSeconds = atoi
		}
	case "V_MAX_LATENCY_MS":
		if atoi > 0 {
			s.VMaxLatencyMS = atoi
		}
	case "V_RESERVE_WINDOW_SECONDS":
		if atoi > 0 {
			s.VReserveWindowSeconds = atoi
		}
	case "V_SWITCH_COOLDOWN_SECONDS":
		if atoi > 0 {
			s.VSwitchCooldownSeconds = atoi
		}
	case "PROBE_DIAL_TIMEOUT_SECONDS":
		if atoi > 0 {
			s.ProbeDialTimeoutSeconds = atoi
		}
	case "WARP_ENDPOINT_HOST":
		if v != "" {
			s.WarpEndpointHost = v
		}
	case "WARP_ENDPOINT_PORTS":
		if v != "" {
			s.WarpEndpointPorts = v
		}
	case "WARP_SCAN_POOLS":
		if v != "" {
			s.WarpScanPools = v
		}
	case "WARP_SCAN_PORTS":
		if v != "" {
			s.WarpScanPorts = v
		}
	case "CANDIDATE_TTL_SECONDS":
		if atoi >= 0 {
			s.CandidateTTLSeconds = atoi
		}
	case "QUARANTINE_BASE_SECONDS":
		if atoi > 0 {
			s.QuarantineBaseSeconds = atoi
		}
	case "QUARANTINE_MAX_SECONDS":
		if atoi > 0 {
			s.QuarantineMaxSeconds = atoi
		}
	case "DRAIN_TIMEOUT_SECONDS":
		if atoi > 0 {
			s.DrainTimeoutSeconds = atoi
		}
	case "CLOSE_RETRY_SECONDS":
		if atoi > 0 {
			s.CloseRetrySeconds = atoi
		}
	case "SEARCH_BATCH_SIZE":
		if atoi > 0 {
			s.SearchBatchSize = atoi
		}
	case "BOOTSTRAP_TARGET":
		if atoi > 0 {
			s.BootstrapTarget = atoi
		}
	case "BOOTSTRAP_DEADLINE_SECONDS":
		if atoi > 0 {
			s.BootstrapDeadlineSeconds = atoi
		}
	case "LOG_MAX_BYTES":
		if atoi64 > 0 {
			s.LogMaxBytes = atoi64
		}
	case "LOG_KEEP":
		if atoi > 0 {
			s.LogKeep = atoi
		}
	case "AVAIL_LOG_MAX_BYTES":
		if atoi64 > 0 {
			s.AvailabilityMaxBytes = atoi64
		}
	case "AVAIL_LOG_KEEP":
		if atoi > 0 {
			s.AvailabilityKeep = atoi
		}
	case "AMNEZIA_JC":
		if atoi > 0 {
			s.AmneziaJC = atoi
		}
	case "AMNEZIA_JMIN":
		if atoi > 0 {
			s.AmneziaJmin = atoi
		}
	case "AMNEZIA_JMAX":
		if atoi > 0 {
			s.AmneziaJmax = atoi
		}
	case "AMNEZIA_H1":
		if atoi > 0 {
			s.AmneziaH1 = atoi
		}
	case "AMNEZIA_H2":
		if atoi > 0 {
			s.AmneziaH2 = atoi
		}
	case "AMNEZIA_H3":
		if atoi > 0 {
			s.AmneziaH3 = atoi
		}
	case "AMNEZIA_H4":
		if atoi > 0 {
			s.AmneziaH4 = atoi
		}
	case "AMNEZIA_I1":
		s.AmneziaI1 = v
	case "CF_USER_AGENT":
		if v != "" {
			s.CFUserAgent = v
		}
	case "CF_CLIENT_VERSION":
		if v != "" {
			s.CFClientVersion = v
		}
	case "MEOW_BIN":
		if v != "" {
			s.MeowBinary = v
		}
	case "CLASH_API_CONTROLLER":
		if v != "" {
			s.ClashAPIController = v
		}
	case "MEOW_DIR":
		if v != "" {
			s.MeowDir = v
		}
	}
	return s
}

// PreflightDependency is one record of the preflight manifest.
type PreflightDependency struct {
	Type     string
	Name     string
	Targets  []string
	Timeout  int
	Attempts int
}

// PreflightEntries parses the embedded preflight manifest.
func PreflightEntries() []PreflightDependency {
	var out []PreflightDependency
	sc := bufio.NewScanner(strings.NewReader(preflightConfig))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		if parts[0] != "https" || len(parts) < 3 {
			continue
		}
		timeout := 10
		if len(parts) > 3 {
			if n, err := strconv.Atoi(parts[3]); err == nil && n > 0 {
				timeout = n
			}
		}
		attempts := 1
		if len(parts) > 4 {
			if n, err := strconv.Atoi(parts[4]); err == nil && n > 0 {
				attempts = n
			}
		}
		out = append(out, PreflightDependency{Type: parts[0], Name: parts[1], Targets: strings.Fields(parts[2]), Timeout: timeout, Attempts: attempts})
	}
	return out
}

// DefaultsConfig returns the embedded defaults text.
func DefaultsConfig() string { return defaultConfig }

// EnsureUIJSON writes the panel port file read by LuCI.
func EnsureUIJSON(port int) error {
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(Dir, "ui.json")
	if err := os.WriteFile(path+".tmp", []byte(`{"port":`+strconv.Itoa(port)+"}\n"), 0644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
