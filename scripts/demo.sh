#!/usr/bin/env bash
# Demo script: builds and starts the service, then exercises all five core
# capabilities in order against it using curl. Safe to run repeatedly; it
# uses its own data file and port and cleans up after itself.
#
# Usage: bash scripts/demo.sh
#   LLM_API_KEY can be exported first to show the LLM-backed agent path
#   instead of the fallback path for step 5.
set -euo pipefail

cd "$(dirname "$0")/.."

PORT=8098
ADDR=":${PORT}"
BASE="http://localhost:${PORT}"
DATA_FILE="$(mktemp -u).json"
BIN="$(mktemp -u)"

hr() { printf '\n=== %s ===\n' "$1"; }
show() { echo "+ $*"; eval "$*"; echo; }

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]]; then
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$DATA_FILE" "$BIN" "${BIN}.exe"
}
trap cleanup EXIT

hr "Build and start the server"
go build -o "$BIN" ./cmd/server
ADDR="$ADDR" DATA_FILE="$DATA_FILE" "$BIN" &
SERVER_PID=$!

for _ in $(seq 1 50); do
  if curl -s -o /dev/null "$BASE/"; then
    break
  fi
  sleep 0.1
done

hr "1. Skill profile: create a user with skills and a goal"
show "curl -s -X POST $BASE/api/profiles -H 'content-type: application/json' -d '{\"id\":\"demo\",\"skills\":[{\"name\":\"JavaScript\",\"level\":3,\"years\":2}],\"goal\":{\"name\":\"Backend developer\",\"target_skills\":[\"Node.js\",\"PostgreSQL\"]}}'"
show "curl -s $BASE/api/profiles/demo"

hr "2. Gap analysis: required vs. missing skills, then add/remove a skill"
show "curl -s $BASE/api/profiles/demo/gap"
show "curl -s -X POST $BASE/api/profiles/demo/skills -H 'content-type: application/json' -d '{\"name\":\"SQL\",\"level\":2,\"years\":1}'"
show "curl -s -X DELETE $BASE/api/profiles/demo/skills/SQL"

hr "3. Learning path: missing skills ordered by prerequisite"
show "curl -s $BASE/api/profiles/demo/path"

hr "4. Progress: current status, complete a step, see the next step and what changed"
show "curl -s $BASE/api/profiles/demo/progress"
show "curl -s -X POST $BASE/api/profiles/demo/progress -H 'content-type: application/json' -d '{\"step_index\":0}'"
show "curl -s $BASE/api/profiles/demo/progress"
echo "--- now widen the goal, to show the path recompute and report what changed ---"
show "curl -s -X PUT $BASE/api/profiles/demo/goal -H 'content-type: application/json' -d '{\"name\":\"Fullstack developer\",\"target_skills\":[\"Node.js\",\"PostgreSQL\",\"Next.js\"]}'"

hr "5. Agent feature: a personalised plan (LLM if LLM_API_KEY is set, fallback otherwise)"
show "curl -s -X POST $BASE/api/profiles/demo/plan"

hr "Demo complete"
