package graph

import (
	"errors"
	"reflect"
	"testing"
)

func intp(i int) *int { return &i }

func sampleSkills() []Skill {
	// SQL(1) -> PostgreSQL(2)
	// JavaScript(3) -> Node.js(4) -> Next.js(5)
	// Docker(6) is standalone
	return []Skill{
		{ID: 1, Name: "SQL", ParentID: nil},
		{ID: 2, Name: "PostgreSQL", ParentID: intp(1)},
		{ID: 3, Name: "JavaScript", ParentID: nil},
		{ID: 4, Name: "Node.js", ParentID: intp(3)},
		{ID: 5, Name: "Next.js", ParentID: intp(4)},
		{ID: 6, Name: "Docker", ParentID: nil},
	}
}

func TestNewDetectsCycle(t *testing.T) {
	cases := []struct {
		name    string
		skills  []Skill
		wantErr bool
	}{
		{
			name:    "acyclic sample",
			skills:  sampleSkills(),
			wantErr: false,
		},
		{
			name: "direct cycle",
			skills: []Skill{
				{ID: 1, Name: "A", ParentID: intp(2)},
				{ID: 2, Name: "B", ParentID: intp(1)},
			},
			wantErr: true,
		},
		{
			name: "self cycle",
			skills: []Skill{
				{ID: 1, Name: "A", ParentID: intp(1)},
			},
			wantErr: true,
		},
		{
			name: "longer cycle",
			skills: []Skill{
				{ID: 1, Name: "A", ParentID: intp(2)},
				{ID: 2, Name: "B", ParentID: intp(3)},
				{ID: 3, Name: "C", ParentID: intp(1)},
			},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(tc.skills)
			if tc.wantErr && err == nil {
				t.Fatalf("expected cycle error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr {
				var ce *CycleError
				if !errors.As(err, &ce) {
					t.Fatalf("expected *CycleError, got %T: %v", err, err)
				}
			}
		})
	}
}

func TestAncestors(t *testing.T) {
	g, err := New(sampleSkills())
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	cases := []struct {
		name string
		id   int
		want []string
	}{
		{"root has no ancestors", 1, nil},
		{"standalone has no ancestors", 6, nil},
		{"one level", 2, []string{"SQL"}},
		{"two levels, root first", 4, []string{"JavaScript"}},
		{"three levels, root first", 5, []string{"JavaScript", "Node.js"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := g.Ancestors(tc.id)
			gotNames := make([]string, len(got))
			for i, s := range got {
				gotNames[i] = s.Name
			}
			if !reflect.DeepEqual(gotNames, tc.want) && !(len(gotNames) == 0 && len(tc.want) == 0) {
				t.Fatalf("Ancestors(%d) = %v, want %v", tc.id, gotNames, tc.want)
			}
		})
	}
}

func TestRequiredSet(t *testing.T) {
	g, err := New(sampleSkills())
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}

	cases := []struct {
		name    string
		targets []int
		want    []string
	}{
		{
			name:    "single target pulls in full chain",
			targets: []int{5},
			want:    []string{"JavaScript", "Node.js", "Next.js"},
		},
		{
			name:    "two independent chains union without duplicates",
			targets: []int{2, 5},
			want:    []string{"SQL", "PostgreSQL", "JavaScript", "Node.js", "Next.js"},
		},
		{
			name:    "overlapping targets dedupe shared prerequisite",
			targets: []int{4, 5},
			want:    []string{"JavaScript", "Node.js", "Next.js"},
		},
		{
			name:    "unknown target id is ignored",
			targets: []int{999},
			want:    nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := g.RequiredSet(tc.targets)
			if len(got) != len(tc.want) {
				t.Fatalf("RequiredSet(%v) size = %d, want %d (%v)", tc.targets, len(got), len(tc.want), got)
			}
			for _, name := range tc.want {
				found := false
				for _, s := range got {
					if s.Name == name {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("RequiredSet(%v) missing %q, got %v", tc.targets, name, got)
				}
			}
		})
	}
}

func TestResolveCaseInsensitive(t *testing.T) {
	g, err := New(sampleSkills())
	if err != nil {
		t.Fatalf("unexpected build error: %v", err)
	}
	s, ok := g.Resolve("  postgresql ")
	if !ok || s.ID != 2 {
		t.Fatalf("Resolve(postgresql) = %v, %v, want id 2", s, ok)
	}
	if _, ok := g.Resolve("nope"); ok {
		t.Fatalf("Resolve(nope) should not match")
	}
}
