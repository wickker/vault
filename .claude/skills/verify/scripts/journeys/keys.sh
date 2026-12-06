#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/keys.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
call() { "$S/api.sh" "$@"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
b64() { openssl rand "$1" | openssl base64 -A; }
hex() { openssl base64 -d -A <<<"$1" | xxd -p | tr -d '\n'; }

expect() {
  local want="$1" step="$2" r; shift 2
  r="$(call "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): $2 $3 -> $r"
  if [[ "$(code "$r")" == "$want" ]]; then log "  ok: $want"; else log "  FAIL: want $want"; fail=1; fi
  LAST="$(body "$r")"
}
same_json() {
  local step="$1" got="$2" want; want="$(jq -c '. + {has_verifier:false}' <<<"$3")"
  if [[ "$(jq -S . <<<"$got")" == "$(jq -S . <<<"$want")" ]]; then log "  ok: $step equals the sent bundle, plus has_verifier false"; else log "  FAIL: $step differs from the sent bundle"; fail=1; fi
}
stored_row() {
  psql_row "select version, kdf_params::text, encode(kdf_salt,'hex'), encode(wrapped_key_password,'hex'), encode(wrapped_key_recovery,'hex') from user_keys where clerk_user_id='$1'"
}
expected_row() {
  local params; params="$(psql_row "select '$(jq -c .kdf_params <<<"$1")'::jsonb::text")"
  echo "$(jq -r .version <<<"$1")|$params|$(hex "$(jq -r .kdf_salt <<<"$1")")|$(hex "$(jq -r .wrapped_key_password <<<"$1")")|$(hex "$(jq -r .wrapped_key_recovery <<<"$1")")"
}
check_row() {
  local step="$1" user="$2" bundle="$3" got
  got="$(stored_row "$user")"
  log "[$step] db user_keys row (version|kdf_params|hex salt|hex password copy|hex recovery copy): $got"
  if [[ "$got" == "$(expected_row "$bundle")" ]]; then log "  ok: row holds the sent bytes"; else log "  FAIL: row differs from the sent bytes"; fail=1; fi
}
bundle() {
  jq -cn --arg s "$(b64 16)" --arg p "$(b64 60)" --arg r "$(b64 60)" --argjson m "$1" \
    '{version:1,kdf_params:{algorithm:"argon2id",memory_kib:$m,iterations:2,parallelism:1},kdf_salt:$s,wrapped_key_password:$p,wrapped_key_recovery:$r}'
}

[[ "$(psql_row 'select count(*) from user_keys')" == 0 ]] || { log "needs an empty user_keys table: run down.sh and up.sh first"; exit 1; }
read -r A_ID B_ID <<<"$("$S/token.sh" ensure-users | sed 's/[ab]=//g')"
log "user A=$A_ID user B=$B_ID"

A_BUNDLE="$(bundle 19456)"
B_BUNDLE="$(bundle 19456)"

log "== before any bundle exists"
expect 404 no-bundle-a a good GET /keys
expect 404 no-bundle-b b good GET /keys

log "== shape checks reject bad bundles before any handler"
expect 400 short-wrapped-key b good POST /keys "$(jq -c '.wrapped_key_password="AAAA"' <<<"$B_BUNDLE")"
expect 400 version-2 b good POST /keys "$(jq -c '.version=2' <<<"$B_BUNDLE")"
expect 400 extra-field b good POST /keys "$(jq -c '.vault_key="plain"' <<<"$B_BUNDLE")"
expect 404 still-no-bundle-b b good GET /keys

log "== user A creates a bundle once"
expect 201 create-a a good POST /keys "$A_BUNDLE"; same_json "201 body" "$LAST" "$A_BUNDLE"
expect 409 create-a-again a good POST /keys "$(bundle 19456)"
expect 200 read-a a good GET /keys; same_json "GET body" "$LAST" "$A_BUNDLE"
check_row after-create "$A_ID" "$A_BUNDLE"

log "== user B cannot see or replace A's bundle"
expect 404 b-reads b good GET /keys
expect 404 b-replaces-password-copy b good PUT /keys/password "$(jq -c 'del(.version,.wrapped_key_recovery)' <<<"$(bundle 19456)")"
check_row a-after-b "$A_ID" "$A_BUNDLE"
log "[a-after-b] db user_keys rows for B: $(psql_row "select count(*) from user_keys where clerk_user_id='$B_ID'")"

log "== user A replaces only the password copy"
NEW="$(bundle 47104)"
A_AFTER="$(jq -c --argjson n "$NEW" '.kdf_params=$n.kdf_params | .kdf_salt=$n.kdf_salt | .wrapped_key_password=$n.wrapped_key_password' <<<"$A_BUNDLE")"
expect 200 replace-password-copy a good PUT /keys/password "$(jq -c 'del(.version,.wrapped_key_recovery)' <<<"$A_AFTER")"; same_json "200 body" "$LAST" "$A_AFTER"
check_row after-replace "$A_ID" "$A_AFTER"
log "[after-replace] db updated_at is set: $(psql_row "select updated_at is not null from user_keys where clerk_user_id='$A_ID'")"

log "== user B creates its own bundle"
expect 201 create-b b good POST /keys "$B_BUNDLE"; same_json "201 body" "$LAST" "$B_BUNDLE"
expect 200 read-b b good GET /keys; same_json "GET body" "$LAST" "$B_BUNDLE"
check_row b-own "$B_ID" "$B_BUNDLE"
check_row a-untouched "$A_ID" "$A_AFTER"

log "== server.log holds no wrapped key or salt"
leaks=0
for v in $(jq -r '.kdf_salt, .wrapped_key_password, .wrapped_key_recovery' <<<"$A_BUNDLE $A_AFTER $B_BUNDLE"); do
  grep -qF "$v" "$EV/server.log" && leaks=$((leaks + 1))
done
log "[server.log] values found: $leaks"
[[ $leaks == 0 ]] || fail=1

log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
