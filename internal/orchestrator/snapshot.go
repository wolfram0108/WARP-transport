package orchestrator

import (
	"fmt"
	"time"

	"warp-transport/internal/domain"
	"warp-transport/internal/history"
	"warp-transport/internal/vless"
)

func (o *Orchestrator) buildSnapshotLocked(now time.Time) Snapshot {
	p := o.machine.Persisted()
	pb := o.machine.ProfileBundle()
	search := o.machine.Search()
	running := p.Running
	snap := Snapshot{
		Version:    o.version,
		Vless:      []VlessInfo{},
		HistoryRev: o.historyRev,
	}

	// Transport state.
	tr := TransportInfo{Enabled: running, Autostart: p.Autostart}
	if o.startupErr != "" {
		tr.Enabled = false
		tr.State = "down"
		tr.Message = "Конфликт владения: " + o.startupErr
	} else if !running {
		tr.Enabled = false
		tr.State = "stopped"
	} else {
		primarySlot, primary := pickPrimary(p.Slots)
		standbyHealthy := false
		for _, s := range domain.Slots() {
			sl := p.Slots[s]
			if sl != nil && o.machine.ReserveReady(s) && s != primarySlot {
				standbyHealthy = true
			}
		}
		switch {
		case primary != nil && primary.State == domain.StateActive && primary.W == domain.CheckOK && primary.V == domain.CheckOK &&
			primary.VSlowStreak >= o.machine.Params().FailThresholdV:
			tr.State = "degraded"
			tr.Message = "Высокая задержка VLESS на основном канале"
		case primary != nil && primary.State == domain.StateActive && primary.W == domain.CheckOK && primary.V == domain.CheckOK && standbyHealthy:
			tr.State = "up"
		case primary != nil && primary.State == domain.StateActive && primary.W == domain.CheckOK && primary.V == domain.CheckOK:
			tr.State = "degraded"
			tr.Message = "Резерв готовится, активный канал работает"
		case search != nil || hasTransientSlot(p.Slots):
			tr.State = "starting"
			tr.Message = "Запуск и проверка каналов"
		default:
			tr.State = "down"
			tr.Message = "Нет рабочего канала"
		}
	}
	// Checked: latest known probe timestamp across slots.
	var last time.Time
	for _, s := range domain.Slots() {
		if sl := p.Slots[s]; sl != nil && sl.LastChecked.After(last) {
			last = sl.LastChecked
		}
	}
	if !last.IsZero() {
		tr.Checked = last.UTC().Format(time.RFC3339)
	}
	snap.Transport = tr

	// Provisioning state from immutable profiles.
	readyAll := pb.Current[domain.ProfileSlotA] != nil && pb.Current[domain.ProfileSlotB] != nil && pb.Current[domain.ProfileProbe] != nil
	if readyAll {
		pi := ProvisionInfo{State: "ready"}
		var issued, expires time.Time
		for _, role := range []domain.ProfileRole{domain.ProfileSlotA, domain.ProfileSlotB} {
			prof := pb.Current[role]
			if prof == nil {
				continue
			}
			if issued.IsZero() || (!prof.IssuedAt.IsZero() && prof.IssuedAt.Before(issued)) {
				issued = prof.IssuedAt
			}
			if !prof.ExpiresAt.IsZero() && (expires.IsZero() || prof.ExpiresAt.Before(expires)) {
				expires = prof.ExpiresAt
			}
		}
		if !issued.IsZero() {
			pi.IssuedAt = issued.UTC().Format(time.RFC3339)
		}
		if !expires.IsZero() {
			pi.ExpiresAt = expires.UTC().Format(time.RFC3339)
		}
		if ra, rp, re := o.machine.RefreshState(); !ra.IsZero() || rp != "" || re != "" {
			pi.RefreshAt = fmtSeconds(ra)
			pi.RefreshPath = rp
			pi.RefreshError = re
		}
		snap.Provisioning = pi
	} else {
		inFlight := false
		errMsg := ""
		for _, role := range domain.ProfileRoles() {
			if pb.Current[role] == nil {
				if o.machine.ProvisioningInFlight(role) {
					inFlight = true
				}
				if errMsg == "" {
					errMsg = o.machine.ProvisionError(role)
				}
			}
		}
		if errMsg != "" && !inFlight {
			snap.Provisioning = ProvisionInfo{State: "error", Message: "Не удалось зарегистрировать WARP-профиль: " + errMsg}
		} else {
			snap.Provisioning = ProvisionInfo{State: "pending", Message: "Регистрация WARP-профилей"}
		}
	}

	// Primary/reserve presentation derived from slot states (single source of truth).
	primarySlot, primary := pickPrimary(p.Slots)
	reserveSlot, reserve := pickReserve(p.Slots, primarySlot, primary)
	snap.Warp = WarpInfo{CanRestore: o.machine.CanRestore(), Searching: search != nil}
	if primary != nil {
		snap.Warp.Primary = o.channelInfo(primarySlot, primary, pb, running, now)
	}
	if reserve != nil {
		snap.Warp.Reserve = o.channelInfo(reserveSlot, reserve, pb, running, now)
	}
	if search != nil {
		snap.Warp.Search = &SearchProgress{
			Done: search.Done, Total: search.Total, Endpoint: search.Current,
			Note: search.Note, Error: search.Error,
		}
	}
	if search != nil && snap.Warp.Search != nil && snap.Warp.Search.Error == "" && o.machine.SearchError() != "" {
		snap.Warp.Search.Error = o.machine.SearchError()
	}

	// VLESS links (only non-secret fields).
	health, activeLink := o.machine.VlessLinkStatus()
	for i, l := range p.Vless {
		vi := VlessInfo{ID: l.ID, Primary: i == 0, Active: l.ID == activeLink && running, Healthy: true}
		if parsed, err := vless.Parse(l.URL); err == nil {
			pub := parsed.Public()
			vi.Protocol = pub.Protocol
			vi.Host, vi.Port, vi.Flow = pub.Host, pub.Port, pub.Flow
			vi.Security, vi.Insecure = pub.Security, pub.Insecure
		} else {
			vi.Host = "некорректная ссылка"
		}
		if h, ok := health[l.ID]; ok {
			vi.Healthy = h
		}
		snap.Vless = append(snap.Vless, vi)
	}

	// Connection info (frontend contract; same as previous backend).
	s := o.getSettings()
	proxy := fmt.Sprintf("socks5://127.0.0.1:%d", s.ProxyPort)
	snap.Connection = ConnectionInfo{
		ProxyType: "socks5", ProxyURL: proxy, ProxyAddress: proxy,
		DNSType: "udp", DNSAddress: s.DNSListen, DNSPort: s.DNSListenPort,
		Raw: fmt.Sprintf("PROXY_TYPE=socks5\nPROXY_URL=%s\nDNS_TYPE=udp\nDNS_ADDRESS=%s\nDNS_PORT=%d", proxy, s.DNSListen, s.DNSListenPort),
	}
	return snap
}

