package store

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/model"
)

//go:embed defaults.conf
var defaultConfig string

//go:embed preflight.conf
var preflightConfig string

const (
	Dir                 = "/etc/warp-transport"
	RunDir              = "/var/run/warp-transport"
	LogPath             = "/var/log/warp-transport.log"
	AvailabilityLogPath = "/var/log/warp-transport-availability.log"
	HistoryDir          = "/etc/warp-transport/history"
	UIJSON              = "/etc/warp-transport/ui.json"
	StateFile           = "/etc/warp-transport/state.json"
	ControlPlaneFile    = "/etc/warp-transport/control-plane.conf"
	WatchdogFile        = "/etc/warp-transport/watchdog.json"
)

type Settings struct {
	ProxyPort               int
	PanelPort               int
	DNSListen               string
	DNSListenPort           int
	DNSUpstream             string
	DNSUpstreamPort         int
	CheckInterval           int
	FailThreshold           int
	MTU                     int
	LogMaxBytes             int64
	LogKeep                 int
	AvailabilityMaxBytes    int64
	AvailabilityKeep        int
	ProvisionURLs           []string
	ProvisionRetrySeconds   int
	ProvisionAttempts       int
	ProvisionRefreshSeconds int
	WarpEndpointHost        string
	WarpEndpointPorts       string
	ClashAPIController      string
	MeasurePort             int
	ProbeHealthURL          string
	ProbeSpeedURL           string
	SingBoxBin              string
	IfaceA                  string
	IfaceB                  string
	TableA                  string
	TableB                  string
	MarkA                   string
	MarkB                   string
	PrefA                   string
	PrefB                   string
	RouteMarkA              int
	RouteMarkB              int
	AmneziaJC               int
	AmneziaJmin             int
	AmneziaJmax             int
	AmneziaH1               int
	AmneziaH2               int
	AmneziaH3               int
	AmneziaH4               int
	AmneziaI1               string
	CFUserAgent             string
	CFClientVersion         string
	WarpScanPools           string
	WarpScanPorts           string
	WarpScanPortsExt        string
	WarpScanSample          int
	WarpScanParallel        int
	WarpScanHandshakeSec    int
	WarpScanCacheTTLSec     int
	WarpScanBudgetSec       int
	WarpScanMaxFull         int
	WarpScanStopOK          int
	WarpMasks               string
	WatchdogMinutes         int
	WatchdogAttempts        int
	WatchdogKeysAfter       int
	ColonyCheckMinutes      int
	ColonyURL               string
	SelfCheckMinutes        int
	SelfCheckURL            string
}

func DefaultSettings() Settings {
	s := parseSettings(strings.NewReader(defaultConfig), Settings{})
	s.ProvisionURLs = ReadControlPlane()
	return s
}

func ReadControlPlane() []string {
	if b, err := os.ReadFile(ControlPlaneFile); err == nil {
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
	for _, dep := range PreflightEntries() {
		if dep.Name == "cloudflare_control" {
			return append([]string(nil), dep.Targets...)
		}
	}
	return nil
}

func SaveControlPlane(urls []string) error {
	var b strings.Builder
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u != "" {
			b.WriteString(u)
			b.WriteByte('\n')
		}
	}
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	tmp := ControlPlaneFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, ControlPlaneFile)
}

