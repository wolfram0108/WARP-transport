package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/discovery"
	"warp-transport/internal/domain"
	"warp-transport/internal/logutil"
	"warp-transport/internal/provision"
	"warp-transport/internal/settings"
	"warp-transport/internal/vless"
)

// SettingsView returns the public settings payload.
func (o *Orchestrator) SettingsView() SettingsPayload {
	return payloadFromSettings(o.getSettings())
}

func validateSettings(p SettingsPayload) error {
	if p.ProxyPort < 1 || p.ProxyPort > 65535 {
		return errors.New("PROXY_PORT: порт должен быть от 1 до 65535")
	}
	if p.DNSListenPort < 1 || p.DNSListenPort > 65535 {
		return errors.New("DNS_PORT: порт должен быть от 1 до 65535")
	}
	if strings.TrimSpace(p.DNSListen) == "" {
		return errors.New("DNS_LISTEN: адрес обязателен")
	}
	if p.MTU < 576 || p.MTU > 1500 {
		return errors.New("MTU: значение должно быть от 576 до 1500")
	}
	if p.CheckInterval < 1 || p.CheckInterval > 86400 {
		return errors.New("CHECK_INTERVAL: значение вне допустимого диапазона")
	}
	if p.FailThreshold < 1 || p.FailThreshold > 100 {
		return errors.New("CHECK_FAIL_THRESHOLD: значение вне допустимого диапазона")
	}
	if p.ProvisionRetrySeconds < 1 || p.ProvisionRetrySeconds > 86400 {
		return errors.New("PROVISION_RETRY_SECONDS: значение вне допустимого диапазона")
	}
	if p.ProvisionAttempts < 1 || p.ProvisionAttempts > 100 {
		return errors.New("PROVISION_ATTEMPTS: значение вне допустимого диапазона")
	}
	if strings.TrimSpace(p.WarpEndpointHost) == "" {
		return errors.New("WARP_ENDPOINT_HOST: домен обязателен")
	}
	ports := strings.Fields(p.WarpEndpointPorts)
	if len(ports) == 0 {
		return errors.New("WARP_ENDPOINT_PORTS: укажите хотя бы один порт")
	}
	for _, port := range ports {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("WARP_ENDPOINT_PORTS: укажите порты 1..65535 через пробел")
		}
	}
	probeURLs := map[string]string{
		"PROBE_HEALTH_URL": p.ProbeHealthURL,
		"PROBE_SPEED_URL":  strings.ReplaceAll(p.ProbeSpeedURL, "%d", "1024"),
	}
	for name, raw := range probeURLs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s: нужен корректный HTTP(S)-адрес", name)
		}
	}
	if p.LogMaxBytes < 1024 || p.LogMaxBytes > 1<<30 {
		return errors.New("LOG_MAX_BYTES: значение вне допустимого диапазона")
	}
	if p.LogKeep < 1 || p.LogKeep > 100 {
		return errors.New("LOG_KEEP: значение вне допустимого диапазона")
	}
	if p.AvailabilityMaxBytes < 1024 || p.AvailabilityMaxBytes > 1<<30 {
		return errors.New("AVAIL_LOG_MAX_BYTES: значение вне допустимого диапазона")
	}
	if p.AvailabilityKeep < 1 || p.AvailabilityKeep > 100 {
		return errors.New("AVAIL_LOG_KEEP: значение вне допустимого диапазона")
	}
	for name, v := range map[string]int{
		"AMNEZIA_JC": p.AmneziaJC, "AMNEZIA_JMIN": p.AmneziaJmin, "AMNEZIA_JMAX": p.AmneziaJmax,
		"AMNEZIA_H1": p.AmneziaH1, "AMNEZIA_H2": p.AmneziaH2, "AMNEZIA_H3": p.AmneziaH3, "AMNEZIA_H4": p.AmneziaH4,
	} {
		if v < 1 || v > 65535 {
			return fmt.Errorf("%s: значение вне допустимого диапазона", name)
		}
	}
	if p.AmneziaJmin > p.AmneziaJmax {
		return errors.New("AMNEZIA_JMIN не может быть больше AMNEZIA_JMAX")
	}
	headers := map[int]bool{p.AmneziaH1: true, p.AmneziaH2: true, p.AmneziaH3: true, p.AmneziaH4: true}
	if len(headers) != 4 {
		return errors.New("AMNEZIA_H1..H4 должны быть разными")
	}
	if len(p.ControlPlane) == 0 {
		return errors.New("control_plane: нужен хотя бы один адрес регистрации")
	}
	for i, raw := range p.ControlPlane {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Path == "" {
			return fmt.Errorf("control_plane[%d]: нужен корректный HTTPS-адрес", i)
		}
	}
	return nil
}

