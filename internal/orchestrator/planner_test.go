package orchestrator

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"warp-transport/internal/core"
	"warp-transport/internal/domain"
	"warp-transport/internal/settings"
)

func plannerSettings() settings.Settings {
	return settings.Settings{WarpScanPools: "203.0.113. 198.51.100.", WarpScanPorts: "2408 1701"}
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

func TestPlanBootstrapPreferredThenAnchorsThenRandom(t *testing.T) {
	s := plannerSettings()
	req := core.EffectPlanCandidates{
		Mode: domain.SearchBootstrap, Count: 4,
		Preferred:   []string{"pool.example:2408"},
		Exclude:     []string{"203.0.113.1:2408"},
		Quarantined: map[string]time.Time{"198.51.100.1:1701": time.Now().Add(time.Hour)},
		Tried:       []string{"203.0.113.1:1701"},
	}
	list, ex := planCandidates(req, s, rand.New(rand.NewSource(7)))
	if ex {
		t.Fatalf("unexpected exhaustion")
	}
	if len(list) < 1+1+2 {
		// preferred + one remaining anchor + at least part of the random batch
		t.Fatalf("too few candidates: %v", list)
	}
	if list[0] != "pool.example:2408" {
		t.Fatalf("preferred verified lead must be first, got %v", list)
	}
	i1 := indexOf(list, "203.0.113.1:1701") // tried -> must NOT appear
	if i1 >= 0 {
		t.Fatalf("tried endpoint appeared: %v", list)
	}
	// Remaining anchors must precede random hosts (2..254).
	anchorA := indexOf(list, "203.0.113.1:1701")
	anchorB := indexOf(list, "198.51.100.1:2408")
	if anchorA >= 0 {
		t.Fatalf("tried anchor appeared")
	}
	if anchorB < 0 {
		t.Fatalf("remaining anchor missing: %v", list)
	}
	for i, ep := range list {
		if i == 0 {
			continue
		}
		if strings.HasPrefix(ep, "198.51.100.1:1701") || strings.HasPrefix(ep, "203.0.113.1:2408") {
			t.Fatalf("excluded/quarantined endpoint appeared: %v", list)
		}
	}
	// Anchor must be before any random host.
	randIdx := -1
	for i, ep := range list {
		if i == 0 || i == indexOf(list, "198.51.100.1:2408") {
			continue
		}
		if _, ok := req.Quarantined[ep]; ok {
			t.Fatalf("quarantined candidate in bootstrap plan: %v", list)
		}
		if strings.Contains(ep, ":") {
			host := ep[:strings.LastIndex(ep, ":")]
			last := host[strings.LastIndex(host, ".")+1:]
			if last != "1" {
				randIdx = i
				break
			}
		}
	}
	if randIdx >= 0 && randIdx < indexOf(list, "198.51.100.1:2408") {
		t.Fatalf("random host appeared before canonical anchor: %v", list)
	}
}

func TestPlanEmergencyIgnoresQuarantineAndRotates(t *testing.T) {
	s := plannerSettings()
	q := map[string]time.Time{"203.0.113.1:2408": time.Now().Add(time.Hour), "198.51.100.1:2408": time.Now().Add(time.Hour)}
	req := core.EffectPlanCandidates{Mode: domain.SearchEmergency, Count: 3, Quarantined: q, Exclude: []string{"203.0.113.99:2408"}}
	a, ex := planCandidates(req, s, rand.New(rand.NewSource(11)))
	if ex || len(a) == 0 {
		t.Fatalf("emergency plan must produce candidates")
	}
	// Quarantined anchors must be allowed in emergency, live endpoint excluded.
	if indexOf(a, "203.0.113.1:2408") < 0 || indexOf(a, "198.51.100.1:2408") < 0 {
		t.Fatalf("emergency must ignore quarantine: %v", a)
	}
	if indexOf(a, "203.0.113.99:2408") >= 0 {
		t.Fatalf("emergency must never use a live slot endpoint")
	}
	// Next round with tried list must not repeat.
	req.Tried = a
	b, _ := planCandidates(req, s, rand.New(rand.NewSource(11)))
	for _, ep := range a {
		if indexOf(b, ep) >= 0 {
			t.Fatalf("emergency repeated tried endpoint %s", ep)
		}
	}
}

func TestPlanBackgroundRandomBatch(t *testing.T) {
	s := plannerSettings()
	req := core.EffectPlanCandidates{Mode: domain.SearchBackground, Count: 10, Exclude: []string{"203.0.113.50:2408"},
		Quarantined: map[string]time.Time{"198.51.100.7:1701": time.Now().Add(time.Hour)}}
	list, ex := planCandidates(req, s, rand.New(rand.NewSource(3)))
	if ex || len(list) == 0 {
		t.Fatalf("background batch empty")
	}
	if len(list) > 10 {
		t.Fatalf("background batch exceeds configured portion: %d", len(list))
	}
	for _, ep := range list {
		if ep == "203.0.113.50:2408" {
			t.Fatalf("live endpoint leaked into background batch")
		}
		if ep == "198.51.100.7:1701" {
			t.Fatalf("quarantined endpoint leaked into background batch")
		}
	}
}

func TestPlanEmptyUniverseExhausted(t *testing.T) {
	if list, ex := planCandidates(core.EffectPlanCandidates{Mode: domain.SearchBootstrap, Count: 3}, settings.Settings{}, rand.New(rand.NewSource(1))); !ex || len(list) != 0 {
		t.Fatalf("empty pool config must report exhausted")
	}
}

func TestScanPrefixesNormalizes(t *testing.T) {
	got := scanPrefixes(" 188.114.96. 162.159.192 188.114.96. bad prefix. ")
	if len(got) != 2 || got[0] != "188.114.96." || got[1] != "162.159.192." {
		t.Fatalf("unexpected prefixes: %v", got)
	}
}

func TestPlanBootstrapIncludesConfiguredHostEndpointsFirst(t *testing.T) {
	s := plannerSettings()
	hostEPs := []string{"203.0.113.7:2408", "203.0.113.7:1701"}
	list, ex := planCandidatesExtra(core.EffectPlanCandidates{Mode: domain.SearchBootstrap, Count: 2}, s, rand.New(rand.NewSource(5)), hostEPs)
	if ex {
		t.Fatalf("unexpected exhaustion")
	}
	if len(list) < 2 || list[0] != hostEPs[0] || list[1] != hostEPs[1] {
		t.Fatalf("configured host endpoints must be tried first, got %v", list)
	}
	// Tried and excluded endpoints stay out even when they come from config.
	list, _ = planCandidatesExtra(core.EffectPlanCandidates{
		Mode: domain.SearchBootstrap, Count: 2,
		Exclude: []string{hostEPs[0]}, Tried: []string{hostEPs[1]},
	}, s, rand.New(rand.NewSource(5)), hostEPs)
	if indexOf(list, hostEPs[0]) >= 0 || indexOf(list, hostEPs[1]) >= 0 {
		t.Fatalf("excluded/tried configured endpoint appeared: %v", list)
	}
}

func TestPlanUsesConfiguredHostEvenWithoutScanUniverse(t *testing.T) {
	s := settings.Settings{}
	hostEPs := []string{"203.0.113.7:1701"}
	list, ex := planCandidatesExtra(core.EffectPlanCandidates{Mode: domain.SearchEmergency, Count: 3}, s, rand.New(rand.NewSource(5)), hostEPs)
	if ex || len(list) != 1 || list[0] != hostEPs[0] {
		t.Fatalf("configured host must be planned without scan pools, got list=%v ex=%v", list, ex)
	}
	// Background stays a random scan batch and does not add configured hosts.
	bg, ex := planCandidatesExtra(core.EffectPlanCandidates{Mode: domain.SearchBackground, Count: 3}, plannerSettings(), rand.New(rand.NewSource(5)), hostEPs)
	if ex || len(bg) == 0 || len(bg) > 3 || indexOf(bg, hostEPs[0]) >= 0 {
		t.Fatalf("background plan must remain a random batch, got %v ex=%v", bg, ex)
	}
}

func TestHostPortEndpointsExpandsAndValidates(t *testing.T) {
	got := hostPortEndpoints(
		[]string{"162.159.192.1", "bad", "172.16.0.2", "162.159.192.1"},
		[]string{"2408", "1701", "0", "70000", "x", "2408"},
	)
	if len(got) != 4 {
		t.Fatalf("expected 2 valid IPs x 2 valid ports = 4 unique endpoints, got %v", got)
	}
	want := map[string]bool{"162.159.192.1:2408": true, "162.159.192.1:1701": true, "172.16.0.2:2408": true, "172.16.0.2:1701": true}
	for _, ep := range got {
		if !want[ep] {
			t.Fatalf("unexpected endpoint %q in %v", ep, got)
		}
	}
}
