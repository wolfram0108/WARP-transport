package engine

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"warp-transport/internal/history"
	"warp-transport/internal/store"
)

func parseAvailabilityLine(line string) (at time.Time, slot string, ok bool, delayMS int, valid bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return
	}
	t, err := time.Parse(time.RFC3339, fields[0])
	if err != nil {
		return
	}
	at = t.UTC()
	for _, f := range fields[1:] {
		switch {
		case strings.HasPrefix(f, "slot="):
			slot = strings.TrimPrefix(f, "slot=")
		case strings.HasPrefix(f, "ok="):
			ok = strings.TrimPrefix(f, "ok=") == "1"
		case strings.HasPrefix(f, "delay_ms="):
			delayMS, _ = strconv.Atoi(strings.TrimPrefix(f, "delay_ms="))
		}
	}
	valid = slot != ""
	return
}

func (d *Daemon) seedHistory() {
	if d.history == nil {
		return
	}
	slots := map[string]string{}
	for slot, ss := range d.state.Slots {
		if ss.Endpoint != "" {
			slots[slot] = ss.Endpoint
		}
	}
	if len(slots) == 0 {
		return
	}
	paths := []string{store.AvailabilityLogPath}
	keep := d.settings.AvailabilityKeep
	if keep < 1 {
		keep = 3
	}
	for i := 1; i <= keep; i++ {
		paths = append(paths, fmt.Sprintf("%s.%d", store.AvailabilityLogPath, i))
	}
	type item struct {
		at    time.Time
		ep    string
		ok    bool
		delay int
	}
	var items []item
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			at, slot, ok, delay, valid := parseAvailabilityLine(sc.Text())
			if !valid {
				continue
			}
			ep := slots[slot]
			if ep == "" {
				continue
			}
			items = append(items, item{at: at, ep: ep, ok: ok, delay: delay})
		}
		_ = f.Close()
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	covered := map[string]time.Time{}
	for _, it := range items {
		lc, ok := covered[it.ep]
		if !ok {
			lc = d.history.LastCovered(it.ep)
			covered[it.ep] = lc
		}
		if !lc.IsZero() && it.at.Before(lc) {
			d.history.SeedRaw(it.at, it.ep, it.ok, it.delay)
		} else {
			d.history.Seed(it.at, it.ep, it.ok, it.delay)
		}
	}
}

func (d *Daemon) Availability(endpoint, rangeKey string, now time.Time) history.Response {
	if !history.ValidRange(rangeKey) {
		rangeKey = "24h"
	}
	d.mu.Lock()
	if endpoint == "" {
		if slot := d.state.Primary; slot != "" {
			endpoint = d.state.Slots[slot].Endpoint
		}
	}
	h := d.history
	d.mu.Unlock()
	if h == nil {
		return history.Response{Endpoint: endpoint, Range: rangeKey, GeneratedAt: now.UTC().Unix()}
	}
	return h.Query(endpoint, rangeKey, now.UTC())
}