func hasTransientSlot(slots map[domain.SlotID]*domain.Slot) bool {
	for _, s := range domain.Slots() {
		if sl := slots[s]; sl != nil {
			switch sl.State {
			case domain.StateOpening, domain.StateVerifying, domain.StateWarpReady, domain.StateVerifyingV,
				domain.StateActivating, domain.StateDraining, domain.StateClosing, domain.StateStandby:
				return true
			}
		}
	}
	return false
}

// pickPrimary chooses the visible primary channel: Active, then Activating,
// then a lone Standby, then slot A among preparing slots.
func pickPrimary(slots map[domain.SlotID]*domain.Slot) (domain.SlotID, *domain.Slot) {
	for _, state := range []domain.SessionState{domain.StateActive, domain.StateActivating} {
		for _, s := range domain.Slots() {
			if sl := slots[s]; sl != nil && sl.State == state && sl.Endpoint != "" {
				return s, sl
			}
		}
	}
	a, b := slots[domain.SlotA], slots[domain.SlotB]
	visible := func(sl *domain.Slot) bool {
		return sl != nil && sl.Endpoint != "" && sl.State != domain.StateDraining && sl.State != domain.StateClosing && sl.State != domain.StateEmpty
	}
	if visible(a) && !visible(b) {
		return domain.SlotA, a
	}
	if visible(b) && !visible(a) {
		return domain.SlotB, b
	}
	if visible(a) && visible(b) {
		if a.State == domain.StateStandby && b.State != domain.StateStandby {
			return domain.SlotA, a
		}
		if b.State == domain.StateStandby && a.State != domain.StateStandby {
			return domain.SlotB, b
		}
		return domain.SlotA, a
	}
	return "", nil
}

