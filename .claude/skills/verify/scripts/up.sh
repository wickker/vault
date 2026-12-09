#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

require_dev_clerk_key

if lsof -nP -iTCP:"$API_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  if [[ -f "$STATE/server.pid" ]] && kill -0 "$(cat "$STATE/server.pid")" 2>/dev/null; then
    echo "already up (pid $(cat "$STATE/server.pid")). Run down.sh first for a fresh instance."; exit 0
  fi
  echo "port $API_PORT is held by a process this skill did not start:" >&2
  lsof -nP -iTCP:"$API_PORT" -sTCP:LISTEN >&2
  echo "stop it yourself (it may be the owner's dev server), then retry." >&2; exit 1
fi

mkdir -p "$STATE/run"
EV="$(evidence_dir)"

docker rm -f "$PG_CONTAINER" >/dev/null 2>&1 || true
docker image inspect postgres:17 >/dev/null 2>&1 || docker pull -q postgres:17 >/dev/null
docker run -d --name "$PG_CONTAINER" -p "${PG_PORT}:5432" \
  -e POSTGRES_USER=vault -e POSTGRES_PASSWORD=vault -e POSTGRES_DB=vault \
  postgres:17 >/dev/null
for _ in $(seq 1 60); do
  # pg_isready passes during the image's init restart; wait for init to finish, then query.
  # Not grep -q: under pipefail, grep -q exiting early SIGPIPEs docker logs and the check fails.
  if docker logs "$PG_CONTAINER" 2>&1 | grep 'PostgreSQL init process complete' >/dev/null \
     && docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc 'select 1' >/dev/null 2>&1; then break; fi
  sleep 1
done
docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc 'select 1' >/dev/null

for f in "$REPO"/db/schemas/v*.sql; do
  docker exec -i "$PG_CONTAINER" psql -v ON_ERROR_STOP=1 -q -U vault -d vault < "$f" >/dev/null
done

(cd "$REPO" && go build -o "$STATE/run/vault-server" .)

(
  cd "$STATE/run"
  ENV=dev \
  DATABASE_URL="$PG_URL" \
  FRONTEND_ORIGINS="$ALLOWED_ORIGIN" \
  CLERK_SECRET_KEY="$(clerk_secret)" \
  nohup ./vault-server > "$EV/server.log" 2>&1 &
  echo $! > "$STATE/server.pid"
)

for _ in $(seq 1 30); do
  curl -sf "$API/" >/dev/null 2>&1 && break; sleep 0.5
done
curl -sf "$API/" >/dev/null || { echo "API did not come up; see $EV/server.log" >&2; exit 1; }

"$(dirname "$0")/token.sh" ensure-users >/dev/null

echo "up: api=$API pid=$(cat "$STATE/server.pid") db=$PG_CONTAINER:$PG_PORT evidence=$EV"
