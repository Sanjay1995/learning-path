# Evidence

Every command below was run against a live instance of the service
(`go run ./cmd/server`, default port 8080, here shown against port 8097
during capture). Responses are pasted verbatim, only re-wrapped for
readability. The skill graph is the repository's real `skills.json`.

Setup used for every section below:

```
curl -s -X POST localhost:8097/api/profiles \
  -H "content-type: application/json" \
  -d '{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}}'
```

## 1. Skill profile

Create/update a user with skills and a goal:

```
curl -s -X POST localhost:8097/api/profiles \
  -H "content-type: application/json" \
  -d '{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}}'
```

```json
{"profile":{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}},"gap":{"required":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"}],"missing":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}]},"path":[{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}]},{"index":1,"skills":[{"id":14,"name":"PostgreSQL"}]}],"changes":{"added":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"removed":null,"reordered":null}}
```

Fetch it back:

```
curl -s localhost:8097/api/profiles/evidence
```

```json
{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}}
```

## 2. Gap analysis

Required skills come from the goal's target skills plus every transitive
prerequisite (`PostgreSQL` requires `SQL`); missing is required minus what
the profile already has (`JavaScript`).

```
curl -s localhost:8097/api/profiles/evidence/gap
```

```json
{"required":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"}],"missing":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}]}
```

Add a skill and watch the gap shrink:

```
curl -s -X POST localhost:8097/api/profiles/evidence/skills \
  -H "content-type: application/json" -d '{"name":"SQL","level":2,"years":1}'
```

```json
{"profile":{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2},{"name":"SQL","level":2,"years":1}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}},"gap":{"required":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"},{"id":92,"name":"SQL"}],"missing":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"}]},"path":[{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"}]}],"changes":{"added":null,"removed":[{"id":92,"name":"SQL"}],"reordered":[{"skill":{"id":14,"name":"PostgreSQL"},"old_index":1,"new_index":0}]}}
```

Remove it again and watch the gap grow back:

```
curl -s -X DELETE localhost:8097/api/profiles/evidence/skills/SQL
```

```json
{"profile":{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2}],"goal":{"name":"Backend developer","target_skills":["Node.js","PostgreSQL"]}},"gap":{"required":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"}],"missing":[{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}]},"path":[{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}]},{"index":1,"skills":[{"id":14,"name":"PostgreSQL"}]}],"changes":{"added":[{"id":92,"name":"SQL"}],"removed":null,"reordered":[{"skill":{"id":14,"name":"PostgreSQL"},"old_index":0,"new_index":1}]}}
```

## 3. Learning path

```
curl -s localhost:8097/api/profiles/evidence/path
```

```json
[{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}]},{"index":1,"skills":[{"id":14,"name":"PostgreSQL"}]}]
```

`Node.js` and `SQL` have no missing prerequisite (JavaScript is already
known; SQL has none), so they share step 0. `PostgreSQL` needs `SQL` first,
so it waits for step 1.

## 4. Progress

Current status:

```
curl -s localhost:8097/api/profiles/evidence/progress
```

```json
{"done":false,"remaining_steps":2,"total_missing_skills":3,"next_step":{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}]}}
```

Mark step 0 done:

```
curl -s -X POST localhost:8097/api/profiles/evidence/progress \
  -H "content-type: application/json" -d '{"step_index":0}'
```

```json
{"completed_step":{"index":0,"skills":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}]},"status":{"done":false,"remaining_steps":1,"total_missing_skills":1,"next_step":{"index":0,"skills":[{"id":14,"name":"PostgreSQL"}]}},"changes":{"added":null,"removed":[{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}],"reordered":[{"skill":{"id":14,"name":"PostgreSQL"},"old_index":1,"new_index":0}]},"gap":{"required":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}],"missing":[{"id":14,"name":"PostgreSQL"}]}}
```

Status now shows the new next step:

```
curl -s localhost:8097/api/profiles/evidence/progress
```

```json
{"done":false,"remaining_steps":1,"total_missing_skills":1,"next_step":{"index":0,"skills":[{"id":14,"name":"PostgreSQL"}]}}
```

