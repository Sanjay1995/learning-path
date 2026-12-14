# Known limits

Honest limitations of this implementation, in the spirit of the five-day
hackathon window.

- **Storage is a single JSON file.** `data/profiles.json` holds every user
  profile. There is no database, no indexing, and no migration story. It
  is read fully into memory on startup and rewritten fully (via a
  write-temp-then-rename) on every change. Fine for a handful of users and
  a demo; would not scale to many concurrent users or large profiles.

- **Concurrency is coarse.** The profile store is one mutex guarding the
  whole file. Two requests for different users still serialize on writes.
  There is no per-user locking, no optimistic concurrency control, and no
  protection against two browser tabs racing to update the same profile —
  last write wins.

- **Goals are resolved by exact skill name.** A goal's `target_skills` must
  match a name in `skills.json` (case-insensitively). There is no fuzzy
  matching, no support for role names that aren't already skills (for
  example "Backend Developer" has to be expressed as the skills it needs,
  not typed in as a role and expanded automatically), and no handling of
  skills.json itself changing shape at runtime (it is loaded once at
  startup).

- **The skill graph is a single-parent tree.** Each skill has at most one
  prerequisite (`parent_id`). That is what `skills.json` models and what
  the gap/path logic assumes; it cannot express "requires A AND B" for a
  single skill, only chains.

- **The fallback plan is rule-based, not adaptive.** Its effort estimates
  come from a small, fixed heuristic (prerequisite known well → fewer
  hours; prerequisite unknown or absent → more hours). It does not learn
  from outcomes, does not know about resource availability or cost, and
  the "why" text is templated, not reasoned. It is useful and honest, not
  intelligent.

- **LLM output quality is not verified for correctness.** When the LLM
  path succeeds, its plan (resources, effort estimates, reasoning) is
  trusted as returned, beyond checking that the JSON shape is well-formed
  and non-empty. A plausible-looking but wrong estimate or a hallucinated
  resource would not be caught.

- **No retries beyond one, and no circuit breaker.** A flaky LLM endpoint
  gets exactly one retry with a fixed backoff; sustained outages fall back
  every time (which is the intended behaviour) but there is no
  backoff-and-recover logic across requests, no caching of prior plans,
  and no rate limiting of outbound calls.

- **No authentication.** Any caller can read or write any profile by id.
  There is no session, no per-user access control, and no multi-tenant
  isolation — acceptable for a local demo, not for anything public.

- **The HTML page is intentionally minimal.** It is a thin client over the
  REST API for demo purposes (view/edit a profile, trigger gap/path/
  progress/plan calls), not a full UI: no routing, no styling system, no
  accessibility pass beyond basic semantic HTML.

- **"Completing a step" always records level 2.** Marking a step done adds
  its skills to the profile at a fixed baseline level (2/5), regardless of
  how the user actually performed. There is no assessment step; the user
  can manually raise the level afterwards via the add-skill endpoint.

- **No pagination or multi-user listing.** There is no endpoint to list
  all profiles; you must know a profile's id to look it up. Fine for a
  single-user demo, not for an admin view.
