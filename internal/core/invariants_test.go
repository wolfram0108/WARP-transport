package core

import (
	"os"
	"strings"
	"testing"
)

// I21: the pure decision core must not synchronize by sleeping and must not
// depend on network or process execution. Time only enters through events.
func TestCoreHasNoSleepSynchronizationOrIOImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	forbiddenImports := []string{`"net"`, `"net/http"`, `"os/exec"`, `"database/sql"`}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if strings.Contains(src, "time.Sleep(") {
			t.Fatalf("%s contains time.Sleep: sleeping is forbidden as synchronization in core", name)
		}
		for _, imp := range forbiddenImports {
			if strings.Contains(src, imp) {
				t.Fatalf("%s imports %s: the decision core must stay free of I/O and process dependencies", name, imp)
			}
		}
	}
}
