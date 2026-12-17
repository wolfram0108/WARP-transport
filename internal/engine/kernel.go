package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"warp-transport/internal/store"
)

const (
	kifA   = "warpk-a"
	kifB   = "warpk-b"
	tableA = "5181"
	tableB = "5182"
	markA  = "0x51a"
	markB  = "0x51b"
	prefA  = "120"
	prefB  = "121"
)

type Kernel struct {
	warp *WarpFile
}

func NewKernel(w *WarpFile) *Kernel { return &Kernel{warp: w} }

func slotParams(slot string) (iface, table, mark, pref string, err error) {
	switch slot {
	case "a":
		return kifA, tableA, markA, prefA, nil
	case "b":
		return kifB, tableB, markB, prefB, nil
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

func (k *Kernel) TeardownSlot(slot string) {
	iface, table, _, pref, err := slotParams(slot)
	if err != nil {
		return
	}
	_, _ = k.ip("rule", "del", "pref", pref)
	_, _ = k.ip("route", "flush", "table", table)
	_, _ = k.ip("link", "del", "dev", iface)
	_ = os.Remove(filepath.Join(store.RunDir, "awg-"+slot+".conf"))
}

func (k *Kernel) TeardownAll() {
	k.TeardownSlot("a")
	k.TeardownSlot("b")
}

func (k *Kernel) SetupSlot(slot, endpoint string) error {
	iface, table, mark, pref, err := slotParams(slot)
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
	_ = os.Chmod(confPath, 0600)
	sess := k.warp.Sessions[slot]
	if len(sess.Address) < 1 {
		return fmt.Errorf("в профиле %s нет адреса", slot)
	}
	addr4 := sess.Address[0]
	addr4src := addr4
	if i := strings.Index(addr4src, "/"); i >= 0 {
		addr4src = addr4src[:i]
	}
	_, _ = command("modprobe", "amneziawg")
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
		_, _ = k.ip("-6", "addr", "add", sess.Address[1], "dev", iface)
	}
	if out, err := k.ip("link", "set", "dev", iface, "mtu", fmt.Sprintf("%d", k.warp.MTU), "up"); err != nil {
		return fail("подъём "+iface, err, out)
	}
	if out, err := command(awg, "setconf", iface, confPath); err != nil {
		return fail("настройка "+iface, err, out)
	}
	if out, err := k.ip("route", "replace", "default", "dev", iface, "src", addr4src, "table", table); err != nil {
		return fail("маршрут "+table, err, out)
	}
	if out, err := k.ip("rule", "add", "fwmark", mark, "lookup", table, "pref", pref); err != nil {
		return fail("правило "+pref, err, out)
	}
	return nil
}
