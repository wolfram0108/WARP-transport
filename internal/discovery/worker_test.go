package discovery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"warp-transport/internal/domain"
	"warp-transport/internal/kernelnet"
	"warp-transport/internal/settings"
)

type probeRunner struct {
	dir      string
	ifaces   map[string]bool
	rules    map[string]bool
	routes   map[string]bool
	commands []string
}

func (f *probeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.commands = append(f.commands, name+" "+strings.Join(args, " "))
	switch name {
	case "awg":
		if len(args) == 3 && args[0] == "setconf" {
			return "", nil
		}
	case "ip":
		switch {
		case len(args) == 6 && args[0] == "link" && args[1] == "add" && args[4] == "type" && args[5] == "amneziawg":
			f.ifaces[args[3]] = true
			if err := os.WriteFile(filepath.Join(f.dir, args[3]), []byte("iface"), 0644); err != nil {
				return "", err
			}
			return "", nil
		case len(args) >= 3 && (args[0] == "-4" || args[0] == "-6") && args[1] == "addr" && args[2] == "add":
			return "", nil
		case len(args) >= 4 && args[0] == "link" && args[1] == "set":
			return "", nil
		case len(args) == 4 && args[0] == "link" && args[1] == "del":
			delete(f.ifaces, args[3])
			_ = os.Remove(filepath.Join(f.dir, args[3]))
			return "", nil
		case len(args) == 9 && args[0] == "route" && args[1] == "replace":
			f.routes[args[8]] = true
			return "", nil
		case len(args) == 4 && args[0] == "route" && args[1] == "show":
			if f.routes[args[3]] {
				return "default dev wtprobe1", nil
			}
			return "", nil
		case len(args) == 4 && args[0] == "route" && args[1] == "flush":
			delete(f.routes, args[3])
			return "", nil
		case len(args) == 8 && args[0] == "rule" && args[1] == "add":
			f.rules[args[7]] = true
			return "", nil
		case len(args) == 2 && args[0] == "rule" && args[1] == "show":
			var b strings.Builder
			for pref := range f.rules {
				fmt.Fprintf(&b, "%s:\tfrom all fwmark 0x51c lookup 5183\n", pref)
			}
			return b.String(), nil
		case len(args) == 4 && args[0] == "rule" && args[1] == "del" && args[2] == "pref":
			delete(f.rules, args[3])
			return "", nil
		}
	}
	return "", fmt.Errorf("unhandled command %s %v", name, args)
}

func probeAdapter(t *testing.T) (*kernelnet.Adapter, *probeRunner) {
	t.Helper()
	dir := t.TempDir()
	runDir := filepath.Join(dir, "run")
	ifaceDir := filepath.Join(dir, "net")
	if err := os.MkdirAll(ifaceDir, 0755); err != nil {
		t.Fatal(err)
	}
	fk := &probeRunner{
		dir: ifaceDir, ifaces: map[string]bool{}, rules: map[string]bool{}, routes: map[string]bool{},
	}
	a := kernelnet.New("test-instance")
	a.RunDir = runDir
	a.Manifest = kernelnet.NewManifest(filepath.Join(runDir, "ownership.json"))
	a.IfaceDir = ifaceDir
	a.Runner = fk
	a.AwgBin = "awg"
	a.PID = 42
	return a, fk
}

func probeProfile() domain.Profile {
	return domain.Profile{
		Role: domain.ProfileProbe, Generation: 1, PrivateKey: "private", PeerPublicKey: "peer",
		Addresses: []string{"172.16.0.2/32"}, MTU: 1280,
	}
}

func TestProbeFailureAlwaysRemovesProbeInterface(t *testing.T) {
	a, fk := probeAdapter(t)
	w := NewWorker(a, settings.Settings{
		ProbeTargets:            []string{"http://127.0.0.1:1/"},
		ProbeTimeoutSeconds:     1,
		ProbeDialTimeoutSeconds: 1,
	})
	res := w.Probe(context.Background(), 11, "162.159.192.1:2408", probeProfile(), nil)
	if res.OpenFailed {
		t.Fatalf("probe interface open must succeed: %+v", res)
	}
	if res.W.OK || res.W.Reason != "target_unavailable" {
		t.Fatalf("non-public probe target must yield target_unavailable, got %+v", res.W)
	}
	if len(fk.ifaces) != 0 || len(fk.rules) != 0 || len(fk.routes) != 0 {
		t.Fatalf("probe cleanup left kernel objects: ifaces=%v rules=%v routes=%v", fk.ifaces, fk.rules, fk.routes)
	}
	if len(a.Manifest.Entries()) != 0 {
		t.Fatalf("probe cleanup left ownership entries: %+v", a.Manifest.Entries())
	}
	if a.Active("wtprobe1") {
		t.Fatalf("probe interface must not remain active after cleanup")
	}
	joined := strings.Join(fk.commands, "\n")
	if !strings.Contains(joined, "link add dev wtprobe1") || !strings.Contains(joined, "link del dev wtprobe1") {
		t.Fatalf("probe must create and delete wtprobe1:\n%s", joined)
	}
	if strings.Count(joined, "awg setconf wtprobe1") != 1 {
		t.Fatalf("probe setconf must be called exactly once:\n%s", joined)
	}
}

func TestProbeCanceledContextDoesNoKernelWork(t *testing.T) {
	a, fk := probeAdapter(t)
	w := NewWorker(a, settings.Settings{ProbeTargets: []string{"http://127.0.0.1:1/"}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := w.Probe(ctx, 12, "162.159.192.1:2408", probeProfile(), nil)
	if res.Reason != "canceled" || res.W.OK {
		t.Fatalf("canceled probe must report canceled, got %+v", res)
	}
	if len(fk.commands) != 0 {
		t.Fatalf("canceled probe must not run kernel commands: %v", fk.commands)
	}
	if len(a.Manifest.Entries()) != 0 {
		t.Fatalf("canceled probe must not create ownership entries")
	}
}
