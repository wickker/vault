#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/auth.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }

expect() {
  local want="$1" label="$2" who="$3" variant="$4" r c
  r="$("$S/api.sh" "$who" "$variant" GET /categories)"; c="${r%% *}"
  if [[ "$c" == "$want" ]]; then log "ok   $label: $c"; else log "FAIL $label: want $want got $r"; fail=1; fi
}

expect 200 "valid token, azp=$ALLOWED_ORIGIN"           a good
expect 401 "no Authorization header"                      none -
expect 401 "valid token, no azp claim"                    a missing
expect 401 "valid token, azp=https://evil.example"        a wrong
expect 401 "valid token, azp=http://localhost (substring)" a prefix

r="$(curl -sS -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer not.a.jwt' "$API/protected/categories")"
[[ "$r" == 401 ]] && log "ok   garbage token: 401" || { log "FAIL garbage token: want 401 got $r"; fail=1; }

log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
