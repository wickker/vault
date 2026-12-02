#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
set +e

if [[ -f "$STATE/server.pid" ]]; then
  pid="$(cat "$STATE/server.pid")"
  kill "$pid" 2>/dev/null && echo "stopped api pid $pid"
  for _ in $(seq 1 20); do kill -0 "$pid" 2>/dev/null || break; sleep 0.5; done
fi
docker rm -f "$PG_CONTAINER" >/dev/null 2>&1 && echo "removed $PG_CONTAINER"

ev="$(cat "$STATE/evidence_dir" 2>/dev/null)"
rm -rf "$STATE"
[[ -n "$ev" ]] && echo "evidence kept: $ev"
exit 0
