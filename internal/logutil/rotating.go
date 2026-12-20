package logutil

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// RotatingWriter appends to one log file and keeps a bounded number of rotated copies.
type RotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	file     *os.File
	size     int64
}

var (
	defaultMu      sync.RWMutex
	defaultW       *RotatingWriter
	defaultAvailMu sync.RWMutex
	defaultAvailW  *RotatingWriter
)

func New(path string, maxBytes int64, keep int) (*RotatingWriter, error) {
	if maxBytes <= 0 {
		maxBytes = 512 * 1024
	}
	if keep < 1 {
		keep = 1
	}
	w := &RotatingWriter{path: path, maxBytes: maxBytes, keep: keep}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func SetDefault(w *RotatingWriter) {
	defaultMu.Lock()
	defaultW = w
	defaultMu.Unlock()
}

func Default() *RotatingWriter {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultW
}

func SetAvailability(w *RotatingWriter) {
	defaultAvailMu.Lock()
	defaultAvailW = w
	defaultAvailMu.Unlock()
}

func Availability() *RotatingWriter {
	defaultAvailMu.RLock()
	defer defaultAvailMu.RUnlock()
	return defaultAvailW
}

func (w *RotatingWriter) open() error {
	if err := os.MkdirAll(filepath.Dir(w.path), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	w.file = f
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
	}
	return nil
}

func (w *RotatingWriter) rotate() error {
	if w.file != nil {
		_ = w.file.Sync()
		_ = w.file.Close()
		w.file = nil
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", w.path, w.keep))
	for i := w.keep - 1; i >= 1; i-- {
		oldName := fmt.Sprintf("%s.%d", w.path, i)
		newName := fmt.Sprintf("%s.%d", w.path, i+1)
		if _, err := os.Stat(oldName); err == nil {
			_ = os.Rename(oldName, newName)
		}
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	return nil
}

func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingWriter) SetLimits(maxBytes int64, keep int) {
	w.mu.Lock()
	if maxBytes > 0 {
		w.maxBytes = maxBytes
	}
	if keep > 0 {
		w.keep = keep
	}
	w.mu.Unlock()
}

func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
