package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"warp-transport/internal/history"
	"warp-transport/internal/logutil"
	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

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
	Searching bool   `json:"-"`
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
	ID      string `json:"id"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Flow    string `json:"flow"`
	Primary bool   `json:"primary"`
	Active  bool   `json:"active"`
	Healthy bool   `json:"healthy"`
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
	Watchdog     WatchdogInfo   `json:"watchdog"`
	Paths        []PathInfo     `json:"paths,omitempty"`
	SelfCheck    SelfCheckInfo  `json:"selfcheck"`
	Actions      []ActionRecord `json:"actions,omitempty"`
}

type childProc struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

type provisionResult struct {
	warp *WarpFile
	err  error
	path string
}

type vlessProbe struct {
	OK      bool
	DelayMS int
}

type Daemon struct {
	appVersion string

	mu   sync.Mutex
	opMu sync.Mutex

	state      *model.State
	settings   store.Settings
	history    *history.Store
	historyRev uint64
	warp       *WarpFile
	endpoints  []string
	channels   map[string]model.ChannelResult
	enabled    bool
	autostart  bool

	probes       map[string]map[string]bool
	probeAt      string
	checked      string
	slotOK       map[string]bool
	health       string
	healthMsg    string
	activeID     string
	activeTag    string
	reserveFail  int
	primaryFails int
	activeFails  int
	recoverCount int

	stateVersion  uint64
	ifaceUp       map[string]bool
	ifaceEndpoint map[string]string

	sb          *childProc
	runningHash string
	kernel      *Kernel

	search            *SearchProgress
	searchGen         int
	searchCancel      context.CancelFunc
	searchMu          sync.Mutex
	searchRetryAfter  time.Time
	telemetryInFlight bool
	telemetryTried    map[string]time.Time
	telemetryCancel   context.CancelFunc

	subs               map[chan []byte]struct{}
	wake               chan struct{}
	ctx                context.Context
	cancel             context.CancelFunc
	lastPublished      []byte
	provisioning       bool
	provisionErr       string
	provisionNext      time.Time
	provisionCh        chan provisionResult
	refreshCh          chan provisionResult
	refreshing         bool
	refreshNext        time.Time
	refreshErr         string
	refreshPath        string
	refreshPrevPath    string
	autoSearchNext     time.Time
	assignGraceUntil   time.Time
	warpPrev           *WarpFile
	refreshVerifyUntil time.Time

	watchdog      model.WatchState
	watchdogNext  time.Time
	watchdogLast  time.Time
	watchdogLog   []ActionRecord
	watchdogNote  string
	actions       []ActionRecord
	colony        map[string]PathInfo
	colonyNext    time.Time
	colonyBusy    bool
	selfCheck     SelfCheckInfo
	selfCheckNext time.Time
	selfBusy      bool
}

func New(appVersion string) (*Daemon, error) {
	ensureBaseFiles()
	settings := store.LoadSettings()
	endpoints := mergeEndpoints(store.ReadEndpoints(), discoverWarpEndpoints(settings))
	_, statErr := os.Stat(store.StateFile)
	freshState := os.IsNotExist(statErr)
	st, err := store.LoadState()
	if err != nil {
		return nil, err
	}
	if freshState && st.Primary == "" {
		eps := endpoints
		if len(eps) > 0 {
			st.Slots["a"] = model.SlotState{Endpoint: eps[0]}
			st.Primary = "a"
		}
		if len(eps) > 1 {
			st.Slots["b"] = model.SlotState{Endpoint: eps[1]}
			st.Reserve = "b"
		}
		if err := store.SaveState(st); err != nil {
			log.Printf("initial state: %v", err)
		}
	}
	warp, err := LoadWarpFile()
	if err != nil {
		log.Printf("warp.json: %v", err)
		warp = &WarpFile{MTU: settings.MTU, Amnezia: map[string]json.RawMessage{}, Sessions: map[string]WarpSession{}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	refreshNext := time.Time{}
	if seconds := settings.ProvisionRefreshSeconds; seconds > 0 && warpProfilesReady(warp) {
		refreshNext = nextRefreshAt(warp, settings, time.Now())
	}
	d := &Daemon{
		appVersion: appVersion,
		state:      st, settings: settings, warp: warp,
		endpoints: endpoints, channels: store.LoadChannels(),
		probes: map[string]map[string]bool{}, slotOK: map[string]bool{},
		telemetryTried: map[string]time.Time{},
		health:         "starting", healthMsg: "Запуск транспорта",
		enabled: true, autostart: autostartEnabled(),
		ifaceUp: map[string]bool{}, ifaceEndpoint: map[string]string{},
		kernel: NewKernel(warp, settings), subs: map[chan []byte]struct{}{},
		wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel,
		provisionCh: make(chan provisionResult, 1),
		refreshCh:   make(chan provisionResult, 1),
		refreshNext: refreshNext,
		watchdog:    store.LoadWatchdog(), actions: loadActions(), colony: map[string]PathInfo{},
	}
	h, herr := history.New(store.HistoryDir)
	if herr != nil {
		log.Printf("history dir: %v", herr)
	}
	d.history = h
	d.seedHistory()
	if err := store.EnsureUIJSON(settings.PanelPort); err != nil {
		log.Printf("ui.json: %v", err)
	}
	return d, nil
}

func (d *Daemon) signalWake() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Daemon) pollProvisioning() {
	select {
	case res := <-d.provisionCh:
		if res.err == nil && res.warp != nil {
			d.opMu.Lock()
			d.mu.Lock()
			now := time.Now()
			d.warp = res.warp
			d.kernel.SetWarp(res.warp)
			d.provisioning = false
			d.provisionErr = ""
			d.provisionNext = time.Time{}
			d.refreshNext = nextRefreshAt(res.warp, d.settings, now)
			d.ifaceUp = map[string]bool{}
			d.ifaceEndpoint = map[string]string{}
			d.health = "starting"
			d.healthMsg = "Применение WARP-профилей"
			d.checked = time.Now().UTC().Format(time.RFC3339)
			d.publishLocked()
			d.mu.Unlock()
			d.opMu.Unlock()
			return
		}
		d.mu.Lock()
		d.provisioning = false
		if res.err != nil {
			d.provisionErr = res.err.Error()
		} else {
			d.provisionErr = "warp.json не содержит профили a, b, probe"
		}
		d.provisionNext = time.Now().Add(provisionRetryInterval(d.settings))
		d.publishLocked()
		d.mu.Unlock()
	default:
	}
}

func (d *Daemon) startProvisioningIfNeeded() {
	d.mu.Lock()
	if warpProfilesReady(d.warp) || d.provisioning {
		d.mu.Unlock()
		return
	}
	if !d.provisionNext.IsZero() && time.Now().Before(d.provisionNext) {
		d.mu.Unlock()
		return
	}
	d.provisioning = true
	d.provisionErr = ""
	d.publishLocked()
	d.mu.Unlock()
	go func() {
		err := ensureWarpProfiles(d.settings)
		var w *WarpFile
		if err == nil {
			w, err = LoadWarpFile()
		}
		d.provisionCh <- provisionResult{warp: w, err: err}
		d.signalWake()
	}()
}

func refreshInterval(s store.Settings) time.Duration {
	seconds := s.ProvisionRefreshSeconds
	if seconds <= 0 {
		seconds = store.DefaultSettings().ProvisionRefreshSeconds
	}
	if seconds <= 0 {
		seconds = 21600
	}
	return time.Duration(seconds) * time.Second
}

func nextRefreshAt(w *WarpFile, s store.Settings, now time.Time) time.Time {
	if w != nil && w.ExpiresAt != "" {
		if expires, err := time.Parse(time.RFC3339, w.ExpiresAt); err == nil {
			if remaining := time.Until(expires); remaining > 0 {
				return now.Add(remaining / 2)
			}
			return now.Add(time.Minute)
		}
	}
	if w != nil && w.IssuedAt != "" {
		if issued, err := time.Parse(time.RFC3339, w.IssuedAt); err == nil {
			return issued.Add(refreshInterval(s))
		}
	}
	return now.Add(refreshInterval(s))
}

func (d *Daemon) pollRefresh() {
	select {
	case res := <-d.refreshCh:
		d.opMu.Lock()
		d.mu.Lock()
		d.refreshing = false
		now := time.Now()
		if res.err != nil || res.warp == nil {
			if res.err != nil {
				d.refreshErr = res.err.Error()
			} else {
				d.refreshErr = "warp.json не содержит профили a, b, probe"
			}
			d.refreshNext = now.Add(provisionRetryInterval(d.settings))
			if res.path == "direct" && d.health == "up" {
				d.refreshNext = now.Add(2 * time.Second)
			}
			log.Printf("WARP refresh failed (%s): %s", res.path, d.refreshErr)
		} else {
			d.warpPrev = d.warp
			d.refreshPrevPath = d.refreshPath
			d.warp = res.warp
			d.kernel.SetWarp(res.warp)
			d.ifaceUp = map[string]bool{}
			d.ifaceEndpoint = map[string]string{}
			d.provisioning = false
			d.provisionErr = ""
			d.refreshErr = ""
			d.refreshPath = res.path
			d.refreshNext = nextRefreshAt(res.warp, d.settings, now)
			d.refreshVerifyUntil = now.Add(30 * time.Second)
			d.health = "starting"
			d.healthMsg = "Применение обновлённых WARP-профилей"
			d.checked = now.UTC().Format(time.RFC3339)
			log.Printf("WARP profiles refreshed via %s; next refresh %s", res.path, d.refreshNext.UTC().Format(time.RFC3339))
		}
		d.publishLocked()
		d.mu.Unlock()
		d.opMu.Unlock()
	default:
	}
}

func (d *Daemon) checkRefreshRollback() {
	d.mu.Lock()
	if d.refreshVerifyUntil.IsZero() || time.Now().Before(d.refreshVerifyUntil) {
		d.mu.Unlock()
		return
	}
	if d.health == "up" {
		d.refreshVerifyUntil = time.Time{}
		d.warpPrev = nil
		d.refreshPrevPath = ""
		d.mu.Unlock()
		return
	}
	prev := d.warpPrev
	d.mu.Unlock()
	if prev == nil {
		return
	}
	d.opMu.Lock()
	d.mu.Lock()
	if err := writeWarpFile(prev); err != nil {
		log.Printf("WARP refresh rollback write failed: %v", err)
		d.refreshVerifyUntil = time.Now().Add(30 * time.Second)
		d.mu.Unlock()
		d.opMu.Unlock()
		return
	}
	d.warp = prev
	if d.refreshPrevPath != "" {
		d.refreshPath = d.refreshPrevPath
	}
	d.refreshPrevPath = ""
	d.kernel.SetWarp(prev)
	d.ifaceUp = map[string]bool{}
	d.ifaceEndpoint = map[string]string{}
	d.health = "starting"
	d.healthMsg = "Откат WARP-профилей после неудачного обновления"
	d.refreshVerifyUntil = time.Time{}
	d.warpPrev = nil
	d.refreshNext = nextRefreshAt(prev, d.settings, time.Now())
	log.Printf("WARP refresh rolled back to previous profiles: transport did not recover")
	d.publishLocked()
	d.mu.Unlock()
	d.opMu.Unlock()
}

func (d *Daemon) maybeStartRefresh() {
	d.mu.Lock()
	if d.refreshing || !d.enabled || !warpProfilesReady(d.warp) || d.refreshNext.IsZero() || time.Now().Before(d.refreshNext) {
		d.mu.Unlock()
		return
	}
	d.refreshing = true
	d.refreshErr = ""
	s := d.settings
	canTunnel := d.health == "up" && d.sb != nil && d.activeID != ""
	d.mu.Unlock()
	go func() {
		sessions, err := registerWarpProfiles(s, 0)
		path := "direct"
		if err != nil && canTunnel {
			log.Printf("WARP refresh direct failed: %v; retrying via active tunnel", err)
			sessions, err = registerWarpProfiles(s, s.ProxyPort)
			path = "tunnel"
		}
		if err != nil {
			d.refreshCh <- provisionResult{err: err, path: path}
			d.signalWake()
			return
		}
		warpPath := filepath.Join(store.Dir, "warp.json")
		if old, readErr := os.ReadFile(warpPath); readErr == nil {
			_ = os.WriteFile(warpPath+".prev", old, 0600)
		}
		w, err := saveWarpProfiles(s, sessions)
		d.refreshCh <- provisionResult{warp: w, err: err, path: path}
		d.signalWake()
	}()
}

func (d *Daemon) RequestRefresh() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !warpProfilesReady(d.warp) {
		return errors.New("WARP-профили не готовы")
	}
	if d.refreshing {
		return errors.New("обновление WARP уже выполняется")
	}
	d.refreshNext = time.Now().Add(-time.Second)
	d.refreshErr = ""
	d.signalWake()
	return nil
}

func (d *Daemon) RestoreWarpProfiles() error {
	b, err := os.ReadFile(filepath.Join(store.Dir, "warp.json.prev"))
	if err != nil {
		return fmt.Errorf("нет сохранённых предыдущих WARP-профилей: %v", err)
	}
	var prev WarpFile
	if err := json.Unmarshal(b, &prev); err != nil {
		return fmt.Errorf("warp.json.prev повреждён: %v", err)
	}
	if !warpProfilesReady(&prev) {
		return errors.New("warp.json.prev не содержит профили a, b, probe")
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := writeWarpFile(&prev); err != nil {
		return fmt.Errorf("не удалось восстановить warp.json.prev: %v", err)
	}
	d.warp = &prev
	d.kernel.SetWarp(&prev)
	d.ifaceUp = map[string]bool{}
	d.ifaceEndpoint = map[string]string{}
	d.refreshErr = ""
	d.refreshVerifyUntil = time.Time{}
	d.warpPrev = nil
	d.refreshNext = nextRefreshAt(&prev, d.settings, time.Now())
	d.health = "starting"
	d.healthMsg = "Применение предыдущих WARP-профилей"
	d.checked = time.Now().UTC().Format(time.RFC3339)
	log.Printf("WARP profiles restored from warp.json.prev")
	d.publishLocked()
	return nil
}

func warpPrevAvailable() bool {
	return warpPrevAvailableAt(filepath.Join(store.Dir, "warp.json.prev"))
}

func warpPrevAvailableAt(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var prev WarpFile
	if json.Unmarshal(b, &prev) != nil {
		return false
	}
	return warpProfilesReady(&prev)
}

func (d *Daemon) ensureAutoSearchLocked() {
	if !d.enabled || d.probeAt == "" || time.Now().Before(d.assignGraceUntil) {
		return
	}
	if d.search != nil && d.search.Searching {
		return
	}
	now := time.Now()
	if !d.autoSearchNext.IsZero() && now.Before(d.autoSearchNext) {
		return
	}
	slot := ""
	reason := ""
	clear := func(s string) {
		d.state.Slots[s] = model.SlotState{}
		d.kernel.TeardownSlot(s)
		d.ifaceUp[s] = false
		d.ifaceEndpoint[s] = ""
	}
	switch {
	case d.state.Primary == "":
		slot = "a"
		if d.state.Slots["a"].Endpoint != "" && d.state.Slots["b"].Endpoint == "" {
			slot = "b"
		}
		clear(slot)
		reason = "Нет основного WARP-канала — автоматически ищем доступный эндпоинт."
	case !d.slotOK[d.state.Primary]:
		if d.state.Reserve != "" && d.slotOK[d.state.Reserve] {
			return // applyProbes promotes the healthy reserve on this pass
		}
		if d.state.Reserve != "" {
			slot = d.state.Reserve
			d.state.Reserve = ""
			reason = "Резервный WARP-канал не отвечает — автоматически ищем замену."
		} else {
			slot = d.state.Primary
			d.state.Primary = ""
			reason = "Основной WARP-канал не отвечает — автоматически ищем замену."
		}
		clear(slot)
	case d.state.Reserve == "":
		slot = otherSlot(d.state.Primary)
		clear(slot)
		reason = "Свободен резервный слот — запускаем автопоиск нового WARP-канала."
	case !d.slotOK[d.state.Reserve]:
		slot = d.state.Reserve
		d.state.Reserve = ""
		clear(slot)
		reason = "Резервный WARP-канал не отвечает — автоматически ищем замену."
	default:
		return
	}
	d.autoSearchNext = now.Add(20 * time.Second)
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		log.Printf("save state: %v", err)
	}
	log.Printf("auto-search: starting search for slot %s (%s)", slot, reason)
	d.startSearchLocked(slot, reason)
}

func (d *Daemon) resetTelemetryLocked() {
	d.channels = map[string]model.ChannelResult{}
	d.telemetryTried = map[string]time.Time{}
}

func (d *Daemon) versionString() string {
	if d.appVersion == "" {
		return "dev"
	}
	return d.appVersion
}

func (d *Daemon) connectionLocked() ConnectionInfo {
	s := d.settings
	proxy := fmt.Sprintf("socks5://127.0.0.1:%d", s.ProxyPort)
	raw := fmt.Sprintf("PROXY_TYPE=socks5\nPROXY_URL=%s\nDNS_TYPE=udp\nDNS_ADDRESS=%s\nDNS_PORT=%d",
		proxy, s.DNSListen, s.DNSListenPort)
	return ConnectionInfo{
		ProxyType: "socks5", ProxyURL: proxy, ProxyAddress: proxy,
		DNSType: "udp", DNSAddress: s.DNSListen, DNSPort: s.DNSListenPort,
		Raw: raw,
	}
}

func (d *Daemon) channelInfoLocked(slot string) *ChannelInfo {
	if slot != "a" && slot != "b" {
		return nil
	}
	ep := d.state.Slots[slot].Endpoint
	if ep == "" {
		return nil
	}
	ci := &ChannelInfo{Slot: slot, Endpoint: ep, State: "starting"}
	// Each channel carries the lifecycle of the profile in its own slot.
	if d.warp != nil {
		if sess, ok := d.warp.Sessions[slot]; ok {
			ci.IssuedAt = sess.IssuedAt
			if ci.IssuedAt == "" {
				ci.IssuedAt = d.warp.IssuedAt
			}
			ci.ExpiresAt = sess.ExpiresAt
		}
	}
	if !d.refreshNext.IsZero() {
		ci.RefreshAt = d.refreshNext.UTC().Format(time.RFC3339)
	}
	ci.RefreshPath = d.refreshPath
	ci.RefreshError = d.refreshErr
	if !d.enabled {
		ci.State = "stopped"
		return ci
	}
	if d.probeAt != "" {
		if d.slotOK[slot] {
			if slot == d.state.Primary {
				ci.State = "working"
			} else {
				ci.State = "ready"
			}
		} else {
			ci.State = "down"
		}
		if d.enabled && !d.ifaceUp[slot] {
			ci.State = "down"
		}
	}
	if r, ok := d.channels[ep]; ok {
		if r.LatencyMS > 0 {
			v := r.LatencyMS
			ci.LatencyMS = &v
		}
		if r.SpeedMbps > 0 {
			v := r.SpeedMbps
			ci.SpeedMbps = &v
		}
		ci.Checked = r.Checked
	}
	if d.history != nil {
		ci.UptimeSeconds = d.history.Uptime(ep, time.Now().UTC())
	}
	return ci
}

func (d *Daemon) snapshotLocked() Snapshot {
	s := Snapshot{
		Version: d.versionString(),
		Transport: TransportInfo{
			State: d.health, Checked: d.checked, Message: d.healthMsg,
			Enabled: d.enabled, Autostart: d.autostart,
		},
		Provisioning: d.provisioningInfoLocked(),
		Warp: WarpInfo{
			Primary:    d.channelInfoLocked(d.state.Primary),
			Reserve:    d.channelInfoLocked(d.state.Reserve),
			CanRestore: warpPrevAvailable(),
		},
		Vless: []VlessInfo{}, Connection: d.connectionLocked(),
		HistoryRev: d.historyRev,
		Watchdog:   d.watchdogInfoLocked(),
		Paths:      d.pathsLocked(),
		SelfCheck:  d.selfCheck,
		Actions:    append([]ActionRecord(nil), d.actions...),
	}
	if d.search != nil {
		s.Warp.Searching = d.search.Searching
		copy := *d.search
		s.Warp.Search = &copy
	}
	primarySlot := d.state.Primary
	for i, entry := range d.state.Vless {
		vi := VlessInfo{ID: entry.ID, Primary: i == 0, Active: entry.ID == d.activeID}
		if v, err := ParseVLESS(entry.URL); err == nil {
			vi.Host = v.Host
			vi.Port = v.Port
			vi.Flow = v.Flow
		} else {
			vi.Host = "некорректная ссылка"
		}
		if primarySlot != "" && d.probes[primarySlot] != nil {
			vi.Healthy = d.probes[primarySlot][entry.ID]
		}
		if !vi.Healthy {
			for _, slot := range []string{"a", "b"} {
				if d.probes[slot] != nil && d.probes[slot][entry.ID] && d.ifaceUp[slot] {
					vi.Healthy = true
					break
				}
			}
		}
		s.Vless = append(s.Vless, vi)
	}
	return s
}

func (d *Daemon) provisioningInfoLocked() ProvisionInfo {
	if warpProfilesReady(d.warp) {
		info := ProvisionInfo{State: "ready", RefreshPath: d.refreshPath, RefreshError: d.refreshErr}
		if d.warp != nil {
			info.IssuedAt = d.warp.IssuedAt
			info.ExpiresAt = d.warp.ExpiresAt
		}
		if !d.refreshNext.IsZero() {
			info.RefreshAt = d.refreshNext.UTC().Format(time.RFC3339)
		}
		return info
	}
	if d.provisioning {
		return ProvisionInfo{State: "pending", Message: "Регистрация WARP-профилей"}
	}
	if d.provisionErr != "" {
		return ProvisionInfo{State: "error", Message: d.provisionErr}
	}
	return ProvisionInfo{State: "pending", Message: "Ожидание регистрации WARP-профилей"}
}

func (d *Daemon) Snapshot() Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.snapshotLocked()
}

func (d *Daemon) snapshotJSONLocked() []byte {
	b, _ := json.Marshal(d.snapshotLocked())
	return b
}

func (d *Daemon) broadcastLocked() {
	snap := d.snapshotLocked()
	data, _ := json.Marshal(snap)
	compare := snap
	compare.Transport.Checked = ""
	key, _ := json.Marshal(compare)
	if bytes.Equal(key, d.lastPublished) {
		return
	}
	d.lastPublished = append(d.lastPublished[:0], key...)
	for ch := range d.subs {
		select {
		case ch <- data:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- data:
			default:
			}
		}
	}
}

func (d *Daemon) publishLocked() {
	d.broadcastLocked()
}

func (d *Daemon) Subscribe() (chan []byte, []byte) {
	ch := make(chan []byte, 1)
	d.mu.Lock()
	d.subs[ch] = struct{}{}
	initial := d.snapshotJSONLocked()
	d.mu.Unlock()
	return ch, initial
}

func (d *Daemon) Unsubscribe(ch chan []byte) {
	d.mu.Lock()
	delete(d.subs, ch)
	d.mu.Unlock()
}

func otherSlot(slot string) string {
	if slot == "a" {
		return "b"
	}
	return "a"
}

func outboundTag(id, slot string) string {
	return "vless-" + id + "-" + slot
}

func cloneState(st *model.State) *model.State {
	b, _ := json.Marshal(st)
	var out model.State
	_ = json.Unmarshal(b, &out)
	if out.Slots == nil {
		out.Slots = map[string]model.SlotState{}
	}
	return &out
}

func (d *Daemon) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	d.mu.Lock()
	d.ctx = ctx
	d.cancel = cancel
	d.mu.Unlock()
	d.kernel.TeardownAll()
	for _, slot := range []string{"a", "b"} {
		d.kernel.ArmSlot(slot)
	}
	d.mu.Lock()
	d.ifaceUp = map[string]bool{}
	d.ifaceEndpoint = map[string]string{}
	d.health = "starting"
	d.healthMsg = "Запуск транспорта"
	d.publishLocked()
	d.mu.Unlock()

	interval := time.Duration(d.settings.CheckInterval) * time.Second
	if interval < time.Second {
		interval = 3 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		d.mu.Lock()
		nextInterval := time.Duration(d.settings.CheckInterval) * time.Second
		d.mu.Unlock()
		if nextInterval < time.Second {
			nextInterval = 3 * time.Second
		}
		if nextInterval != interval {
			interval = nextInterval
			ticker.Reset(interval)
		}
		d.pollProvisioning()
		d.pollRefresh()
		d.startProvisioningIfNeeded()
		d.maybeStartRefresh()
		d.mu.Lock()
		enabled := d.enabled
		d.mu.Unlock()
		if enabled {
			d.reconcile(ctx)
		}
		if enabled {
			d.mu.Lock()
			d.ensureAutoSearchLocked()
			d.mu.Unlock()
			d.maybeWatchdog(ctx)
			d.maybePeriodicChecks(ctx)
		}
		d.checkRefreshRollback()
		select {
		case <-ctx.Done():
			d.shutdown()
			return
		case <-d.wake:
		case <-ticker.C:
		}
	}
}

func (d *Daemon) shutdown() {
	d.mu.Lock()
	if d.searchCancel != nil {
		d.searchCancel()
		d.searchCancel = nil
	}
	if d.search != nil {
		d.search.Searching = false
	}
	if d.telemetryCancel != nil {
		d.telemetryCancel()
		d.telemetryCancel = nil
	}
	d.mu.Unlock()
	d.opMu.Lock()
	d.stopSingBoxLocked()
	d.kernel.TeardownAll()
	d.opMu.Unlock()
	_ = os.Remove(filepath.Join(store.RunDir, "health"))
}

func autostartEnabled() bool {
	path := "/etc/init.d/warp-transport"
	if _, err := os.Stat(path); err != nil {
		return true
	}
	cmd := exec.Command(path, "enabled")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run() == nil
}

func (d *Daemon) SetAutostart(enabled bool) error {
	path := "/etc/init.d/warp-transport"
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("не найден /etc/init.d/warp-transport")
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	out, err := exec.Command(path, action).CombinedOutput()
	if err != nil {
		return fmt.Errorf("не удалось изменить автозапуск: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	d.mu.Lock()
	d.autostart = enabled
	d.publishLocked()
	d.mu.Unlock()
	return nil
}

func (d *Daemon) StopTransport() error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	if !d.enabled {
		d.mu.Unlock()
		return nil
	}
	d.enabled = false
	d.stateVersion++
	d.searchGen++
	if d.searchCancel != nil {
		d.searchCancel()
		d.searchCancel = nil
	}
	d.search = nil
	d.searchRetryAfter = time.Time{}
	if d.telemetryCancel != nil {
		d.telemetryCancel()
		d.telemetryCancel = nil
	}
	d.mu.Unlock()

	d.stopSingBoxLocked()
	d.kernel.TeardownAll()

	d.mu.Lock()
	d.ifaceUp = map[string]bool{}
	d.ifaceEndpoint = map[string]string{}
	d.activeID = ""
	d.activeTag = ""
	d.probes = map[string]map[string]bool{}
	d.slotOK = map[string]bool{"a": false, "b": false}
	d.primaryFails = 0
	d.activeFails = 0
	d.recoverCount = 0
	d.reserveFail = 0
	d.health = "stopped"
	d.healthMsg = ""
	d.checked = time.Now().UTC().Format(time.RFC3339)
	d.writeHealthLocked()
	d.publishLocked()
	d.mu.Unlock()
	return nil
}

func (d *Daemon) StartTransport() error {
	d.opMu.Lock()
	d.mu.Lock()
	if d.enabled {
		d.mu.Unlock()
		d.opMu.Unlock()
		return nil
	}
	d.enabled = true
	d.health = "starting"
	d.healthMsg = "Запуск транспорта"
	d.primaryFails = 0
	d.activeFails = 0
	d.recoverCount = 0
	d.reserveFail = 0
	d.resetTelemetryLocked()
	d.mu.Unlock()
	d.opMu.Unlock()
	d.signalWake()
	return nil
}

func (d *Daemon) stopSingBoxLocked() {
	if d.sb != nil {
		if d.sb.cmd != nil && d.sb.cmd.Process != nil {
			_ = d.sb.cmd.Process.Kill()
		}
		select {
		case <-d.sb.done:
		case <-time.After(3 * time.Second):
		}
		d.sb = nil
	}
	d.runningHash = ""
	_ = os.Remove(filepath.Join(store.RunDir, "singbox.pid"))
}

func (d *Daemon) startSingBoxLocked(cfgPath, hash string) error {
	probe, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", d.settings.ProxyPort))
	if err != nil {
		return fmt.Errorf("локальный порт %d занят: %v", d.settings.ProxyPort, err)
	}
	_ = probe.Close()
	var out io.Writer = os.Stderr
	if rot := logutil.Default(); rot != nil {
		out = rot
	}
	cmd := exec.Command(d.settings.SingBoxBin, "run", "-c", cfgPath)
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		return err
	}
	cp := &childProc{cmd: cmd, done: make(chan struct{})}
	d.sb = cp
	go func() {
		cp.err = cmd.Wait()
		close(cp.done)
		d.signalWake()
	}()
	_ = os.WriteFile(filepath.Join(store.RunDir, "singbox.pid"), []byte(fmt.Sprintf("%d\n", cmd.Process.Pid)), 0600)
	deadline := time.Now().Add(15 * time.Second)
	for {
		select {
		case <-cp.done:
			return fmt.Errorf("sing-box завершился: %v", cp.err)
		default:
		}
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", d.settings.ProxyPort), 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			d.runningHash = hash
			return nil
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			<-cp.done
			return fmt.Errorf("sing-box не открыл порт %d", d.settings.ProxyPort)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (d *Daemon) reconcile(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	d.opMu.Lock()
	d.mu.Lock()
	if !d.enabled {
		d.mu.Unlock()
		d.opMu.Unlock()
		return
	}
	if d.sb != nil {
		select {
		case <-d.sb.done:
			log.Printf("sing-box exited: %v", d.sb.err)
			d.sb = nil
			d.runningHash = ""
		default:
		}
	}
	slots := map[string]string{
		"a": d.state.Slots["a"].Endpoint,
		"b": d.state.Slots["b"].Endpoint,
	}
	warpReady := warpProfilesReady(d.warp)
	provisioning := d.provisioning
	provisionErr := d.provisionErr
	d.mu.Unlock()

	if !warpReady {
		d.mu.Lock()
		d.health = "degraded"
		if provisioning {
			d.healthMsg = "Регистрация WARP-профилей"
		} else if provisionErr != "" {
			d.healthMsg = "WARP-профили не зарегистрированы: " + provisionErr
		} else {
			d.healthMsg = "Ожидание регистрации WARP-профилей"
		}
		d.checked = time.Now().UTC().Format(time.RFC3339)
		d.publishLocked()
		d.mu.Unlock()
		d.opMu.Unlock()
		return
	}

	for _, slot := range []string{"a", "b"} {
		ep := slots[slot]
		d.mu.Lock()
		up := d.ifaceUp[slot]
		curEp := d.ifaceEndpoint[slot]
		d.mu.Unlock()
		if ep == "" {
			if up {
				d.kernel.TeardownSlot(slot)
				d.mu.Lock()
				d.ifaceUp[slot] = false
				d.ifaceEndpoint[slot] = ""
				d.mu.Unlock()
			}
			continue
		}
		if !up || curEp != ep || !d.kernel.SlotReady(slot) {
			if err := d.kernel.SetupSlot(slot, ep); err != nil {
				log.Printf("kernel setup %s (%s): %v", slot, ep, err)
				d.mu.Lock()
				d.ifaceUp[slot] = false
				d.ifaceEndpoint[slot] = ""
				d.health = "degraded"
				d.healthMsg = "Не удалось поднять WARP-интерфейс: " + err.Error()
				d.publishLocked()
				d.mu.Unlock()
			} else {
				d.mu.Lock()
				d.ifaceUp[slot] = true
				d.ifaceEndpoint[slot] = ep
				d.assignGraceUntil = time.Now().Add(10 * time.Second)
				d.mu.Unlock()
			}
		}
	}

	d.mu.Lock()
	stCopy := cloneState(d.state)
	stateVer := d.stateVersion
	var ids []string
	for _, e := range d.state.Vless {
		ids = append(ids, e.ID)
	}
	d.mu.Unlock()

	cfg, err := renderConfig(stCopy, d.settings)
	hasConfig := err == nil
	if err != nil {
		d.stopSingBoxLocked()
		d.mu.Lock()
		d.activeID = ""
		d.activeTag = ""
		if errors.Is(err, errNoLinks) {
			// WARP is still maintained and probed without any VLESS link.
			d.checked = time.Now().UTC().Format(time.RFC3339)
			d.mu.Unlock()
		} else {
			d.health = "down"
			d.healthMsg = err.Error()
			d.checked = time.Now().UTC().Format(time.RFC3339)
			d.publishLocked()
			d.mu.Unlock()
			d.opMu.Unlock()
			return
		}
	}
	if hasConfig {
		sum := sha256.Sum256(cfg)
		hash := hex.EncodeToString(sum[:])
		cfgPath := filepath.Join(store.RunDir, "config.json")
		_ = os.MkdirAll(store.RunDir, 0700)
		if err := os.WriteFile(cfgPath, cfg, 0600); err != nil {
			d.opMu.Unlock()
			return
		}
		if d.sb == nil || d.runningHash != hash {
			d.stopSingBoxLocked()
			if err := d.startSingBoxLocked(cfgPath, hash); err != nil {
				log.Printf("sing-box start: %v", err)
				d.stopSingBoxLocked()
				d.mu.Lock()
				d.health = "down"
				d.healthMsg = "sing-box не запустился: " + err.Error()
				d.checked = time.Now().UTC().Format(time.RFC3339)
				d.publishLocked()
				d.mu.Unlock()
				d.opMu.Unlock()
				return
			}
		}
		d.mu.Lock()
		if d.state.Primary != "" && d.state.Reserve == "" &&
			(d.search == nil || !d.search.Searching) &&
			(d.searchRetryAfter.IsZero() || time.Now().After(d.searchRetryAfter)) {
			d.startSearchLocked(otherSlot(d.state.Primary), "Свободен резервный слот — запускаем автопоиск нового WARP-канала.")
		}
		d.mu.Unlock()
	}
	d.opMu.Unlock()

	results := d.probeAll(ctx, ids)
	if ctx.Err() != nil {
		return
	}
	d.opMu.Lock()
	d.mu.Lock()
	if d.enabled && d.stateVersion == stateVer {
		d.applyProbesLocked(ctx, results, ids)
	}
	d.mu.Unlock()
	d.opMu.Unlock()
}

type probeResults struct {
	vless map[string]map[string]vlessProbe
	warp  map[string]vlessProbe
}

const slotHandshakeFreshAge = 3 * time.Minute

func (d *Daemon) probeAll(ctx context.Context, ids []string) probeResults {
	d.mu.Lock()
	var rawURL string
	if d.activeID != "" {
		for _, e := range d.state.Vless {
			if e.ID == d.activeID {
				rawURL = e.URL
				break
			}
		}
	}
	if rawURL == "" && len(d.state.Vless) > 0 {
		rawURL = d.state.Vless[0].URL
	}
	d.mu.Unlock()
	target := ""
	if v, err := ParseVLESS(rawURL); err == nil {
		target = fmt.Sprintf("%s:%d", v.Host, v.Port)
	}
	ready := map[string]bool{
		"a": d.kernel.SlotReady("a"),
		"b": d.kernel.SlotReady("b"),
	}
	type result struct {
		slot, id string
		probe    vlessProbe
	}
	ch := make(chan result, len(ids)*2)
	sem := make(chan struct{}, 8)
	for _, id := range ids {
		for _, slot := range []string{"a", "b"} {
			go func(id, slot string) {
				sem <- struct{}{}
				defer func() { <-sem }()
				if !ready[slot] {
					ch <- result{slot: slot, id: id}
					return
				}
				tag := outboundTag(id, slot)
				delay, ok := clashDelay(ctx, d.settings, tag)
				ch <- result{slot: slot, id: id, probe: vlessProbe{OK: ok, DelayMS: delay}}
			}(id, slot)
		}
	}
	out := probeResults{
		vless: map[string]map[string]vlessProbe{"a": {}, "b": {}},
		warp:  map[string]vlessProbe{"a": {}, "b": {}},
	}
	for range ids {
		for range []string{"a", "b"} {
			r := <-ch
			out.vless[r.slot][r.id] = r.probe
		}
	}
	type warpResult struct {
		slot  string
		probe vlessProbe
	}
	wch := make(chan warpResult, 2)
	var wg sync.WaitGroup
	for _, slot := range []string{"a", "b"} {
		if !ready[slot] || d.state.Slots[slot].Endpoint == "" {
			continue
		}
		iface := d.settings.IfaceA
		if slot == "b" {
			iface = d.settings.IfaceB
		}
		wg.Add(1)
		go func(slot, iface string) {
			defer wg.Done()
			fresh := d.kernel.SlotHandshakeFresh(slot, slotHandshakeFreshAge)
			if !fresh {
				wch <- warpResult{slot: slot}
				return
			}
			if target == "" {
				// No VLESS link yet: a fresh handshake is the only WARP proof needed.
				wch <- warpResult{slot: slot, probe: vlessProbe{OK: true}}
				return
			}
			delay, ok := warpSlotProbe(ctx, iface, target)
			wch <- warpResult{slot: slot, probe: vlessProbe{OK: ok, DelayMS: delay}}
		}(slot, iface)
	}
	wg.Wait()
	close(wch)
	for r := range wch {
		out.warp[r.slot] = r.probe
	}
	return out
}

func (d *Daemon) firstWorkingID(slot string, entries []model.VLESSEntry) string {
	for _, e := range entries {
		if d.probes[slot][e.ID] {
			return e.ID
		}
	}
	return ""
}

func (d *Daemon) failThreshold() int {
	if d.settings.FailThreshold < 1 {
		return 1
	}
	return d.settings.FailThreshold
}

func (d *Daemon) pickActiveLocked(slot string, entries []model.VLESSEntry, results map[string]map[string]vlessProbe) (string, string, bool) {
	threshold := d.failThreshold()
	first := d.firstWorkingID(slot, entries)
	current := d.activeID != "" && d.activeTag == outboundTag(d.activeID, slot)
	if !current {
		d.activeFails = 0
		d.recoverCount = 0
		if first == "" {
			return "", "", false
		}
		return first, outboundTag(first, slot), true
	}
	if results[slot][d.activeID].OK {
		d.activeFails = 0
		if first == d.activeID {
			d.recoverCount = 0
			return d.activeID, d.activeTag, true
		}
		// Hold the working exit until the higher-priority one passes the fail threshold.
		d.recoverCount++
		if d.recoverCount < threshold {
			return d.activeID, d.activeTag, true
		}
		d.recoverCount = 0
		return first, outboundTag(first, slot), true
	}
	d.recoverCount = 0
	d.activeFails++
	if first == "" {
		if d.activeFails < threshold {
			return d.activeID, d.activeTag, false
		}
		d.activeFails = 0
		return "", "", false
	}
	if d.activeFails < threshold {
		return d.activeID, d.activeTag, false
	}
	d.activeFails = 0
	return first, outboundTag(first, slot), true
}

func (d *Daemon) updateChannelLatencyLocked(slot string, delayMS int) {
	if slot == "" || delayMS <= 0 {
		return
	}
	ep := d.state.Slots[slot].Endpoint
	if ep == "" {
		return
	}
	r := d.channels[ep]
	r.Endpoint = ep
	r.OK = true
	r.LatencyMS = delayMS
	r.Checked = d.probeAt
	r.Error = ""
	d.channels[ep] = r
}

func formatAvailabilityLine(at time.Time, role, slot string, ok bool, delayMS int) string {
	okValue := 0
	if ok {
		okValue = 1
	}
	if delayMS < 0 {
		delayMS = 0
	}
	return fmt.Sprintf("%s role=%s slot=%s ok=%d delay_ms=%d\n", at.UTC().Format(time.RFC3339), role, slot, okValue, delayMS)
}

func (d *Daemon) logAvailability(role, slot string, ok bool, delayMS int) {
	at := time.Now()
	if w := logutil.Availability(); w != nil {
		if _, err := w.Write([]byte(formatAvailabilityLine(at, role, slot, ok, delayMS))); err != nil {
			log.Printf("availability log: %v", err)
		}
	}
	if d.history != nil {
		if ep := d.state.Slots[slot].Endpoint; ep != "" {
			d.history.Add(at, ep, ok, delayMS)
			d.historyRev++
		}
	}
}

func (d *Daemon) applyProbesLocked(ctx context.Context, results probeResults, ids []string) {
	if !d.enabled {
		return
	}
	d.probes = map[string]map[string]bool{"a": {}, "b": {}}
	for _, slot := range []string{"a", "b"} {
		for _, id := range ids {
			d.probes[slot][id] = results.vless[slot][id].OK
		}
	}
	d.probeAt = time.Now().UTC().Format(time.RFC3339)
	grace := time.Now().Before(d.assignGraceUntil)
	d.checked = d.probeAt
	d.slotOK = map[string]bool{"a": false, "b": false}
	for _, slot := range []string{"a", "b"} {
		if d.state.Slots[slot].Endpoint != "" && d.ifaceUp[slot] {
			d.slotOK[slot] = results.warp[slot].OK
		}
	}
	for _, role := range []struct {
		name string
		slot string
	}{
		{"primary", d.state.Primary},
		{"reserve", d.state.Reserve},
	} {
		if role.slot == "" {
			continue
		}
		r := results.warp[role.slot]
		d.logAvailability(role.name, role.slot, r.OK, r.DelayMS)
		if r.OK && r.DelayMS > 0 {
			d.updateChannelLatencyLocked(role.slot, r.DelayMS)
		}
	}
	// Without a running sing-box there is no selector to switch.
	setSelector := func(tag string) error {
		if d.sb == nil {
			return nil
		}
		return selectorSet(ctx, d.settings, tag)
	}
	if d.state.Primary == "" && d.state.Reserve != "" && d.slotOK[d.state.Reserve] {
		reserve := d.state.Reserve
		if d.kernel.SlotReady(reserve) {
			id := d.firstWorkingID(reserve, d.state.Vless)
			tag := "block"
			if id != "" {
				tag = outboundTag(id, reserve)
			}
			if err := setSelector(tag); err == nil {
				d.state.Primary = reserve
				d.state.Reserve = ""
				d.activeID = id
				d.activeTag = tag
				if id != "" {
					d.health = "up"
					d.healthMsg = ""
				} else if len(d.state.Vless) == 0 {
					d.health = "degraded"
					d.healthMsg = "Основной WARP-канал работает; нет добавленных VLESS-ссылок"
				} else {
					d.health = "degraded"
					d.healthMsg = "Резерв переведён в основной; VLESS-выход через него ещё не подтверждён"
				}
				d.primaryFails = 0
				d.reserveFail = 0
				d.stateVersion++
				if err := store.SaveState(d.state); err != nil {
					log.Printf("save state: %v", err)
				}
				d.recordActionLocked("switch", fmt.Sprintf("Резерв %s переведён в основной", reserve))
				d.writeHealthLocked()
				d.publishLocked()
				return
			}
		}
	}
	threshold := d.failThreshold()
	if d.state.Primary == "" {
		if err := setSelector("block"); err != nil {
			d.health = "degraded"
			d.healthMsg = "Нет основного WARP-канала; не удалось включить блокировку: " + err.Error()
		} else {
			d.health = "down"
			d.healthMsg = "Нет основного WARP-канала"
		}
		d.activeID = ""
		d.activeTag = "block"
		d.primaryFails = 0
		d.activeFails = 0
		d.recoverCount = 0
		d.writeHealthLocked()
		d.publishLocked()
		return
	}
	primary := d.state.Primary
	if d.slotOK[primary] {
		d.primaryFails = 0
	} else if !grace {
		d.primaryFails++
	}
	if d.slotOK[primary] {
		// The WARP transport is alive. VLESS health is reported separately
		// and never tears the channel down or triggers endpoint replacement.
		activeID, tag, healthy := d.pickActiveLocked(primary, d.state.Vless, results.vless)
		if activeID != "" {
			if err := setSelector(tag); err != nil {
				d.health = "degraded"
				d.healthMsg = "Не удалось переключить выход: " + err.Error()
			} else {
				if d.activeTag != tag {
					log.Printf("active switched %s -> %s", d.activeTag, tag)
					d.recordActionLocked("switch", fmt.Sprintf("Активный выход переключён на %s", tag))
				}
				d.activeID = activeID
				d.activeTag = tag
				if healthy {
					d.health = "up"
					d.healthMsg = ""
				} else {
					d.health = "degraded"
					d.healthMsg = "Активный выход не ответил на проверку; ждём подтверждения"
				}
			}
		} else if len(d.state.Vless) == 0 {
			d.health = "degraded"
			d.healthMsg = "Основной WARP-канал работает; нет добавленных VLESS-ссылок"
		} else {
			// Keep the current selector: a failed probe is not proof that
			// already established traffic is broken.
			d.health = "degraded"
			d.healthMsg = "Основной WARP-канал работает, VLESS-выход не ответил на проверку; ждём подтверждения"
		}
		if reserve := d.state.Reserve; reserve != "" {
			if d.slotOK[reserve] || grace {
				d.reserveFail = 0
			} else {
				d.reserveFail++
				if d.reserveFail >= threshold && (d.search == nil || !d.search.Searching) {
					d.state.Reserve = ""
					d.state.Slots[reserve] = model.SlotState{}
					d.kernel.TeardownSlot(reserve)
					d.ifaceUp[reserve] = false
					d.ifaceEndpoint[reserve] = ""
					d.stateVersion++
					if err := store.SaveState(d.state); err != nil {
						log.Printf("save state: %v", err)
					}
					log.Printf("WARP reserve %s failed; replacing", reserve)
					d.startSearchLocked(reserve, "Резервный WARP-канал не отвечает. Основной продолжает работать, ищем новый резерв.")
					d.reserveFail = 0
				}
			}
		} else {
			d.reserveFail = 0
		}
		d.maybeStartTelemetryLocked()
		d.writeHealthLocked()
		d.publishLocked()
		return
	}
	if d.primaryFails < threshold {
		d.health = "degraded"
		d.healthMsg = "Основной WARP-канал не отвечает; ждём подтверждения"
		d.writeHealthLocked()
		d.publishLocked()
		return
	}
	if d.state.Reserve != "" && d.slotOK[d.state.Reserve] {
		if err := d.promoteReserveLocked(ctx, "Основной WARP-канал не отвечает. Резерв переведён в основной, ищем новый резерв."); err == nil {
			d.primaryFails = 0
			d.activeFails = 0
			d.recoverCount = 0
			d.maybeStartTelemetryLocked()
			d.writeHealthLocked()
			d.publishLocked()
			return
		}
	}
	if err := setSelector("block"); err != nil {
		d.health = "degraded"
		d.healthMsg = "Нет доступных выходов через WARP; не удалось включить блокировку: " + err.Error()
	} else {
		d.health = "down"
		d.healthMsg = "Нет доступных выходов через WARP"
	}
	d.activeID = ""
	d.activeTag = "block"
	if d.state.Reserve == "" && d.state.Primary != "" && d.primaryFails >= threshold && (d.search == nil || !d.search.Searching) {
		old := d.state.Primary
		d.state.Primary = ""
		d.state.Slots[old] = model.SlotState{}
		d.kernel.TeardownSlot(old)
		d.ifaceUp[old] = false
		d.ifaceEndpoint[old] = ""
		d.stateVersion++
		if err := store.SaveState(d.state); err != nil {
			log.Printf("save state: %v", err)
		}
		d.startSearchLocked(old, "Основной WARP-канал не отвечает, резерва нет. Ищем новый основной канал.")
		d.primaryFails = 0
		d.activeFails = 0
		d.recoverCount = 0
	}
	d.writeHealthLocked()
	d.publishLocked()
}

func (d *Daemon) writeHealthLocked() {
	_ = os.MkdirAll(store.RunDir, 0700)
	var b strings.Builder
	fmt.Fprintf(&b, "state=%s\nchecked=%s\nprofile=%s\nendpoint=%s\nwarp=%s\n", d.health, d.checked, d.state.Primary, d.state.Slots[d.state.Primary].Endpoint, d.activeTag)
	tmp := filepath.Join(store.RunDir, "health.tmp")
	if err := os.WriteFile(tmp, []byte(b.String()), 0600); err == nil {
		_ = os.Rename(tmp, filepath.Join(store.RunDir, "health"))
	}
}

func (d *Daemon) promoteReserveLocked(ctx context.Context, reason string) error {
	st := d.state
	if st.Primary == "" {
		return errors.New("нет основного WARP-канала")
	}
	if st.Reserve == "" || st.Slots[st.Reserve].Endpoint == "" {
		return errors.New("резервный WARP-канал отсутствует")
	}
	if !d.slotOK[st.Reserve] {
		return errors.New("резервный WARP-канал сейчас не отвечает")
	}
	if !d.kernel.SlotReady(st.Reserve) {
		return errors.New("резервный WARP-канал не поднят в ядре")
	}
	newP := st.Reserve
	oldP := st.Primary
	id := d.firstWorkingID(newP, st.Vless)
	tag := "block"
	if id != "" {
		tag = outboundTag(id, newP)
	}
	if d.sb != nil {
		if err := selectorSet(ctx, d.settings, tag); err != nil {
			return fmt.Errorf("не удалось переключить трафик: %v", err)
		}
	}
	st.Primary = newP
	st.Reserve = ""
	st.Slots[oldP] = model.SlotState{}
	d.kernel.TeardownSlot(oldP)
	d.ifaceUp[oldP] = false
	d.ifaceEndpoint[oldP] = ""
	d.stateVersion++
	if err := store.SaveState(st); err != nil {
		log.Printf("save state: %v", err)
	}
	d.activeID = id
	d.activeTag = tag
	if id != "" {
		d.health = "up"
		d.healthMsg = ""
	} else if len(st.Vless) == 0 {
		d.health = "degraded"
		d.healthMsg = "Основной WARP-канал переключён на резерв; нет добавленных VLESS-ссылок"
	} else {
		d.health = "degraded"
		d.healthMsg = "Основной WARP-канал переключён на резерв; VLESS-выход через него ещё не подтверждён"
	}
	d.primaryFails = 0
	d.activeFails = 0
	d.recoverCount = 0
	d.writeHealthLocked()
	log.Printf("WARP roles: primary %s -> %s, slot %s cleared (%s)", oldP, newP, oldP, reason)
	d.recordActionLocked("switch", fmt.Sprintf("WARP: основной канал %s → %s (%s)", oldP, newP, reason))
	d.startSearchLocked(oldP, reason)
	return nil
}

func (d *Daemon) SwitchToReserve() error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.promoteReserveLocked(d.ctx, "Ручной переход на резерв. Старый основной удалён; ищем новый резерв."); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) replaceReserveLocked(reason string) error {
	st := d.state
	if st.Primary == "" {
		return errors.New("нет основного WARP-канала")
	}
	if d.search != nil && d.search.Searching {
		return errors.New("поиск нового резерва уже идёт")
	}
	slot := st.Reserve
	if slot == "" {
		slot = otherSlot(st.Primary)
	}
	if slot == st.Primary {
		slot = otherSlot(st.Primary)
	}
	if st.Slots[slot].Endpoint != "" {
		st.Slots[slot] = model.SlotState{}
		d.kernel.TeardownSlot(slot)
		d.ifaceUp[slot] = false
		d.ifaceEndpoint[slot] = ""
	}
	st.Reserve = ""
	d.stateVersion++
	if err := store.SaveState(st); err != nil {
		log.Printf("save state: %v", err)
	}
	d.startSearchLocked(slot, reason)
	return nil
}

func (d *Daemon) ReplaceReserve() error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.replaceReserveLocked("Резерв заменяется вручную. Основной канал продолжает работать, ищем новый резерв."); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) DeleteReserve() error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.replaceReserveLocked("Резервный канал удалён. Основной продолжает работать, ищем новый резерв."); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) DeletePrimary() error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	st := d.state
	if st.Primary == "" {
		return errors.New("основного WARP-канала нет")
	}
	if st.Reserve != "" {
		if err := d.promoteReserveLocked(d.ctx, "Основной WARP-канал удалён. Трафик переведён на резерв, ищем новый резерв."); err != nil {
			return err
		}
	} else {
		if d.search != nil && d.search.Searching {
			return errors.New("поиск нового резерва уже идёт")
		}
		old := st.Primary
		st.Primary = ""
		st.Slots[old] = model.SlotState{}
		d.kernel.TeardownSlot(old)
		d.ifaceUp[old] = false
		d.ifaceEndpoint[old] = ""
		d.activeID = ""
		d.activeTag = ""
		d.health = "down"
		d.healthMsg = "Основной канал удалён, резерва нет — ищем новый основной"
		d.stateVersion++
		if err := store.SaveState(st); err != nil {
			log.Printf("save state: %v", err)
		}
		d.startSearchLocked(old, "Основной WARP-канал удалён, резерв отсутствует. Ищем новый основной канал.")
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) startSearchLocked(targetSlot, reason string) {
	d.searchGen++
	gen := d.searchGen
	d.searchRetryAfter = time.Time{}
	d.reserveFail = 0
	if d.searchCancel != nil {
		d.searchCancel()
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.searchCancel = cancel
	ports := len(splitFields(d.settings.WarpScanPorts))
	total := len(d.endpoints) + (len(scanPrefixes(d.settings.WarpScanPools))+d.settings.WarpScanSample)*(ports+1)
	if total < len(d.endpoints) {
		total = len(d.endpoints)
	}
	d.search = &SearchProgress{Searching: true, Total: total, Note: reason}
	log.Printf("search started: target=%s total=%d reason=%s", targetSlot, len(d.endpoints), reason)
	go d.runSearch(ctx, gen, targetSlot, reason)
}

func (d *Daemon) updateSearchProgress(gen, done, total int, endpoint, note string) {
	d.mu.Lock()
	if gen == d.searchGen && d.search != nil && d.search.Searching {
		d.search.Done = done
		d.search.Total = total
		d.search.Endpoint = endpoint
		if note != "" {
			d.search.Note = note
		}
		d.publishLocked()
	}
	d.mu.Unlock()
}

func (d *Daemon) finishSearchLocked(gen int, errText string) {
	if gen != d.searchGen || d.search == nil {
		return
	}
	d.search.Searching = false
	d.search.Error = errText
	if d.search.Done > 0 {
		d.search.Total = d.search.Done
	}
	if errText != "" {
		d.search.Note = ""
		d.searchRetryAfter = time.Now().Add(30 * time.Second)
	}
	d.publishLocked()
}

func sortChannelResults(results []model.ChannelResult) []model.ChannelResult {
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
	return sorted
}

func (d *Daemon) runSearch(ctx context.Context, gen int, targetSlot, reason string) {
	d.searchMu.Lock()
	defer d.searchMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	d.mu.Lock()
	var rawURL string
	if d.activeID != "" {
		for _, e := range d.state.Vless {
			if e.ID == d.activeID {
				rawURL = e.URL
				break
			}
		}
	}
	if rawURL == "" && len(d.state.Vless) > 0 {
		rawURL = d.state.Vless[0].URL
	}
	warp := d.warp
	endpoints := append([]string(nil), d.endpoints...)
	var v *VLESS
	if rawURL != "" {
		v, _ = ParseVLESS(rawURL)
	}
	measure := false
	if v != nil {
		for _, slot := range []string{"a", "b"} {
			if !d.slotOK[slot] || d.probes[slot] == nil {
				continue
			}
			for _, e := range d.state.Vless {
				if d.probes[slot][e.ID] {
					measure = true
					break
				}
			}
			if measure {
				break
			}
		}
	}
	d.mu.Unlock()
	if warp == nil || (len(endpoints) == 0 && len(scanPrefixes(d.settings.WarpScanPools)) == 0) {
		d.mu.Lock()
		d.finishSearchLocked(gen, "Нет списка WARP-эндпоинтов для поиска")
		d.mu.Unlock()
		return
	}
	results := d.reconScan(ctx, gen, v, warp, endpoints, measure)
	if ctx.Err() != nil {
		return
	}
	if len(results) == 0 {
		d.mu.Lock()
		d.finishSearchLocked(gen, "Нет проверенных кандидатов")
		d.mu.Unlock()
		return
	}
	for _, res := range results {
		log.Printf("search %s ok=%v speed=%.2f Mbps latency=%d ms loss=%d rtt=%d torn=%v mask=%s error=%s", res.Endpoint, res.OK, res.SpeedMbps, res.LatencyMS, res.LossPct, res.RTTms, res.Torn, res.Mask, res.Error)
	}
	sorted := sortChannelResults(results)
	d.mu.Lock()
	for _, r := range results {
		d.channels[r.Endpoint] = r
	}
	d.saveChannelsLocked()
	d.mu.Unlock()

	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	if ctx.Err() != nil || gen != d.searchGen || d.search == nil {
		d.mu.Unlock()
		return
	}
	primEp := ""
	if d.state.Primary != "" {
		primEp = d.state.Slots[d.state.Primary].Endpoint
	}
	slot := targetSlot
	if d.state.Primary == "" {
		if slot != "a" && slot != "b" {
			slot = "a"
		}
	} else {
		if slot == "" || slot == d.state.Primary || d.state.Slots[slot].Endpoint != "" {
			slot = otherSlot(d.state.Primary)
		}
		if d.state.Slots[slot].Endpoint != "" {
			d.finishSearchLocked(gen, "Свободного слота для нового канала нет")
			d.mu.Unlock()
			return
		}
	}
	chosen := model.ChannelResult{}
	for _, r := range sorted {
		if r.OK && r.Endpoint != primEp {
			chosen = r
			break
		}
	}
	if chosen.Endpoint == "" {
		d.finishSearchLocked(gen, "Подходящий кандидат в резерв не найден")
		d.mu.Unlock()
		return
	}
	d.mu.Unlock()

	if chosen.Mask != "" {
		d.persistMask(chosen.Mask)
	}
	slotErr := d.kernel.SetupSlot(slot, chosen.Endpoint)
	d.mu.Lock()
	if slotErr != nil || ctx.Err() != nil || gen != d.searchGen || d.search == nil {
		if slotErr == nil {
			d.kernel.TeardownSlot(slot)
		}
		if ctx.Err() == nil && gen == d.searchGen && d.search != nil {
			if slotErr != nil {
				d.finishSearchLocked(gen, "Не удалось поднять найденный канал: "+slotErr.Error())
			} else {
				d.finishSearchLocked(gen, "Поиск отменён")
			}
		}
		d.mu.Unlock()
		return
	}
	candidate := chosen.Endpoint
	d.state.Slots[slot] = model.SlotState{Endpoint: candidate}
	d.assignGraceUntil = time.Now().Add(15 * time.Second)
	d.reserveFail = 0
	d.primaryFails = 0
	if d.state.Primary == "" {
		d.state.Primary = slot
		if other := otherSlot(slot); d.state.Slots[other].Endpoint != "" {
			d.state.Reserve = other
		} else {
			d.state.Reserve = ""
		}
	} else if slot != d.state.Primary {
		d.state.Reserve = slot
	}
	d.ifaceUp[slot] = true
	d.ifaceEndpoint[slot] = candidate
	d.slotOK[slot] = true
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		log.Printf("save state: %v", err)
	}
	d.search.Searching = false
	d.searchRetryAfter = time.Time{}
	d.search.Error = ""
	d.search.Note = ""
	d.search.Candidate = candidate
	if d.search.Total < d.search.Done {
		d.search.Total = d.search.Done
	}
	d.search.Done = d.search.Total
	delete(d.channels, candidate)
	delete(d.telemetryTried, candidate)
	log.Printf("search complete: %s assigned to slot %s", candidate, slot)
	d.recordActionLocked("search", fmt.Sprintf("Найден рабочий эндпоинт %s для слота %s", candidate, slot))
	d.selfCheckNext = time.Time{}
	d.colonyNext = time.Time{}
	d.publishLocked()
	d.signalWake()
	d.mu.Unlock()
}

func (d *Daemon) saveChannelsLocked() {
	vals := make([]model.ChannelResult, 0, len(d.channels))
	for _, r := range d.channels {
		vals = append(vals, r)
	}
	if err := store.SaveChannels(vals); err != nil {
		log.Printf("save channels: %v", err)
	}
}

func (d *Daemon) vlessURLForSlotLocked(slot string) string {
	if slot == "" || len(d.state.Vless) == 0 {
		return ""
	}
	if slot == d.state.Primary && d.activeID != "" {
		for _, e := range d.state.Vless {
			if e.ID == d.activeID {
				return e.URL
			}
		}
	}
	for _, e := range d.state.Vless {
		if d.probes[slot] != nil && d.probes[slot][e.ID] {
			return e.URL
		}
	}
	return d.state.Vless[0].URL
}

func (d *Daemon) maybeStartTelemetryLocked() {
	if !d.enabled || d.telemetryInFlight || (d.search != nil && d.search.Searching) {
		return
	}
	var slot, endpoint, rawURL string
	for _, candidate := range []string{d.state.Primary, d.state.Reserve} {
		if candidate == "" {
			continue
		}
		ep := d.state.Slots[candidate].Endpoint
		if ep == "" {
			continue
		}
		if r, ok := d.channels[ep]; ok && r.OK && r.SpeedMbps > 0 && r.LatencyMS > 0 {
			continue
		}
		if t := d.telemetryTried[ep]; !t.IsZero() && time.Since(t) < 60*time.Second {
			continue
		}
		url := d.vlessURLForSlotLocked(candidate)
		if url == "" {
			continue
		}
		slot, endpoint, rawURL = candidate, ep, url
		break
	}
	if endpoint == "" {
		return
	}
	d.telemetryInFlight = true
	d.telemetryTried[endpoint] = time.Now()
	ctx, cancel := context.WithCancel(d.ctx)
	d.telemetryCancel = cancel
	go d.runTelemetry(ctx, slot, endpoint, rawURL)
}

func (d *Daemon) runTelemetry(ctx context.Context, slot, endpoint, rawURL string) {
	defer func() {
		d.mu.Lock()
		d.telemetryInFlight = false
		d.telemetryCancel = nil
		d.mu.Unlock()
		d.signalWake()
	}()
	v, err := ParseVLESS(rawURL)
	if err != nil {
		return
	}
	d.searchMu.Lock()
	defer d.searchMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	res := measureLiveEndpoint(ctx, slot, endpoint, v, d.settings)
	if !res.OK {
		log.Printf("telemetry slot=%s %s: error=%s", slot, endpoint, res.Error)
		return
	}
	log.Printf("telemetry slot=%s %s: %.2f Mbps, %d ms", slot, endpoint, res.SpeedMbps, res.LatencyMS)
	d.mu.Lock()
	if d.enabled && d.state.Slots[slot].Endpoint == endpoint {
		d.channels[endpoint] = res
		d.saveChannelsLocked()
		d.publishLocked()
	}
	d.mu.Unlock()
}

func (d *Daemon) AddVless(raw string) error {
	if _, err := ParseVLESS(raw); err != nil {
		return err
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.Vless = append(d.state.Vless, model.VLESSEntry{ID: store.NewID(), URL: strings.TrimSpace(raw)})
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) DeleteVless(id string) error {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	idx := -1
	for i, e := range d.state.Vless {
		if e.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("ссылка не найдена")
	}
	d.state.Vless = append(d.state.Vless[:idx], d.state.Vless[idx+1:]...)
	if d.activeID == id {
		d.activeID = ""
		d.activeTag = ""
	}
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}

func (d *Daemon) MoveVless(id string, dir int) error {
	if dir != -1 && dir != 1 {
		return errors.New("направление перемещения должно быть -1 или 1")
	}
	d.opMu.Lock()
	defer d.opMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	idx := -1
	for i, e := range d.state.Vless {
		if e.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("ссылка не найдена")
	}
	to := idx + dir
	if to < 0 || to >= len(d.state.Vless) {
		return errors.New("ссылка уже на краю списка")
	}
	d.state.Vless[idx], d.state.Vless[to] = d.state.Vless[to], d.state.Vless[idx]
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		return err
	}
	d.publishLocked()
	d.signalWake()
	return nil
}
