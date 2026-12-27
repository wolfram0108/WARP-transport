// Package logutil provides size-bounded rotating file output for the main
// daemon text log. The structured diagnostic journal has its own recorder.
package logutil

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// Rotating writes to path, rotating to path.1..path.N when maxBytes is
// exceeded.
type Rotating struct {
	mu    sync.Mutex
	path  string
	max   int64
	keep  int
	file  *os.File
	size  int64
	closed bool
}

// New opens (or creates) a rotating log file.
func New(path string, maxBytes int64, keep int) (*Rotating, error) {
	if maxBytes <= 0 {
		maxBytes = 512 * 1024
	}
	if keep <= 0 {
		keep = 3
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	r := &Rotating{path: path, max: maxBytes, keep: keep}
	if err := r.openLocked(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Rotating) openLocked() error {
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

// Write implements io.Writer and never returns a short write on success.
func (r *Rotating) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.file == nil {
		return len(p), nil
	}
	if r.max > 0 && r.size+int64(len(p)) > r.max {
		r.rotateLocked()
	}
	if r.file == nil {
		return len(p), nil
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *Rotating) rotateLocked() {
	_ = r.file.Close()
	r.file = nil
	for i := r.keep; i >= 2; i-- {
		_ = os.Rename(r.path+"."+strconv.Itoa(i-1), r.path+"."+strconv.Itoa(i))
	}
	_ = os.Rename(r.path, r.path+".1")
	_ = os.Remove(r.path)
	_ = r.openLocked()
}

// SetLimits updates rotation limits for subsequent writes.
func (r *Rotating) SetLimits(maxBytes int64, keep int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if maxBytes > 0 {
		r.max = maxBytes
	}
	if keep > 0 {
		r.keep = keep
	}
	r.mu.Unlock()
}

// Close closes the current file.
func (r *Rotating) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
}

var (
	defaultMu sync.Mutex
	defaultR  *Rotating
)

// SetDefault registers the daemon's main rotating log for settings updates.
func SetDefault(r *Rotating) {
	defaultMu.Lock()
	defaultR = r
	defaultMu.Unlock()
}

// UpdateDefaultLimits applies new limits to the registered main log.
func UpdateDefaultLimits(maxBytes int64, keep int) {
	defaultMu.Lock()
	r := defaultR
	defaultMu.Unlock()
	r.SetLimits(maxBytes, keep)
}
