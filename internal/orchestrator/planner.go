package orchestrator

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

// planCandidates turns the pure core's plan request into concrete endpoints.
// Canonical anchors (prefix + ".1") are tried before random hosts for
// bootstrap/emergency; background search asks for random batches. Emergency
// ignores quarantine; all other modes respect it and previously tried leads.
func planCandidates(req core.EffectPlanCandidates, s settings.Settings, rng *rand.Rand) ([]string, bool) {
	prefixes := scanPrefixes(s.WarpScanPools)
	ports := strings.Fields(s.WarpScanPorts)
	if len(prefixes) == 0 || len(ports) == 0 {
		return nil, true
	}
	tried := make(map[string]bool, len(req.Tried))
	for _, ep := range req.Tried {
		tried[ep] = true
	}
	excluded := make(map[string]bool, len(req.Exclude))
	for _, ep := range req.Exclude {
		excluded[ep] = true
	}
	avoid := func(ep string) bool {
		if ep == "" || tried[ep] || excluded[ep] {
			return true
		}
		if req.Mode != domain.SearchEmergency {
			if _, q := req.Quarantined[ep]; q {
				return true
			}
		}
		return false
	}
	var out []string
	seen := map[string]bool{}
	add := func(ep string) bool {
		if seen[ep] || avoid(ep) {
			return false
		}
		seen[ep] = true
		out = append(out, ep)
		return true
	}
	// Verified pool leads first (canonical preference).
	for _, ep := range req.Preferred {
		add(ep)
	}
	if req.Mode != domain.SearchBackground {
		// Canonical anchors of the primary configured port first: one .1 host
		// per pool prefix. Other ports' anchors follow the first random batch,
		// so a dead port cannot delay the first random leads indefinitely.
		for _, p := range prefixes {
			add(p + "1:" + ports[0])
		}
	}
	// Random hosts batch (portion size comes from configuration).
	batch := req.Count
	if batch < 1 {
		batch = 1
	}
	attempts := 0
	maxAttempts := batch * 20
	randomAdded := 0
	for randomAdded < batch && attempts < maxAttempts {
		attempts++
		p := prefixes[rng.Intn(len(prefixes))]
		host := 2 + rng.Intn(253)
		ip := fmt.Sprintf("%s%d", p, host)
		port := ports[rng.Intn(len(ports))]
		if add(ip + ":" + port) {
			randomAdded++
		}
	}
	if req.Mode != domain.SearchBackground {
		for _, port := range ports[1:] {
			for _, p := range prefixes {
				add(p + "1:" + port)
			}
		}
	}
	if len(out) == 0 {
		return nil, true
	}
	return out, false
}

// scanPrefixes extracts /24 prefixes such as "162.159.192." from config.
func scanPrefixes(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.Fields(raw) {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.HasSuffix(f, ".") {
			f += "."
		}
		// Keep only clearly IPv4 /24 prefix forms (three labels plus dot).
		if strings.Count(f, ".") != 3 {
			continue
		}
		if seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// paramsFromSettings maps configuration to pure-core parameters.
func paramsFromSettings(s settings.Settings) core.Params {
	fv := s.FailThresholdV
	if fv <= 0 {
		fv = s.FailThreshold
	}
	sec := func(n int) time.Duration { return time.Duration(n) * time.Second }
	return core.Params{
		ProbePeriod:       sec(s.CheckIntervalSeconds),
		FailThresholdW:    s.FailThreshold,
		FailThresholdV:    fv,
		QuarantineBase:    sec(s.QuarantineBaseSeconds),
		QuarantineMax:     sec(s.QuarantineMaxSeconds),
		CandidateTTL:      sec(s.CandidateTTLSeconds),
		BootstrapTarget:   s.BootstrapTarget,
		BootstrapDeadline: sec(s.BootstrapDeadlineSeconds),
		BackgroundBatch:   s.SearchBatchSize,
		CloseRetry:        sec(s.CloseRetrySeconds),
		DrainTimeout:      sec(s.DrainTimeoutSeconds),
		ProvisionRetry:    sec(s.ProvisionRetrySeconds),
		ProvisionRefresh:  sec(s.ProvisionRefreshSeconds),
		VMaxLatencyMS:     s.VMaxLatencyMS,
		VSwitchCooldown:   sec(s.VSwitchCooldownSeconds),
	}
}
