# Learning path service

A REST API (plus a tiny HTML control panel) that tracks a user's skills,
compares them against a goal, and builds an ordered learning path to close
the gap — with an optional LLM-personalised plan that always has a working,
deterministic fallback.

**Stack: Go** (standard library only — `net/http`, `encoding/json`,
`log/slog`; no web framework). Go 1.22+ is required for the router (pattern
matching with path parameters in `net/http.ServeMux`); this repo is
developed and tested on Go 1.27.

## How it works

- **Skill graph** (`skills.json`): skills with a `parent_id`, which is the
  prerequisite that must be learned first. Loaded once at startup and
  validated to be free of prerequisite cycles.
- **Profile** (`internal/profile`): a user's current skills (name, level
  1-5, years) and goal (a name plus the target skills it requires),
  persisted to `data/profiles.json`.
- **Gap** (`internal/httpapi/gap.go`): required = each target skill plus
  every transitive prerequisite; missing = required minus what the profile
  already has.
- **Path** (`internal/path`): the missing skills ordered by a layered
  topological sort — a skill unlocks once its prerequisite is already
  known or already scheduled earlier.
- **Progress**: marking a step done records its skills on the profile,
  which shrinks the gap and reshuffles the path. Every endpoint that can
  change the gap (goal update, skill add/remove, step completion) reports
  what changed: added, removed, and reordered steps.
- **Agent** (`internal/agent`): turns the path into a personalised plan by
  calling an LLM messages API, with a 10s per-attempt timeout and one
  retry with backoff. Any failure — no key, timeout, bad HTTP status,
  unparseable reply — produces a deterministic fallback plan built
  straight from the graph, tagged `"source": "fallback"` with a specific
  `"reason"`. **The service is fully functional with no `LLM_API_KEY` set
  at all** — every feature works in fallback-only mode.

## Running it

### Windows

```powershell
go run .\cmd\server
```

### Linux / macOS

```bash
go run ./cmd/server
```

The server listens on `:8080` by default and serves a small HTML page at
`http://localhost:8080/`. Environment variables (all optional):

| Variable | Default | Purpose |
|---|---|---|
| `ADDR` | `:8080` | listen address |
| `SKILLS_FILE` | `skills.json` | path to the skill graph |
| `DATA_FILE` | `data/profiles.json` | where profiles are persisted |
| `LLM_API_KEY` | *(unset)* | enables the LLM call; **leave unset to run in fallback-only mode** |
| `LLM_BASE_URL` | `https://api.anthropic.com/v1/messages` | LLM endpoint |
| `LLM_MODEL` | `claude-haiku-4-5-20251001` | model name sent to the LLM |

`LLM_API_KEY` is read only from the environment. It is never logged,
never echoed in a response, and never written to any file under `data/` —
see `internal/httpapi/server_test.go` (`TestAPIKeyNeverLeaks`) for the test
that proves it.

### Demo script

```bash
bash scripts/demo.sh
```

Builds the server, starts it on its own port and data file, and exercises
all five features in order with curl, printing each request and response.

## Curl examples

Full real output for each of these (plus a captured LLM failure and its
fallback) is in [`docs/evidence.md`](docs/evidence.md). Short version:

**1. Skill profile** — create/update a user:

```bash
curl -s -X POST localhost:8080/api/profiles \
  -H "content-type: application/json" \
  -d '{"id":"demo","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}}'

curl -s localhost:8080/api/profiles/demo
```

**2. Gap analysis** — required/have/missing, and add/remove a skill:

```bash
curl -s localhost:8080/api/profiles/demo/gap

curl -s -X POST localhost:8080/api/profiles/demo/skills \
  -H "content-type: application/json" -d '{"name":"SQL","level":2,"years":1}'

curl -s -X DELETE localhost:8080/api/profiles/demo/skills/SQL
```

**3. Learning path** — missing skills ordered into steps:

```bash
curl -s localhost:8080/api/profiles/demo/path
```

**4. Progress** — status, complete a step, see what changed:

```bash
curl -s localhost:8080/api/profiles/demo/progress

curl -s -X POST localhost:8080/api/profiles/demo/progress \
  -H "content-type: application/json" -d '{"step_index":0}'

curl -s -X PUT localhost:8080/api/profiles/demo/goal \
  -H "content-type: application/json" \
  -d '{"name":"Fullstack developer","target_skills":["Node.js","PostgreSQL","Next.js"]}'
```

**5. Agent feature** — personalised plan (LLM if configured, fallback
otherwise):

```bash
curl -s -X POST localhost:8080/api/profiles/demo/plan
```

## Other endpoints

| Method & path | Purpose |
|---|---|
| `GET /api/skills` | list the whole skill graph |
| `GET /` | tiny HTML control panel over the API above |

## Testing

```bash
go test ./...
go vet ./...
```

Table-driven tests cover the skill graph (ancestors, required-set union,
cycle detection on both synthetic and the real `skills.json`), the path
builder and diff logic, profile storage, gap computation, and the agent's
LLM/fallback behaviour (success, retry-then-success, HTTP error, timeout,
malformed JSON, empty response, no API key) using `httptest` fake servers —
no real LLM call is ever made in tests. A dedicated test proves
`LLM_API_KEY` never appears in logs, responses, or any file under `data/`.

## Results

Latest run (`go test ./... -v` and `go vet ./...`):

- **24 test functions, 57 total cases (including table-driven subtests),
  0 failures, 5 packages all passing.**
- `go vet ./...` — clean, no issues.
- `gofmt -l .` — clean, no formatting diffs.

Scenarios specifically checked:
- Gap analysis with transitive prerequisites (multi-hop chains, union of
  two goal skills, already-known prerequisites shrinking the gap, unknown
  skill names handled without crashing).
- Prerequisite-cycle detection, both on a synthetic cyclic fixture loaded
  through `Load()` and confirming the real `skills.json` is acyclic.
- Path recompute and change reporting after a goal change and after a
  skill add/remove, asserting the specific added/removed/reordered steps.
- Agent failure modes: LLM timeout, HTTP 500, malformed JSON, empty steps,
  and no API key — each asserted to return `"source": "fallback"` with the
  matching `"reason"` (`timeout`, `http_error`, `invalid_response`,
  `no_api_key`), plus a retry-then-success case proving the one-retry path
  also works.
- API key never appears in logs, HTTP responses, or the on-disk data
  directory, including on the exact request path that uses it.

See [`docs/limits.md`](docs/limits.md) for known limits and
[`docs/evidence.md`](docs/evidence.md) for full real responses per feature.
