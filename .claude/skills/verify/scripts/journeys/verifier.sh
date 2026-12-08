#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/verifier.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
call() { "$S/api.sh" "$@"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
b64() { openssl rand "$1" | openssl base64 -A; }
sha_hex() { openssl base64 -d -A <<<"$1" | openssl dgst -sha256 -binary | xxd -p | tr -d '\n'; }

expect() {
  local want="$1" step="$2" r; shift 2
  r="$(call "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): $2 $3 -> $(cut -c1-160 <<<"$r")"
  if [[ "$(code "$r")" == "$want" ]]; then log "  ok: $want"; else log "  FAIL: want $want"; fail=1; fi
  LAST="$(body "$r")"
}
check() {
  local step="$1" got="$2" want="$3"
  if [[ "$got" == "$want" ]]; then log "  ok: $step = $want"; else log "  FAIL: $step = $got, want $want"; fail=1; fi
}
row() { psql_row "select encode(kdf_salt,'hex'), encode(wrapped_key_password,'hex'), coalesce(encode(verifier_hash,'hex'),'null') from user_keys where clerk_user_id='$1'"; }
bundle() {
  jq -cn --arg s "$(b64 16)" --arg p "$(b64 60)" --arg r "$(b64 60)" \
    '{version:1,kdf_params:{algorithm:"argon2id",memory_kib:19456,iterations:2,parallelism:1},kdf_salt:$s,wrapped_key_password:$p,wrapped_key_recovery:$r}'
}
with_verifier() { jq -c --arg v "$1" '.verifier=$v' <<<"$2"; }
password_update() {
  jq -cn --arg s "$(b64 16)" --arg p "$(b64 60)" --arg v "${1:-}" \
    '{kdf_params:{algorithm:"argon2id",memory_kib:47104,iterations:3,parallelism:1},kdf_salt:$s,wrapped_key_password:$p} + (if $v == "" then {} else {verifier:$v} end)'
}

read -r A_ID B_ID <<<"$("$S/token.sh" ensure-users | sed 's/[ab]=//g')"
log "user A=$A_ID user B=$B_ID"
reset() { psql_row "delete from user_keys where clerk_user_id in ('$A_ID','$B_ID')" >/dev/null; }
reset

VA="$(b64 32)"; VB="$(b64 32)"; WRONG="$(b64 32)"
A_BUNDLE="$(bundle)"; B_BUNDLE="$(bundle)"

log "== user B, with no bundle, cannot touch the verifier gate"
expect 404 b-set-verifier-no-bundle b good PUT /keys/verifier "{\"verifier\":\"$VB\"}"
expect 404 b-password-no-bundle b good PUT /keys/password "$(password_update "$VB")"

log "== a new bundle with a verifier"
expect 201 create-a-with-verifier a good POST /keys "$(with_verifier "$VA" "$A_BUNDLE")"
check "201 body has_verifier" "$(jq -r .has_verifier <<<"$LAST")" true
check "201 body keys that name a verifier or hash" "$(jq -r '[keys[] | select(test("verif|hash"))] | join(",")' <<<"$LAST")" "has_verifier"
expect 200 read-a a good GET /keys
check "GET has_verifier" "$(jq -r .has_verifier <<<"$LAST")" true
check "GET keys that name a verifier or hash" "$(jq -r '[keys[] | select(test("verif|hash"))] | join(",")' <<<"$LAST")" "has_verifier"
A_HASH="$(row "$A_ID" | cut -d'|' -f3)"
check "db verifier_hash is SHA-256 of the raw verifier" "$A_HASH" "$(sha_hex "$VA")"

log "== a new bundle without a verifier (the old frontend)"
expect 201 create-b-without-verifier b good POST /keys "$B_BUNDLE"
check "201 body has_verifier" "$(jq -r .has_verifier <<<"$LAST")" false
check "db verifier_hash" "$(row "$B_ID" | cut -d'|' -f3)" null

log "== wrong or missing verifier on PUT /keys/password gets 403 and changes nothing"
expect 200 a-before a good GET /keys; BEFORE="$LAST"; BEFORE_ROW="$(row "$A_ID")"
expect 403 a-wrong-verifier a good PUT /keys/password "$(password_update "$WRONG")"
check "403 body" "$LAST" '{"message":"forbidden"}'
expect 403 a-no-verifier a good PUT /keys/password "$(password_update)"
expect 403 a-b-verifier a good PUT /keys/password "$(password_update "$VB")"
expect 200 a-after a good GET /keys
check "GET /keys before and after, byte for byte" "$LAST" "$BEFORE"
check "db row before and after" "$(row "$A_ID")" "$BEFORE_ROW"

log "== the right verifier replaces the password copy"
NEW="$(password_update "$VA")"
expect 200 a-right-verifier a good PUT /keys/password "$NEW"
check "200 body has_verifier" "$(jq -r .has_verifier <<<"$LAST")" true
check "200 body kdf_salt is the new salt" "$(jq -r .kdf_salt <<<"$LAST")" "$(jq -r .kdf_salt <<<"$NEW")"
IFS='|' read -r SALT_HEX PW_HEX HASH <<<"$(row "$A_ID")"
check "db kdf_salt is the new salt" "$SALT_HEX" "$(openssl base64 -d -A <<<"$(jq -r .kdf_salt <<<"$NEW")" | xxd -p | tr -d '\n')"
check "db password copy is the new copy" "$PW_HEX" "$(openssl base64 -d -A <<<"$(jq -r .wrapped_key_password <<<"$NEW")" | xxd -p | tr -d '\n')"
check "db verifier_hash unchanged" "$HASH" "$A_HASH"

