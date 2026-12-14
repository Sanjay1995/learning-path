package httpapi

import (
	"testing"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/profile"
)

func testGraph(t *testing.T) *graph.Graph {
	t.Helper()
	intp := func(i int) *int { return &i }
	g, err := graph.New([]graph.Skill{
		{ID: 1, Name: "SQL"},
		{ID: 2, Name: "PostgreSQL", ParentID: intp(1)},
		{ID: 3, Name: "JavaScript"},
		{ID: 4, Name: "Node.js", ParentID: intp(3)},
	})
	if err != nil {
		t.Fatalf("build test graph: %v", err)
	}
	return g
}

func names(refs []skillRefDTO) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.Name
	}
	return out
}

func TestComputeGap(t *testing.T) {
	g := testGraph(t)

	cases := []struct {
		name        string
		profile     profile.Profile
		wantMissing []string
		wantHave    []string
	}{
		{
			name: "no skills, goal needs full chain",
			profile: profile.Profile{
				Goal: profile.Goal{TargetSkills: []string{"Node.js"}},
			},
			wantMissing: []string{"JavaScript", "Node.js"},
			wantHave:    []string{},
		},
		{
			name: "prerequisite already known shrinks the gap",
			profile: profile.Profile{
				Skills: []profile.SkillEntry{{Name: "JavaScript", Level: 3}},
				Goal:   profile.Goal{TargetSkills: []string{"Node.js"}},
			},
			wantMissing: []string{"Node.js"},
			wantHave:    []string{"JavaScript"},
		},
		{
			name: "everything already known closes the gap",
			profile: profile.Profile{
				Skills: []profile.SkillEntry{{Name: "JavaScript", Level: 3}, {Name: "Node.js", Level: 2}},
				Goal:   profile.Goal{TargetSkills: []string{"Node.js"}},
			},
			wantMissing: []string{},
			wantHave:    []string{"JavaScript", "Node.js"},
		},
		{
			name: "two independent goal skills union their prerequisites",
			profile: profile.Profile{
				Goal: profile.Goal{TargetSkills: []string{"Node.js", "PostgreSQL"}},
			},
			wantMissing: []string{"JavaScript", "Node.js", "PostgreSQL", "SQL"},
			wantHave:    []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeGap(g, tc.profile)
			if diff := diffStringSlices(names(got.Missing), tc.wantMissing); diff != "" {
				t.Errorf("missing: %s", diff)
			}
			if diff := diffStringSlices(names(got.Have), tc.wantHave); diff != "" {
				t.Errorf("have: %s", diff)
			}
		})
	}
}

func TestComputeGapUnknownNames(t *testing.T) {
	g := testGraph(t)
	p := profile.Profile{
		Skills: []profile.SkillEntry{{Name: "Cobol", Level: 1}},
		Goal:   profile.Goal{TargetSkills: []string{"Fortran"}},
	}
	got := computeGap(g, p)
	if len(got.UnknownProfileSkills) != 1 || got.UnknownProfileSkills[0] != "Cobol" {
		t.Fatalf("UnknownProfileSkills = %v", got.UnknownProfileSkills)
	}
	if len(got.UnknownTargetSkills) != 1 || got.UnknownTargetSkills[0] != "Fortran" {
		t.Fatalf("UnknownTargetSkills = %v", got.UnknownTargetSkills)
	}
	if len(got.Missing) != 0 {
		t.Fatalf("Missing = %v, want empty since the target could not be resolved", got.Missing)
	}
}

func diffStringSlices(got, want []string) string {
	if len(got) != len(want) {
		return formatMismatch(got, want)
	}
	seen := make(map[string]bool, len(want))
	for _, w := range want {
		seen[w] = true
	}
	for _, g := range got {
		if !seen[g] {
			return formatMismatch(got, want)
		}
	}
	return ""
}

func formatMismatch(got, want []string) string {
	return "got " + sliceToStr(got) + ", want " + sliceToStr(want)
}

func sliceToStr(s []string) string {
	out := "["
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out + "]"
}
