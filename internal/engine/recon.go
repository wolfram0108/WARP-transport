package engine

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"warp-transport/internal/model"
	"warp-transport/internal/store"
)

// handshakeInfo is the cheap first-stage result of endpoint reconnaissance.
type handshakeInfo struct {
	OK          bool
	Unsupported bool
	LossPct     int
	RTTms       int
	Torn        bool
	Err         string
}

// Indirections keep the reconnaissance pipeline testable without a kernel.
var (
	reconPrescreen = kernelPrescreen
	reconMeasure   = measureEndpointWithMask
)

func splitFields(s string) []string {
	return strings.Fields(strings.ReplaceAll(s, "|", " "))
}

// splitMaskSpec splits a mask list by "|" only: literal I1 expressions may
// contain spaces (for example "<b 0x...>").
func splitMaskSpec(s string) []string {
	var out []string
	parts := []string{s}
	if strings.Contains(s, "|") {
		parts = strings.Split(s, "|")
	} else if strings.HasPrefix(strings.TrimSpace(s), "<") {
		parts = []string{s}
	} else {
		parts = strings.Fields(s)
	}
	for _, part := range parts {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func normalizePrefix(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "/") {
		_, ipnet, err := net.ParseCIDR(raw)
		if err != nil || ipnet.IP.To4() == nil {
			return ""
		}
		parts := strings.Split(ipnet.IP.To4().String(), ".")
		if len(parts) != 4 {
			return ""
		}
		return parts[0] + "." + parts[1] + "." + parts[2] + "."
	}
	trimmed := strings.TrimSuffix(raw, ".")
	if net.ParseIP(trimmed+".1") == nil {
		return ""
	}
	return trimmed + "."
}

func scanPrefixes(pools string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range splitFields(pools) {
		p := normalizePrefix(raw)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func anchorIPs(pools string) []string {
	var out []string
	for _, p := range scanPrefixes(pools) {
		out = append(out, p+"1")
	}
	return out
}

// poolCandidates returns anchors plus random hosts from the configured /24 prefixes.
func poolCandidates(pools string, sample int, rng *rand.Rand) []string {
	prefixes := scanPrefixes(pools)
	if len(prefixes) == 0 {
		return nil
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range prefixes {
		ip := p + "1"
		if !seen[ip] {
			seen[ip] = true
			out = append(out, ip)
		}
	}
	if sample < 0 {
		sample = 0
	}
	for i := 0; i < sample; i++ {
		p := prefixes[rng.Intn(len(prefixes))]
		ip := fmt.Sprintf("%s%d", p, 2+rng.Intn(253))
		if seen[ip] {
			continue
		}
		seen[ip] = true
		out = append(out, ip)
	}
	return out
}

func endpointsFromIPs(ips, ports []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, ip := range ips {
		for _, port := range ports {
			ep := ip + ":" + port
			if seen[ep] {
				continue
			}
			seen[ep] = true
			out = append(out, ep)
		}
	}
	return out
}

var (
	pingTxRe   = regexp.MustCompile(`(\d+) packets transmitted`)
	pingRxRe   = regexp.MustCompile(`(\d+) (?:packets )?received`)
	pingLossRe = regexp.MustCompile(`([\d.]+)% packet loss`)
	pingSeqRe  = regexp.MustCompile(`(?:icmp_)?seq=(\d+)`)
	pingRTTRe  = regexp.MustCompile(`=\s*[\d.]+/([\d.]+)/`)
)

// parsePingOutput extracts loss, average RTT and the DPI "torn" signature
// (some replies arrived, then the stream stopped before the burst ended).
func parsePingOutput(out string) (lossPct, rttms int, torn bool) {
	tx := 0
	if m := pingTxRe.FindStringSubmatch(out); len(m) == 2 {
		tx, _ = strconv.Atoi(m[1])
	}
	rx := 0
	if m := pingRxRe.FindStringSubmatch(out); len(m) == 2 {
		rx, _ = strconv.Atoi(m[1])
	}
	haveLoss := false
	if m := pingLossRe.FindStringSubmatch(out); len(m) == 2 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil {
			lossPct = int(f + 0.5)
			haveLoss = true
		}
	}
	if !haveLoss {
		if tx > 0 {
			lossPct = (tx - rx) * 100 / tx
		} else {
			lossPct = 100
		}
	}
	hi := -1
	got := 0
	for _, m := range pingSeqRe.FindAllStringSubmatch(out, -1) {
		if len(m) == 2 {
			if seq, err := strconv.Atoi(m[1]); err == nil {
				got++
				if seq > hi {
					hi = seq
				}
			}
		}
	}
	if m := pingRTTRe.FindStringSubmatch(out); len(m) == 2 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil {
			rttms = int(f + 0.5)
		}
	}
	if rttms <= 0 && got > 0 {
		rttms = 1
	}
	if got > 0 && tx > 0 && tx-1-hi >= 2 {
		torn = true
	}
	return lossPct, rttms, torn
}

func findIPBin() string {
	if p, err := exec.LookPath("ip"); err == nil {
		return p
	}
	if _, err := os.Stat("/sbin/ip"); err == nil {
		return "/sbin/ip"
	}
	return "ip"
}

func findAwgBin() string {
	for _, name := range []string{"awg", "amneziawg"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func runCmd(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func cloneWarpWithMask(w *WarpFile, mask string) *WarpFile {
	if w == nil {
		return nil
	}
	cp := *w
	cp.Amnezia = map[string]json.RawMessage{}
	for k, v := range w.Amnezia {
		cp.Amnezia[k] = v
	}
	if mask != "" {
		raw, _ := json.Marshal(mask)
		cp.Amnezia["i1"] = raw
	}
	return &cp
}

func cloneWarpWithSession(w *WarpFile, slot string, sess WarpSession) *WarpFile {
	cp := *w
	cp.Sessions = map[string]WarpSession{}
	for k, v := range w.Sessions {
		cp.Sessions[k] = v
	}
	cp.Sessions[slot] = sess
	return &cp
}

func firstIPv4(sess WarpSession) string {
	for _, a := range sess.Address {
		a = strings.TrimSpace(a)
		if a == "" || strings.Contains(a, ":") {
			continue
		}
		if i := strings.Index(a, "/"); i > 0 {
			a = a[:i]
		}
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil {
			return a
		}
	}
	return ""
}

// kernelPrescreen brings up a temporary AmneziaWG interface, waits for a
// handshake and optionally measures loss/RTT/torn with a ping burst. It takes
// the WARP address only when no live slot holds it, so it never shadows a slot.
func kernelPrescreen(ctx context.Context, dev string, w *WarpFile, sess WarpSession, ep, mask string, wait time.Duration, doPing bool) handshakeInfo {
	if w == nil {
		return handshakeInfo{Unsupported: true, Err: "no-warp"}
	}
	ipBin := findIPBin()
	awgBin := findAwgBin()
	if awgBin == "" {
		return handshakeInfo{Unsupported: true, Err: "no-awg"}
	}
	addr := firstIPv4(sess)
	if addr == "" {
		return handshakeInfo{Unsupported: true, Err: "no-address"}
	}
	w2 := cloneWarpWithSession(cloneWarpWithMask(w, mask), "probe", sess)
	conf, err := awgConf(w2, "probe", ep)
	if err != nil {
		return handshakeInfo{Err: "config"}
	}
	_ = os.MkdirAll(store.RunDir, 0700)
	confPath := filepath.Join(store.RunDir, "prescreen-"+dev+".conf")
	if err := os.WriteFile(confPath, []byte(conf), 0600); err != nil {
		return handshakeInfo{Err: "config"}
	}
	defer os.Remove(confPath)
	cleanup := func() {
		_, _ = runCmd(context.Background(), ipBin, "link", "del", dev)
	}
	cleanup()
	if out, err := runCmd(ctx, ipBin, "link", "add", "dev", dev, "type", "amneziawg"); err != nil {
		msg := strings.ToLower(out + " " + err.Error())
		if strings.Contains(msg, "not found") || strings.Contains(msg, "unknown") || strings.Contains(msg, "operation not supported") {
			return handshakeInfo{Unsupported: true, Err: "no-kernel"}
		}
		return handshakeInfo{Err: "link"}
	}
	defer cleanup()
	// Ping replies to the WARP address need that address to be local. Reuse
	// the live slot's address when it exists; only add it to the probe
	// interface when no live slot holds it, so temporary probes never create
	// a duplicate local route next to a working channel.
	if addrs, aerr := runCmd(ctx, ipBin, "-o", "-4", "addr", "show"); aerr != nil || !strings.Contains(addrs, addr+"/") {
		if out, err := runCmd(ctx, ipBin, "addr", "add", addr+"/32", "dev", dev); err != nil {
			return handshakeInfo{Err: "addr:" + strings.TrimSpace(out)}
		}
	}
	if out, err := runCmd(ctx, ipBin, "link", "set", "dev", dev, "mtu", "1280", "up"); err != nil {
		return handshakeInfo{Err: "up:" + strings.TrimSpace(out)}
	}
	if out, err := runCmd(ctx, awgBin, "setconf", dev, confPath); err != nil {
		msg := strings.ToLower(out + " " + err.Error())
		if strings.Contains(msg, "not supported") || strings.Contains(msg, "unknown") || strings.Contains(msg, "invalid") {
			return handshakeInfo{Err: "setconf:" + strings.TrimSpace(out)}
		}
		return handshakeInfo{Err: "setconf:" + strings.TrimSpace(out)}
	}
	deadline := time.Now().Add(wait)
	hsOK := false
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return handshakeInfo{Err: "canceled"}
		}
		if out, err := runCmd(ctx, awgBin, "show", dev, "latest-handshakes"); err == nil {
			for _, line := range strings.Split(out, "\n") {
				f := strings.Fields(line)
				if len(f) >= 2 {
					if ts, e := strconv.ParseInt(f[1], 10, 64); e == nil && ts > 0 {
						hsOK = true
						break
					}
				}
			}
		}
		if hsOK {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !hsOK {
		return handshakeInfo{Err: "handshake"}
	}
	info := handshakeInfo{OK: true}
	if !doPing {
		return info
	}
	pingBin, err := exec.LookPath("ping")
	if err != nil {
		return info
	}
	// The probe interface carries no address; the source address is bound
	// explicitly and policy rules send only the two ping targets through it.
	tid := "5401"
	if strings.HasPrefix(dev, "wtprobe") {
		if n, e := strconv.Atoi(strings.TrimPrefix(dev, "wtprobe")); e == nil {
			tid = strconv.Itoa(5400 + n)
		}
	}
	_, _ = runCmd(ctx, ipBin, "route", "replace", "default", "dev", dev, "table", tid)
	_, _ = runCmd(ctx, ipBin, "rule", "add", "pref", tid, "to", "1.1.1.1/32", "lookup", tid)
	_, _ = runCmd(ctx, ipBin, "rule", "add", "pref", tid, "to", "8.8.8.8/32", "lookup", tid)
	defer func() {
		bg := context.Background()
		for i := 0; i < 4; i++ {
			if _, e := runCmd(bg, ipBin, "rule", "del", "pref", tid); e != nil {
				break
			}
		}
		_, _ = runCmd(bg, ipBin, "route", "flush", "table", tid)
	}()
	out, _ := runCmd(ctx, pingBin, "-I", addr, "-c", "5", "-W", "1", "1.1.1.1")
	loss, rtt, torn := parsePingOutput(out)
	if loss >= 100 {
		out2, _ := runCmd(ctx, pingBin, "-I", addr, "-c", "5", "-W", "1", "8.8.8.8")
		loss, rtt, torn = parsePingOutput(out2)
	}
	info.LossPct, info.RTTms, info.Torn = loss, rtt, torn
	return info
}

// maskCandidates returns the current mask first, followed by configured masks.
// Entries may be generator names (dns, stun, sip) or literal I1 expressions.
func maskCandidates(s store.Settings) []string {
	seen := map[string]bool{}
	var out []string
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			return
		}
		seen[m] = true
		out = append(out, m)
	}
	add(s.AmneziaI1)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	host := s.WarpEndpointHost
	if host == "" {
		host = "engage.cloudflareclient.com"
	}
	for _, name := range splitMaskSpec(s.WarpMasks) {
		switch name {
		case "dns":
			add(genDNSMask(host, rng))
		case "stun":
			add(genSTUNMask(rng))
		case "sip":
			add(genSIPMask(host, rng))
		default:
			if strings.HasPrefix(name, "<") {
				add(name)
			}
		}
	}
	return out
}

func randAlnum(rng *rand.Rand, n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rng.Intn(len(alphabet))]
	}
	return string(b)
}

func genDNSMask(host string, rng *rand.Rand) string {
	var q strings.Builder
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			continue
		}
		fmt.Fprintf(&q, "%02x%s", len(label), hex.EncodeToString([]byte(label)))
	}
	p := 60 + rng.Intn(121)
	return fmt.Sprintf("<r 2><b 0x01000001000000000001%s0000010001000029100000000000%04x000c%04x><r %d>", q.String(), p+4, p, p)
}

