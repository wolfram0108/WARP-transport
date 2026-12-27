// Package storage persists the new backend state and WARP profiles. It never
// interprets roles or promotes reserves: saving is a pure serialization, and
// loading returns exactly what was saved.
package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"warp-transport/internal/domain"
)

// State is the persisted part of the orchestrator state.
type State struct {
	SchemaVersion int                            `json:"schema_version"`
	Epoch         uint64                         `json:"epoch"`
	Running       bool                           `json:"running"`
	Autostart     bool                           `json:"autostart"`
	Slots         map[domain.SlotID]*domain.Slot `json:"slots"`
	Pool          []domain.Candidate             `json:"pool,omitempty"`
	Endpoints     map[string]*domain.EndpointRecord `json:"endpoints,omitempty"`
	Vless         []domain.VLESSLink             `json:"vless,omitempty"`
	UpdatedAt     time.Time                      `json:"updated_at,omitempty"`
}

// Store writes state and profile files atomically with 0600 permissions.
type Store struct {
	StatePath    string
	ProfilesPath string
	Now          func() time.Time
}

// New returns a store rooted at the product state locations.
func New() *Store {
	return &Store{
		StatePath:    domain.StateFile,
		ProfilesPath: domain.ProfilesFile,
		Now:          func() time.Time { return time.Now().UTC() },
	}
}

// NewAt returns a store using explicit paths (tests, alternate roots).
func NewAt(statePath, profilesPath string) *Store {
	return &Store{StatePath: statePath, ProfilesPath: profilesPath, Now: func() time.Time { return time.Now().UTC() }}
}

// FreshState returns the initial state without any prepopulated endpoints or
// promoted roles.
func FreshState() State {
	st := State{
		SchemaVersion: domain.SchemaVersion,
		Slots:         map[domain.SlotID]*domain.Slot{},
		Endpoints:     map[string]*domain.EndpointRecord{},
	}
	for _, s := range domain.Slots() {
		st.Slots[s] = &domain.Slot{State: domain.StateEmpty, W: domain.CheckUnknown, V: domain.CheckUnknown}
	}
	return st
}

// LoadState reads the state file. A missing file yields FreshState. It never
// rewrites the file and never changes roles or slots.
func (s *Store) LoadState() (State, error) {
	b, err := os.ReadFile(s.StatePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FreshState(), nil
		}
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, fmt.Errorf("state: %w", err)
	}
	if st.SchemaVersion != domain.SchemaVersion {
		return State{}, fmt.Errorf("state: unsupported schema version %d", st.SchemaVersion)
	}
	normalizeMapsForLoad(&st)
	return st, nil
}

// normalizeMapsForLoad only initializes empty and missing collections so that
// callers never need nil checks. It must not alter roles, sessions or slots.
func normalizeMapsForLoad(st *State) {
	if st.Slots == nil {
		st.Slots = map[domain.SlotID]*domain.Slot{}
	}
	for _, s := range domain.Slots() {
		if st.Slots[s] == nil {
			st.Slots[s] = &domain.Slot{State: domain.StateEmpty, W: domain.CheckUnknown, V: domain.CheckUnknown}
		}
	}
	if st.Endpoints == nil {
		st.Endpoints = map[string]*domain.EndpointRecord{}
	}
}

// SaveState writes the state atomically and does not modify it in memory.
func (s *Store) SaveState(st State) error {
	if st.SchemaVersion == 0 {
		st.SchemaVersion = domain.SchemaVersion
	}
	if st.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("state: unsupported schema version %d", st.SchemaVersion)
	}
	st.UpdatedAt = s.Now()
	return writeAtomicJSON(s.StatePath, st)
}

// LoadProfiles reads the profile bundle. A missing file yields an empty
// bundle. It never invents or rotates profiles.
func (s *Store) LoadProfiles() (domain.ProfileBundle, error) {
	b, err := os.ReadFile(s.ProfilesPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.ProfileBundle{SchemaVersion: domain.SchemaVersion, Current: map[domain.ProfileRole]*domain.Profile{}, Pending: map[domain.ProfileRole]*domain.Profile{}}, nil
		}
		return domain.ProfileBundle{}, err
	}
	var pb domain.ProfileBundle
	if err := json.Unmarshal(b, &pb); err != nil {
		return domain.ProfileBundle{}, fmt.Errorf("profiles: %w", err)
	}
	if pb.SchemaVersion != domain.SchemaVersion {
		return domain.ProfileBundle{}, fmt.Errorf("profiles: unsupported schema version %d", pb.SchemaVersion)
	}
	if pb.Current == nil {
		pb.Current = map[domain.ProfileRole]*domain.Profile{}
	}
	if pb.Pending == nil {
		pb.Pending = map[domain.ProfileRole]*domain.Profile{}
	}
	if pb.Retired == nil {
		pb.Retired = map[domain.ProfileRole][]domain.Profile{}
	}
	return pb, nil
}

// SaveProfiles writes the profile bundle atomically with 0600 permissions.
func (s *Store) SaveProfiles(pb domain.ProfileBundle) error {
	if pb.SchemaVersion == 0 {
		pb.SchemaVersion = domain.SchemaVersion
	}
	if pb.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("profiles: unsupported schema version %d", pb.SchemaVersion)
	}
	return writeAtomicJSON(s.ProfilesPath, pb)
}

func writeAtomicJSON(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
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
	if err := os.Rename(name, path); err != nil {
		return err
	}
	name = ""
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer d.Close()
	_ = d.Sync()
	return nil
}
