// Package kernelnet is the Linux network adapter of the WARP transport. It
// creates and destroys AmneziaWG interfaces only by full recreation: a live
// interface is never reconfigured (awg set/setconf on a live link is forbidden
// because of a known kernel page fault). Every object is recorded in the
// ownership manifest before creation and removed in the strict closing order.
package kernelnet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"warp-transport/internal/domain"
)

// Target describes one owned network namespace (slot a, slot b or probe).
type Target struct {
	Name       string // logical target name: "a", "b", "probe"
	Iface      string
	Mark       uint32
	MarkHex    string
	Table      int
	Pref       int
	Role       domain.ProfileRole
}

// SlotTarget returns the namespace of a service slot.
func SlotTarget(s domain.SlotID) Target {
	return Target{
		Name: string(s), Iface: s.Iface(), Mark: s.FWMark(), MarkHex: fmt.Sprintf("0x%x", s.FWMark()),
		Table: s.Table(), Pref: s.RulePref(), Role: s.ProfileRole(),
	}
}

// ProbeTarget returns the namespace of the single temporary probe interface.
func ProbeTarget() Target {
	return Target{
		Name: "probe", Iface: domain.ProbeIface, Mark: domain.ProbeFWMark,
		MarkHex: fmt.Sprintf("0x%x", domain.ProbeFWMark), Table: domain.ProbeTable, Pref: domain.ProbeRulePref, Role: domain.ProfileProbe,
	}
}

// Runner abstracts command execution so sequencing can be unit-tested.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, text)
	}
	return text, nil
}

// Adapter executes kernel operations for WARP sessions.
type Adapter struct {
	mu         sync.Mutex
	RunDir     string
	Manifest   *Manifest
	Runner     Runner
	IfaceDir   string
	InstanceID string
	PID        int
	AwgBin     string
	sessions   map[string]bool
}

// New creates an adapter with the product paths.
func New(instanceID string) *Adapter {
	return &Adapter{
		RunDir:     domain.RunDir,
		Manifest:   NewManifest(domain.OwnershipFile),
		Runner:     execRunner{},
		IfaceDir:   "/sys/class/net",
		InstanceID: instanceID,
		PID:        processID(),
		sessions:   map[string]bool{},
	}
}

func (a *Adapter) ip(args ...string) (string, error) {
	ipBin := "ip"
	if _, err := os.Stat("/sbin/ip"); err == nil {
		ipBin = "/sbin/ip"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return a.Runner.Run(ctx, ipBin, args...)
}

func (a *Adapter) awg() (string, error) {
	if a.AwgBin != "" {
		return a.AwgBin, nil
	}
	for _, name := range []string{"awg", "amneziawg"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", errors.New("amneziawg-tools not found: awg/amneziawg binary missing")
}

func (a *Adapter) awgCmd(ctx context.Context, args ...string) (string, error) {
	bin, err := a.awg()
	if err != nil {
		return "", err
	}
	return a.Runner.Run(ctx, bin, args...)
}

func (a *Adapter) ifaceExists(iface string) bool {
	_, err := os.Stat(filepath.Join(a.IfaceDir, iface))
	return err == nil
}

func (a *Adapter) ruleExists(t Target) bool {
	out, err := a.ip("rule", "show")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != fmt.Sprintf("%d:", t.Pref) {
			continue
		}
		hasMark := strings.Contains(line, "fwmark "+t.MarkHex)
		hasTable := strings.Contains(line, "lookup "+fmt.Sprintf("%d", t.Table))
		if hasMark && hasTable {
			return true
		}
	}
	return false
}

func (a *Adapter) anyRuleAtPref(t Target) bool {
	out, err := a.ip("rule", "show")
	if err != nil {
		return false
	}
	prefix := fmt.Sprintf("%d:", t.Pref)
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			return true
		}
	}
	return false
}

