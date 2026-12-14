package profile

import (
	"path/filepath"
	"testing"
)

func TestValidateSkillEntry(t *testing.T) {
	cases := []struct {
		name    string
		entry   SkillEntry
		wantErr bool
	}{
		{"valid", SkillEntry{Name: "Go", Level: 3, Years: 1.5}, false},
		{"valid min level", SkillEntry{Name: "Go", Level: 1, Years: 0}, false},
		{"valid max level", SkillEntry{Name: "Go", Level: 5, Years: 10}, false},
		{"empty name", SkillEntry{Name: "  ", Level: 3}, true},
		{"level too low", SkillEntry{Name: "Go", Level: 0}, true},
		{"level too high", SkillEntry{Name: "Go", Level: 6}, true},
		{"negative years", SkillEntry{Name: "Go", Level: 3, Years: -1}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSkillEntry(tc.entry)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestStoreUpsertAddRemoveSkillPersists(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "profiles.json")

	s, err := NewStore(storePath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	if _, err := s.Upsert("u1", []SkillEntry{{Name: "SQL", Level: 2, Years: 1}}, Goal{Name: "backend", TargetSkills: []string{"PostgreSQL"}}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	// A fresh store instance must see what was persisted to disk.
	reloaded, err := NewStore(storePath)
	if err != nil {
		t.Fatalf("NewStore (reload): %v", err)
	}
	p, err := reloaded.Get("u1")
	if err != nil {
		t.Fatalf("Get after reload: %v", err)
	}
	if len(p.Skills) != 1 || p.Skills[0].Name != "SQL" {
		t.Fatalf("reloaded profile skills = %v, want [SQL]", p.Skills)
	}

	if _, err := reloaded.AddSkill("u1", SkillEntry{Name: "Docker", Level: 3, Years: 2}); err != nil {
		t.Fatalf("AddSkill: %v", err)
	}
	p, _ = reloaded.Get("u1")
	if len(p.Skills) != 2 {
		t.Fatalf("after AddSkill, skills = %v, want 2 entries", p.Skills)
	}

	// Adding the same skill name again should update, not duplicate.
	if _, err := reloaded.AddSkill("u1", SkillEntry{Name: "docker", Level: 5, Years: 3}); err != nil {
		t.Fatalf("AddSkill (update): %v", err)
	}
	p, _ = reloaded.Get("u1")
	if len(p.Skills) != 2 {
		t.Fatalf("case-insensitive re-add should update in place, got %v", p.Skills)
	}
	if e, ok := p.HasSkill("Docker"); !ok || e.Level != 5 {
		t.Fatalf("expected Docker level 5, got %+v, ok=%v", e, ok)
	}

	if _, err := reloaded.RemoveSkill("u1", "sql"); err != nil {
		t.Fatalf("RemoveSkill: %v", err)
	}
	p, _ = reloaded.Get("u1")
	if len(p.Skills) != 1 {
		t.Fatalf("after RemoveSkill, skills = %v, want 1 entry", p.Skills)
	}

	if _, err := reloaded.RemoveSkill("u1", "nonexistent"); err != ErrNotFound {
		t.Fatalf("RemoveSkill unknown skill: err = %v, want ErrNotFound", err)
	}

	if _, err := reloaded.Get("missing-user"); err != ErrNotFound {
		t.Fatalf("Get missing user: err = %v, want ErrNotFound", err)
	}
}

func TestStoreInvalidSkillRejected(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(filepath.Join(dir, "profiles.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := s.AddSkill("u1", SkillEntry{Name: "Go", Level: 9}); err == nil {
		t.Fatalf("expected validation error for out-of-range level")
	}
}
