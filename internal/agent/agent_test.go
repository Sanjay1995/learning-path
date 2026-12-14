package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

func intp(i int) *int { return &i }

func testGraph(t *testing.T) *graph.Graph {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 1, Name: "JavaScript"},
		{ID: 2, Name: "Node.js", ParentID: intp(1)},
	})
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}
	return g
}

func testSteps() []path.Step {
	return []path.Step{
		{Index: 0, Skills: []path.SkillRef{{ID: 1, Name: "JavaScript"}}},
		{Index: 1, Skills: []path.SkillRef{{ID: 2, Name: "Node.js"}}},
	}
}

func baseTestConfig(baseURL string, client *http.Client) Config {
	return Config{
		APIKey:       "test-key-not-real",
		BaseURL:      baseURL,
		Model:        "test-model",
		MaxTokens:    256,
		Timeout:      200 * time.Millisecond,
		RetryBackoff: 10 * time.Millisecond,
		HTTPClient:   client,
	}
}

func anthropicEnvelope(jsonPlan string) string {
	env := messagesResponse{Content: []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{{Type: "text", Text: jsonPlan}}}
	b, _ := json.Marshal(env)
	return string(b)
}

func TestGeneratePlan_NoAPIKey(t *testing.T) {
	g := testGraph(t)
	cfg := Config{} // zero value: no API key
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Source != "fallback" {
		t.Fatalf("Source = %q, want fallback", plan.Source)
	}
	if plan.Reason != ReasonNoAPIKey {
		t.Fatalf("Reason = %q, want %q", plan.Reason, ReasonNoAPIKey)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("Steps = %d, want 2", len(plan.Steps))
	}
}

func TestGeneratePlan_Success(t *testing.T) {
	g := testGraph(t)
	planJSON := `{"summary":"test plan","steps":[{"skill":"JavaScript","why":"root","estimated_effort":"5h"},{"skill":"Node.js","why":"needs JavaScript","estimated_effort":"5h"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(anthropicEnvelope(planJSON)))
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Source != "llm" {
		t.Fatalf("Source = %q, want llm", plan.Source)
	}
	if plan.Reason != "" {
		t.Fatalf("Reason = %q, want empty on success", plan.Reason)
	}
	if plan.Summary != "test plan" {
		t.Fatalf("Summary = %q", plan.Summary)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("Steps = %d, want 2", len(plan.Steps))
	}
}

func TestGeneratePlan_SucceedsOnRetry(t *testing.T) {
	g := testGraph(t)
	planJSON := `{"summary":"ok after retry","steps":[{"skill":"JavaScript","why":"root","estimated_effort":"5h"}]}`
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(anthropicEnvelope(planJSON)))
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Source != "llm" {
		t.Fatalf("Source = %q, want llm (should have succeeded on retry)", plan.Source)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("calls = %d, want exactly 2 (one retry)", got)
	}
}

func TestGeneratePlan_HTTPErrorFallsBackAfterOneRetry(t *testing.T) {
	g := testGraph(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Source != "fallback" {
		t.Fatalf("Source = %q, want fallback", plan.Source)
	}
	if plan.Reason != ReasonHTTPError {
		t.Fatalf("Reason = %q, want %q", plan.Reason, ReasonHTTPError)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("calls = %d, want exactly 2 (initial attempt + one retry)", got)
	}
}

func TestGeneratePlan_Timeout(t *testing.T) {
	g := testGraph(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	cfg.Timeout = 50 * time.Millisecond
	cfg.RetryBackoff = 5 * time.Millisecond

	start := time.Now()
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())
	elapsed := time.Since(start)

	if plan.Source != "fallback" {
		t.Fatalf("Source = %q, want fallback", plan.Source)
	}
	if plan.Reason != ReasonTimeout {
		t.Fatalf("Reason = %q, want %q", plan.Reason, ReasonTimeout)
	}
	if elapsed > time.Second {
		t.Fatalf("GeneratePlan took %v, expected it to respect the short per-attempt timeout", elapsed)
	}
}

func TestGeneratePlan_MalformedJSON(t *testing.T) {
	g := testGraph(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(anthropicEnvelope("this is not { valid json")))
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Source != "fallback" {
		t.Fatalf("Source = %q, want fallback", plan.Source)
	}
	if plan.Reason != ReasonInvalidResponse {
		t.Fatalf("Reason = %q, want %q", plan.Reason, ReasonInvalidResponse)
	}
}

func TestGeneratePlan_EmptyStepsIsInvalid(t *testing.T) {
	g := testGraph(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(anthropicEnvelope(`{"summary":"nothing here","steps":[]}`)))
	}))
	defer srv.Close()

	cfg := baseTestConfig(srv.URL, srv.Client())
	plan := GeneratePlan(t.Context(), cfg, g, profile.Profile{}, testSteps())

	if plan.Reason != ReasonInvalidResponse {
		t.Fatalf("Reason = %q, want %q", plan.Reason, ReasonInvalidResponse)
	}
}

func TestFallbackPlanReflectsUserLevel(t *testing.T) {
	g := testGraph(t)
	prof := profile.Profile{Skills: []profile.SkillEntry{{Name: "JavaScript", Level: 5, Years: 5}}}
	plan := GeneratePlan(t.Context(), Config{}, g, prof, testSteps())

	var nodeStep *PlanStep
	for i := range plan.Steps {
		if plan.Steps[i].Skill == "Node.js" {
			nodeStep = &plan.Steps[i]
		}
	}
	if nodeStep == nil {
		t.Fatalf("expected a Node.js step in %v", plan.Steps)
	}
	if nodeStep.EstimatedEffort != "8h" {
		t.Fatalf("EstimatedEffort = %q, want 8h for a user with level 5 in the prerequisite", nodeStep.EstimatedEffort)
	}
	if len(nodeStep.ComesAfter) != 1 || nodeStep.ComesAfter[0] != "JavaScript" {
		t.Fatalf("ComesAfter = %v, want [JavaScript]", nodeStep.ComesAfter)
	}
}