// UpdateSettings validates, persists and applies settings. Engine-affecting
// changes are applied by reconfiguring and restarting the engine through the
// owning event loop.
func (o *Orchestrator) UpdateSettings(p SettingsPayload) error {
	if err := validateSettings(p); err != nil {
		return err
	}
	old := o.getSettings()
	next := applyPayload(old, p)
	cleaned := make([]string, 0, len(p.ControlPlane))
	for _, u := range p.ControlPlane {
		cleaned = append(cleaned, strings.TrimSpace(u))
	}
	next.ControlPlane = cleaned
	oldControl, readErr := os.ReadFile(settings.ControlPlaneFile)
	hadControl := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("чтение control_plane: %w", readErr)
	}
	if err := settings.SaveControlPlane(cleaned); err != nil {
		return fmt.Errorf("сохранение control_plane: %w", err)
	}
	if err := settings.Save(next); err != nil {
		var rollbackErr error
		if hadControl {
			rollbackErr = os.WriteFile(settings.ControlPlaneFile, oldControl, 0644)
		} else {
			rollbackErr = os.Remove(settings.ControlPlaneFile)
			if os.IsNotExist(rollbackErr) {
				rollbackErr = nil
			}
		}
		if rollbackErr != nil {
			return fmt.Errorf("сохранение настроек: %w; откат control_plane: %v", err, rollbackErr)
		}
		return fmt.Errorf("сохранение настроек: %w", err)
	}
	o.cfgMu.Lock()
	o.settings = next
	o.provider = provision.NewProvider(next)
	o.worker = discovery.NewWorker(o.kernel, next)
	o.cfgMu.Unlock()
	logutil.UpdateDefaultLimits(next.LogMaxBytes, next.LogKeep)
	o.rec.SetLimits(next.LogMaxBytes, next.LogKeep)
	if o.hist != nil {
		o.hist.SetLimits(next.AvailabilityMaxBytes, next.AvailabilityKeep)
	}
	o.engineMu.Lock()
	o.engine.UpdateSettings(next)
	o.engineMu.Unlock()

	o.mu.Lock()
	o.machine.SetParams(paramsFromSettings(next))
	effects := o.machine.Apply(core.EvTick{Now: time.Now().UTC()})
	for _, j := range o.machine.TakeJournal() {
		o.rec.Write(j.Kind, j.Fields)
	}
	o.persistAndPublishLocked(time.Now().UTC())
	vless := o.machine.Vless()
	o.mu.Unlock()
	o.executeEffects(context.Background(), effects)

	engineChanged := old.ProxyPort != next.ProxyPort || old.ClashAPIController != next.ClashAPIController ||
		old.MeowBinary != next.MeowBinary || old.MeowDir != next.MeowDir
	if engineChanged {
		// Reuse the VLESS reconfiguration path to restart the engine with new
		// settings; the link list itself is unchanged.
		o.post(core.EvVlessLinksChanged{At: time.Now().UTC(), Links: vless})
	}
	if old.DNSListen != next.DNSListen || old.DNSListenPort != next.DNSListenPort ||
		old.DNSUpstream != next.DNSUpstream || old.DNSUpstreamPort != next.DNSUpstreamPort {
		o.restartLocalDNS()
	}
	profileParamsChanged := old.MTU != next.MTU || old.AmneziaJC != next.AmneziaJC ||
		old.AmneziaJmin != next.AmneziaJmin || old.AmneziaJmax != next.AmneziaJmax ||
		old.AmneziaH1 != next.AmneziaH1 || old.AmneziaH2 != next.AmneziaH2 ||
		old.AmneziaH3 != next.AmneziaH3 || old.AmneziaH4 != next.AmneziaH4 ||
		old.AmneziaI1 != next.AmneziaI1
	if profileParamsChanged {
		// MTU and AmneziaWG obfuscation are immutable parts of a profile:
		// apply saved changes by registering new profiles and rotating slots.
		o.post(core.EvCmdRefreshProfiles{At: time.Now().UTC()})
	}
	return nil
}

// --- transport actions ---

// StartTransport starts the lifecycle loop (provisioning/search/opening).
func (o *Orchestrator) StartTransport() error {
	o.mu.Lock()
	startupErr := o.startupErr
	running := o.machine.Running()
	o.mu.Unlock()
	if startupErr != "" {
		return errors.New("конфликт владения: " + startupErr)
	}
	if running {
		return nil
	}
	o.post(core.EvCmdStart{At: time.Now().UTC()})
	return nil
}

// StopTransport stops traffic and closes owned sessions.
func (o *Orchestrator) StopTransport() error {
	o.post(core.EvCmdStop{At: time.Now().UTC()})
	return nil
}

