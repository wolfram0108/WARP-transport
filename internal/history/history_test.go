package history

import (
	"os"
	"testing"
	"time"
)

func TestHistoryRotatesByLimitsAndReloadsArchives(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetLimits(180, 2)
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	ep := "162.159.192.1:2408"
	for i := 0; i < 6; i++ {
		s.Add(base.Add(time.Duration(i)*time.Hour), ep, i%2 == 0, 100+i)
	}
	path := s.filePath(ep)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("active history file missing: %v", err)
	}
	for _, suffix := range []string{".1", ".2"} {
		if _, err := os.Stat(path + suffix); err != nil {
			t.Fatalf("archive %s missing: %v", suffix, err)
		}
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("keep=2 must not leave a .3 archive")
	}

	// A restarted store must merge the archives and expose the history.
	s2, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	s2.SetLimits(180, 2)
	now := base.Add(6 * time.Hour)
	resp := s2.Query(ep, "24h", now)
	if resp.Summary.Probes == 0 {
		t.Fatalf("history after reload has no probes: %+v", resp.Summary)
	}
	up := s2.Uptime(ep, now)
	if up == nil || *up <= 0 {
		t.Fatalf("uptime after reload not restored: %v", up)
	}
	// Compaction merged the archives into the main file.
	for _, suffix := range []string{".1", ".2"} {
		if _, err := os.Stat(path + suffix); !os.IsNotExist(err) {
			t.Fatalf("archive %s must be removed after compaction", suffix)
		}
	}
}

func TestHistorySetLimitsAppliesToNextAppend(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ep := "162.159.192.2:2408"
	base := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	s.Add(base, ep, true, 100)
	s.SetLimits(120, 1)
	s.Add(base.Add(time.Hour), ep, true, 110)
	path := s.filePath(ep)
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("lowered limit must rotate on the next append: %v", err)
	}
	if _, err := os.Stat(path + ".2"); !os.IsNotExist(err) {
		t.Fatalf("keep=1 must not leave a .2 archive")
	}
}
