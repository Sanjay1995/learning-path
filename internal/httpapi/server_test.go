package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanjay1995/learning-path/internal/agent"
	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/profile"
)

func intp(i int) *int { return &i }

// chainGraph: JavaScript(1) -> Node.js(2) -> Next.js(3).
func chainGraph(t *testing.T) *graph.Graph {
	t.Helper()
	g, err := graph.New([]graph.Skill{
		{ID: 1, Name: "JavaScript"},
		{ID: 2, Name: "Node.js", ParentID: intp(1)},
		{ID: 3, Name: "Next.js", ParentID: intp(2)},
	})
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}
	return g
}

func newTestServer(t *testing.T, agentCfg agent.Config, logWriter *bytes.Buffer) (*Server, string) {
	t.Helper()
	storePath := filepath.Join(t.TempDir(), "profiles.json")
	store, err := profile.NewStore(storePath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	var logger *slog.Logger
	if logWriter != nil {
		logger = slog.New(slog.NewTextHandler(logWriter, nil))
	}
	return New(chainGraph(t), store, agentCfg, logger), storePath
}

func doJSON(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	req.Header.Set("content-type", "application/json")
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, req)
	return w
}

func TestPathRecomputesAfterGoalChange(t *testing.T) {
	s, _ := newTestServer(t, agent.Config{}, nil)

	w := doJSON(t, s, http.MethodPost, "/api/profiles", map[string]any{
		"id":     "u1",
		"skills": []map[string]any{{"name": "JavaScript", "level": 3, "years": 2}},
		"goal":   map[string]any{"name": "backend", "target_skills": []string{"Node.js"}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create profile: status %d body %s", w.Code, w.Body.String())
	}
	var first recomputeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode first response: %v", err)
	}
	if len(first.Path) != 1 || first.Path[0].Skills[0].Name != "Node.js" {
		t.Fatalf("initial path = %+v, want a single Node.js step", first.Path)
	}

	// Broaden the goal to require Next.js too, which itself requires Node.js.
	w = doJSON(t, s, http.MethodPut, "/api/profiles/u1/goal", map[string]any{
		"name":          "backend+frontend",
		"target_skills": []string{"Node.js", "Next.js"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("set goal: status %d body %s", w.Code, w.Body.String())
	}
	var second recomputeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode second response: %v", err)
	}

	if len(second.Path) != 2 {
		t.Fatalf("path after goal change = %+v, want 2 steps", second.Path)
	}
	if len(second.Changes.Added) != 1 || second.Changes.Added[0].Name != "Next.js" {
		t.Fatalf("Changes.Added = %v, want [Next.js]", second.Changes.Added)
	}
	if len(second.Changes.Removed) != 0 {
		t.Fatalf("Changes.Removed = %v, want none", second.Changes.Removed)
	}
}

func TestSkillChangeRecomputesGapAndPath(t *testing.T) {
	s, _ := newTestServer(t, agent.Config{}, nil)

	doJSON(t, s, http.MethodPost, "/api/profiles", map[string]any{
		"id":     "u2",
		"skills": []map[string]any{},
		"goal":   map[string]any{"name": "backend", "target_skills": []string{"Next.js"}},
	})

	// Learning JavaScript (adding it as a skill) should shrink the gap and
	// drop it from the path, while leaving Node.js and Next.js still missing.
	w := doJSON(t, s, http.MethodPost, "/api/profiles/u2/skills", map[string]any{
		"name": "JavaScript", "level": 3, "years": 1,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("add skill: status %d body %s", w.Code, w.Body.String())
	}
	var resp recomputeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, sk := range resp.Gap.Missing {
		if sk.Name == "JavaScript" {
			t.Fatalf("JavaScript should no longer be missing: %v", resp.Gap.Missing)
		}
	}
	if len(resp.Changes.Removed) != 1 || resp.Changes.Removed[0].Name != "JavaScript" {
		t.Fatalf("Changes.Removed = %v, want [JavaScript]", resp.Changes.Removed)
	}
}

// TestAPIKeyNeverLeaks proves the configured LLM_API_KEY never shows up in
// request logs, in the on-disk profile store, or in any HTTP response body,
// even on the code path that actually uses it (a plan request that fails
// and falls back).
func TestAPIKeyNeverLeaks(t *testing.T) {
	const secret = "sk-ant-super-secret-value-should-never-appear-anywhere"

	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Confirm the key really was sent (so this test isn't vacuous),
		// then fail the call so the fallback path runs.
		if r.Header.Get("x-api-key") != secret {
			t.Errorf("expected llm call to carry the api key header")
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer llm.Close()

	var logBuf bytes.Buffer
	cfg := agent.Config{
		APIKey:       secret,
		BaseURL:      llm.URL,
		Model:        "test-model",
		MaxTokens:    128,
		Timeout:      1_000_000_000, // 1s, in nanoseconds, avoids importing time here
		RetryBackoff: 1_000_000,     // 1ms
		HTTPClient:   llm.Client(),
	}
	s, storePath := newTestServer(t, cfg, &logBuf)

	doJSON(t, s, http.MethodPost, "/api/profiles", map[string]any{
		"id":     "secret-test",
		"skills": []map[string]any{{"name": "JavaScript", "level": 2, "years": 1}},
		"goal":   map[string]any{"name": "backend", "target_skills": []string{"Node.js"}},
	})
	w := doJSON(t, s, http.MethodPost, "/api/profiles/secret-test/plan", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("plan request: status %d body %s", w.Code, w.Body.String())
	}

	if strings.Contains(w.Body.String(), secret) {
		t.Fatalf("response body contains the API key")
	}
	if strings.Contains(logBuf.String(), secret) {
		t.Fatalf("log output contains the API key: %s", logBuf.String())
	}

	raw, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("read profile store: %v", err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("profile store file contains the API key")
	}

	// Walk the whole data directory the store lives in, in case any other
	// file ends up there.
	dataDir := filepath.Dir(storePath)
	err = filepath.Walk(dataDir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), secret) {
			t.Fatalf("file %s under data dir contains the API key", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk data dir: %v", err)
	}
}