func SaveSettings(s Settings) error {
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "PROXY_PORT=%d\nPANEL_PORT=%d\nDNS_LISTEN=%s\nDNS_PORT=%d\nDNS_UPSTREAM=%s\nDNS_UPSTREAM_PORT=%d\n", s.ProxyPort, s.PanelPort, s.DNSListen, s.DNSListenPort, s.DNSUpstream, s.DNSUpstreamPort)
	fmt.Fprintf(&b, "CHECK_INTERVAL=%d\nCHECK_FAIL_THRESHOLD=%d\nMTU=%d\n", s.CheckInterval, s.FailThreshold, s.MTU)
	fmt.Fprintf(&b, "LOG_MAX_BYTES=%d\nLOG_KEEP=%d\n", s.LogMaxBytes, s.LogKeep)
	fmt.Fprintf(&b, "AVAIL_LOG_MAX_BYTES=%d\nAVAIL_LOG_KEEP=%d\n", s.AvailabilityMaxBytes, s.AvailabilityKeep)
	fmt.Fprintf(&b, "PROVISION_RETRY_SECONDS=%d\nPROVISION_ATTEMPTS=%d\nPROVISION_REFRESH_SECONDS=%d\n", s.ProvisionRetrySeconds, s.ProvisionAttempts, s.ProvisionRefreshSeconds)
	fmt.Fprintf(&b, "WARP_ENDPOINT_HOST=%s\nWARP_ENDPOINT_PORTS=%s\n", s.WarpEndpointHost, s.WarpEndpointPorts)
	fmt.Fprintf(&b, "CLASH_API_CONTROLLER=%s\nMEASURE_PORT=%d\n", s.ClashAPIController, s.MeasurePort)
	fmt.Fprintf(&b, "PROBE_HEALTH_URL=%s\nPROBE_SPEED_URL=%s\n", s.ProbeHealthURL, s.ProbeSpeedURL)
	fmt.Fprintf(&b, "SING_BOX_BIN=%s\nIFACE_A=%s\nIFACE_B=%s\n", s.SingBoxBin, s.IfaceA, s.IfaceB)
	fmt.Fprintf(&b, "TABLE_A=%s\nTABLE_B=%s\nMARK_A=%s\nMARK_B=%s\n", s.TableA, s.TableB, s.MarkA, s.MarkB)
	fmt.Fprintf(&b, "PREF_A=%s\nPREF_B=%s\nROUTE_MARK_A=%d\nROUTE_MARK_B=%d\n", s.PrefA, s.PrefB, s.RouteMarkA, s.RouteMarkB)
	fmt.Fprintf(&b, "AMNEZIA_JC=%d\nAMNEZIA_JMIN=%d\nAMNEZIA_JMAX=%d\n", s.AmneziaJC, s.AmneziaJmin, s.AmneziaJmax)
	fmt.Fprintf(&b, "AMNEZIA_H1=%d\nAMNEZIA_H2=%d\nAMNEZIA_H3=%d\nAMNEZIA_H4=%d\nAMNEZIA_I1=%s\n", s.AmneziaH1, s.AmneziaH2, s.AmneziaH3, s.AmneziaH4, s.AmneziaI1)
	fmt.Fprintf(&b, "CF_USER_AGENT=%s\nCF_CLIENT_VERSION=%s\n", s.CFUserAgent, s.CFClientVersion)
	fmt.Fprintf(&b, "WARP_SCAN_POOLS=%s\nWARP_SCAN_PORTS=%s\nWARP_SCAN_PORTS_EXT=%s\n", s.WarpScanPools, s.WarpScanPorts, s.WarpScanPortsExt)
	fmt.Fprintf(&b, "WARP_SCAN_SAMPLE=%d\nWARP_SCAN_PARALLEL=%d\nWARP_SCAN_HANDSHAKE_SECONDS=%d\nWARP_SCAN_CACHE_TTL_SECONDS=%d\nWARP_SCAN_BUDGET_SECONDS=%d\nWARP_SCAN_MAX_FULL=%d\nWARP_SCAN_STOP_AFTER_OK=%d\n", s.WarpScanSample, s.WarpScanParallel, s.WarpScanHandshakeSec, s.WarpScanCacheTTLSec, s.WarpScanBudgetSec, s.WarpScanMaxFull, s.WarpScanStopOK)
	fmt.Fprintf(&b, "WARP_MASKS=%s\n", s.WarpMasks)
	fmt.Fprintf(&b, "WARP_WATCHDOG_MINUTES=%d\nWARP_WATCHDOG_ATTEMPTS=%d\nWARP_WATCHDOG_KEYS_AFTER=%d\n", s.WatchdogMinutes, s.WatchdogAttempts, s.WatchdogKeysAfter)
	fmt.Fprintf(&b, "WARP_COLONY_CHECK_MINUTES=%d\nWARP_COLONY_URL=%s\n", s.ColonyCheckMinutes, s.ColonyURL)
	fmt.Fprintf(&b, "WARP_SELFCHECK_MINUTES=%d\nWARP_SELFCHECK_URL=%s\n", s.SelfCheckMinutes, s.SelfCheckURL)
	tmp := filepath.Join(Dir, "config.tmp")
	if err := os.WriteFile(tmp, []byte(b.String()), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(Dir, "config"))
}

