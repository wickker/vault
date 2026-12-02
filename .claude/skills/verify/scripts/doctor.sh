#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
set +e
ok=0
check() { if eval "$2" >/dev/null 2>&1; then echo "ok   $1"; else echo "FAIL $1"; ok=1; fi; }

pid="$(cat "$STATE/server.pid" 2>/dev/null)"
check "server pid file present and alive"        "[[ -n '$pid' ]] && kill -0 '$pid'"
check "port $API_PORT owned by our pid"               "lsof -nP -t -iTCP:$API_PORT -sTCP:LISTEN | grep -qx '$pid'"
check "health check GET / returns 200"           "curl -sf $API/"
check "postgres container running"               "docker exec $PG_CONTAINER psql -U vault -d vault -tAc 'select 1'"
check "schema applied (categories.color exists)" "docker exec $PG_CONTAINER psql -U vault -d vault -tAc \"select color from categories limit 0\""
check "binary newer than every .go source file"  "[[ -f '$STATE/run/vault-server' && -z \$(find '$REPO' -name '*.go' -newer '$STATE/run/vault-server' -not -path '*/.verify/*' | head -1) ]]"
check "Clerk dev key + test users reachable"     "'$(dirname "$0")/token.sh' ensure-users"
check "good token is accepted (GET /categories)" "[[ \$('$(dirname "$0")/api.sh' a good GET /categories | cut -d' ' -f1) == 200 ]]"
exit $ok
