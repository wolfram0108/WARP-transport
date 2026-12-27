package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

type ActionRecord struct {
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

type WatchdogSlotInfo struct {
	Slot     string `json:"slot"`
	Endpoint string `json:"endpoint,omitempty"`
	Since    int64  `json:"since"`
	Tries    int    `json:"tries"`
	Last     int64  `json:"last"`
	Minutes  int    `json:"minutes"`
}

type WatchdogInfo struct {
	Enabled   bool               `json:"enabled"`
	Minutes   int                `json:"minutes"`
	Attempts  int                `json:"attempts"`
	KeysAfter int                `json:"keys_after"`
	Dead      []WatchdogSlotInfo `json:"dead,omitempty"`
	LastCheck string             `json:"last_check,omitempty"`
	Note      string             `json:"note,omitempty"`
	Log       []ActionRecord     `json:"log,omitempty"`
}

type PathInfo struct {
	Slot    string `json:"slot"`
	Colony  string `json:"colony,omitempty"`
	Country string `json:"country,omitempty"`
	Checked string `json:"checked,omitempty"`
	Error   string `json:"error,omitempty"`
}

type SelfCheckInfo struct {
	State    string `json:"state"`
	Checked  string `json:"checked,omitempty"`
	ExitIP   string `json:"exit_ip,omitempty"`
	DirectIP string `json:"direct_ip,omitempty"`
	Warp     string `json:"warp,omitempty"`
	Message  string `json:"message,omitempty"`
}

func actionsFilePath() string {
	return filepath.Join(store.Dir, "actions.log")
}

func loadActions() []ActionRecord {
	f, err := os.Open(actionsFilePath())
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []ActionRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var rec ActionRecord
		if json.Unmarshal(sc.Bytes(), &rec) == nil && rec.Time != "" {
			out = append(out, rec)
		}
	}
	if len(out) > 100 {
		out = out[len(out)-100:]
	}
	return out
}

