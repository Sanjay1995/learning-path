package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrNotFound is returned when a profile id has no stored profile.
var ErrNotFound = errors.New("profile: not found")

// Store is a mutex-guarded, file-backed collection of profiles, persisted
// as a single JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	data map[string]*Profile
}

// NewStore loads a Store from path, creating an empty one if the file does
// not yet exist.
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, data: make(map[string]*Profile)}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("profile store: read %s: %w", path, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		return nil, fmt.Errorf("profile store: parse %s: %w", path, err)
	}
	return s, nil
}

// saveLocked writes the store to disk. Callers must hold s.mu.
func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("profile store: create data dir: %w", err)
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("profile store: marshal: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("profile store: write temp file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("profile store: replace file: %w", err)
	}
	return nil
}

// Get returns a copy of the profile for id.
func (s *Store) Get(id string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok {
		return Profile{}, ErrNotFound
	}
	return *p, nil
}

// getOrCreateLocked returns the stored profile for id, creating an empty
// one if needed. Callers must hold s.mu.
func (s *Store) getOrCreateLocked(id string) *Profile {
	p, ok := s.data[id]
	if !ok {
		p = &Profile{ID: id}
		s.data[id] = p
	}
	return p
}

// Upsert replaces the full profile for p.ID (skills and goal), keeping any
// previously stored learning path baseline unless the caller already set
// one.
func (s *Store) Upsert(id string, skills []SkillEntry, goal Goal) (Profile, error) {
	for _, e := range skills {
		if err := ValidateSkillEntry(e); err != nil {
			return Profile{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.getOrCreateLocked(id)
	p.Skills = skills
	p.Goal = goal
	p.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return Profile{}, err
	}
	return *p, nil
}

// AddSkill adds or updates a single skill entry on the profile.
func (s *Store) AddSkill(id string, e SkillEntry) (Profile, error) {
	if err := ValidateSkillEntry(e); err != nil {
		return Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.getOrCreateLocked(id)
	p.upsertSkill(e)
	p.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return Profile{}, err
	}
	return *p, nil
}

// RemoveSkill removes a skill entry by name. It returns ErrNotFound if the
// profile or the skill does not exist.
func (s *Store) RemoveSkill(id, name string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.data[id]
	if !ok {
		return Profile{}, ErrNotFound
	}
	if !p.removeSkill(name) {
		return Profile{}, ErrNotFound
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return Profile{}, err
	}
	return *p, nil
}

// SetGoal updates the profile's goal.
func (s *Store) SetGoal(id string, goal Goal) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.getOrCreateLocked(id)
	p.Goal = goal
	p.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(); err != nil {
		return Profile{}, err
	}
	return *p, nil
}

// SetLastPath stores the most recently computed learning path for id, used
// as the baseline for change reporting on the next recompute.
func (s *Store) SetLastPath(id string, steps []PathStep) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.getOrCreateLocked(id)
	p.LastPath = steps
	if err := s.saveLocked(); err != nil {
		return err
	}
	return nil
}
