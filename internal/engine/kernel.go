package engine

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/store"
)

type Kernel struct {
	warp     *WarpFile
	settings store.Settings
}

func NewKernel(w *WarpFile, s store.Settings) *Kernel { return &Kernel{warp: w, settings: s} }

func (k *Kernel) SetWarp(w *WarpFile) { k.warp = w }

func (k *Kernel) SetSettings(s store.Settings) { k.settings = s }

func (k *Kernel) slotParams(slot string) (iface, table, mark, pref string, err error) {
	switch slot {
	case "a":
		return k.settings.IfaceA, k.settings.TableA, k.settings.MarkA, k.settings.PrefA, nil
	case "b":
		return k.settings.IfaceB, k.settings.TableB, k.settings.MarkB, k.settings.PrefB, nil
	default:
		return "", "", "", "", fmt.Errorf("неизвестный слот %q", slot)
	}
}

func command(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (k *Kernel) ip(args ...string) (string, error) {
	ipBin := "/sbin/ip"
	if _, err := os.Stat(ipBin); err != nil {
		ipBin = "ip"
	}
	return command(ipBin, args...)
}

func (k *Kernel) awgBin() (string, error) {
	for _, name := range []string{"awg", "amneziawg"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("не найдена утилита awg/amneziawg")
}

func (k *Kernel) ensureRule(slot string) error {
	_, table, mark, pref, err := k.slotParams(slot)
	if err != nil {
		return err
	}
	out, _ := k.ip("rule", "show")
	if hasSlotRule(out, mark, table) {
		return nil
	}
	if out, err := k.ip("rule", "add", "fwmark", mark, "lookup", table, "pref", pref); err != nil {
		if again, _ := k.ip("rule", "show"); hasSlotRule(again, mark, table) {
			return nil
		}
		return fmt.Errorf("правило %s: %v (%s)", pref, err, out)
	}
	return nil
}

func (k *Kernel) ensureGuard(slot string) error {
	_, table, _, _, err := k.slotParams(slot)
	if err != nil {
		return err
	}
	if out, err := k.ip("route", "replace", "unreachable", "default", "metric", "1000", "table", table); err != nil {
		return fmt.Errorf("заглушка таблицы %s: %v (%s)", table, err, out)
	}
	return nil
}

func (k *Kernel) ArmSlot(slot string) {
	if _, _, _, _, err := k.slotParams(slot); err != nil {
		return
	}
	if err := k.ensureRule(slot); err != nil {
		log.Printf("kernel rule %s: %v", slot, err)
	}
	if err := k.ensureGuard(slot); err != nil {
		log.Printf("kernel guard %s: %v", slot, err)
	}
}

func hasSlotRule(out, mark, table string) bool {
	return strings.Contains(out, "fwmark "+mark+" lookup "+table)
}

func hasSlotRoute(out, iface string) bool {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "default ") && strings.Contains(line, "dev "+iface+" ") && !strings.HasPrefix(line, "unreachable") {
			return true
		}
	}
	return false
}

func (k *Kernel) SlotReady(slot string) bool {
	iface, table, mark, _, err := k.slotParams(slot)
	if err != nil {
		return false
	}
	if _, err := os.Stat("/sys/class/net/" + iface); err != nil {
		return false
	}
	rules, err := k.ip("rule", "show")
	if err != nil || !hasSlotRule(rules, mark, table) {
		return false
	}
	routes, err := k.ip("route", "show", "table", table)
	if err != nil || !hasSlotRoute(routes, iface) {
		return false
	}
	return true
}

// SlotHandshakeFresh proves the WARP transport itself is alive: the interface
// exists, its policy route is armed and a recent WireGuard handshake is present.
// It deliberately never looks at VLESS state.
func (k *Kernel) SlotHandshakeFresh(slot string, maxAge time.Duration) bool {
	if !k.SlotReady(slot) {
		return false
	}
	awg, err := k.awgBin()
	if err != nil {
		return false
	}
	out, err := command(awg, "show", slotIface(k.settings, slot), "latest-handshakes")
	if err != nil {
		return false
	}
	var newest int64
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ts, err := strconv.ParseInt(fields[len(fields)-1], 10, 64)
		if err == nil && ts > newest {
			newest = ts
		}
	}
	if newest <= 0 {
		return false
	}
	age := time.Since(time.Unix(newest, 0))
	return age >= -time.Minute && age <= maxAge
}