func appendActionFile(rec ActionRecord) {
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	_ = os.MkdirAll(store.Dir, 0700)
	f, err := os.OpenFile(actionsFilePath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

// recordActionLocked appends an automatic action to the in-memory journal and
// its append-only file. Caller holds d.mu.
func (d *Daemon) recordActionLocked(kind, msg string) {
	rec := ActionRecord{Time: time.Now().UTC().Format(time.RFC3339), Kind: kind, Message: msg}
	d.actions = append(d.actions, rec)
	if len(d.actions) > 100 {
		d.actions = d.actions[len(d.actions)-100:]
	}
	if kind == "watchdog" || kind == "keys" || kind == "mask" {
		d.watchdogLog = append(d.watchdogLog, rec)
		if len(d.watchdogLog) > 20 {
			d.watchdogLog = d.watchdogLog[len(d.watchdogLog)-20:]
		}
	}
	appendActionFile(rec)
	log.Printf("action[%s]: %s", kind, msg)
}

func (d *Daemon) watchdogInfoLocked() WatchdogInfo {
	info := WatchdogInfo{
		Enabled: d.settings.WatchdogMinutes > 0, Minutes: d.settings.WatchdogMinutes,
		Attempts: d.settings.WatchdogAttempts, KeysAfter: d.settings.WatchdogKeysAfter,
		Note: d.watchdogNote, Log: append([]ActionRecord(nil), d.watchdogLog...),
	}
	if !d.watchdogLast.IsZero() {
		info.LastCheck = d.watchdogLast.UTC().Format(time.RFC3339)
	}
	now := time.Now().Unix()
	for _, slot := range []string{"a", "b"} {
		ws, ok := d.watchdog.Slots[slot]
		if !ok {
			continue
		}
		ep := ""
		if d.state != nil {
			ep = d.state.Slots[slot].Endpoint
		}
		mins := 0
		if now > ws.Since {
			mins = int((now - ws.Since) / 60)
		}
		info.Dead = append(info.Dead, WatchdogSlotInfo{Slot: slot, Endpoint: ep, Since: ws.Since, Tries: ws.Tries, Last: ws.Last, Minutes: mins})
	}
	return info
}

func (d *Daemon) pathsLocked() []PathInfo {
	out := make([]PathInfo, 0, len(d.colony))
	for _, slot := range []string{"a", "b"} {
		if p, ok := d.colony[slot]; ok {
			out = append(out, p)
		}
	}
	return out
}

func directInternetOK(ctx context.Context, s store.Settings) bool {
	u, err := url.Parse(s.ProbeHealthURL)
	if err != nil || u.Host == "" {
		return true
	}
	host := u.Hostname()
	if net.ParseIP(host) == nil {
		ips, lookupErr := lookupPublicHost(ctx, s, host)
		if lookupErr != nil || len(ips) == 0 {
			return false
		}
		host = ips[0]
	}
	if !strings.Contains(host, ":") {
		if u.Scheme == "https" {
			host += ":443"
		} else {
			host += ":80"
		}
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// maybeWatchdog advances the degradation watchdog. A slot that stays dead for
// the configured threshold triggers one bounded repair attempt (new endpoint
// search, and after N attempts a new official registration).
func (d *Daemon) maybeWatchdog(ctx context.Context) {
	d.mu.Lock()
	s := d.settings
	if s.WatchdogMinutes <= 0 || s.WatchdogAttempts <= 0 || !d.enabled || d.warp == nil || d.health == "stopped" || d.probeAt == "" {
		d.mu.Unlock()
		return
	}
	now := time.Now()
	if !d.watchdogNext.IsZero() && now.Before(d.watchdogNext) {
		d.mu.Unlock()
		return
	}
	d.watchdogNext = now.Add(5 * time.Second)
	d.watchdogLast = now
	if d.watchdog.Slots == nil {
		d.watchdog.Slots = map[string]model.WatchSlot{}
	}
	threshold := time.Duration(s.WatchdogMinutes) * time.Minute
	anyAssigned := false
	anyAlive := false
	var eligible []string
	for _, slot := range []string{"a", "b"} {
		ep := ""
		if d.state != nil {
			ep = d.state.Slots[slot].Endpoint
		}
		if d.state != nil && (ep != "" || d.state.Primary == slot || d.state.Reserve == slot) {
			anyAssigned = true
		}
		if d.slotOK[slot] {
			anyAlive = true
			if _, ok := d.watchdog.Slots[slot]; ok {
				delete(d.watchdog.Slots, slot)
				_ = store.SaveWatchdog(d.watchdog)
				d.recordActionLocked("watchdog", fmt.Sprintf("WARP %s снова работает", slot))
			}
			continue
		}
		ws, ok := d.watchdog.Slots[slot]
		if !ok {
			ws = model.WatchSlot{Since: now.Unix()}
			d.watchdog.Slots[slot] = ws
			_ = store.SaveWatchdog(d.watchdog)
		}
		if now.Sub(time.Unix(ws.Since, 0)) < threshold {
			continue
		}
		if ws.Tries >= s.WatchdogAttempts {
			continue
		}
		if ws.Last > 0 && now.Sub(time.Unix(ws.Last, 0)) < threshold {
			continue
		}
		eligible = append(eligible, slot)
	}
	if len(eligible) == 0 {
		d.mu.Unlock()
		return
	}
	needNet := anyAssigned && !anyAlive
	d.mu.Unlock()
	if needNet && !directInternetOK(ctx, s) {
		d.mu.Lock()
		if d.watchdogNote != "нет интернета — подбор отложен" {
			d.watchdogNote = "нет интернета — подбор отложен"
			d.recordActionLocked("watchdog", "нет интернета — подбор отложен")
		}
		d.mu.Unlock()
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.watchdogNote = ""
	slot := eligible[0]
	ws := d.watchdog.Slots[slot]
	ws.Tries++
	ws.Last = time.Now().Unix()
	d.watchdog.Slots[slot] = ws
	_ = store.SaveWatchdog(d.watchdog)
	ep := d.state.Slots[slot].Endpoint
	d.state.Slots[slot] = model.SlotState{}
	if d.state.Primary == slot {
		d.state.Primary = ""
	}
	if d.state.Reserve == slot {
		d.state.Reserve = ""
	}
	d.kernel.TeardownSlot(slot)
	d.ifaceUp[slot] = false
	d.ifaceEndpoint[slot] = ""
	d.stateVersion++
	if err := store.SaveState(d.state); err != nil {
		log.Printf("save state: %v", err)
	}
	keysAfter := d.settings.WatchdogKeysAfter
	renew := keysAfter > 0 && ws.Tries > keysAfter
	reason := fmt.Sprintf("Сторож: WARP %s не работал %d мин — переподбор точки входа", slot, int(time.Since(time.Unix(ws.Since, 0)).Minutes()))
	if renew {
		reason += " с новыми ключами"
	}
	d.recordActionLocked("watchdog", fmt.Sprintf("WARP %s: попытка %d/%d, %s", slot, ws.Tries, d.settings.WatchdogAttempts, reason))
	if renew {
		go d.watchdogRenewAndSearch(slot, reason)
	} else {
		d.startSearchLocked(slot, reason)
	}
	_ = ep
}

// watchdogRenewAndSearch obtains a fresh profile through the official
// registration path only, then starts a normal endpoint search.
func (d *Daemon) watchdogRenewAndSearch(slot, reason string) {
	d.mu.Lock()
	s := d.settings
	health := d.health
	proxyPort := 0
	if health == "up" {
		proxyPort = s.ProxyPort
	}
	d.mu.Unlock()
	sess, err := registerWarpSession(s.ProvisionURLs, proxyPort, s)
	if err != nil && proxyPort != 0 {
		sess, err = registerWarpSession(s.ProvisionURLs, 0, s)
	}
	if err != nil {
		d.mu.Lock()
		d.recordActionLocked("keys", fmt.Sprintf("WARP %s: новые ключи не получены (%v)", slot, err))
		d.watchdogNote = "новые ключи не получены: " + err.Error()
		d.mu.Unlock()
	} else {
		d.mu.Lock()
		if d.warp != nil {
			nw := cloneWarpWithSession(d.warp, slot, sess)
			if werr := writeWarpFile(nw); werr != nil {
				d.recordActionLocked("keys", fmt.Sprintf("WARP %s: не удалось сохранить новые ключи (%v)", slot, werr))
			} else {
				d.warp = nw
				d.kernel.SetWarp(nw)
				d.recordActionLocked("keys", fmt.Sprintf("WARP %s: получены новые ключи официальной регистрацией", slot))
			}
		}
		d.mu.Unlock()
	}
	d.mu.Lock()
	if d.enabled {
		d.startSearchLocked(slot, reason)
	}
	d.mu.Unlock()
	d.signalWake()
}

func parseTraceBody(body string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k != "" {
			out[k] = v
		}
	}
	return out
}

func (d *Daemon) runSelfCheck(ctx context.Context, s store.Settings) {
	proxyURL, err := url.Parse(fmt.Sprintf("socks5://127.0.0.1:%d", s.ProxyPort))
	if err != nil {
		return
	}
	proxied := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	direct := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}}
	fetch := func(c *http.Client) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.SelfCheckURL, nil)
		if err != nil {
			return "", err
		}
		resp, err := c.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return string(b), nil
	}
	info := SelfCheckInfo{State: "error", Checked: time.Now().UTC().Format(time.RFC3339)}
	body, err := fetch(proxied)
	if err != nil {
		info.Message = "проверка через туннель не прошла: " + err.Error()
	} else {
		t := parseTraceBody(body)
		info.ExitIP = t["ip"]
		info.Warp = t["warp"]
		if dbody, derr := fetch(direct); derr == nil {
			dt := parseTraceBody(dbody)
			info.DirectIP = dt["ip"]
		}
		switch {
		case info.ExitIP != "" && info.DirectIP != "" && info.ExitIP == info.DirectIP && info.Warp != "on" && info.Warp != "plus":
			info.State = "leak"
			info.Message = "выход совпадает с адресом провайдера — трафик идёт мимо WARP"
		case info.Warp == "on" || info.Warp == "plus":
			info.State = "ok"
			info.Message = "трафик идёт через Cloudflare WARP"
		case info.ExitIP != "" && info.DirectIP != "" && info.ExitIP != info.DirectIP:
			info.State = "ok"
			info.Message = "выход отличается от адреса провайдера"
		default:
			info.State = "error"
			info.Message = "не удалось подтвердить выход через WARP"
		}
	}
	d.mu.Lock()
	prev := d.selfCheck
	d.selfCheck = info
	if info.State == "leak" {
		d.health = "degraded"
		d.healthMsg = info.Message
		d.writeHealthLocked()
	}
	if prev.State != info.State {
		d.recordActionLocked("selfcheck", info.State+": "+info.Message)
	}
	d.publishLocked()
	d.mu.Unlock()
}

