package orchestrator

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// hostInfoFields returns non-secret host identification for journal_start:
// kernel release and the OpenWrt distribution name when available. On other
// platforms the values are empty rather than failing startup.
func hostInfoFields() map[string]any {
	fields := map[string]any{"kernel": "", "openwrt": ""}
	if runtime.GOOS != "linux" {
		return fields
	}
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		fields["kernel"] = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		fields["openwrt"] = parseOSRelease(string(b))
	}
	return fields
}

// parseOSRelease extracts a human-readable distribution name from os-release.
func parseOSRelease(text string) string {
	vals := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.Trim(v, "\"'")
		vals[strings.TrimSpace(k)] = v
	}
	if pretty := strings.TrimSpace(vals["PRETTY_NAME"]); pretty != "" {
		return pretty
	}
	name := strings.TrimSpace(vals["NAME"])
	version := strings.TrimSpace(vals["VERSION_ID"])
	if name != "" && version != "" {
		return name + " " + version
	}
	if name != "" {
		return name
	}
	return version
}

// parseLoad1 extracts the 1-minute load average from /proc/loadavg content.
func parseLoad1(text string) float64 {
	f := strings.Fields(text)
	if len(f) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0
	}
	return v
}

// parseMemAvailableKB extracts MemAvailable from /proc/meminfo content.
func parseMemAvailableKB(text string) int64 {
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "MemAvailable:") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			return 0
		}
		v, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return 0
		}
		return v
	}
	return 0
}

// readHostResourceMetrics reads the two Linux kernel counters used by
// resource_sample; on other platforms it returns zeros.
func readHostResourceMetrics() (float64, int64) {
	if runtime.GOOS != "linux" {
		return 0, 0
	}
	var load1 float64
	var memKB int64
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		load1 = parseLoad1(string(b))
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		memKB = parseMemAvailableKB(string(b))
	}
	return load1, memKB
}

// resourceSampleFields builds the structured resource_sample record required
// by OBSERVABILITY.md. It contains no secrets and never affects decisions.
func resourceSampleFields(poolCount, ownIfaces, ownRules, ownProcs int) map[string]any {
	load1, memKB := readHostResourceMetrics()
	return map[string]any{
		"load1": load1, "mem_available_kb": memKB,
		"own_ifaces": ownIfaces, "own_rules": ownRules, "own_procs": ownProcs,
		"pool_count": poolCount,
	}
}
