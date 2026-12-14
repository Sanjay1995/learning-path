# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

## Linking decisions to your git history

Every decision must be traceable in your commits. Follow these three rules:

1. **Give each decision an ID**: `D1`, `D2`, `D3`, and so on, in the order you make them.
2. **Log it when you make it.** Add the entry to this file in the same commit as the first code that carries the decision out, or in an earlier commit. Don't write the log at the end.
3. **Tag every commit that carries the decision out** with a trailer on the last line of the commit message:

   ```
   Add retry wrapper for outbound HTTP calls

   Decision: D4
   ```

   A commit that carries out more than one decision gets one trailer line per decision.

Don't squash, rebase or force-push your history, because that removes the link between this log and your code.

Check your links before you submit:

```
git log --grep="Decision: D4" --oneline
git log --oneline -- .worklog/README.md
```

The first command should list the commits for that decision. The second should show this file growing over the five days, not appearing in one commit at the end.

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | REST API, plus a small HTML page |
| Coding agent(s) and model(s) | Claude Code (CLI), Opus 5 (model id `claude-opus-5`) |
| LLM used in the agent feature | Anthropic Messages API, model `claude-haiku-4-5`. In my own runs I left `LLM_API_KEY` unset, so what I actually saw was the fallback path; the LLM path itself is covered by automated tests against a fake server, not a real call |
| Extensions built, if any | None |

## Decisions

### D1. Go over Java/Kotlin

- **When:** day 1
- **Area:** architecture, stack choice
- **Context:** my distance tier gave me a few options for this stack level, including Go, Java, and Kotlin.
- **Options considered:** Go; Java; Kotlin.
- **Choice:** Go.
- **Why:** the standard library covers everything I needed (HTTP server, JSON, routing with path params) without pulling in a framework or extra build tooling, and it kept the five features small and explicit.
- **Agent's role:** I made the stack choice myself before kick-off. I asked the agent to scaffold the Go module and confirm it built cleanly.
- **Commits:** `3990256`
- **Looking back:** same choice. It fit the scope well.

### D2. Standard library only, Go 1.22+ ServeMux over a framework

- **When:** day 1
- **Area:** architecture
- **Context:** the REST API needed routing with path parameters (for example `/api/profiles/{id}`).
- **Options considered:** a third-party router or web framework; the standard library's `net/http.ServeMux`, which has supported method- and path-parameter routing since Go 1.22.
- **Choice:** standard library `ServeMux`.
- **Why:** no framework dependency was needed for this scope, and the project rules asked for standard library first.
- **Agent's role:** I asked the agent to build the HTTP layer on stdlib routing. I reviewed the route table it produced and tested every route with curl myself before moving to the next feature.
- **Commits:** `37ad341`
- **Looking back:** same choice.

### D3. JSON file storage over a database

- **When:** day 1
- **Area:** data
- **Context:** user profiles (skills, levels, years, goal) needed to persist without an external database.
- **Options considered:** an embedded database such as SQLite; a single JSON file under `data/`, guarded by a mutex, written atomically.
- **Choice:** a single JSON file.
- **Why:** the task ruled out an external DB, and a JSON file is simple and easy for a reviewer to open and inspect directly. I accepted the trade-off of coarse concurrency and no querying, which is fine for a single-user demo.
- **Agent's role:** I asked the agent to implement the store with an atomic write (temp file then rename) so a crash mid-write can't corrupt it. I reviewed that code myself and tested that a profile survives a server restart.
- **Commits:** `37ad341`
- **Looking back:** same choice for this scope. I'd move to a real database if this ever needed multiple concurrent users.

### D4. Gap = target skills plus transitive prerequisites

- **When:** day 1
- **Area:** architecture, domain modeling
- **Context:** `skills.json` only gives each skill a single `parent_id`; a goal needed a concrete definition of "the skills required for it."
- **Options considered:** treat a goal as a free-text role name and build a separate role-to-skills mapping; treat a goal as a set of target skill names that must already exist in `skills.json`, with the required set being each target plus its full ancestor chain.
- **Choice:** the second option — goal targets are skill names, required = ancestor closure of those targets.
- **Why:** `parent_id` already encodes the real prerequisite relationship (for example PostgreSQL needs SQL first), so reusing it avoided inventing and maintaining a second mapping that would drift from the graph.
- **Agent's role:** I asked the agent to implement the ancestor/required-set traversal with table-driven tests. I checked by hand that the test cases matched real chains in `skills.json`, like PostgreSQL→SQL and Next.js→Node.js→JavaScript.
- **Commits:** `803d21f`
- **Looking back:** same choice. A role-name-to-skills mapping would be a reasonable extension with more time.

### D5. Layered topological sort for the learning path

