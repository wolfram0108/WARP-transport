package history

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	TierRaw    = "raw"
	TierMinute = "minute"
	Tier10Min  = "10m"
	TierHour   = "hour"
	TierDay    = "day"
)

type Sample struct {
	At      time.Time
	OK      bool
	DelayMS int
}

type bucket struct {
	Start   int64
	Probes  uint32
	OK      uint32
	Sum     uint64
	Max     uint32
	Min     uint32
	written bool
}

type diskRecord struct {
	Tier   string `json:"tier"`
	Start  int64  `json:"start"`
	Probes uint32 `json:"probes"`
	OK     uint32 `json:"ok"`
	Sum    uint64 `json:"sum"`
	Max    uint32 `json:"max"`
	Min    uint32 `json:"min"`
}

type series struct {
	endpoint string
	raw      []Sample
	tiers    map[string][]bucket
	firstAt  time.Time
	lastFail time.Time
}

type Store struct {
	mu       sync.Mutex
	dir      string
	series   map[string]*series
	maxBytes int64
	keep     int
}

type RangeSpec struct {
	Key          string
	Duration     int64
	StepSeconds  int
	Blocks       int
	BlockSeconds int
	Tier         string
}

var rangeSpecs = []RangeSpec{
	{Key: "5m", Duration: 300, StepSeconds: 3, Blocks: 50, BlockSeconds: 6, Tier: TierRaw},
	{Key: "1h", Duration: 3600, StepSeconds: 3, Blocks: 60, BlockSeconds: 60, Tier: TierRaw},
	{Key: "24h", Duration: 86400, StepSeconds: 60, Blocks: 72, BlockSeconds: 1200, Tier: TierMinute},
	{Key: "7d", Duration: 7 * 86400, StepSeconds: 600, Blocks: 84, BlockSeconds: 7200, Tier: Tier10Min},
	{Key: "30d", Duration: 30 * 86400, StepSeconds: 3600, Blocks: 60, BlockSeconds: 43200, Tier: TierHour},
	{Key: "all", Duration: 365 * 86400, StepSeconds: 86400, Blocks: 73, BlockSeconds: 432000, Tier: TierDay},
}

var tierDur = map[string]int64{
	TierMinute: 60,
	Tier10Min:  600,
	TierHour:   3600,
	TierDay:    86400,
}

var tierCaps = map[string]int{
	TierMinute: 1500,
	Tier10Min:  1020,
	TierHour:   744,
	TierDay:    370,
}

var tierOrder = []string{TierMinute, Tier10Min, TierHour, TierDay}

type Block struct {
	Start        int64    `json:"start"`
	End          int64    `json:"end"`
	Probes       int      `json:"probes"`
	OK           int      `json:"ok"`
	Status       string   `json:"status"`
	Availability *float64 `json:"availability"`
	LatencyMS    *float64 `json:"latency_ms"`
	LatencyMaxMS *int     `json:"latency_max_ms,omitempty"`
	LatencyMinMS *int     `json:"latency_min_ms,omitempty"`
}

type Summary struct {
	Probes           int      `json:"probes"`
	OK               int      `json:"ok"`
	Availability     *float64 `json:"availability"`
	LatencyMS        *float64 `json:"latency_ms"`
	LatencyMaxMS     *int     `json:"latency_max_ms,omitempty"`
	LatencyCurrentMS *int     `json:"latency_current_ms,omitempty"`
	UptimeSeconds    *int64   `json:"uptime_seconds,omitempty"`
}

type Response struct {
	Endpoint     string  `json:"endpoint"`
	Range        string  `json:"range"`
	StepSeconds  int     `json:"step_seconds"`
	BlockSeconds int     `json:"block_seconds"`
	GeneratedAt  int64   `json:"generated_at"`
	Blocks       []Block `json:"blocks"`
	Summary      Summary `json:"summary"`
}

func ValidRange(key string) bool {
	for _, spec := range rangeSpecs {
		if spec.Key == key {
			return true
		}
	}
	return false
}

func RangeSpecFor(key string) RangeSpec {
	for _, spec := range rangeSpecs {
		if spec.Key == key {
			return spec
		}
	}
	return rangeSpecs[2]
}

func New(dir string) (*Store, error) {
	s := &Store{series: map[string]*series{}}
	if dir == "" {
		return s, nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return s, err
	}
	s.dir = dir
	return s, nil
}