Widening the goal (adding `Next.js`, which itself requires `Node.js`) shows
the recompute reporting exactly what changed — `Next.js` was added, nothing
was removed, nothing reordered, because `Node.js` was already learned:

```
curl -s -X PUT localhost:8097/api/profiles/evidence/goal \
  -H "content-type: application/json" \
  -d '{"name":"Fullstack developer","target_skills":["Node.js","PostgreSQL","Next.js"]}'
```

```json
{"profile":{"id":"evidence","skills":[{"name":"JavaScript","level":3,"years":2},{"name":"Node.js","level":2,"years":0},{"name":"SQL","level":2,"years":0}],"goal":{"name":"Fullstack developer","target_skills":["Node.js","PostgreSQL","Next.js"]}},"gap":{"required":[{"id":7,"name":"JavaScript"},{"id":113,"name":"Next.js"},{"id":33,"name":"Node.js"},{"id":14,"name":"PostgreSQL"},{"id":92,"name":"SQL"}],"have":[{"id":7,"name":"JavaScript"},{"id":33,"name":"Node.js"},{"id":92,"name":"SQL"}],"missing":[{"id":113,"name":"Next.js"},{"id":14,"name":"PostgreSQL"}]},"path":[{"index":0,"skills":[{"id":113,"name":"Next.js"},{"id":14,"name":"PostgreSQL"}]}],"changes":{"added":[{"id":113,"name":"Next.js"}],"removed":null,"reordered":null}}
```

## 5. Agent feature

### 5a. No API key at all (fallback, reason `no_api_key`)

Server started with no `LLM_API_KEY` set:

```
curl -s -X POST localhost:8097/api/profiles/evidence/plan
```

```json
{"source":"fallback","reason":"no_api_key","summary":"Rule-based plan covering 2 skill(s) across 1 step(s), ordered by prerequisite. No LLM_API_KEY was configured, so no external call was attempted.","steps":[{"skill":"Next.js","why":"requires Node.js first, per the skill graph","estimated_effort":"12h","comes_after":["Node.js"]},{"skill":"PostgreSQL","why":"requires SQL first, per the skill graph","estimated_effort":"12h","comes_after":["SQL"]}],"generated_at":"2026-12-14T14:43:57.3500863Z"}
```

### 5b. Failed LLM call (fallback, reason `http_error`)

Server restarted with `LLM_API_KEY=dummy-test-key-not-real` and
`LLM_BASE_URL` pointed at a local server that always answers `500`
(standing in for a real outage, so no real external call or key was
needed to produce this evidence):

```
LLM_API_KEY="dummy-test-key-not-real" \
LLM_BASE_URL="http://localhost:9321/v1/messages" \
ADDR=:8097 go run ./cmd/server
```

```
curl -s -X POST localhost:8097/api/profiles/evidence/plan
```

```json
{"source":"fallback","reason":"http_error","summary":"Rule-based plan covering 2 skill(s) across 1 step(s), ordered by prerequisite. The LLM call failed, so this plan was built from the graph instead.","steps":[{"skill":"Next.js","why":"requires Node.js first, per the skill graph","estimated_effort":"12h","comes_after":["Node.js"]},{"skill":"PostgreSQL","why":"requires SQL first, per the skill graph","estimated_effort":"12h","comes_after":["SQL"]}],"generated_at":"2026-12-14T14:44:26.4982576Z"}
```

The call took about 1.1s end to end: one attempt, a ~1s backoff, one retry,
both rejected with HTTP 500, then the deterministic fallback — matching the
"10s timeout, one retry with backoff, then fallback" requirement. The
`timeout`, and `invalid_response` reasons are each covered by an automated
test with a fake LLM server instead of being captured here by hand; see
`internal/agent/agent_test.go` (`TestGeneratePlan_Timeout`,
`TestGeneratePlan_MalformedJSON`, `TestGeneratePlan_HTTPErrorFallsBackAfterOneRetry`).