func (d *Daemon) runColonyCheck(ctx context.Context, s store.Settings) {
	d.mu.Lock()
	slots := []struct {
		slot  string
		iface string
	}{}
	if d.ifaceUp["a"] && d.state.Slots["a"].Endpoint != "" {
		slots = append(slots, struct{ slot, iface string }{"a", s.IfaceA})
	}
	if d.ifaceUp["b"] && d.state.Slots["b"].Endpoint != "" {
		slots = append(slots, struct{ slot, iface string }{"b", s.IfaceB})
	}
	d.mu.Unlock()
	for _, sl := range slots {
		if ctx.Err() != nil {
			return
		}
		pi := PathInfo{Slot: sl.slot, Checked: time.Now().UTC().Format(time.RFC3339)}
		out, err := exec.CommandContext(ctx, "curl", "-s", "--interface", sl.iface, "--connect-timeout", "4", "--max-time", "8", s.ColonyURL).Output()
		if err != nil {
			pi.Error = err.Error()
		} else {
			var raw map[string]any
			if json.Unmarshal(out, &raw) == nil {
				pi.Colony = metaString(raw["colo"])
				pi.Country = metaString(raw["country"])
			} else {
				pi.Error = "не удалось разобрать ответ"
			}
		}
		if pi.Error == "" && pi.Colony == "" && s.SelfCheckURL != "" {
			out2, err2 := exec.CommandContext(ctx, "curl", "-s", "--interface", sl.iface, "--connect-timeout", "4", "--max-time", "8", s.SelfCheckURL).Output()
			if err2 == nil {
				tr := parseTraceBody(string(out2))
				pi.Colony = tr["colo"]
				pi.Country = tr["loc"]
			}
		}
		if pi.Error == "" && pi.Colony == "" {
			pi.Error = "колония не определена"
		}
		d.mu.Lock()
		if d.colony == nil {
			d.colony = map[string]PathInfo{}
		}
		old := d.colony[sl.slot]
		d.colony[sl.slot] = pi
		if pi.Error == "" && old.Error == "" && old.Colony != "" && old.Colony != pi.Colony {
			d.recordActionLocked("colony", fmt.Sprintf("WARP %s: колония изменилась %s → %s", sl.slot, old.Colony, pi.Colony))
		} else if pi.Error == "" && old.Error != "" {
			d.recordActionLocked("colony", fmt.Sprintf("WARP %s: путь снова проверяется, колония %s", sl.slot, pi.Colony))
		}
		d.publishLocked()
		d.mu.Unlock()
	}
}

