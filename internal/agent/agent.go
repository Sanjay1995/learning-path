// Package agent turns a learning path into a personalised plan, either by
// calling an external LLM HTTP API or, if that is unavailable or fails, by
// building a deterministic plan straight from the skill graph.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sanjay1995/learning-path/internal/graph"
	"github.com/sanjay1995/learning-path/internal/path"
	"github.com/sanjay1995/learning-path/internal/profile"
)

// Config holds everything needed to call the LLM. The zero value (no
// APIKey) always produces a fallback plan.
type Config struct {
	APIKey       string
	BaseURL      string
	Model        string
	MaxTokens    int
	Timeout      time.Duration
	RetryBackoff time.Duration
	HTTPClient   *http.Client
}

// ConfigFromEnv builds a Config from environment variables. LLM_API_KEY is
// the only required one; everything else has a working default. The key is
// never logged or echoed anywhere by this package.
func ConfigFromEnv() Config {
	return Config{
		APIKey:       os.Getenv("LLM_API_KEY"),
		BaseURL:      envOr("LLM_BASE_URL", "https://api.anthropic.com/v1/messages"),
		Model:        envOr("LLM_MODEL", "claude-haiku-4-5-20251001"),
		MaxTokens:    1024,
		Timeout:      10 * time.Second,
		RetryBackoff: time.Second,
		HTTPClient:   &http.Client{},
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// PlanStep is one personalised step in a plan.
type PlanStep struct {
	Skill           string   `json:"skill"`
	Why             string   `json:"why"`
	EstimatedEffort string   `json:"estimated_effort"`
	Resources       []string `json:"resources,omitempty"`
	ComesAfter      []string `json:"comes_after,omitempty"`
	LeadsTo         []string `json:"leads_to,omitempty"`
}

// Known fallback reasons, reported verbatim in Plan.Reason.
const (
	ReasonNoAPIKey        = "no_api_key"
	ReasonTimeout         = "timeout"
	ReasonHTTPError       = "http_error"
	ReasonInvalidResponse = "invalid_response"
)

// Plan is a personalised learning plan, either produced by the LLM
// ("source": "llm") or built deterministically from the graph
// ("source": "fallback", with a "reason").
type Plan struct {
	Source      string     `json:"source"`
	Reason      string     `json:"reason,omitempty"`
	Summary     string     `json:"summary"`
	Steps       []PlanStep `json:"steps"`
	GeneratedAt time.Time  `json:"generated_at"`
}

// httpStatusError is returned when the LLM HTTP call completes but with a
// non-200 status.
type httpStatusError struct {
	StatusCode int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("llm: unexpected status %d", e.StatusCode)
}

// invalidResponseError is returned when the LLM call succeeds at the HTTP
// level but the body is not the JSON shape the agent expects.
type invalidResponseError struct {
	msg string
}

func (e *invalidResponseError) Error() string {
	return "llm: invalid response: " + e.msg
}

// GeneratePlan produces a personalised plan for the given profile and
// learning path. With no API key configured it returns a fallback plan
// immediately. Otherwise it attempts the LLM call with a 10s timeout, retries
// once after a short backoff on failure, and falls back to a deterministic
// plan (tagged with why) if both attempts fail.
func GeneratePlan(ctx context.Context, cfg Config, g *graph.Graph, prof profile.Profile, steps []path.Step) *Plan {
	if cfg.APIKey == "" {
		return fallbackPlan(g, prof, steps, ReasonNoAPIKey)
	}

	const maxAttempts = 2
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(cfg.RetryBackoff)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				lastErr = ctx.Err()
				return fallbackPlan(g, prof, steps, classify(lastErr))
			}
		}

		attemptCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
		plan, err := callLLM(attemptCtx, cfg, prof, steps)
		cancel()
		if err == nil {
			plan.Source = "llm"
			plan.GeneratedAt = time.Now().UTC()
			return plan
		}
		lastErr = err
	}
	return fallbackPlan(g, prof, steps, classify(lastErr))
}

