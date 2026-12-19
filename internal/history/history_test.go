package history

import (
	"math"
	"testing"
	"time"
)

func TestQueryTiersPersistenceAndUptime(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ep := "198.51.100.10:1701"
	failFrom := now.Add(-10*time.Minute + 30*time.Second)
	failTo := now.Add(-8 * time.Minute)
	for at := now.Add(-2 * time.Hour); !at.After(now); at = at.Add(3 * time.Second) {
		fail := !at.Before(failFrom) && at.Before(failTo)
		delay := 320 + int(at.Unix()%20)
		st.Add(at, ep, !fail, delay)
	}

	q5 := st.Query(ep, "5m", now)
	if len(q5.Blocks) != 50 || q5.Summary.Probes == 0 || q5.Summary.Availability == nil || *q5.Summary.Availability != 100 {
		t.Fatalf("5m summary unexpected: %+v", q5.Summary)
	}
	for i, b := range q5.Blocks {
		if b.Status != "ok" {
			t.Fatalf("5m block %d status = %s, want ok", i, b.Status)
		}
	}

	q1h := st.Query(ep, "1h", now)
	if len(q1h.Blocks) != 60 {
		t.Fatalf("1h blocks = %d", len(q1h.Blocks))
	}
	if q1h.Summary.Availability == nil || *q1h.Summary.Availability >= 100 {
		t.Fatalf("1h availability should include the outage: %+v", q1h.Summary)
	}
	if q1h.Blocks[50].Status != "partial" {
		t.Fatalf("1h outage block 50 = %+v", q1h.Blocks[50])
	}
	if q1h.Blocks[51].Status != "down" || q1h.Blocks[51].Availability == nil || *q1h.Blocks[51].Availability != 0 {
		t.Fatalf("1h down block 51 = %+v", q1h.Blocks[51])
	}

	q24 := st.Query(ep, "24h", now)
	if len(q24.Blocks) != 72 || q24.Summary.Probes == 0 {
		t.Fatalf("24h summary = %+v blocks=%d", q24.Summary, len(q24.Blocks))
	}
	if q24.Summary.LatencyMS == nil || q24.Summary.LatencyMaxMS == nil || q24.Summary.LatencyCurrentMS == nil {
		t.Fatalf("24h latency missing: %+v", q24.Summary)
	}
	if q24.Summary.UptimeSeconds == nil || *q24.Summary.UptimeSeconds < 400 || *q24.Summary.UptimeSeconds > 560 {
		t.Fatalf("24h uptime = %v, want about 480s", q24.Summary.UptimeSeconds)
	}
	if q24.Blocks[0].Status != "nodata" {
		t.Fatalf("24h oldest block should be nodata, got %+v", q24.Blocks[0])
	}

	q7 := st.Query(ep, "7d", now)
	if len(q7.Blocks) != 84 || q7.Summary.Probes != q24.Summary.Probes {
		t.Fatalf("7d summary probes=%d, 24h=%d", q7.Summary.Probes, q24.Summary.Probes)
	}
	q30 := st.Query(ep, "30d", now)
	if len(q30.Blocks) != 60 || q30.Summary.Probes == 0 {
		t.Fatalf("30d summary = %+v", q30.Summary)
	}
	qAll := st.Query(ep, "all", now)
	if len(qAll.Blocks) != 73 || qAll.Summary.Probes == 0 {
		t.Fatalf("all summary = %+v", qAll.Summary)
	}

	// Persistence: finalized rollups survive reload, raw samples do not.
	st2, err := New(dir)
	if err != nil {
		t.Fatalf("New reload: %v", err)
	}
	q24b := st2.Query(ep, "24h", now)
	if q24b.Summary.Probes != q24.Summary.Probes || q24b.Summary.OK != q24.Summary.OK {
		t.Fatalf("reloaded summary = %+v, want %+v", q24b.Summary, q24.Summary)
	}
	if q24b.Summary.Availability == nil || q24.Summary.Availability == nil || math.Abs(*q24b.Summary.Availability-*q24.Summary.Availability) > 0.001 {
		t.Fatalf("reloaded availability differs: %+v vs %+v", q24b.Summary, q24.Summary)
	}
	q5b := st2.Query(ep, "5m", now)
	if q5b.Summary.Probes != 0 {
		t.Fatalf("raw samples should not survive reload, got %+v", q5b.Summary)
	}
	up := st2.Uptime(ep, now)
	if up == nil || *up < 300 || *up > 560 {
		t.Fatalf("reloaded uptime = %v, want a few minutes", up)
	}
}

func TestTierCapsAndLastCovered(t *testing.T) {
	st, _ := New("")
	ep := "203.0.113.5:1701"
	base := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	st.Add(base, ep, true, 300)
	if lc := st.LastCovered(ep); !lc.IsZero() {
		t.Fatalf("LastCovered before rollover = %v, want zero", lc)
	}
	st.Add(base.Add(61*time.Second), ep, true, 310)
	lc := st.LastCovered(ep)
	if !lc.Equal(base.Add(time.Minute)) {
		t.Fatalf("LastCovered = %v, want %v", lc, base.Add(time.Minute))
	}
	ser := st.series[ep]
	minute := ser.tiers[TierMinute]
	if len(minute) != 2 || minute[0].Probes != 1 || minute[1].Probes != 1 {
		t.Fatalf("minute buckets = %+v", minute)
	}
	for i := 1; i <= 1600; i++ {
		st.Add(base.Add(time.Duration(i)*time.Minute), ep, true, 300)
	}
	minute = st.series[ep].tiers[TierMinute]
	if len(minute) != tierCaps[TierMinute] {
		t.Fatalf("minute cap = %d, want %d", len(minute), tierCaps[TierMinute])
	}
	if minute[len(minute)-1].Start != base.Unix()+1600*60 {
		t.Fatalf("latest minute bucket = %d", minute[len(minute)-1].Start)
	}

	// Reload: LastCovered is preserved and seeded samples after it are not double counted.
	dir := t.TempDir()
	st2, _ := New(dir)
	st2.Add(base, ep, true, 300)
	st2.Add(base.Add(61*time.Second), ep, true, 310)
	reloaded, _ := New(dir)
	if lc := reloaded.LastCovered(ep); !lc.Equal(base.Add(time.Minute)) {
		t.Fatalf("reloaded LastCovered = %v", lc)
	}
	reloaded.Seed(base.Add(90*time.Second), ep, true, 320)
	reloaded.SeedRaw(base.Add(30*time.Second), ep, true, 330)
	q := reloaded.Query(ep, "24h", base.Add(2*time.Minute))
	if q.Summary.Probes != 2 {
		t.Fatalf("seeded probes = %d, want 2 (no double count)", q.Summary.Probes)
	}
	q5 := reloaded.Query(ep, "5m", base.Add(2*time.Minute))
	if q5.Summary.Probes != 1 {
		t.Fatalf("seeded raw probes = %d, want 1", q5.Summary.Probes)
	}
}