log "== a bundle without a verifier: first write wins"
expect 200 b-password-no-verifier b good PUT /keys/password "$(password_update)"
check "has_verifier stays" "$(jq -r .has_verifier <<<"$LAST")" false
check "db verifier_hash" "$(row "$B_ID" | cut -d'|' -f3)" null
expect 204 b-set-verifier b good PUT /keys/verifier "{\"verifier\":\"$VB\"}"
check "db verifier_hash is SHA-256 of B's verifier" "$(row "$B_ID" | cut -d'|' -f3)" "$(sha_hex "$VB")"
expect 204 b-set-same-verifier-again b good PUT /keys/verifier "{\"verifier\":\"$VB\"}"
check "db verifier_hash unchanged by the same verifier" "$(row "$B_ID" | cut -d'|' -f3)" "$(sha_hex "$VB")"
expect 409 b-set-other-verifier b good PUT /keys/verifier "{\"verifier\":\"$WRONG\"}"
check "409 body" "$LAST" '{"message":"verifier already set"}'
check "db verifier_hash still B's first" "$(row "$B_ID" | cut -d'|' -f3)" "$(sha_hex "$VB")"
expect 403 b-password-no-verifier-now b good PUT /keys/password "$(password_update)"
expect 403 b-password-a-verifier b good PUT /keys/password "$(password_update "$VA")"
expect 200 b-password-set-verifier b good PUT /keys/password "$(password_update "$VB")"

log "== a second bundle without a verifier: PUT /keys/password with one sets it"
psql_row "delete from user_keys where clerk_user_id='$B_ID'" >/dev/null
expect 201 create-b-again b good POST /keys "$(bundle)"
check "201 body has_verifier" "$(jq -r .has_verifier <<<"$LAST")" false
expect 200 b-password-with-verifier b good PUT /keys/password "$(password_update "$VB")"
check "200 body has_verifier" "$(jq -r .has_verifier <<<"$LAST")" true
check "db verifier_hash" "$(row "$B_ID" | cut -d'|' -f3)" "$(sha_hex "$VB")"
expect 403 b-password-wrong-after-backfill b good PUT /keys/password "$(password_update "$WRONG")"

log "== user B never reads or changes user A's verifier state"
check "A's db verifier_hash after all of B's calls" "$(row "$A_ID" | cut -d'|' -f3)" "$A_HASH"
expect 409 a-set-verifier-again a good PUT /keys/verifier "{\"verifier\":\"$VB\"}"
check "A's db verifier_hash still A's" "$(row "$A_ID" | cut -d'|' -f3)" "$A_HASH"
expect 403 b-sends-a-verifier b good PUT /keys/password "$(password_update "$VA")"

log "== bad bodies and unknown paths use the openapi.Error shape"
TOKEN="$("$S/token.sh" a good)"
R="$(curl -sS -D - -o "$STATE/last_body" -X PUT -H "Authorization: Bearer $TOKEN" -H "Origin: $ALLOWED_ORIGIN" -H 'Content-Type: application/json' \
  -d '{"kdf_salt":"not-a-salt","verifier":"not-a-verifier"}' "$API/protected/keys/password")"
STATUS="$(head -1 <<<"$R" | awk '{print $2}')"; RID="$(grep -i '^x-request-id:' <<<"$R" | tr -d '\r' | awk '{print $2}')"
log "[malformed-body] PUT /keys/password -> $STATUS $(cat "$STATE/last_body") x-request-id=$RID"
check "status" "$STATUS" 400
check "body" "$(cat "$STATE/last_body")" '{"message":"invalid request"}'
[[ -n "$RID" ]] && log "  ok: X-Request-Id present" || { log "  FAIL: X-Request-Id missing"; fail=1; }
expect 400 verifier-wrong-length a good PUT /keys/verifier "{\"verifier\":\"$(b64 31)\"}"
expect 400 verifier-extra-field a good PUT /keys/verifier "{\"verifier\":\"$VA\",\"x\":1}"
expect 400 create-has-verifier-field a good POST /keys "$(jq -c '.has_verifier=true' <<<"$A_BUNDLE")"
expect 404 unknown-path a good GET /nope
check "body" "$LAST" '{"message":"not found"}'

log "== server.log holds no verifier, no hash and no validator text in a response"
leaks=0
for v in "$VA" "$VB" "$WRONG" "$(sha_hex "$VA")" "$(sha_hex "$VB")"; do
  grep -qF "$v" "$EV/server.log" && leaks=$((leaks + 1))
done
log "[server.log] values found: $leaks"
[[ $leaks == 0 ]] || fail=1
log "[server.log] 403 lines carry user_id: $(grep -c 'verifier missing or wrong' "$EV/server.log") lines, $(grep 'verifier missing or wrong' "$EV/server.log" | grep -c "user_id=$A_ID\|user_id=$B_ID\|$A_ID\|$B_ID") with a user id"

reset
log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