type PreflightDependency struct {
	Type     string
	Name     string
	Targets  []string
	Timeout  int
	Attempts int
}

func PreflightEntries() []PreflightDependency {
	var out []PreflightDependency
	sc := bufio.NewScanner(strings.NewReader(preflightConfig))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		if parts[0] != "https" {
			continue
		}
		if len(parts) < 3 {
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
		out = append(out, PreflightDependency{
			Type: parts[0], Name: parts[1], Targets: strings.Fields(parts[2]), Timeout: timeout, Attempts: attempts,
		})
	}
	return out
}

func DefaultsConfig() string { return defaultConfig }

func (s Settings) ClashAPIURL() string {
	return "http://" + s.ClashAPIController
}

func LoadSettings() Settings {
	f, err := os.Open(filepath.Join(Dir, "config"))
	if err != nil {
		return DefaultSettings()
	}
	defer f.Close()
	return parseSettings(f, DefaultSettings())
}

func parseSettings(r io.Reader, s Settings) Settings {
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
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		n, _ := strconv.Atoi(v)
		switch k {
		case "PROXY_PORT":
			if n > 0 && n < 65536 {
				s.ProxyPort = n
			}
		case "PANEL_PORT":
			if n > 0 && n < 65536 {
				s.PanelPort = n
			}
		case "DNS_LISTEN":
			if v != "" {
				s.DNSListen = v
			}
		case "DNS_PORT":
			if n > 0 && n < 65536 {
				s.DNSListenPort = n
			}
		case "DNS_UPSTREAM":
			if v != "" {
				s.DNSUpstream = v
			}
		case "DNS_UPSTREAM_PORT":
			if n > 0 && n < 65536 {
				s.DNSUpstreamPort = n
			}
		case "CHECK_INTERVAL":
			if n > 0 {
				s.CheckInterval = n
			}
		case "CHECK_FAIL_THRESHOLD":
			if n > 0 {
				s.FailThreshold = n
			}
		case "MTU":
			if n > 0 {
				s.MTU = n
			}
		case "LOG_MAX_BYTES":
			if n64, err := strconv.ParseInt(v, 10, 64); err == nil && n64 > 0 {
				s.LogMaxBytes = n64
			}
		case "LOG_KEEP":
			if n > 0 {
				s.LogKeep = n
			}
		case "AVAIL_LOG_MAX_BYTES":
			if n64, err := strconv.ParseInt(v, 10, 64); err == nil && n64 > 0 {
				s.AvailabilityMaxBytes = n64
			}
		case "AVAIL_LOG_KEEP":
			if n > 0 {
				s.AvailabilityKeep = n
			}
		case "PROVISION_RETRY_SECONDS":
			if n > 0 {
				s.ProvisionRetrySeconds = n
			}
		case "PROVISION_ATTEMPTS":
			if n > 0 {
				s.ProvisionAttempts = n
			}
		case "PROVISION_REFRESH_SECONDS":
			if n > 0 {
				s.ProvisionRefreshSeconds = n
			}
		case "WARP_ENDPOINT_HOST":
			if v != "" {
				s.WarpEndpointHost = v
			}
		case "WARP_ENDPOINT_PORTS":
			if v != "" {
				s.WarpEndpointPorts = v
			}
		case "CLASH_API_CONTROLLER":
			if v != "" {
				s.ClashAPIController = v
			}
		case "MEASURE_PORT":
			if n > 0 && n < 65536 {
				s.MeasurePort = n
			}
		case "PROBE_HEALTH_URL":
			if v != "" {
				s.ProbeHealthURL = v
			}
		case "PROBE_SPEED_URL":
			if v != "" {
				s.ProbeSpeedURL = v
			}
		case "SING_BOX_BIN":
			if v != "" {
				s.SingBoxBin = v
			}
		case "IFACE_A":
			if v != "" {
				s.IfaceA = v
			}
		case "IFACE_B":
			if v != "" {
				s.IfaceB = v
			}
		case "TABLE_A":
			if v != "" {
				s.TableA = v
			}
		case "TABLE_B":
			if v != "" {
				s.TableB = v
			}
		case "MARK_A":
			if v != "" {
				s.MarkA = v
			}
		case "MARK_B":
			if v != "" {
				s.MarkB = v
			}
		case "PREF_A":
			if v != "" {
				s.PrefA = v
			}
		case "PREF_B":
			if v != "" {
				s.PrefB = v
			}
		case "ROUTE_MARK_A":
			if n > 0 {
				s.RouteMarkA = n
			}
		case "ROUTE_MARK_B":
			if n > 0 {
				s.RouteMarkB = n
			}
		case "AMNEZIA_JC":
			if n > 0 {
				s.AmneziaJC = n
			}
		case "AMNEZIA_JMIN":
			if n > 0 {
				s.AmneziaJmin = n
			}
		case "AMNEZIA_JMAX":
			if n > 0 {
				s.AmneziaJmax = n
			}
		case "AMNEZIA_H1":
			if n > 0 {
				s.AmneziaH1 = n
			}
		case "AMNEZIA_H2":
			if n > 0 {
				s.AmneziaH2 = n
			}
		case "AMNEZIA_H3":
			if n > 0 {
				s.AmneziaH3 = n
			}
		case "AMNEZIA_H4":
			if n > 0 {
				s.AmneziaH4 = n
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
		case "WARP_SCAN_POOLS":
			if v != "" {
				s.WarpScanPools = v
			}
		case "WARP_SCAN_PORTS":
			if v != "" {
				s.WarpScanPorts = v
			}
		case "WARP_SCAN_PORTS_EXT":
			if v != "" {
				s.WarpScanPortsExt = v
			}
		case "WARP_SCAN_SAMPLE":
			if n >= 0 {
				s.WarpScanSample = n
			}
		case "WARP_SCAN_PARALLEL":
			if n > 0 {
				s.WarpScanParallel = n
			}
		case "WARP_SCAN_HANDSHAKE_SECONDS":
			if n > 0 {
				s.WarpScanHandshakeSec = n
			}
		case "WARP_SCAN_CACHE_TTL_SECONDS":
			if n >= 0 {
				s.WarpScanCacheTTLSec = n
			}
		case "WARP_SCAN_BUDGET_SECONDS":
			if n > 0 {
				s.WarpScanBudgetSec = n
			}
		case "WARP_SCAN_MAX_FULL":
			if n > 0 {
				s.WarpScanMaxFull = n
			}
		case "WARP_SCAN_STOP_AFTER_OK":
			if n > 0 {
				s.WarpScanStopOK = n
			}
		case "WARP_MASKS":
			s.WarpMasks = v
		case "WARP_WATCHDOG_MINUTES":
			if n >= 0 {
				s.WatchdogMinutes = n
			}
		case "WARP_WATCHDOG_ATTEMPTS":
			if n > 0 {
				s.WatchdogAttempts = n
			}
		case "WARP_WATCHDOG_KEYS_AFTER":
			if n >= 0 {
				s.WatchdogKeysAfter = n
			}
		case "WARP_COLONY_CHECK_MINUTES":
			if n >= 0 {
				s.ColonyCheckMinutes = n
			}
		case "WARP_COLONY_URL":
			s.ColonyURL = v
		case "WARP_SELFCHECK_MINUTES":
			if n >= 0 {
				s.SelfCheckMinutes = n
			}
		case "WARP_SELFCHECK_URL":
			s.SelfCheckURL = v
		}
	}
	return s
}