func mod(a, b int64) int64 {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

func tierStart(unix int64, tier string) int64 {
	dur := tierDur[tier]
	return unix - mod(unix, dur)
}

func (s *Store) filePath(endpoint string) string {
	name := base64.RawURLEncoding.EncodeToString([]byte(endpoint)) + ".jsonl"
	return filepath.Join(s.dir, name)
}

// SetLimits bounds each availability history file by size and keeps the given
// number of rotated archives (.1 .. .keep). Zero values keep the current limit.
func (s *Store) SetLimits(maxBytes int64, keep int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if maxBytes > 0 {
		s.maxBytes = maxBytes
	}
	if keep > 0 {
		s.keep = keep
	}
}

func (s *Store) effectiveKeep() int {
	if s.keep > 0 {
		return s.keep
	}
	return 3
}

func (s *Store) ensureLocked(endpoint string) *series {
	if ser, ok := s.series[endpoint]; ok {
		return ser
	}
	ser := &series{endpoint: endpoint, tiers: map[string][]bucket{}}
	if s.dir != "" {
		s.loadLocked(ser)
	}
	s.series[endpoint] = ser
	return ser
}

func (s *Store) loadLocked(ser *series) {
	path := s.filePath(ser.endpoint)
	paths := []string{path}
	for i := 1; i <= s.effectiveKeep(); i++ {
		paths = append(paths, path+"."+strconv.Itoa(i))
	}
	byTier := map[string]map[int64]bucket{}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var rec diskRecord
			if err := json.Unmarshal(line, &rec); err != nil {
				continue
			}
			if _, ok := tierDur[rec.Tier]; !ok {
				continue
			}
			if byTier[rec.Tier] == nil {
				byTier[rec.Tier] = map[int64]bucket{}
			}
			byTier[rec.Tier][rec.Start] = bucket{
				Start: rec.Start, Probes: rec.Probes, OK: rec.OK,
				Sum: rec.Sum, Max: rec.Max, Min: rec.Min, written: true,
			}
		}
		_ = f.Close()
	}
	var earliest int64
	for _, tier := range tierOrder {
		m := byTier[tier]
		if len(m) == 0 {
			continue
		}
		keys := make([]int64, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		if len(keys) > tierCaps[tier] {
			keys = keys[len(keys)-tierCaps[tier]:]
		}
		list := make([]bucket, 0, len(keys))
		for _, k := range keys {
			b := m[k]
			list = append(list, b)
			if earliest == 0 || b.Start < earliest {
				earliest = b.Start
			}
		}
		ser.tiers[tier] = list
	}
	if earliest > 0 {
		ser.firstAt = time.Unix(earliest, 0).UTC()
	}
	// Compact once at startup: drops duplicates and buckets beyond the retention window.
	s.compactLocked(ser)
}

