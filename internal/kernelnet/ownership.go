package kernelnet

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"warp-transport/internal/domain"
)

// Ownership kinds recorded before creating an object.
const (
	KindInterface = "iface"
	KindRule      = "rule"
	KindRoute     = "route"
)

// OwnershipEntry is a single intent/ownership record.
type OwnershipEntry struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Slot       string `json:"slot"`
	Role       string `json:"role"`
	Generation uint64 `json:"generation"`
	OpID       string `json:"op_id"`
	InstanceID string `json:"instance_id"`
	PID        int    `json:"pid"`
}

// OwnershipFile is the persisted manifest format.
type OwnershipFile struct {
	SchemaVersion int              `json:"schema_version"`
	Entries       []OwnershipEntry `json:"entries"`
}

// Manifest owns the in-memory view of ownership.json. Every mutation writes
// the file atomically with 0600 before the kernel object is created.
type Manifest struct {
	mu      sync.Mutex
	path    string
	entries []OwnershipEntry
	loaded  bool
}

// NewManifest creates a manifest handle at path.
func NewManifest(path string) *Manifest { return &Manifest{path: path} }

// Load reads the manifest from disk. A missing file is an empty manifest.
func (m *Manifest) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = nil
	m.loaded = true
	b, err := os.ReadFile(m.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var f OwnershipFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("ownership manifest: %w", err)
	}
	if f.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("ownership manifest: unsupported schema version %d", f.SchemaVersion)
	}
	m.entries = f.Entries
	return nil
}

// Entries returns a copy of all entries.
func (m *Manifest) Entries() []OwnershipEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]OwnershipEntry(nil), m.entries...)
}

// Has reports whether an exact kind/name pair is owned.
func (m *Manifest) Has(kind, name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.Kind == kind && e.Name == name {
			return true
		}
	}
	return false
}

// Add appends an intent and persists the manifest atomically.
func (m *Manifest) Add(e OwnershipEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.entries {
		if m.entries[i].Kind == e.Kind && m.entries[i].Name == e.Name {
			m.entries[i] = e
			return m.flushLocked()
		}
	}
	m.entries = append(m.entries, e)
	return m.flushLocked()
}

// Remove deletes one entry and persists; an empty manifest file is removed.
func (m *Manifest) Remove(kind, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.entries[:0]
	for _, e := range m.entries {
		if e.Kind == kind && e.Name == name {
			continue
		}
		out = append(out, e)
	}
	m.entries = out
	return m.flushLocked()
}

// RemoveTarget removes all entries belonging to a slot/namespace name.
func (m *Manifest) RemoveTarget(slot string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.entries[:0]
	for _, e := range m.entries {
		if e.Slot == slot {
			continue
		}
		out = append(out, e)
	}
	m.entries = out
	return m.flushLocked()
}

func (m *Manifest) flushLocked() error {
	if len(m.entries) == 0 {
		if err := os.Remove(m.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(m.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(OwnershipFile{SchemaVersion: domain.SchemaVersion, Entries: m.entries}, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(dir, filepath.Base(m.path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if name != "" {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, m.path); err != nil {
		return err
	}
	name = ""
	return nil
}

// OwnershipConflictError is returned when a namespace object exists without
// an ownership record: the object is foreign and must not be touched.
type OwnershipConflictError struct {
	Object string
	Detail string
}

func (e *OwnershipConflictError) Error() string {
	return fmt.Sprintf("ownership conflict: %s: %s", e.Object, e.Detail)
}

// processID is separated for tests.
var processID = os.Getpid

func opString(op uint64) string { return fmt.Sprintf("%d", op) }

func unixNow() time.Time { return time.Now().UTC() }