// SwitchToReserve asks the engine to move new traffic to the standby slot.
func (o *Orchestrator) SwitchToReserve() error {
	snap := o.Snapshot()
	if snap.Warp.Searching {
		return errors.New("идёт поиск резерва")
	}
	if snap.Warp.Primary == nil || snap.Warp.Primary.State != "working" {
		return errors.New("нет активного основного канала")
	}
	if snap.Warp.Reserve == nil || snap.Warp.Reserve.State != "ready" {
		return errors.New("резерв не готов")
	}
	o.post(core.EvCmdSwitchToReserve{At: time.Now().UTC()})
	return nil
}

// DeletePrimary removes the active channel (promoting a ready reserve first).
func (o *Orchestrator) DeletePrimary() error {
	snap := o.Snapshot()
	if snap.Warp.Primary == nil || snap.Warp.Primary.State != "working" {
		return errors.New("нет активного основного канала")
	}
	o.post(core.EvCmdDeletePrimary{At: time.Now().UTC()})
	return nil
}

// DeleteReserve closes the standby slot.
func (o *Orchestrator) DeleteReserve() error {
	snap := o.Snapshot()
	if snap.Warp.Reserve == nil {
		return errors.New("резерв отсутствует")
	}
	o.post(core.EvCmdDeleteReserve{At: time.Now().UTC()})
	return nil
}

// ReplaceReserve closes the standby slot and searches a replacement.
func (o *Orchestrator) ReplaceReserve() error {
	snap := o.Snapshot()
	if snap.Warp.Searching {
		return errors.New("поиск уже идёт")
	}
	if snap.Warp.Primary == nil || snap.Warp.Primary.State != "working" {
		return errors.New("нет активного основного канала")
	}
	o.post(core.EvCmdReplaceReserve{At: time.Now().UTC()})
	return nil
}

// RequestRefresh starts a new registration for all three roles (rotation).
func (o *Orchestrator) RequestRefresh() error {
	o.post(core.EvCmdRefreshProfiles{At: time.Now().UTC()})
	return nil
}

// RestoreProfiles rolls back to retired profiles where possible.
func (o *Orchestrator) RestoreProfiles() error {
	o.mu.Lock()
	can := o.machine.CanRestore()
	o.mu.Unlock()
	if !can {
		return errors.New("нет сохранённых профилей для восстановления")
	}
	o.post(core.EvCmdRestoreProfiles{At: time.Now().UTC()})
	return nil
}

// SetAutostart toggles the init script autostart and persists the flag.
func (o *Orchestrator) SetAutostart(enabled bool) error {
	path := "/etc/init.d/warp-transport"
	if _, err := os.Stat(path); err != nil {
		return errors.New("не найден /etc/init.d/warp-transport")
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	out, err := exec.Command(path, action).CombinedOutput()
	if err != nil {
		return fmt.Errorf("не удалось изменить автозапуск: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	// Autostart is a persisted toggle without a core event; update directly.
	o.mu.Lock()
	o.machine.SetAutostart(enabled)
	o.persistAndPublishLocked(time.Now().UTC())
	o.mu.Unlock()
	return nil
}

// --- VLESS links ---

// AddVless validates and appends a link, then asks the loop to reconfigure.
func (o *Orchestrator) AddVless(raw string) error {
	raw = strings.TrimSpace(raw)
	if _, err := vless.Parse(raw); err != nil {
		return err
	}
	o.vlessMu.Lock()
	defer o.vlessMu.Unlock()
	o.mu.Lock()
	links := o.machine.Vless()
	links = append(links, domain.VLESSLink{ID: newInstanceID()[:8], URL: raw})
	o.mu.Unlock()
	o.post(core.EvVlessLinksChanged{At: time.Now().UTC(), Links: links})
	return nil
}

// DeleteVless removes a link by ID.
func (o *Orchestrator) DeleteVless(id string) error {
	o.vlessMu.Lock()
	defer o.vlessMu.Unlock()
	o.mu.Lock()
	links := o.machine.Vless()
	o.mu.Unlock()
	out := make([]domain.VLESSLink, 0, len(links))
	found := false
	for _, l := range links {
		if l.ID == id {
			found = true
			continue
		}
		out = append(out, l)
	}
	if !found {
		return errors.New("ссылка не найдена")
	}
	o.post(core.EvVlessLinksChanged{At: time.Now().UTC(), Links: out})
	return nil
}

// MoveVless swaps a link with its neighbour.
func (o *Orchestrator) MoveVless(id string, dir int) error {
	if dir != -1 && dir != 1 {
		return errors.New("направление перемещения должно быть -1 или 1")
	}
	o.vlessMu.Lock()
	defer o.vlessMu.Unlock()
	o.mu.Lock()
	links := o.machine.Vless()
	o.mu.Unlock()
	idx := -1
	for i, l := range links {
		if l.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("ссылка не найдена")
	}
	to := idx + dir
	if to < 0 || to >= len(links) {
		return errors.New("ссылка уже на краю списка")
	}
	links[idx], links[to] = links[to], links[idx]
	o.post(core.EvVlessLinksChanged{At: time.Now().UTC(), Links: links})
	return nil
}