func genSTUNMask(rng *rand.Rand) string {
	size := (4 + rng.Intn(5)) * 4
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(rng.Intn(256))
	}
	return fmt.Sprintf("<b 0x0001%04x2112a442><r 12><b 0x8022%04x%s>", size+4, size, hex.EncodeToString(b))
}

func genSIPMask(host string, rng *rand.Rand) string {
	text := fmt.Sprintf("OPTIONS sip:%s SIP/2.0\r\n"+
		"Via: SIP/2.0/UDP 192.168.%d.%d:5060;branch=z9hG4bK%s\r\n"+
		"From: <sip:%s@%s>;tag=%d\r\n"+
		"To: <sip:%s>\r\n"+
		"Call-ID: %s@%s\r\n"+
		"CSeq: %d OPTIONS\r\n"+
		"Max-Forwards: 70\r\n"+
		"User-Agent: PJSIP/2.13\r\n"+
		"Content-Length: 0\r\n\r\n",
		host, rng.Intn(256), 2+rng.Intn(253), randAlnum(rng, 10),
		randAlnum(rng, 8), host, 100000+rng.Intn(900000),
		host, randAlnum(rng, 16), host, 1000+rng.Intn(9000))
	return "<b 0x" + hex.EncodeToString([]byte(text)) + ">"
}