func NewID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func readLine(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.Split(string(b), "\n")[0])
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	_ = os.Chmod(tmp, perm)
	return os.Rename(tmp, path)
}

func Normalize(st *model.State) {
	if st.Slots == nil {
		st.Slots = map[string]model.SlotState{}
	}
	for _, s := range []string{"a", "b"} {
		if _, ok := st.Slots[s]; !ok {
			st.Slots[s] = model.SlotState{}
		}
	}
	if st.Primary != "a" && st.Primary != "b" {
		st.Primary = ""
	}
	if st.Reserve != "a" && st.Reserve != "b" {
		st.Reserve = ""
	}
	if st.Primary != "" && st.Slots[st.Primary].Endpoint == "" {
		st.Primary = ""
	}
	if st.Reserve != "" && st.Slots[st.Reserve].Endpoint == "" {
		st.Reserve = ""
	}
	if st.Reserve != "" && st.Reserve == st.Primary {
		st.Reserve = ""
	}
	if st.Primary == "" && st.Reserve != "" {
		st.Primary = st.Reserve
		st.Reserve = ""
	}
}

func LoadState() (*model.State, error) {
	st := &model.State{Slots: map[string]model.SlotState{}}
	if b, err := os.ReadFile(StateFile); err == nil {
		if err := json.Unmarshal(b, st); err != nil {
			return nil, err
		}
		Normalize(st)
		return st, nil
	}
	curA := readLine(filepath.Join(Dir, "current"))
	curB := readLine(filepath.Join(Dir, "current-b"))
	if curA != "" {
		st.Slots["a"] = model.SlotState{Endpoint: curA}
		st.Primary = "a"
	}
	if curB != "" {
		st.Slots["b"] = model.SlotState{Endpoint: curB}
		if st.Primary == "" {
			st.Primary = "b"
		} else {
			st.Reserve = "b"
		}
	}
	for _, name := range []string{"eu", "us"} {
		if b, err := os.ReadFile(filepath.Join(Dir, "links", name+".conf")); err == nil {
			raw := strings.TrimSpace(string(b))
			if raw != "" {
				st.Vless = append(st.Vless, model.VLESSEntry{ID: NewID(), URL: raw})
			}
		}
	}
	Normalize(st)
	if err := SaveState(st); err != nil {
		return nil, err
	}
	return st, nil
}