func slotIface(s store.Settings, slot string) string {
	if slot == "b" {
		return s.IfaceB
	}
	return s.IfaceA
}

// TeardownSlot removes the tunnel but keeps the mark rule and an unreachable
// route in place so marked traffic can never fall through to the main table.
func (k *Kernel) TeardownSlot(slot string) {
	iface, _, _, _, err := k.slotParams(slot)
	if err != nil {
		return
	}
	k.ArmSlot(slot)
	_, _ = k.ip("link", "del", "dev", iface)
	if err := k.ensureGuard(slot); err != nil {
		log.Printf("kernel guard %s: %v", slot, err)
	}
	_ = os.Remove(filepath.Join(store.RunDir, "awg-"+slot+".conf"))
}

// TeardownAll removes rules, guarded tables and interfaces for a clean stop.
func (k *Kernel) TeardownAll() {
	for _, slot := range []string{"a", "b"} {
		iface, table, _, pref, err := k.slotParams(slot)
		if err != nil {
			continue
		}
		_, _ = k.ip("rule", "del", "pref", pref)
		_, _ = k.ip("route", "flush", "table", table)
		_, _ = k.ip("link", "del", "dev", iface)
		_ = os.Remove(filepath.Join(store.RunDir, "awg-"+slot+".conf"))
	}
}

func (k *Kernel) SetupSlot(slot, endpoint string) error {
	iface, table, mark, pref, err := k.slotParams(slot)
	if err != nil {
		return err
	}
	if endpoint == "" {
		return fmt.Errorf("пустой эндпоинт для слота %s", slot)
	}
	k.TeardownSlot(slot)
	conf, err := awgConf(k.warp, slot, endpoint)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(store.RunDir, 0700); err != nil {
		return err
	}
	confPath := filepath.Join(store.RunDir, "awg-"+slot+".conf")
	if err := os.WriteFile(confPath, []byte(conf), 0600); err != nil {
		return err
	}
	if err := os.Chmod(confPath, 0600); err != nil {
		return fmt.Errorf("права на %s: %v", confPath, err)
	}
	sess := k.warp.Sessions[slot]
	if len(sess.Address) < 1 {
		return fmt.Errorf("в профиле %s нет адреса", slot)
	}
	addr4 := sess.Address[0]
	addr4src := addr4
	if i := strings.Index(addr4src, "/"); i >= 0 {
		addr4src = addr4src[:i]
	}
	if out, err := command("modprobe", "amneziawg"); err != nil {
		return fmt.Errorf("загрузка модуля amneziawg: %v (%s)", err, out)
	}
	awg, err := k.awgBin()
	if err != nil {
		return err
	}
	fail := func(step string, e error, out string) error {
		k.TeardownSlot(slot)
		return fmt.Errorf("%s: %v (%s)", step, e, out)
	}
	if out, err := k.ip("link", "add", "dev", iface, "type", "amneziawg"); err != nil {
		return fail("создание интерфейса "+iface, err, out)
	}
	if out, err := k.ip("-4", "addr", "add", addr4, "dev", iface); err != nil {
		return fail("назначение IPv4 на "+iface, err, out)
	}
	if len(sess.Address) > 1 {
		if out, err := k.ip("-6", "addr", "add", sess.Address[1], "dev", iface); err != nil {
			// IPv4 transport must still come up on routers with IPv6 disabled.
			log.Printf("amneziawg %s: IPv6 %s not added: %v (%s)", iface, sess.Address[1], err, out)
		}
	}
	if out, err := k.ip("link", "set", "dev", iface, "mtu", fmt.Sprintf("%d", k.warp.MTU), "up"); err != nil {
		return fail("подъём "+iface, err, out)
	}
	if out, err := command(awg, "setconf", iface, confPath); err != nil {
		return fail("настройка "+iface+": установленный amneziawg-tools не поддерживает I1 или отклонил конфигурацию", err, out)
	}
	if out, err := k.ip("route", "replace", "default", "dev", iface, "src", addr4src, "metric", "100", "table", table); err != nil {
		return fail("маршрут "+table, err, out)
	}
	if out, err := k.ip("rule", "add", "fwmark", mark, "lookup", table, "pref", pref); err != nil {
		if rules, _ := k.ip("rule", "show"); hasSlotRule(rules, mark, table) {
			return nil
		}
		return fail("правило "+pref, err, out)
	}
	return nil
}
