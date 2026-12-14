\# Agent instructions



\## Project

Learning path service in Go for the "Go beyond your stack" hackathon.

Skill graph source: skills.json (skills with prerequisites).



\## Rules

\- Go 1.22+, standard library first (net/http, encoding/json, log/slog). No web framework.

\- Idiomatic Go: small packages under internal/, explicit error returns, wrapped errors with %w,

&#x20; context.Context on every request path, table driven tests, gofmt and go vet clean.

\- No secrets in code, logs, or stored data. LLM key only from the LLM\_API\_KEY env variable.

\- Commit after each working feature with a clear message. Never squash, rebase, or force push.

&#x20; Do not add co-author trailers or tool names to commit messages.

\- Do not mention any AI tool or product name in code, comments, docs, or commits.