func metaString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		for _, k := range []string{"iata", "cca2", "code"} {
			if s, ok := t[k].(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// maybePeriodicChecks launches the colony/path guard and the self-check on
// their configured periods.
func (d *Daemon) maybePeriodicChecks(ctx context.Context) {
	d.mu.Lock()
	if !d.enabled || d.health != "up" {
		d.mu.Unlock()
		return
	}
	now := time.Now()
	s := d.settings
	doColony := s.ColonyCheckMinutes > 0 && s.ColonyURL != "" && !d.colonyBusy && (d.colonyNext.IsZero() || !now.Before(d.colonyNext))
	doSelf := s.SelfCheckMinutes > 0 && s.SelfCheckURL != "" && !d.selfBusy && (d.selfCheckNext.IsZero() || !now.Before(d.selfCheckNext))
	if !doColony && !doSelf {
		d.mu.Unlock()
		return
	}
	if doColony {
		d.colonyBusy = true
		d.colonyNext = now.Add(time.Duration(s.ColonyCheckMinutes) * time.Minute)
	}
	if doSelf {
		d.selfBusy = true
		d.selfCheckNext = now.Add(time.Duration(s.SelfCheckMinutes) * time.Minute)
	}
	d.mu.Unlock()
	if doColony {
		go func() {
			defer func() { d.mu.Lock(); d.colonyBusy = false; d.mu.Unlock() }()
			d.runColonyCheck(ctx, s)
		}()
	}
	if doSelf {
		go func() {
			defer func() { d.mu.Lock(); d.selfBusy = false; d.mu.Unlock() }()
			d.runSelfCheck(ctx, s)
		}()
	}
}
