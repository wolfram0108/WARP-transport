package kernelnet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"warp-transport/internal/domain"
)

type fakeRule struct {
	mark  string
	table string
}

type fakeKernel struct {
	dir      string
	ifaces   map[string]bool
	rules    map[string]fakeRule
	routes   map[string]string
	order    []string
	conf     string
	failRule bool
}

func newFake(dir string) *fakeKernel {
	return &fakeKernel{dir: dir, ifaces: map[string]bool{}, rules: map[string]fakeRule{}, routes: map[string]string{}}
}

func (f *fakeKernel) Run(_ context.Context, name string, args ...string) (string, error) {
	f.order = append(f.order, name+" "+strings.Join(args, " "))
	if name == "awg" {
		if len(args) == 3 && args[0] == "setconf" {
			if !f.ifaces[args[1]] {
				return "", fmt.Errorf("no such device %s", args[1])
			}
			b, err := os.ReadFile(args[2])
			if err != nil {
				return "", err
			}
			f.conf = string(b)
			return "", nil
		}
		return "", fmt.Errorf("unexpected awg args %v", args)
	}
	if name != "ip" {
		return "", fmt.Errorf("unexpected command %s", name)
	}
	switch {
	case len(args) == 6 && args[0] == "link" && args[1] == "add" && args[4] == "type" && args[5] == "amneziawg":
		if f.ifaces[args[3]] {
			return "", fmt.Errorf("file exists")
		}
		f.ifaces[args[3]] = true
		if err := os.WriteFile(filepath.Join(f.dir, args[3]), []byte("iface"), 0644); err != nil {
			return "", err
		}
		return "", nil
	case len(args) >= 4 && args[0] == "link" && args[1] == "set":
		dev := args[3]
		if !f.ifaces[dev] {
			return "", fmt.Errorf("no such device %s", dev)
		}
		return "", nil
	case len(args) >= 3 && (args[0] == "-4" || args[0] == "-6") && args[1] == "addr" && args[2] == "add":
		dev := args[5]
		if !f.ifaces[dev] {
			return "", fmt.Errorf("no such device %s", dev)
		}
		return "", nil
	case len(args) >= 4 && args[0] == "link" && args[1] == "del":
		dev := args[3]
		if f.ifaces[dev] {
			delete(f.ifaces, dev)
			_ = os.Remove(filepath.Join(f.dir, dev))
		}
		return "", nil
	case len(args) == 9 && args[0] == "route" && args[1] == "replace":
		dev := args[4]
		table := args[8]
		if !f.ifaces[dev] {
			return "", fmt.Errorf("no such device %s", dev)
		}
		f.routes[table] = "default dev " + dev
		return "", nil
	case len(args) == 4 && args[0] == "route" && args[1] == "show":
		return f.routes[args[3]], nil
	case len(args) == 4 && args[0] == "route" && args[1] == "flush":
		delete(f.routes, args[3])
		return "", nil
	case len(args) == 8 && args[0] == "rule" && args[1] == "add":
		if f.failRule {
			return "", fmt.Errorf("injected rule add failure")
		}
		f.rules[args[7]] = fakeRule{mark: args[3], table: args[5]}
		return "", nil
	case len(args) == 2 && args[0] == "rule" && args[1] == "show":
		var b strings.Builder
		for pref, r := range f.rules {
			fmt.Fprintf(&b, "%s:\tfrom all fwmark %s lookup %s\n", pref, r.mark, r.table)
		}
		return b.String(), nil
	case len(args) == 4 && args[0] == "rule" && args[1] == "del" && args[2] == "pref":
		delete(f.rules, args[3])
		return "", nil
	}
	return "", fmt.Errorf("unhandled ip args %v", args)
}

func testProfile() domain.Profile {
	return domain.Profile{
		Role: domain.ProfileSlotA, Generation: 1, PrivateKey: "cHJpdmF0ZQ==", PeerPublicKey: "cGVlcg==",
		Addresses: []string{"172.16.0.2/32", "2606:4700:110::2/128"},
		Amnezia:   domain.AmneziaParams{Jc: 3, Jmin: 10, Jmax: 50, H1: 1, H2: 2, H3: 3, H4: 4, I1: "<b 0x01>"},
		MTU:       1280,
	}
}

func newTestAdapter(t *testing.T) (*Adapter, *fakeKernel) {
	t.Helper()
	dir := t.TempDir()
	runDir := filepath.Join(dir, "run")
	ifaceDir := filepath.Join(dir, "net")
	if err := os.MkdirAll(ifaceDir, 0755); err != nil {
		t.Fatal(err)
	}
	fk := newFake(ifaceDir)
	a := &Adapter{
		RunDir: runDir, Manifest: NewManifest(filepath.Join(runDir, "ownership.json")),
		Runner: fk, IfaceDir: ifaceDir, InstanceID: "test-instance", PID: 42, AwgBin: "awg", sessions: map[string]bool{},
	}
	return a, fk
}

