package logutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatesAtLimitAndKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.log")
	r, err := New(path, 32, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 6; i++ {
		if _, err := r.Write([]byte("line-" + string(rune('a'+i)) + " 1234567890\n")); err != nil {
			t.Fatal(err)
		}
	}
	r.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("active log missing: %v", err)
	}
	for _, name := range []string{"main.log.1", "main.log.2"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("rotated log %s missing: %v", name, err)
		}
		if strings.TrimSpace(string(b)) == "" {
			t.Fatalf("rotated log %s is empty", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "main.log.3")); !os.IsNotExist(err) {
		t.Fatalf("keep=2 must not leave .3 rotated file")
	}
	cur, _ := os.ReadFile(path)
	if !strings.Contains(string(cur), "line-f") {
		t.Fatalf("newest record must be in active log, got %q", cur)
	}
}

func TestSetLimitsAffectsSubsequentRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.log")
	r, err := New(path, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.SetLimits(24, 2)
	for i := 0; i < 4; i++ {
		_, _ = r.Write([]byte("0123456789abcdef012345\n"))
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("limits update must trigger rotation: %v", err)
	}
}