func (s *Store) compactLocked(ser *series) {
	if s.dir == "" {
		return
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, tier := range tierOrder {
		for _, b := range ser.tiers[tier] {
			_ = enc.Encode(diskRecord{Tier: tier, Start: b.Start, Probes: b.Probes, OK: b.OK, Sum: b.Sum, Max: b.Max, Min: b.Min})
		}
	}
	path := s.filePath(ser.endpoint)
	if buf.Len() == 0 {
		_ = os.Remove(path)
		for i := 1; i <= s.effectiveKeep(); i++ {
			_ = os.Remove(path + "." + strconv.Itoa(i))
		}
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0644); err != nil {
		log.Printf("history compact: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("history compact: %v", err)
		return
	}
	// The compacted main file already contains the merged tiers from every
	// archive read above; archives are no longer needed.
	for i := 1; i <= s.effectiveKeep(); i++ {
		_ = os.Remove(path + "." + strconv.Itoa(i))
	}
}

func (s *Store) appendRecord(ser *series, tier string, b bucket) {
	if s.dir == "" {
		return
	}
	path := s.filePath(ser.endpoint)
	line, err := json.Marshal(diskRecord{Tier: tier, Start: b.Start, Probes: b.Probes, OK: b.OK, Sum: b.Sum, Max: b.Max, Min: b.Min})
	if err != nil {
		return
	}
	line = append(line, '\n')
	if s.maxBytes > 0 {
		if st, err := os.Stat(path); err == nil && st.Size()+int64(len(line)) > s.maxBytes {
			s.rotateFileLocked(path)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("history append: %v", err)
		return
	}
	defer f.Close()
	_, _ = f.Write(line)
}

// rotateFileLocked shifts path to path.1 and keeps at most keep archives.
func (s *Store) rotateFileLocked(path string) {
	keep := s.effectiveKeep()
	for i := keep; i >= 2; i-- {
		_ = os.Rename(path+"."+strconv.Itoa(i-1), path+"."+strconv.Itoa(i))
	}
	_ = os.Rename(path, path+".1")
}

func (s *Store) Add(at time.Time, endpoint string, ok bool, delayMS int) {
	if endpoint == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	s.addLocked(ser, at.UTC(), ok, delayMS, true)
}

// Seed adds backfilled samples to memory without writing finalized buckets to disk.
func (s *Store) Seed(at time.Time, endpoint string, ok bool, delayMS int) {
	if endpoint == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	s.addLocked(ser, at.UTC(), ok, delayMS, false)
}

// SeedRaw backfills only the one-hour raw ring without touching persisted tiers.
func (s *Store) SeedRaw(at time.Time, endpoint string, ok bool, delayMS int) {
	if endpoint == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	at = at.UTC()
	if delayMS < 0 {
		delayMS = 0
	}
	if ser.firstAt.IsZero() || at.Before(ser.firstAt) {
		ser.firstAt = at
	}
	if len(ser.raw) == 0 || !at.Before(ser.raw[len(ser.raw)-1].At) {
		ser.raw = append(ser.raw, Sample{At: at, OK: ok, DelayMS: delayMS})
	}
	cutoff := at.Add(-time.Hour)
	drop := 0
	for drop < len(ser.raw) && ser.raw[drop].At.Before(cutoff) {
		drop++
	}
	if drop > 0 {
		ser.raw = ser.raw[drop:]
	}
	const rawCap = 2000
	if len(ser.raw) > rawCap {
		ser.raw = ser.raw[len(ser.raw)-rawCap:]
	}
}

func (s *Store) addLocked(ser *series, at time.Time, ok bool, delayMS int, persist bool) {
	if delayMS < 0 {
		delayMS = 0
	}
	if ser.firstAt.IsZero() || at.Before(ser.firstAt) {
		ser.firstAt = at
	}
	if !ok && (ser.lastFail.IsZero() || at.After(ser.lastFail)) {
		ser.lastFail = at
	}
	if len(ser.raw) == 0 || !at.Before(ser.raw[len(ser.raw)-1].At) {
		ser.raw = append(ser.raw, Sample{At: at, OK: ok, DelayMS: delayMS})
	}
	cutoff := at.Add(-time.Hour)
	drop := 0
	for drop < len(ser.raw) && ser.raw[drop].At.Before(cutoff) {
		drop++
	}
	if drop > 0 {
		ser.raw = ser.raw[drop:]
	}
	const rawCap = 2000
	if len(ser.raw) > rawCap {
		ser.raw = ser.raw[len(ser.raw)-rawCap:]
	}
	for _, tier := range tierOrder {
		list := ser.tiers[tier]
		start := tierStart(at.Unix(), tier)
		if len(list) == 0 || list[len(list)-1].Start < start {
			if len(list) > 0 {
				last := &list[len(list)-1]
				if !last.written {
					if persist {
						s.appendRecord(ser, tier, *last)
					}
					last.written = true
				}
			}
			val := uint32(0)
			okCount := uint32(0)
			if ok {
				val = uint32(delayMS)
				okCount = 1
			}
			b := bucket{Start: start, Probes: 1, OK: okCount, Sum: uint64(val), Max: val, Min: val}
			list = append(list, b)
			if capN := tierCaps[tier]; len(list) > capN {
				list = list[len(list)-capN:]
			}
			ser.tiers[tier] = list
			continue
		}
		if list[len(list)-1].Start == start {
			b := &list[len(list)-1]
			b.Probes++
			if ok {
				b.OK++
				b.Sum += uint64(delayMS)
				if b.Max == 0 || uint32(delayMS) > b.Max {
					b.Max = uint32(delayMS)
				}
				if b.Min == 0 || uint32(delayMS) < b.Min {
					b.Min = uint32(delayMS)
				}
			}
			if b.written {
				b.written = false
			}
			ser.tiers[tier] = list
		}
	}
}

// LastCovered returns the end of the newest finalized persisted bucket, if any.
func (s *Store) LastCovered(endpoint string) time.Time {
	if endpoint == "" {
		return time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	var latest int64
	for _, tier := range tierOrder {
		for _, b := range ser.tiers[tier] {
			if !b.written {
				continue
			}
			end := b.Start + tierDur[tier]
			if end > latest {
				latest = end
			}
		}
	}
	if latest == 0 {
		return time.Time{}
	}
	return time.Unix(latest, 0).UTC()
}

func (s *Store) uptimeLocked(ser *series, now time.Time) *int64 {
	if ser.firstAt.IsZero() {
		return nil
	}
	lastFail := ser.lastFail
	if lastFail.IsZero() {
		for _, tier := range tierOrder {
			var found time.Time
			for _, b := range ser.tiers[tier] {
				if b.OK >= b.Probes {
					continue
				}
				end := time.Unix(b.Start+tierDur[tier], 0).UTC()
				if end.After(now) {
					end = now
				}
				if end.After(found) {
					found = end
				}
			}
			if !found.IsZero() {
				lastFail = found
				break
			}
		}
	}
	start := ser.firstAt
	if !lastFail.IsZero() && lastFail.After(start) {
		start = lastFail
	}
	sec := int64(now.Sub(start).Seconds())
	if sec < 0 {
		sec = 0
	}
	return &sec
}

func (s *Store) Uptime(endpoint string, now time.Time) *int64 {
	if endpoint == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	return s.uptimeLocked(ser, now.UTC())
}

func fptr(v float64) *float64 { return &v }
func iptr(v int) *int         { return &v }

func (s *Store) Query(endpoint, rangeKey string, now time.Time) Response {
	spec := RangeSpecFor(rangeKey)
	now = now.UTC()
	resp := Response{
		Endpoint:     endpoint,
		Range:        spec.Key,
		StepSeconds:  spec.StepSeconds,
		BlockSeconds: spec.BlockSeconds,
		GeneratedAt:  now.Unix(),
		Blocks:       make([]Block, spec.Blocks),
	}
	rangeStart := now.Unix() - spec.Duration
	blockDur := int64(spec.BlockSeconds)
	for i := 0; i < spec.Blocks; i++ {
		start := rangeStart + int64(i)*blockDur
		resp.Blocks[i] = Block{Start: start, End: start + blockDur, Status: "nodata"}
	}
	if endpoint == "" {
		return resp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.ensureLocked(endpoint)
	probes := make([]int, spec.Blocks)
	oks := make([]int, spec.Blocks)
	sums := make([]uint64, spec.Blocks)
	maxes := make([]int, spec.Blocks)
	mins := make([]int, spec.Blocks)
	acc := func(idx int, p, o int, sum uint64, mx, mn int) {
		if idx < 0 || idx >= spec.Blocks {
			return
		}
		probes[idx] += p
		oks[idx] += o
		sums[idx] += sum
		if o > 0 {
			if mx > maxes[idx] {
				maxes[idx] = mx
			}
			if mins[idx] == 0 || mn < mins[idx] {
				mins[idx] = mn
			}
		}
	}
	if spec.Tier == TierRaw {
		for _, smp := range ser.raw {
			at := smp.At.Unix()
			if at < rangeStart || at > now.Unix() {
				continue
			}
			idx := int((at - rangeStart) / blockDur)
			if smp.OK {
				acc(idx, 1, 1, uint64(smp.DelayMS), smp.DelayMS, smp.DelayMS)
			} else {
				acc(idx, 1, 0, 0, 0, 0)
			}
		}
	} else {
		for _, b := range ser.tiers[spec.Tier] {
			if b.Start < rangeStart || b.Start > now.Unix() {
				continue
			}
			idx := int((b.Start - rangeStart) / blockDur)
			acc(idx, int(b.Probes), int(b.OK), b.Sum, int(b.Max), int(b.Min))
		}
	}
	var totalProbes, totalOK int
	var totalSum uint64
	var maxLat int
	var currentLat *int
	for i := range resp.Blocks {
		b := &resp.Blocks[i]
		p, o := probes[i], oks[i]
		b.Probes = p
		b.OK = o
		totalProbes += p
		totalOK += o
		totalSum += sums[i]
		switch {
		case p == 0:
			b.Status = "nodata"
		case o == 0:
			b.Status = "down"
		case o < p:
			b.Status = "partial"
		default:
			b.Status = "ok"
		}
		if p > 0 {
			b.Availability = fptr(float64(o) / float64(p) * 100)
		}
		if o > 0 {
			avg := float64(sums[i]) / float64(o)
			b.LatencyMS = fptr(avg)
			b.LatencyMaxMS = iptr(maxes[i])
			b.LatencyMinMS = iptr(mins[i])
			currentLat = iptr(int(math.Round(avg)))
			if maxes[i] > maxLat {
				maxLat = maxes[i]
			}
		}
	}
	summary := Summary{Probes: totalProbes, OK: totalOK}
	if totalProbes > 0 {
		summary.Availability = fptr(float64(totalOK) / float64(totalProbes) * 100)
	}
	if totalOK > 0 {
		summary.LatencyMS = fptr(float64(totalSum) / float64(totalOK))
		summary.LatencyMaxMS = iptr(maxLat)
	}
	summary.LatencyCurrentMS = currentLat
	summary.UptimeSeconds = s.uptimeLocked(ser, now)
	resp.Summary = summary
	return resp
}