func classify(err error) string {
	if err == nil {
		return ReasonHTTPError
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ReasonTimeout
	}
	var vErr *invalidResponseError
	if errors.As(err, &vErr) {
		return ReasonInvalidResponse
	}
	var hErr *httpStatusError
	if errors.As(err, &hErr) {
		return ReasonHTTPError
	}
	return ReasonHTTPError
}

type messagesRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Messages  []message `json:"messages"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type messagesResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

type llmPlanBody struct {
	Summary string     `json:"summary"`
	Steps   []PlanStep `json:"steps"`
}

func callLLM(ctx context.Context, cfg Config, prof profile.Profile, steps []path.Step) (*Plan, error) {
	reqBody := messagesRequest{
		Model:     cfg.Model,
		MaxTokens: cfg.MaxTokens,
		Messages: []message{
			{Role: "user", Content: buildPrompt(prof, steps)},
		},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("llm: encode request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("llm: build request: %w", err)
	}
	httpReq.Header.Set("content-type", "application/json")
	httpReq.Header.Set("x-api-key", cfg.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("llm: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &httpStatusError{StatusCode: resp.StatusCode}
	}

	var envelope messagesResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, &invalidResponseError{msg: "could not parse response envelope"}
	}
	var text string
	for _, block := range envelope.Content {
		if block.Type == "text" && block.Text != "" {
			text = block.Text
			break
		}
	}
	if text == "" {
		return nil, &invalidResponseError{msg: "no text content in response"}
	}

	var parsed llmPlanBody
	if err := json.Unmarshal([]byte(extractJSON(text)), &parsed); err != nil {
		return nil, &invalidResponseError{msg: "plan text is not valid JSON"}
	}
	if len(parsed.Steps) == 0 {
		return nil, &invalidResponseError{msg: "plan has no steps"}
	}

	return &Plan{Summary: parsed.Summary, Steps: parsed.Steps}, nil
}

// extractJSON strips a markdown code fence around a JSON body, if present,
// since models sometimes wrap JSON in ```json ... ``` even when asked not
// to.
func extractJSON(text string) string {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "```") {
		return t
	}
	t = strings.TrimPrefix(t, "```json")
	t = strings.TrimPrefix(t, "```")
	t = strings.TrimSuffix(t, "```")
	return strings.TrimSpace(t)
}

func buildPrompt(prof profile.Profile, steps []path.Step) string {
	var sb strings.Builder
	sb.WriteString("You are a learning plan assistant. A user has the following skill levels (1-5) and years of experience:\n")
	if len(prof.Skills) == 0 {
		sb.WriteString("(no skills recorded yet)\n")
	}
	for _, s := range prof.Skills {
		fmt.Fprintf(&sb, "- %s: level %d, %.1f years\n", s.Name, s.Level, s.Years)
	}
	fmt.Fprintf(&sb, "\nGoal: %s (target skills: %s)\n", prof.Goal.Name, strings.Join(prof.Goal.TargetSkills, ", "))
	sb.WriteString("\nThe missing skills, already ordered into steps by prerequisite (earlier steps must be learned first), are:\n")
	for _, st := range steps {
		names := make([]string, len(st.Skills))
		for i, sk := range st.Skills {
			names[i] = sk.Name
		}
		fmt.Fprintf(&sb, "Step %d: %s\n", st.Index, strings.Join(names, ", "))
	}
	sb.WriteString("\nRespond with ONLY a JSON object (no markdown fence, no commentary) of this exact shape:\n")
	sb.WriteString(`{"summary":"...", "steps":[{"skill":"...","why":"...","estimated_effort":"...","resources":["..."]}]}`)
	sb.WriteString("\nKeep one entry per missing skill, in the given step order. \"why\" should explain the prerequisite reasoning. \"estimated_effort\" should be a short string like \"10h\". \"resources\" is a short list of concrete resource names or types.")
	return sb.String()
}