func TestOpenSequenceAndManifestIntents(t *testing.T) {
	a, fk := newTestAdapter(t)
	if _, err := a.Recover(); err != nil {
		t.Fatalf("recover clean: %v", err)
	}
	target := SlotTarget(domain.SlotA)
	req := OpenRequest{Target: target, Generation: 7, OpID: 11, Endpoint: "162.159.192.1:2408", Profile: testProfile()}
	if err := a.Open(context.Background(), req); err != nil {
		t.Fatalf("open: %v", err)
	}
	if !fk.ifaces["warpk-a"] || fk.rules["120"].mark != "0x51a" || fk.rules["120"].table != "5181" || fk.routes["5181"] == "" {
		t.Fatalf("expected iface/rule/route created: %#v", fk)
	}
	// Verify strict ordering: link add -> addr/mtu -> single setconf -> route -> rule.
	joined := strings.Join(fk.order, "\n")
	idx := func(sub string) int { return strings.Index(joined, sub) }
	add := idx("link add dev warpk-a type amneziawg")
	setconf := idx("awg setconf warpk-a")
	route := idx("route replace default dev warpk-a")
	rule := idx("rule add fwmark 0x51a lookup 5181 pref 120")
	if add < 0 || setconf < add || route < setconf || rule < route {
		t.Fatalf("wrong open order:\n%s", joined)
	}
	if strings.Count(joined, "awg setconf warpk-a") != 1 {
		t.Fatalf("setconf must be called exactly once")
	}
	for _, want := range []string{"PrivateKey = cHJpdmF0ZQ==", "Jc = 3", "I1 = <b 0x01>", "Endpoint = 162.159.192.1:2408", "PersistentKeepalive = 25", "AllowedIPs = 0.0.0.0/0, ::/0"} {
		if !strings.Contains(fk.conf, want) {
			t.Fatalf("awg config missing %q:\n%s", want, fk.conf)
		}
	}
	// Conf file must be removed after setconf.
	if _, err := os.Stat(filepath.Join(a.RunDir, "awg-warpk-a.conf")); !os.IsNotExist(err) {
		t.Fatalf("temporary awg conf must be removed after setconf")
	}
	if len(a.Manifest.Entries()) != 3 {
		t.Fatalf("expected 3 ownership entries while open, got %#v", a.Manifest.Entries())
	}
	// Close must remove rule, route, iface and manifest entries.
	if err := a.Close(context.Background(), target); err != nil {
		t.Fatalf("close: %v", err)
	}
	if len(fk.ifaces) != 0 || len(fk.rules) != 0 || len(fk.routes) != 0 {
		t.Fatalf("kernel objects left after close: %#v", fk)
	}
	if len(a.Manifest.Entries()) != 0 {
		t.Fatalf("manifest entries left after close")
	}
	// Close is idempotent.
	if err := a.Close(context.Background(), target); err != nil {
		t.Fatalf("second close must be a no-op: %v", err)
	}
}

func TestOpenFailureCleansEverythingAndKeepsNoSecret(t *testing.T) {
	a, fk := newTestAdapter(t)
	fk.failRule = true
	target := SlotTarget(domain.SlotA)
	err := a.Open(context.Background(), OpenRequest{Target: target, Generation: 1, OpID: 1, Endpoint: "162.159.192.1:2408", Profile: testProfile()})
	if err == nil {
		t.Fatalf("expected open failure when rule add fails")
	}
	if len(fk.ifaces) != 0 || len(fk.routes) != 0 || len(fk.rules) != 0 {
		t.Fatalf("failed open left kernel objects: %#v", fk)
	}
	if len(a.Manifest.Entries()) != 0 {
		t.Fatalf("failed open left ownership entries: %#v", a.Manifest.Entries())
	}
	if _, err := os.Stat(filepath.Join(a.RunDir, "awg-warpk-a.conf")); !os.IsNotExist(err) {
		t.Fatalf("failed open left awg conf with private key")
	}
}

func TestForeignInterfaceIsConflictAndNotTouched(t *testing.T) {
	a, fk := newTestAdapter(t)
	fk.ifaces["warpk-a"] = true
	if err := os.WriteFile(filepath.Join(fk.dir, "warpk-a"), []byte("foreign"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := a.Recover()
	var conflict *OwnershipConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected OwnershipConflictError, got %v", err)
	}
	if !fk.ifaces["warpk-a"] {
		t.Fatalf("foreign interface must not be deleted")
	}
	if err := a.Open(context.Background(), OpenRequest{Target: SlotTarget(domain.SlotA), Generation: 1, OpID: 1, Endpoint: "162.159.192.1:2408", Profile: testProfile()}); err == nil {
		t.Fatalf("open must refuse foreign interface")
	}
	if !fk.ifaces["warpk-a"] {
		t.Fatalf("open failure must not delete foreign interface")
	}
}

func TestForeignRuleAtOurPrefIsConflict(t *testing.T) {
	a, fk := newTestAdapter(t)
	fk.rules["120"] = fakeRule{mark: "0x999", table: "999"}
	_, err := a.Recover()
	var conflict *OwnershipConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected rule conflict, got %v", err)
	}
	if _, ok := fk.rules["120"]; !ok {
		t.Fatalf("foreign rule must not be deleted")
	}
}