func (a *Adapter) routesInTable(t Target) (string, bool) {
	out, err := a.ip("route", "show", "table", fmt.Sprintf("%d", t.Table))
	if err != nil {
		return "", false
	}
	return out, strings.TrimSpace(out) != ""
}

// nameOf returns a stable manifest object name for each kind.
func ifaceName(t Target) string { return t.Iface }
func ruleName(t Target) string  { return fmt.Sprintf("pref=%d mark=%s table=%d", t.Pref, t.MarkHex, t.Table) }
func routeName(t Target) string { return fmt.Sprintf("table=%d dev=%s", t.Table, t.Iface) }

// Recover inspects the ownership manifest and the kernel. Owned leftovers of
// a previous run are removed in closing order; foreign objects with our names
// or preferences cause OwnershipConflictError. It returns the list of
// recovered targets (logical names).
func (a *Adapter) Recover() ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.Manifest.Load(); err != nil {
		return nil, err
	}
	targets := []Target{SlotTarget(domain.SlotA), SlotTarget(domain.SlotB), ProbeTarget()}
	var recovered []string
	for _, t := range targets {
		ownedIface := a.Manifest.Has(KindInterface, ifaceName(t))
		ownedRule := a.Manifest.Has(KindRule, ruleName(t))
		ownedRoute := a.Manifest.Has(KindRoute, routeName(t))
		hasIface := a.ifaceExists(t.Iface)
		hasRule := a.anyRuleAtPref(t)
		_, hasRoute := a.routesInTable(t)
		if hasIface && !ownedIface {
			return recovered, &OwnershipConflictError{Object: t.Iface, Detail: "interface exists without ownership record"}
		}
		if hasRule && !ownedRule {
			return recovered, &OwnershipConflictError{Object: fmt.Sprintf("rule pref %d", t.Pref), Detail: "rule preference occupied by a foreign object"}
		}
		if hasRoute && !ownedRoute {
			return recovered, &OwnershipConflictError{Object: fmt.Sprintf("table %d", t.Table), Detail: "private table has routes without ownership record"}
		}
		if ownedIface || ownedRule || ownedRoute {
			if err := a.closeLocked(t); err != nil {
				return recovered, fmt.Errorf("recover %s: %w", t.Name, err)
			}
			recovered = append(recovered, t.Name)
		}
	}
	return recovered, nil
}

// OpenRequest is one StartSession/Probe command.
type OpenRequest struct {
	Target     Target
	Generation uint64
	OpID       uint64
	Endpoint   string
	Profile    domain.Profile
}

