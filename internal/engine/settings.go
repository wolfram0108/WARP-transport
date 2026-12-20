package engine

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/logutil"
	"warp-transport/internal/store"
)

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

func payloadFromSettings(s store.Settings) SettingsPayload {
	return SettingsPayload{
		ProxyPort: s.ProxyPort, DNSListen: s.DNSListen, DNSListenPort: s.DNSListenPort,
		MTU: s.MTU, CheckInterval: s.CheckInterval, FailThreshold: s.FailThreshold,
		ProvisionRetrySeconds: s.ProvisionRetrySeconds, ProvisionAttempts: s.ProvisionAttempts,
		WarpEndpointHost: s.WarpEndpointHost, WarpEndpointPorts: s.WarpEndpointPorts,
		ProbeHealthURL: s.ProbeHealthURL, ProbeSpeedURL: s.ProbeSpeedURL,
		LogMaxBytes: s.LogMaxBytes, LogKeep: s.LogKeep,
		AvailabilityMaxBytes: s.AvailabilityMaxBytes, AvailabilityKeep: s.AvailabilityKeep,
		AmneziaJC: s.AmneziaJC, AmneziaJmin: s.AmneziaJmin, AmneziaJmax: s.AmneziaJmax,
		AmneziaH1: s.AmneziaH1, AmneziaH2: s.AmneziaH2, AmneziaH3: s.AmneziaH3, AmneziaH4: s.AmneziaH4,
		AmneziaI1: s.AmneziaI1, ControlPlane: append([]string(nil), s.ProvisionURLs...),
	}
}

func (p SettingsPayload) applyTo(base store.Settings) store.Settings {
	base.ProxyPort = p.ProxyPort
	base.DNSListen = p.DNSListen
	base.DNSListenPort = p.DNSListenPort
	base.MTU = p.MTU
	base.CheckInterval = p.CheckInterval
	base.FailThreshold = p.FailThreshold
	base.ProvisionRetrySeconds = p.ProvisionRetrySeconds
	base.ProvisionAttempts = p.ProvisionAttempts
	base.WarpEndpointHost = strings.TrimSpace(p.WarpEndpointHost)
	base.WarpEndpointPorts = strings.Join(strings.Fields(p.WarpEndpointPorts), " ")
	base.ProbeHealthURL = strings.TrimSpace(p.ProbeHealthURL)
	base.ProbeSpeedURL = strings.TrimSpace(p.ProbeSpeedURL)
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
	base.AmneziaI1 = strings.TrimSpace(p.AmneziaI1)
	base.ProvisionURLs = append([]string(nil), p.ControlPlane...)
	return base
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

func (d *Daemon) SettingsView() SettingsPayload {
	d.mu.Lock()
	defer d.mu.Unlock()
	return payloadFromSettings(d.settings)
}

func (d *Daemon) UpdateSettings(p SettingsPayload) error {
	if err := validateSettings(p); err != nil {
		return err
	}
	d.mu.Lock()
	base := d.settings
	old := d.settings
	d.mu.Unlock()
	next := p.applyTo(base)
	cleaned := make([]string, 0, len(p.ControlPlane))
	for _, u := range p.ControlPlane {
		cleaned = append(cleaned, strings.TrimSpace(u))
	}
	next.ProvisionURLs = append([]string(nil), cleaned...)
	oldControl, readErr := os.ReadFile(store.ControlPlaneFile)
	hadControl := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return fmt.Errorf("чтение control_plane: %w", readErr)
	}
	if err := store.SaveControlPlane(cleaned); err != nil {
		return fmt.Errorf("сохранение control_plane: %w", err)
	}
	if err := store.SaveSettings(next); err != nil {
		var rollbackErr error
		if hadControl {
			rollbackErr = os.WriteFile(store.ControlPlaneFile, oldControl, 0644)
		} else {
			rollbackErr = os.Remove(store.ControlPlaneFile)
			if os.IsNotExist(rollbackErr) {
				rollbackErr = nil
			}
		}
		if rollbackErr != nil {
			return fmt.Errorf("сохранение настроек: %w; откат control_plane: %v", err, rollbackErr)
		}
		return fmt.Errorf("сохранение настроек: %w", err)
	}
	d.mu.Lock()
	d.settings = next
	d.mu.Unlock()
	d.kernel.SetSettings(next)

	restartSingBox := old.ProxyPort != next.ProxyPort || old.DNSListen != next.DNSListen || old.DNSListenPort != next.DNSListenPort
	if restartSingBox {
		d.opMu.Lock()
		d.stopSingBoxLocked()
		d.opMu.Unlock()
		d.mu.Lock()
		d.runningHash = ""
		d.health = "starting"
		d.healthMsg = "Применение настроек"
		d.publishLocked()
		d.mu.Unlock()
	}
	if rot := logutil.Default(); rot != nil {
		rot.SetLimits(next.LogMaxBytes, next.LogKeep)
	}
	if avail := logutil.Availability(); avail != nil {
		avail.SetLimits(next.AvailabilityMaxBytes, next.AvailabilityKeep)
	}
	d.mu.Lock()
	d.endpoints = mergeEndpoints(store.ReadEndpoints(), discoverWarpEndpoints(next))
	profileParamsChanged := old.MTU != next.MTU || old.AmneziaJC != next.AmneziaJC || old.AmneziaJmin != next.AmneziaJmin ||
		old.AmneziaJmax != next.AmneziaJmax || old.AmneziaH1 != next.AmneziaH1 || old.AmneziaH2 != next.AmneziaH2 ||
		old.AmneziaH3 != next.AmneziaH3 || old.AmneziaH4 != next.AmneziaH4 || old.AmneziaI1 != next.AmneziaI1
	needRefresh := profileParamsChanged && warpProfilesReady(d.warp)
	if needRefresh {
		d.refreshNext = time.Now().Add(-time.Second)
	}
	d.publishLocked()
	d.mu.Unlock()
	if needRefresh {
		d.signalWake()
	}
	return nil
}