func isTornError(code string) bool {
	switch code {
	case "warmup", "speed-read", "speed-short", "speed-timeout":
		return true
	}
	return false
}

func classifyChannelResult(res model.ChannelResult) model.ChannelResult {
	if res.OK {
		return res
	}
	if res.Torn || isTornError(res.Error) {
		res.Torn = true
	}
	return res
}

func measureEndpointWithMask(ctx context.Context, w *WarpFile, ep string, v *VLESS, s store.Settings, mask string) model.ChannelResult {
	return measureEndpoint(ctx, cloneWarpWithMask(w, mask), ep, v, s)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// persistMask stores a mask that was proven by a successful probe so the live
// slot interfaces are rebuilt with the same I1 expression.
func (d *Daemon) persistMask(mask string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.warp == nil || mask == "" {
		return
	}
	if rawValue(d.warp.Amnezia["i1"]) == mask {
		d.settings.AmneziaI1 = mask
		return
	}
	nw := cloneWarpWithMask(d.warp, mask)
	if err := writeWarpFile(nw); err != nil {
		log.Printf("WARP mask persist: %v", err)
		return
	}
	d.warp = nw
	d.settings.AmneziaI1 = mask
	if err := store.SaveSettings(d.settings); err != nil {
		log.Printf("WARP mask settings persist: %v", err)
	}
	d.kernel.SetWarp(nw)
	d.kernel.SetSettings(d.settings)
	log.Printf("WARP mask rotated after successful probe")
	d.recordActionLocked("mask", "Маска AmneziaWG обновлена после успешной проверки")
}

// reconScan discovers WARP endpoints by probing every configured pool prefix
// and a random sample, without depending on any anchor IP being reachable.
// A candidate is accepted on its own AmneziaWG handshake and ping burst; the
// VLESS full-chain measure is optional ranking data and never vetoes WARP.
func (d *Daemon) reconScan(ctx context.Context, gen int, v *VLESS, warp *WarpFile, explicit []string, measure bool) []model.ChannelResult {
	d.mu.Lock()
	s := d.settings
	live := map[string]bool{}
	if d.state != nil {
		for _, slot := range []string{"a", "b"} {
			if ep := d.state.Slots[slot].Endpoint; ep != "" {
				live[ep] = true
			}
		}
	}
	var known []string
	for ep, r := range d.channels {
		if r.OK {
			known = append(known, ep)
		}
	}
	d.mu.Unlock()
	sort.Strings(known)
	if warp == nil {
		return nil
	}
	wait := time.Duration(s.WarpScanHandshakeSec) * time.Second
	if wait <= 0 {
		wait = 6 * time.Second
	}
	parallel := s.WarpScanParallel
	if parallel < 1 {
		parallel = 1
	}
	if parallel > 8 {
		parallel = 8
	}
	masks := maskCandidates(s)
	if len(masks) == 0 {
		masks = []string{""}
	}
	sess, ok := warp.Sessions["probe"]
	if !ok {
		sess, ok = warp.Sessions["a"]
	}
	if !ok {
		return nil
	}
	poolIPs := poolCandidates(s.WarpScanPools, s.WarpScanSample, rand.New(rand.NewSource(time.Now().UnixNano())))
	mainPorts := splitFields(s.WarpScanPorts)
	extPorts := splitFields(s.WarpScanPortsExt)

	seen := map[string]bool{}
	var base []string
	addBase := func(ep string) {
		ep = strings.TrimSpace(ep)
		if ep == "" || seen[ep] || live[ep] {
			return
		}
		seen[ep] = true
		base = append(base, ep)
	}
	for _, ep := range known {
		addBase(ep)
	}
	for _, ep := range explicit {
		addBase(ep)
	}

	var groups [][]string
	if len(base) > 0 {
		groups = append(groups, base)
	}
	addGroup := func(ips, ports []string) {
		var group []string
		for _, ep := range endpointsFromIPs(ips, ports) {
			if seen[ep] || live[ep] {
				continue
			}
			seen[ep] = true
			group = append(group, ep)
		}
		if len(group) > 0 {
			groups = append(groups, group)
		}
	}
	for _, port := range mainPorts {
		addGroup(poolIPs, []string{port})
	}
	// Extended ports are a fallback: probe them on a small slice of the pool so
	// a hostile network cannot multiply the search into hundreds of probes.
	if len(extPorts) > 0 && len(poolIPs) > 0 {
		addGroup(poolIPs[:minInt(len(poolIPs), 4)], extPorts)
	}
	if len(groups) == 0 {
		return nil
	}

	stopOK := s.WarpScanStopOK
	if stopOK <= 0 {
		stopOK = 2
	}
	planned := len(base) + len(poolIPs)*len(mainPorts)
	var budgetDeadline time.Time
	if s.WarpScanBudgetSec > 0 {
		var cancel context.CancelFunc
		budget := time.Duration(s.WarpScanBudgetSec) * time.Second
		ctx, cancel = context.WithTimeout(ctx, budget)
		defer cancel()
		budgetDeadline = time.Now().Add(budget)
	}

	var results []model.ChannelResult
	done := 0
	okCount := 0
	unsupported := false
	for mi, mask := range masks {
		if ctx.Err() != nil || okCount >= stopOK || unsupported {
			break
		}
		maskCtx, maskCancel := context.WithCancel(ctx)
		if !budgetDeadline.IsZero() {
			remaining := time.Until(budgetDeadline)
			if remaining <= 0 {
				maskCancel()
				break
			}
			// A wrong I1 mask must not consume the whole search budget.
			slice := remaining / time.Duration(len(masks)-mi)
			if slice <= 0 {
				slice = remaining
			}
			maskCtx, maskCancel = context.WithTimeout(ctx, slice)
		}
		beforeOK := okCount
		var current []model.ChannelResult
		for _, group := range groups {
			if maskCtx.Err() != nil || okCount >= stopOK || unsupported {
				break
			}
			if end := done + len(group); end > planned {
				planned = end
			}
			stageCtx, stageCancel := context.WithCancel(maskCtx)
			jobs := make(chan string)
			out := make(chan model.ChannelResult, parallel*2)
			var wg sync.WaitGroup
			workers := minInt(parallel, len(group))
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					dev := fmt.Sprintf("wtprobe%d", idx+1)
					for ep := range jobs {
						res, unsup := prescreenOneMask(stageCtx, dev, warp, sess, ep, mask, wait)
						if unsup {
							res = model.ChannelResult{Endpoint: ep, Error: "unsupported", Checked: time.Now().UTC().Format(time.RFC3339)}
						}
						select {
						case out <- res:
						case <-stageCtx.Done():
							return
						}
					}
				}(i)
			}
			go func() {
				defer close(jobs)
				for _, ep := range group {
					select {
					case <-stageCtx.Done():
						return
					case jobs <- ep:
					}
				}
			}()
			go func() {
				wg.Wait()
				close(out)
			}()
			for res := range out {
				done++
				if res.Error == "unsupported" {
					unsupported = true
					stageCancel()
				}
				current = append(current, res)
				note := "Прескрин: нет рукопожатия"
				if res.OK {
					note = "Прескрин: рукопожатие прошло"
				}
				d.updateSearchProgress(gen, done, planned, res.Endpoint, note)
				if res.OK {
					okCount++
				}
				if okCount >= stopOK || unsupported {
					stageCancel()
				}
			}
			stageCancel()
		}
		maskCancel()
		results = current
		if okCount > beforeOK || unsupported {
			break
		}
	}

	if !measure || v == nil || okCount == 0 || ctx.Err() != nil {
		return results
	}
	var okIdx []int
	for i := range results {
		if results[i].OK {
			okIdx = append(okIdx, i)
		}
	}
	sort.SliceStable(okIdx, func(i, j int) bool {
		a, b := results[okIdx[i]], results[okIdx[j]]
		if a.LossPct != b.LossPct {
			return a.LossPct < b.LossPct
		}
		if a.RTTms != b.RTTms {
			return a.RTTms < b.RTTms
		}
		return a.Endpoint < b.Endpoint
	})
	maxFull := s.WarpScanMaxFull
	if maxFull <= 0 {
		maxFull = 6
	}
	stopFull := s.WarpScanStopOK
	if stopFull <= 0 {
		stopFull = 2
	}
	fullDone, fullOK := 0, 0
	for _, idx := range okIdx {
		if fullDone >= maxFull || fullOK >= stopFull || ctx.Err() != nil {
			break
		}
		ep := results[idx].Endpoint
		mask := results[idx].Mask
		r := reconMeasure(ctx, warp, ep, v, s, mask)
		if !r.OK && (r.Torn || isTornError(r.Error)) && len(masks) > 1 {
			for _, alt := range masks {
				if alt == mask || ctx.Err() != nil {
					continue
				}
				r2 := reconMeasure(ctx, warp, ep, v, s, alt)
				if r2.OK {
					r = r2
					mask = alt
					results[idx].Mask = alt
					break
				}
			}
		}
		fullDone++
		d.updateSearchProgress(gen, done, planned, ep, fmt.Sprintf("Полный замер %d/%d", fullDone, len(okIdx)))
		if r.OK {
			fullOK++
			results[idx].SpeedMbps = r.SpeedMbps
			results[idx].LatencyMS = r.LatencyMS
			results[idx].Checked = r.Checked
		}
	}
	return results
}

// prescreenOneMask checks one candidate with one I1 mask. Any completed
// handshake is WARP liveness; a torn ping burst is reported as not OK.
func prescreenOneMask(ctx context.Context, dev string, w *WarpFile, sess WarpSession, ep, mask string, wait time.Duration) (model.ChannelResult, bool) {
	info := reconPrescreen(ctx, dev, w, sess, ep, mask, wait, true)
	if info.Unsupported {
		return model.ChannelResult{Endpoint: ep, Error: "unsupported"}, true
	}
	// A handshake alone is control-plane proof. A candidate may be accepted
	// only after at least one data-plane echo reply through the probe tunnel.
	dataOK := info.OK && !info.Torn && info.LossPct < 100
	res := model.ChannelResult{
		Endpoint: ep, OK: dataOK, LossPct: info.LossPct, RTTms: info.RTTms,
		Torn: info.Torn, Mask: mask, Checked: time.Now().UTC().Format(time.RFC3339),
	}
	if !info.OK {
		res.Error = info.Err
		if res.Error == "" {
			res.Error = "handshake"
		}
	} else if info.Torn {
		res.Error = "torn"
	} else if info.LossPct >= 100 {
		res.Error = "no_data"
	}
	return res, false
}
