// Package profile stores user skill profiles and goals as JSON on disk.
package profile

import (
	"fmt"
	"strings"
	"time"
)

// SkillEntry is one skill the user already has, at a self-reported level
// and years of experience.
type SkillEntry struct {
	Name  string  `json:"name"`
	Level int     `json:"level"`
	Years float64 `json:"years"`
}

// Goal describes what the user is working towards. It is backed by a set
// of target skill names that must exist in the skill graph; Name and Type
// are free-form labels for display (for example a role or project name).
type Goal struct {
	Name         string   `json:"name,omitempty"`
	Type         string   `json:"type,omitempty"`
	TargetSkills []string `json:"target_skills"`
}

// PathSkill is the persisted, denormalized shape of a learning path skill.
// Kept local to this package (instead of importing internal/path) so that
// profile has no dependency on path; callers convert at the boundary.
type PathSkill struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// PathStep is the persisted shape of one learning path step.
type PathStep struct {
	Index  int         `json:"index"`
	Skills []PathSkill `json:"skills"`
}

// Profile is one user's stored skill profile.
type Profile struct {
	ID        string       `json:"id"`
	Skills    []SkillEntry `json:"skills"`
	Goal      Goal         `json:"goal"`
	LastPath  []PathStep   `json:"last_path,omitempty"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// ValidateSkillEntry checks that an entry has a usable name and level/years
// within range.
func ValidateSkillEntry(e SkillEntry) error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("skill name is required")
	}
	if e.Level < 1 || e.Level > 5 {
		return fmt.Errorf("skill level must be between 1 and 5, got %d", e.Level)
	}
	if e.Years < 0 {
		return fmt.Errorf("years must not be negative, got %v", e.Years)
	}
	return nil
}

// HasSkill reports whether the profile already lists a skill with the given
// name, case-insensitively.
func (p *Profile) HasSkill(name string) (SkillEntry, bool) {
	for _, s := range p.Skills {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return SkillEntry{}, false
}

// upsertSkill adds or replaces a skill entry by name, case-insensitively.
func (p *Profile) upsertSkill(e SkillEntry) {
	for i, s := range p.Skills {
		if strings.EqualFold(s.Name, e.Name) {
			p.Skills[i] = e
			return
		}
	}
	p.Skills = append(p.Skills, e)
}

// removeSkill removes a skill entry by name, case-insensitively. It reports
// whether a skill was removed.
func (p *Profile) removeSkill(name string) bool {
	for i, s := range p.Skills {
		if strings.EqualFold(s.Name, name) {
			p.Skills = append(p.Skills[:i], p.Skills[i+1:]...)
			return true
		}
	}
	return false
}