func TestRecoverRemovesOwnedLeftoversInClosingOrder(t *testing.T) {
	a, fk := newTestAdapter(t)
	target := SlotTarget(domain.SlotA)
	if err := a.Open(context.Background(), OpenRequest{Target: target, Generation: 3, OpID: 9, Endpoint: "162.159.192.1:2408", Profile: testProfile()}); err != nil {
		t.Fatalf("open: %v", err)
	}
	fk.order = nil
	// Simulate a new process starting with the manifest from the crashed one.
	a2 := &Adapter{RunDir: a.RunDir, Manifest: NewManifest(filepath.Join(a.RunDir, "ownership.json")), Runner: fk, IfaceDir: fk.dir, InstanceID: "new", PID: 43, AwgBin: "awg", sessions: map[string]bool{}}
	recovered, err := a2.Recover()
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if len(recovered) != 1 || recovered[0] != "a" {
		t.Fatalf("expected recovered slot a, got %v", recovered)
	}
	if len(fk.ifaces) != 0 || len(fk.rules) != 0 || len(fk.routes) != 0 {
		t.Fatalf("owned leftovers not removed: %#v", fk)
	}
	if len(a2.Manifest.Entries()) != 0 {
		t.Fatalf("manifest not cleared after recovery")
	}
	// Second recovery finds nothing and succeeds.
	if rec, err := a2.Recover(); err != nil || len(rec) != 0 {
		t.Fatalf("second recover: %v %v", rec, err)
	}
}

type cancelAfterRunner struct {
	inner  Runner
	match  string
	cancel context.CancelFunc
	done   bool
}

func (r *cancelAfterRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := r.inner.Run(ctx, name, args...)
	if !r.done && err == nil && strings.Contains(name+" "+strings.Join(args, " "), r.match) {
		r.done = true
		r.cancel()
	}
	return out, err
}

func TestOpenWithCanceledContextCreatesNothing(t *testing.T) {
	a, fk := newTestAdapter(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := a.Open(ctx, OpenRequest{
		Target: SlotTarget(domain.SlotA), Generation: 1, OpID: 1,
		Endpoint: "162.159.192.1:2408", Profile: testProfile(),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled open must return context.Canceled, got %v", err)
	}
	if len(fk.order) != 0 {
		t.Fatalf("canceled open must not run kernel commands: %v", fk.order)
	}
	if len(fk.ifaces) != 0 || len(fk.rules) != 0 || len(fk.routes) != 0 {
		t.Fatalf("canceled open created kernel objects: %#v", fk)
	}
	if len(a.Manifest.Entries()) != 0 {
		t.Fatalf("canceled open left ownership entries: %#v", a.Manifest.Entries())
	}
}

func TestOpenCancelMidwayCleansEverything(t *testing.T) {
	for _, match := range []string{
		"link add dev warpk-a type amneziawg",
		"-4 addr add",
		"mtu 1280 up",
		"awg setconf warpk-a",
		"route replace default",
		"rule add fwmark",
	} {
		t.Run(match, func(t *testing.T) {
			a, fk := newTestAdapter(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			a.Runner = &cancelAfterRunner{inner: fk, match: match, cancel: cancel}
			err := a.Open(ctx, OpenRequest{
				Target: SlotTarget(domain.SlotA), Generation: 4, OpID: 5,
				Endpoint: "162.159.192.1:2408", Profile: testProfile(),
			})
			if err == nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("open must fail with context.Canceled, got %v", err)
			}
			if len(fk.ifaces) != 0 || len(fk.rules) != 0 || len(fk.routes) != 0 {
				t.Fatalf("canceled open left kernel objects: %#v", fk)
			}
			if len(a.Manifest.Entries()) != 0 {
				t.Fatalf("canceled open left ownership entries: %#v", a.Manifest.Entries())
			}
			if _, err := os.Stat(filepath.Join(a.RunDir, "awg-warpk-a.conf")); !os.IsNotExist(err) {
				t.Fatalf("canceled open left temporary awg config")
			}
			if a.Active("a") {
				t.Fatalf("canceled open must not mark the session active")
			}
		})
	}
}