func pickReserve(slots map[domain.SlotID]*domain.Slot, primarySlot domain.SlotID, primary *domain.Slot) (domain.SlotID, *domain.Slot) {
	visible := func(sl *domain.Slot) bool {
		return sl != nil && sl.Endpoint != "" && sl.State != domain.StateDraining && sl.State != domain.StateClosing && sl.State != domain.StateEmpty
	}
	if primary != nil {
		// While a Standby is being promoted (Activating), it is shown as
		// primary only if there is no Active; the old Active stays primary
		// until the new selector is applied.
		for _, s := range domain.Slots() {
			if s == primarySlot {
				continue
			}
			if sl := slots[s]; visible(sl) {
				return s, sl
			}
		}
		return "", nil
	}
	// No primary visible: reserve is not shown separately.
	return "", nil
}

func (o *Orchestrator) channelInfo(slot domain.SlotID, sl *domain.Slot, pb domain.ProfileBundle, running bool, now time.Time) *ChannelInfo {
	ci := &ChannelInfo{Slot: string(slot), Endpoint: sl.Endpoint}
	switch {
	case !running:
		ci.State = "stopped"
	case sl.State == domain.StateActive || sl.State == domain.StateActivating:
		ci.State = "working"
	case sl.State == domain.StateStandby && o.machine.Params().ReserveReady(sl, now):
		ci.State = "ready"
	case sl.State == domain.StateDraining || sl.State == domain.StateClosing:
		ci.State = "down"
	default:
		ci.State = "starting"
	}
	if sl.WLatencyMS > 0 {
		v := sl.WLatencyMS
		ci.LatencyMS = &v
	}
	if !sl.LastChecked.IsZero() {
		ci.Checked = sl.LastChecked.UTC().Format(time.RFC3339)
	}
	if o.hist != nil && sl.Endpoint != "" {
		ci.UptimeSeconds = o.hist.Uptime(sl.Endpoint, now)
	}
	if prof := pb.Current[slot.ProfileRole()]; prof != nil {
		if !prof.IssuedAt.IsZero() {
			ci.IssuedAt = prof.IssuedAt.UTC().Format(time.RFC3339)
		}
		if !prof.ExpiresAt.IsZero() {
			ci.ExpiresAt = prof.ExpiresAt.UTC().Format(time.RFC3339)
		}
	}
	if o.machine != nil {
		if ra, rp, re := o.machine.RefreshState(); !ra.IsZero() || rp != "" || re != "" {
			ci.RefreshAt = fmtSeconds(ra)
			ci.RefreshPath = rp
			ci.RefreshError = re
		}
	}
	return ci
}

// Snapshot returns the current frontend state.
func (o *Orchestrator) Snapshot() Snapshot {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buildSnapshotLocked(time.Now().UTC())
}

// Availability returns latency/availability history for an endpoint.
func (o *Orchestrator) Availability(endpoint, rangeKey string, now time.Time) history.Response {
	o.mu.Lock()
	p := o.machine.Persisted()
	h := o.hist
	if endpoint == "" {
		if _, a := pickPrimary(p.Slots); a != nil {
			endpoint = a.Endpoint
		}
	}
	o.mu.Unlock()
	if h == nil {
		return history.Response{Endpoint: endpoint, Range: rangeKey, GeneratedAt: now.UTC().Unix()}
	}
	return h.Query(endpoint, rangeKey, now.UTC())
}
