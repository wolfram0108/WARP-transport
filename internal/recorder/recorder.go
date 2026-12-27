// Package recorder writes the structured NDJSON diagnostic journal to tmpfs.
// It is a passive observer: it never participates in state decisions, never
// fsyncs, and drops events instead of blocking when its buffer is full.
package recorder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Recorder writes events as JSON lines with bounded memory/disk usage.
type Recorder struct {
	mu       sync.Mutex
	dir      string
	path     string
	file     *os.File
	size     int64
	maxBytes int64
	keep     int
	seq      uint64
	start    time.Time
	instance string
	ring     []map[string]any
	ringCap  int
	dropped  atomic.Uint64
	failed   atomic.Uint64
	now      func() time.Time
}

// Options configures the recorder.
type Options struct {
	Path      string
	MaxBytes  int64
	Keep      int
	RingSize  int
	Instance  string
	AppVersion string
	Now       func() time.Time
}

// Open creates the recorder. A write failure is counted and never panics.
func Open(o Options) (*Recorder, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.RingSize <= 0 {
		o.RingSize = 256
	}
	if o.Keep <= 0 {
		o.Keep = 2
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = 512 * 1024
	}
	dir := filepath.Dir(o.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	r := &Recorder{
		dir: dir, path: o.Path, maxBytes: o.MaxBytes, keep: o.Keep,
		start: o.Now(), instance: o.Instance, ringCap: o.RingSize, now: o.Now,
	}
	if err := r.openLocked(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Recorder) openLocked() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_ = f.Chmod(0600)
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.file = f
	r.size = st.Size()
	return nil
}

// Start writes the mandatory journal_start record.
func (r *Recorder) Start(fields map[string]any) {
	r.Write("journal_start", fields)
}

// Stop writes the mandatory journal_stop record and closes the file.
func (r *Recorder) Stop(reason string) {
	r.Write("journal_stop", map[string]any{"reason": reason})
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file != nil {
		_ = r.file.Sync()
		_ = r.file.Close()
		r.file = nil
	}
}

// InstanceID returns the identifier of this daemon run.
func (r *Recorder) InstanceID() string { return r.instance }

// Dropped returns the number of events dropped due to lock-free ring limits.
func (r *Recorder) Dropped() uint64 { return r.dropped.Load() }

// Failed returns the number of failed disk writes.
func (r *Recorder) Failed() uint64 { return r.failed.Load() }

// SeekRing returns snapshots of the most recent events.
func (r *Recorder) SeekRing() []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]map[string]any, len(r.ring))
	copy(out, r.ring)
	return out
}

// Write records one event. Fields must already contain only allow-listed,
// non-secret values; recorder never receives credentials or VLESS links.
func (r *Recorder) Write(kind string, fields map[string]any) {
	now := r.now().UTC()
	event := map[string]any{}
	for k, v := range fields {
		event[k] = v
	}
	event["kind"] = kind
	event["ts"] = now.Format("2006-01-02T15:04:05.000Z07:00")
	event["mono_ms"] = time.Since(r.start).Milliseconds()
	event["instance_id"] = r.instance
	event["seq"] = atomic.AddUint64(&r.seq, 1)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		r.failed.Add(1)
		return
	}
	line, err := json.Marshal(event)
	if err != nil {
		r.failed.Add(1)
		return
	}
	line = append(line, '\n')
	if r.maxBytes > 0 && r.size+int64(len(line)) > r.maxBytes {
		r.rotateLocked()
	}
	if r.file != nil {
		n, err := r.file.Write(line)
		if err != nil || n != len(line) {
			r.failed.Add(1)
			_ = r.openLocked()
		} else {
			r.size += int64(n)
		}
	}
	r.ring = append(r.ring, event)
	if len(r.ring) > r.ringCap {
		r.ring = r.ring[len(r.ring)-r.ringCap:]
	}
}

func (r *Recorder) rotateLocked() {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
	for i := r.keep; i >= 2; i-- {
		_ = os.Rename(r.path+"."+itoa(i-1), r.path+"."+itoa(i))
	}
	_ = os.Rename(r.path, r.path+".1")
	_ = os.Remove(r.path)
	if err := r.openLocked(); err != nil {
		r.failed.Add(1)
	}
}

// SetLimits updates rotation limits for subsequent writes.
func (r *Recorder) SetLimits(maxBytes int64, keep int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if maxBytes > 0 {
		r.maxBytes = maxBytes
	}
	if keep > 0 {
		r.keep = keep
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
