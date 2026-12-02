set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
STATE="$REPO/.verify/state"
EVIDENCE_ROOT="$REPO/.verify/evidence"

PG_CONTAINER="vault-verify-pg"
PG_PORT=55432
PG_URL="postgres://vault:vault@localhost:${PG_PORT}/vault?sslmode=disable"
API_PORT=9000
API="http://localhost:${API_PORT}"
ALLOWED_ORIGIN="http://localhost:5173"
CLERK_API="https://api.clerk.com/v1"

env_value() { grep "^$1=" "$REPO/.env" | head -1 | cut -d= -f2- | tr -d '"'; }

require_dev_clerk_key() {
  [[ "$(env_value CLERK_SECRET_KEY)" == sk_test_* ]] && return
  echo "refusing: CLERK_SECRET_KEY in .env is not a dev (sk_test_) key" >&2; exit 2
}

clerk_secret() { require_dev_clerk_key; env_value CLERK_SECRET_KEY; }

evidence_dir() {
  if [[ ! -f "$STATE/evidence_dir" ]]; then
    mkdir -p "$STATE"
    local d="$EVIDENCE_ROOT/$(date +%Y-%m-%dT%H-%M-%S)"
    mkdir -p "$d"; echo "$d" > "$STATE/evidence_dir"
  fi
  cat "$STATE/evidence_dir"
}