- **When:** day 1
- **Area:** architecture
- **Context:** the missing skills needed an order that respects prerequisites, grouped into steps rather than one flat ordered list.
- **Options considered:** a plain topological sort that emits one skill at a time; a layered sort (Kahn's algorithm by generation) that groups every skill whose prerequisite is already satisfied into the same step.
- **Choice:** the layered sort.
- **Why:** the task asked for steps, and grouping skills that can be learned in parallel is more useful to a learner than a single long ordered list.
- **Agent's role:** I asked the agent to implement `BuildPath` and `DiffPaths` with table-driven tests. I ran it against real chains from `skills.json` myself to confirm the grouping looked right before committing.
- **Commits:** `ccbf112`
- **Looking back:** same choice.

### D6. Report added/removed/reordered steps on every change, not just on step completion

- **When:** day 1
- **Area:** interface, domain modeling
- **Context:** the spec asked progress tracking to recompute the path and report what changed when the goal or skills change.
- **Options considered:** only diff the path when a step is explicitly marked done; diff the path on every endpoint that can change the gap — goal update, skill add, skill remove, step completion, and profile upsert — against a stored baseline.
- **Choice:** the broader option, via one shared recompute-and-diff helper.
- **Why:** goal changes and skill changes affect the path just as much as completing a step does, and the spec called both out by name. One shared helper also kept the diff behavior consistent instead of reimplementing it per handler.
- **Agent's role:** I asked the agent to add a single `respondWithRecompute` helper instead of duplicating the diff logic. I tested the goal-change and skill-change cases by hand with curl and confirmed the added/removed/reordered fields were correct before committing.
- **Commits:** `7ca4695`
- **Looking back:** same choice.

### D7. LLM call with a 10s timeout, one retry, and a deterministic fallback with reason codes

- **When:** day 1
- **Area:** agent setup
- **Context:** the agent feature had to work with no API key at all, and degrade gracefully on any real failure instead of just erroring out.
- **Options considered:** return an error response to the caller on any LLM failure; always return a usable plan, falling back to a rule-based one built from the graph and tagging it with a specific reason (`no_api_key`, `timeout`, `http_error`, `invalid_response`) for every failure mode.
- **Choice:** the always-return-a-usable-plan approach.
- **Why:** the task required the fallback to be "fully featured," not an error message, and required the whole service to run with no key configured.
- **Agent's role:** I asked the agent to implement the Anthropic Messages API call over `net/http` with that exact timeout/retry/fallback behavior, and to never log the key. I reviewed the header-setting code myself to confirm the key is only ever placed in the outbound request header and nowhere else.
- **Commits:** `9f285d3`
- **Looking back:** same choice. With more time I'd add a circuit breaker across requests instead of retrying blind on every single call during a sustained outage.

### D8. httptest fakes for every LLM test case, plus a dedicated key-leak test

- **When:** day 1
- **Area:** testing
- **Context:** every LLM failure mode needed a test, without ever making a real external call or needing a real key.
- **Options considered:** skip automated tests for the LLM path and check it by hand with curl only; use `httptest.Server` to fake the LLM endpoint for each failure mode (timeout, 500, malformed JSON, empty steps), plus a dedicated test that scans logs, the HTTP response, and the data directory for the configured key.
- **Choice:** the `httptest` fakes plus the dedicated leak test.
- **Why:** the task explicitly required never making a real LLM call in tests and proving the key never leaks; `httptest` gives full control over status codes, delays, and malformed bodies without any network dependency.
- **Agent's role:** I asked the agent to write the fake-server tests for timeout/500/malformed JSON/no key/retry-then-success, plus the key-leak test. I ran `go test` myself and read through the assertions to confirm every case actually failed the way it claimed to before committing.
- **Commits:** `0b957c4`
- **Looking back:** same choice.

### D9. Evidence and limits docs as the way to verify all five features without running the code

- **When:** day 1
- **Area:** documentation
- **Context:** I am not submitting a demo video, so there needed to be another way for a reviewer to check that all five features actually work and to see the service's real limitations, without having to clone the repo and run it themselves.
- **Options considered:** rely on the README's curl examples alone and trust the reader to run them; also write `docs/evidence.md` with the exact curl command and exact captured response for every feature (including a deliberately failed LLM call), and `docs/limits.md` listing known limitations plainly.
- **Choice:** both extra docs.
- **Why:** having the exact command and exact response already captured in the repo lets a reviewer verify every feature worked without running anything themselves, and writing the limits down plainly is more credible than leaving them unsaid.
- **Agent's role:** I asked the agent to run each feature against a live server (and a fake failing LLM server for the failure case), paste the real output into `evidence.md`, and draft the limits list. I reviewed both documents against what I had actually seen running before accepting them.
- **Commits:** `7794648`
- **Looking back:** same choice.

## Anything else

Known limitations are written up in full in `docs/limits.md` rather than duplicated here — in short: single JSON file storage, coarse single-mutex concurrency, a single-parent skill graph, and a rule-based (not adaptive) fallback plan. Everything above was built and committed in one sitting rather than spread across five days.