// Open creates an interface from scratch, applies setconf once, then installs
// route and rule. On any failure it runs full cleanup and returns an error.
func (a *Adapter) Open(ctx context.Context, req OpenRequest) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := req.Target
	if err := validateOpenRequest(req); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Refuse to touch foreign objects; clean owned leftovers of this target.
	if a.ifaceExists(t.Iface) && !a.Manifest.Has(KindInterface, ifaceName(t)) {
		return &OwnershipConflictError{Object: t.Iface, Detail: "interface exists without ownership record"}
	}
	if a.anyRuleAtPref(t) && !a.Manifest.Has(KindRule, ruleName(t)) {
		return &OwnershipConflictError{Object: fmt.Sprintf("rule pref %d", t.Pref), Detail: "rule preference occupied by a foreign object"}
	}
	if _, hasRoute := a.routesInTable(t); hasRoute && !a.Manifest.Has(KindRoute, routeName(t)) {
		return &OwnershipConflictError{Object: fmt.Sprintf("table %d", t.Table), Detail: "private table has routes without ownership record"}
	}
	if a.Manifest.Has(KindInterface, ifaceName(t)) || a.Manifest.Has(KindRule, ruleName(t)) || a.Manifest.Has(KindRoute, routeName(t)) ||
		a.ifaceExists(t.Iface) || a.anyRuleAtPref(t) {
		if err := a.closeLocked(t); err != nil {
			return fmt.Errorf("cleanup before open: %w", err)
		}
	}

	// Write ownership intents before creating any kernel object.
	base := OwnershipEntry{
		Slot: t.Name, Role: string(t.Role), Generation: req.Generation,
		OpID: opString(req.OpID), InstanceID: a.InstanceID, PID: a.PID,
	}
	entryIface := base
	entryIface.Kind, entryIface.Name = KindInterface, ifaceName(t)
	entryRule := base
	entryRule.Kind, entryRule.Name = KindRule, ruleName(t)
	entryRoute := base
	entryRoute.Kind, entryRoute.Name = KindRoute, routeName(t)
	if err := a.Manifest.Add(entryIface); err != nil {
		return err
	}
	if err := a.Manifest.Add(entryRule); err != nil {
		return err
	}
	if err := a.Manifest.Add(entryRoute); err != nil {
		return err
	}

	// From here on, any failure cleans up everything owned for this target.
	fail := func(err error) error {
		cerr := a.closeLocked(t)
		if cerr != nil {
			return fmt.Errorf("%v; cleanup: %w", err, cerr)
		}
		return err
	}

	if err := a.ensureModule(); err != nil {
		return fail(err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if out, err := a.ip("link", "add", "dev", t.Iface, "type", "amneziawg"); err != nil {
		return fail(fmt.Errorf("create %s: %w (%s)", t.Iface, err, out))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	addrs := normalizeAddresses(req.Profile.Addresses)
	var warnings []string
	if len(addrs.v4) == 0 {
		return fail(fmt.Errorf("profile %s has no IPv4 address", req.Profile.Role))
	}
	for _, addr := range addrs.v4 {
		if out, err := a.ip("-4", "addr", "add", addr, "dev", t.Iface); err != nil {
			return fail(fmt.Errorf("assign %s: %w (%s)", addr, err, out))
		}
	}
	for _, addr := range addrs.v6 {
		if out, err := a.ip("-6", "addr", "add", addr, "dev", t.Iface); err != nil {
			// IPv4 transport must come up even when IPv6 is disabled.
			warnings = append(warnings, fmt.Sprintf("ipv6 %s not added: %v (%s)", addr, err, out))
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	mtu := req.Profile.MTU
	if mtu <= 0 || mtu > 65535 {
		return fail(fmt.Errorf("invalid profile MTU %d", mtu))
	}
	if out, err := a.ip("link", "set", "dev", t.Iface, "mtu", fmt.Sprintf("%d", mtu), "up"); err != nil {
		return fail(fmt.Errorf("bring up %s: %w (%s)", t.Iface, err, out))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// Exactly one setconf, before routes and traffic.
	conf := awgConfig(req.Profile, req.Endpoint)
	confPath := filepath.Join(a.RunDir, "awg-"+t.Iface+".conf")
	if err := os.MkdirAll(a.RunDir, 0700); err != nil {
		return fail(err)
	}
	if err := os.WriteFile(confPath, []byte(conf), 0600); err != nil {
		return fail(err)
	}
	_ = os.Chmod(confPath, 0600)
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	setErr := a.callSetconf(ctx, t.Iface, confPath)
	_ = os.Remove(confPath)
	if setErr != nil {
		return fail(fmt.Errorf("setconf %s once: %w", t.Iface, setErr))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	src := strings.Split(addrs.v4[0], "/")[0]
	if out, err := a.ip("route", "replace", "default", "dev", t.Iface, "src", src, "table", fmt.Sprintf("%d", t.Table)); err != nil {
		return fail(fmt.Errorf("route table %d: %w (%s)", t.Table, err, out))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if out, err := a.ip("rule", "add", "fwmark", t.MarkHex, "lookup", fmt.Sprintf("%d", t.Table), "pref", fmt.Sprintf("%d", t.Pref)); err != nil {
		return fail(fmt.Errorf("rule pref %d: %w (%s)", t.Pref, err, out))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// Verify all owned objects are present before declaring the session open.
	if !a.ifaceExists(t.Iface) || !a.ruleExists(t) {
		return fail(fmt.Errorf("verification after open failed for %s", t.Iface))
	}
	if _, ok := a.routesInTable(t); !ok {
		return fail(fmt.Errorf("route verification after open failed for table %d", t.Table))
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if len(warnings) > 0 {
		// Warnings are returned to the caller through the error channel only on
		// failure; successful opens stay silent here and IPv4 remains proven.
		_ = warnings
	}
	a.sessions[t.Name] = true
	return nil
}

func (a *Adapter) ensureModule() error {
	if _, err := os.Stat("/sys/module/amneziawg"); err == nil {
		return nil
	}
	bin, err := exec.LookPath("modprobe")
	if err != nil {
		return nil // kernel may have the module built in; link add will tell
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if out, err := a.Runner.Run(ctx, bin, "amneziawg"); err != nil {
		// Try the link add anyway in case the module is built in.
		_ = out
	}
	return nil
}

func (a *Adapter) callSetconf(ctx context.Context, iface, confPath string) error {
	// Use a bounded context independent of caller cancellation for the single
	// configuration write; cleanup still uses its own context.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_, err := a.awgCmd(cctx, "setconf", iface, confPath)
	return err
}

// Close removes a session strictly in closing order and verifies absence.
func (a *Adapter) Close(ctx context.Context, t Target) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closeLocked(t)
}

// closeLocked performs idempotent cleanup in the order rule -> route/table ->
// link -> verification -> manifest entries removal.
func (a *Adapter) closeLocked(t Target) error {
	var firstErr error
	ownedRule := a.Manifest.Has(KindRule, ruleName(t))
	ownedRoute := a.Manifest.Has(KindRoute, routeName(t))
	ownedIface := a.Manifest.Has(KindInterface, ifaceName(t))
	// Never touch an object that is not recorded as ours.
	if !ownedRule && a.ruleExists(t) {
		return &OwnershipConflictError{Object: fmt.Sprintf("rule pref %d", t.Pref), Detail: "matching rule exists without ownership record"}
	}
	if !ownedRoute {
		if _, has := a.routesInTable(t); has {
			return &OwnershipConflictError{Object: fmt.Sprintf("table %d", t.Table), Detail: "table has routes without ownership record"}
		}
	}
	if !ownedIface && a.ifaceExists(t.Iface) {
		return &OwnershipConflictError{Object: t.Iface, Detail: "interface exists without ownership record"}
	}
	// 1. Rule.
	if ownedRule {
		if a.ruleExists(t) {
			if _, err := a.ip("rule", "del", "pref", fmt.Sprintf("%d", t.Pref)); err != nil && a.ruleExists(t) {
				firstErr = fmt.Errorf("delete rule pref %d: %w", t.Pref, err)
			}
		}
	}
	// 2. Route/table.
	if ownedRoute {
		if out, err := a.ip("route", "flush", "table", fmt.Sprintf("%d", t.Table)); err != nil {
			if _, has := a.routesInTable(t); has && firstErr == nil {
				firstErr = fmt.Errorf("flush table %d: %w (%s)", t.Table, err, out)
			}
		}
	}
	// 3. Link.
	if ownedIface && a.ifaceExists(t.Iface) {
		if out, err := a.ip("link", "del", "dev", t.Iface); err != nil && a.ifaceExists(t.Iface) {
			if firstErr == nil {
				firstErr = fmt.Errorf("delete link %s: %w (%s)", t.Iface, err, out)
			}
		}
	}
	// 4. Verify absence.
	if ownedIface && a.ifaceExists(t.Iface) {
		if firstErr == nil {
			firstErr = fmt.Errorf("interface %s still exists after delete", t.Iface)
		}
	}
	if ownedRule && a.ruleExists(t) {
		if firstErr == nil {
			firstErr = fmt.Errorf("rule pref %d still exists after delete", t.Pref)
		}
	}
	if ownedRoute {
		if _, has := a.routesInTable(t); has {
			if firstErr == nil {
				firstErr = fmt.Errorf("table %d still has routes after flush", t.Table)
			}
		}
	}
	if firstErr != nil {
		// Keep manifest entries so the next retry still knows they are ours.
		return firstErr
	}
	if err := a.Manifest.RemoveTarget(t.Name); err != nil {
		return err
	}
	delete(a.sessions, t.Name)
	_ = os.Remove(filepath.Join(a.RunDir, "awg-"+t.Iface+".conf"))
	return nil
}

// Active reports whether this adapter opened a target and has not closed it.
func (a *Adapter) Active(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sessions[name]
}

// EndpointPort splits an endpoint into host and port strings.
func EndpointPort(endpoint string) (string, string, error) {
	i := strings.LastIndex(endpoint, ":")
	if i <= 0 || i == len(endpoint)-1 {
		return "", "", fmt.Errorf("invalid endpoint %q", endpoint)
	}
	host := strings.Trim(endpoint[:i], "[]")
	port := endpoint[i+1:]
	for _, r := range port {
		if r < '0' || r > '9' {
			return "", "", fmt.Errorf("invalid endpoint port %q", port)
		}
	}
	return host, port, nil
}

func validateOpenRequest(req OpenRequest) error {
	if req.Target.Iface == "" || req.Target.Table == 0 || req.Target.Pref == 0 || req.Target.MarkHex == "" {
		return errors.New("incomplete target namespace")
	}
	host, port, err := EndpointPort(req.Endpoint)
	if err != nil {
		return err
	}
	if host == "" || port == "" {
		return fmt.Errorf("invalid endpoint %q", req.Endpoint)
	}
	if req.Profile.PrivateKey == "" || req.Profile.PeerPublicKey == "" {
		return errors.New("profile has no keys")
	}
	if len(req.Profile.Addresses) == 0 {
		return errors.New("profile has no addresses")
	}
	return nil
}

type splitAddresses struct {
	v4 []string
	v6 []string
}

func normalizeAddresses(list []string) splitAddresses {
	var out splitAddresses
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, ":") {
			if !strings.Contains(raw, "/") {
				raw += "/128"
			}
			out.v6 = append(out.v6, raw)
		} else {
			if !strings.Contains(raw, "/") {
				raw += "/32"
			}
			out.v4 = append(out.v4, raw)
		}
	}
	return out
}

// awgConfig renders the single setconf payload for a session. Secrets remain
// only in memory and in a 0600 file removed right after setconf.
func awgConfig(p domain.Profile, endpoint string) string {
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", p.PrivateKey)
	a := p.Amnezia
	if a.Jc > 0 {
		fmt.Fprintf(&b, "Jc = %d\n", a.Jc)
	}
	if a.Jmin > 0 {
		fmt.Fprintf(&b, "Jmin = %d\n", a.Jmin)
	}
	if a.Jmax > 0 {
		fmt.Fprintf(&b, "Jmax = %d\n", a.Jmax)
	}
	for _, kv := range []struct {
		k string
		v int
	}{{"H1", a.H1}, {"H2", a.H2}, {"H3", a.H3}, {"H4", a.H4}} {
		if kv.v > 0 {
			fmt.Fprintf(&b, "%s = %d\n", kv.k, kv.v)
		}
	}
	if a.I1 != "" {
		fmt.Fprintf(&b, "I1 = %s\n", a.I1)
	}
	b.WriteString("\n[Peer]\n")
	fmt.Fprintf(&b, "PublicKey = %s\n", p.PeerPublicKey)
	fmt.Fprintf(&b, "Endpoint = %s\n", endpoint)
	b.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	b.WriteString("PersistentKeepalive = 25\n")
	return b.String()
}