func SaveState(st *model.State) error {
	Normalize(st)
	if err := os.MkdirAll(Dir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := writeAtomic(StateFile, b, 0600); err != nil {
		return err
	}
	writeEndpointFile("current", st.Slots["a"].Endpoint)
	writeEndpointFile("current-b", st.Slots["b"].Endpoint)
	return nil
}

func writeEndpointFile(name, endpoint string) {
	path := filepath.Join(Dir, name)
	if endpoint == "" {
		_ = os.Remove(path)
		return
	}
	_ = writeAtomic(path, []byte(endpoint+"\n"), 0644)
}

func EnsureUIJSON(port int) error {
	b := []byte(fmt.Sprintf("{\"port\":%d}\n", port))
	return writeAtomic(UIJSON, b, 0644)
}

func ReadEndpoints() []string {
	b, err := os.ReadFile(filepath.Join(Dir, "endpoints"))
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		ep := strings.TrimSpace(line)
		if ep == "" || seen[ep] {
			continue
		}
		seen[ep] = true
		out = append(out, ep)
	}
	return out
}

func LoadChannels() map[string]model.ChannelResult {
	out := map[string]model.ChannelResult{}
	b, err := os.ReadFile(filepath.Join(Dir, "channels.json"))
	if err != nil {
		return out
	}
	var f model.ChannelsFile
	if json.Unmarshal(b, &f) != nil {
		return out
	}
	for _, r := range f.Results {
		out[r.Endpoint] = r
	}
	return out
}

func LoadWatchdog() model.WatchState {
	out := model.WatchState{Slots: map[string]model.WatchSlot{}}
	b, err := os.ReadFile(WatchdogFile)
	if err != nil {
		return out
	}
	if json.Unmarshal(b, &out) != nil || out.Slots == nil {
		out.Slots = map[string]model.WatchSlot{}
	}
	return out
}

func SaveWatchdog(st model.WatchState) error {
	if st.Slots == nil {
		st.Slots = map[string]model.WatchSlot{}
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return writeAtomic(WatchdogFile, b, 0600)
}

func SaveChannels(results []model.ChannelResult) error {
	sorted := append([]model.ChannelResult(nil), results...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].OK != sorted[j].OK {
			return sorted[i].OK
		}
		if sorted[i].OK {
			if sorted[i].LossPct != sorted[j].LossPct {
				return sorted[i].LossPct < sorted[j].LossPct
			}
			if sorted[i].RTTms != sorted[j].RTTms {
				return sorted[i].RTTms < sorted[j].RTTms
			}
		}
		return sorted[i].SpeedMbps > sorted[j].SpeedMbps
	})
	for i := range sorted {
		sorted[i].Rank = i + 1
	}
	f := model.ChannelsFile{
		Updated: time.Now().UTC().Format(time.RFC3339),
		Test:    fmt.Sprintf(DefaultSettings().ProbeSpeedURL+" (after %d KiB warm-up, body-only)", model.SpeedTestBytes, model.SpeedWarmupBytes/1024),
		Bytes:   model.SpeedTestBytes,
		Results: sorted,
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return writeAtomic(filepath.Join(Dir, "channels.json"), b, 0644)
}
