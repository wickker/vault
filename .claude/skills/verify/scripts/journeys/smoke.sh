#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/smoke.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
b64() { openssl rand "$1" | openssl base64 -A; }
check() {
  if [[ "$2" == "$3" ]]; then log "  ok: $1"; else log "  FAIL: $1 (got '$2', want '$3')"; fail=1; fi
}

expect() {
  local want="$1" step="$2" r; shift 2
  r="$("$S/api.sh" "$@")"; log "[$step] $(tr a-z A-Z <<<"$1") $3 $4 -> $(cut -c1-140 <<<"$r")"
  check "status $want" "${r%% *}" "$want"
  LAST="${r#* }"
}
field() { jq -r "$1" <<<"$LAST"; }

SENT="$STATE/smoke-sent.txt"; : > "$SENT"
opaque() { local v; v="$(b64 "$1")"; echo "$v" >> "$SENT"; echo "$v"; }

NOT_FOUND='{"message":"not found"}'
INVALID='{"message":"invalid request"}'
STALE='{"message":"This version of Vault is out of date. Reload the app."}'

bundle() {
  jq -cn --arg s "$(opaque 16)" --arg p "$(opaque 60)" --arg r "$(opaque 60)" \
    '{version:1,kdf_params:{algorithm:"argon2id",memory_kib:19456,iterations:2,parallelism:1},kdf_salt:$s,wrapped_key_password:$p,wrapped_key_recovery:$r}'
}
password_update() {
  jq -cn --arg s "$(opaque 16)" --arg p "$(opaque 60)" --arg v "${1:-}" \
    '{kdf_params:{algorithm:"argon2id",memory_kib:47104,iterations:3,parallelism:1},kdf_salt:$s,wrapped_key_password:$p} + (if $v == "" then {} else {verifier:$v} end)'
}

A_ID="$("$S/token.sh" ensure-users | tr ' ' '\n' | sed -n 's/^a=//p')"
log "user A=$A_ID"

log "== key bundle: create, read, set the verifier, replace the password copy (A)"
expect 404 no-bundle a good GET /keys
check "body" "$LAST" "$NOT_FOUND"
BUNDLE="$(bundle)"
expect 201 create-bundle a good POST /keys "$BUNDLE"
check "body equals the sent bundle plus has_verifier false" "$(jq -cS . <<<"$LAST")" "$(jq -cS '. + {has_verifier:false}' <<<"$BUNDLE")"
hex() { openssl base64 -d -A <<<"$1" | xxd -p | tr -d '\n'; }
check "user_keys row holds the sent bytes (hex of salt, password copy, recovery copy)" \
  "$(psql_row "select encode(kdf_salt,'hex')||'|'||encode(wrapped_key_password,'hex')||'|'||encode(wrapped_key_recovery,'hex') from user_keys where clerk_user_id='$A_ID'")" \
  "$(hex "$(jq -r .kdf_salt <<<"$BUNDLE")")|$(hex "$(jq -r .wrapped_key_password <<<"$BUNDLE")")|$(hex "$(jq -r .wrapped_key_recovery <<<"$BUNDLE")")"
expect 200 read-bundle a good GET /keys
check "has_verifier" "$(field .has_verifier)" false
VERIFIER="$(opaque 32)"
sha() { openssl base64 -d -A <<<"$VERIFIER" | openssl dgst -sha256 -binary; }
{ sha | openssl base64 -A; echo; sha | xxd -p | tr -d '\n'; echo; } >> "$SENT"
expect 204 set-verifier a good PUT /keys/verifier "{\"verifier\":\"$VERIFIER\"}"
expect 200 read-bundle-again a good GET /keys
check "has_verifier" "$(field .has_verifier)" true
check "keys that name a verifier or hash" "$(field '[keys[] | select(test("verif|hash"))] | join(",")')" has_verifier
expect 403 wrong-verifier a good PUT /keys/password "$(password_update "$(opaque 32)")"
check "body" "$LAST" '{"message":"forbidden"}'
UPDATE="$(password_update "$VERIFIER")"
expect 200 replace-password-copy a good PUT /keys/password "$UPDATE"
check "kdf_salt is the new salt" "$(field .kdf_salt)" "$(jq -r .kdf_salt <<<"$UPDATE")"
check "recovery copy is unchanged" "$(field .wrapped_key_recovery)" "$(jq -r .wrapped_key_recovery <<<"$BUNDLE")"

log "== categories, items and records: create, read, update (A)"
CAT_NAME="$(opaque 48)"; ITEM_NAME="$(opaque 300)"; REC_NAME="$(opaque 40)"; REC_VALUE="$(opaque 64)"; NEW_VALUE="$(opaque 64)"
NEW_CAT_NAME="$(opaque 48)"; NEW_ITEM_NAME="$(opaque 300)"
expect 201 create-category a good POST /categories "$(jq -cn --arg n "$CAT_NAME" '{name:$n,color:"#fff",enc_version:2}')"
CAT="$(field .id)"; check "name and enc_version" "$(field '[.name, .enc_version] | join("|")')" "$CAT_NAME|2"
expect 201 create-item a good POST /items "$(jq -cn --arg n "$ITEM_NAME" --argjson c "$CAT" '{name:$n,category_id:$c,enc_version:2}')"
ITEM="$(field .id)"; check "name and enc_version" "$(field '[.name, .enc_version] | join("|")')" "$ITEM_NAME|2"
expect 201 create-record a good POST /records "$(jq -cn --arg n "$REC_NAME" --arg v "$REC_VALUE" --argjson i "$ITEM" '{name:$n,value:$v,item_id:$i,enc_version:2}')"
REC="$(field .id)"; check "value and enc_version" "$(field '[.value, .enc_version] | join("|")')" "$REC_VALUE|2"
check "record value in the database is the string sent" "$(psql_row "select value from records where id=$REC")" "$REC_VALUE"

expect 200 list-categories a good GET /categories
check "category read back" "$(jq -r --argjson c "$CAT" '.[] | select(.id==$c) | .name' <<<"$LAST")" "$CAT_NAME"
expect 200 list-items a good GET "/items?order_by=created_at_desc&search_phrase=zzz&category_id=$CAT"
check "version 2 item passes any search phrase" "$(jq -r --argjson i "$ITEM" '.[] | select(.id==$i) | .name' <<<"$LAST")" "$ITEM_NAME"
expect 200 read-records a good GET "/records?itemId=$ITEM"
check "item name and record" "$(field '[.name, .records[0].name, .records[0].value] | join("|")')" "$ITEM_NAME|$REC_NAME|$REC_VALUE"

V1_ITEM="$(psql_row "insert into items (name, clerk_user_id, category_id, enc_version) values ('plain-item-verify', '$A_ID', $CAT, 1) returning id" | sed -n 1p)"
echo legacy-stored-verify >> "$SENT"
psql_row "insert into records (name, value, item_id, enc_version) values ('password', 'legacy-stored-verify', $V1_ITEM, 1)" >/dev/null
expect 201 create-v2-record-under-v1-item a good POST /records "$(jq -cn --arg v "$REC_VALUE" --argjson i "$V1_ITEM" '{name:"opaque",value:$v,item_id:$i,enc_version:2}')"
expect 200 read-mixed a good GET "/records?itemId=$V1_ITEM"
check "mixed read" "$(field '[.enc_version, (.records | map("\(.name)=\(.value)@\(.enc_version)") | join(","))] | join("|")')" "1|opaque=$REC_VALUE@2,password=legacy-stored-verify@1"
psql_row "update items set deleted_at = now() where id=$V1_ITEM" >/dev/null

expect 200 update-category a good PUT "/categories/$CAT" "$(jq -cn --arg n "$NEW_CAT_NAME" '{name:$n,color:"#000",enc_version:2}')"
check "category in the database is the new name and color" "$(psql_row "select name||'|'||color from categories where id=$CAT")" "$NEW_CAT_NAME|#000"
expect 200 update-item a good PUT "/items/$ITEM" "$(jq -cn --arg n "$NEW_ITEM_NAME" --argjson c "$CAT" '{name:$n,category_id:$c,enc_version:2}')"
check "item name in the database is the new string sent" "$(psql_row "select name from items where id=$ITEM")" "$NEW_ITEM_NAME"
expect 200 update-record a good PUT "/records/$REC" "$(jq -cn --arg n "$REC_NAME" --arg v "$NEW_VALUE" '{name:$n,value:$v,enc_version:2}')"
check "record value in the database is the new string sent" "$(psql_row "select value from records where id=$REC")" "$NEW_VALUE"

log "== record types: create, update, list (A), refused to B, then delete (A)"
TYPE_NAME="$(opaque 48)"; NEW_TYPE_NAME="$(opaque 48)"
type_row() { psql_row "select name||'|'||is_hidden||'|'||enc_version||'|'||(deleted_at is not null) from record_types where id=$TYPE"; }
type_body() { jq -cn --arg n "$1" --argjson h "$2" '{name:$n,is_hidden:$h,enc_version:2}'; }
expect 201 create-record-type a good POST /record-types "$(type_body "$TYPE_NAME" true)"
TYPE="$(field .id)"; check "name, is_hidden and enc_version" "$(field '[.name, .is_hidden, .enc_version] | join("|")')" "$TYPE_NAME|true|2"
check "record type row is the string sent" "$(type_row)" "$TYPE_NAME|true|2|false"
expect 200 update-record-type a good PUT "/record-types/$TYPE" "$(type_body "$NEW_TYPE_NAME" false)"
check "record type row is the new string sent" "$(type_row)" "$NEW_TYPE_NAME|false|2|false"
expect 200 list-record-types a good GET /record-types
check "record type read back" "$(jq -r --argjson t "$TYPE" '.[] | select(.id==$t) | [.name, .is_hidden, .enc_version] | join("|")' <<<"$LAST")" "$NEW_TYPE_NAME|false|2"
expect 200 b-lists-record-types b good GET /record-types
check "B's record types" "$LAST" '[]'
expect 404 b-updates-record-type b good PUT "/record-types/$TYPE" "$(type_body "$(opaque 48)" true)"
check "body" "$LAST" "$NOT_FOUND"
expect 404 b-deletes-record-type b good DELETE "/record-types/$TYPE"
check "body" "$LAST" "$NOT_FOUND"
check "A's record type row after B" "$(type_row)" "$NEW_TYPE_NAME|false|2|false"
log "== a record with a type: send it, leave it out, send null (A)"
TYPE_READ="$TYPE|$NEW_TYPE_NAME|false|2"
record_type() { field "$1.record_type | if . == null then \"null\" else [.id, .name, .is_hidden, .enc_version] | join(\"|\") end"; }
# typed_body VALUE [extra fields, as a jq object that can use $i, the item, and $t, the type]
typed_body() { jq -cn --arg n "$REC_NAME" --arg v "$1" --argjson i "${TYPED_ITEM:-0}" --argjson t "$TYPE" "{name:\$n,value:\$v,enc_version:2} + ${2:-null}"; }
stored_type() { psql_row "select coalesce(record_type_id::text,'null') from records where id=$TYPED_REC"; }
expect 201 create-typed-item a good POST /items "$(jq -cn --arg n "$(opaque 300)" --argjson c "$CAT" '{name:$n,category_id:$c,enc_version:2}')"
TYPED_ITEM="$(field .id)"
expect 201 create-typed-record a good POST /records "$(typed_body "$(opaque 64)" '{item_id:$i,record_type_id:$t}')"
TYPED_REC="$(field .id)"; check "record_type is the type" "$(record_type '')" "$TYPE_READ"
VALUE_ONLY="$(opaque 64)"
expect 200 edit-value-only a good PUT "/records/$TYPED_REC" "$(typed_body "$VALUE_ONLY")"
check "record_type is still the type" "$(record_type '')" "$TYPE_READ"
check "value and record_type_id in the database" "$(psql_row "select value||'|'||record_type_id from records where id=$TYPED_REC")" "$VALUE_ONLY|$TYPE"
expect 200 send-null-type a good PUT "/records/$TYPED_REC" "$(typed_body "$(opaque 64)" '{record_type_id:null}')"
check "record_type is null" "$(record_type '')" null
check "record_type_id in the database" "$(stored_type)" null
expect 200 send-type-again a good PUT "/records/$TYPED_REC" "$(typed_body "$(opaque 64)" '{record_type_id:$t}')"
expect 200 read-typed-record a good GET "/records?itemId=$TYPED_ITEM"
check "record_type on read" "$(record_type '.records[0]')" "$TYPE_READ"
expect 200 count-record-types a good GET /record-types
check "record_count" "$(field '.[0].record_count')" 1
FK="$(psql_row "delete from record_types where id=$TYPE" 2>&1 || true)"; log "[hard-delete-used-type] $(head -1 <<<"$FK")"
check "the foreign key refuses a hard delete of a used type" "$(grep -c 'violates foreign key constraint' <<<"$FK" || true)" 1

expect 204 delete-record-type a good DELETE "/record-types/$TYPE"
check "deleted_at set on the record type" "$(type_row)" "$NEW_TYPE_NAME|false|2|true"
expect 404 delete-record-type-again a good DELETE "/record-types/$TYPE"
check "body" "$LAST" "$NOT_FOUND"
expect 200 list-record-types-after-delete a good GET /record-types
check "record types after the delete" "$LAST" '[]'
expect 200 edit-record-with-deleted-type a good PUT "/records/$TYPED_REC" "$(typed_body "$(opaque 64)" '{record_type_id:$t}')"
check "record_type is the deleted type" "$(record_type '')" "$TYPE_READ"
expect 404 new-record-with-deleted-type a good POST /records "$(typed_body "$(opaque 64)" '{item_id:$i,record_type_id:$t}')"
check "body" "$LAST" "$NOT_FOUND"
check "records in the item" "$(psql_row "select count(*) from records where item_id=$TYPED_ITEM")" 1
expect 204 delete-typed-item a good DELETE "/items/$TYPED_ITEM"

log "== user B, with a real token of its own, cannot reach A's data"
expect 404 b-reads-records b good GET "/records?itemId=$ITEM"
check "body" "$LAST" "$NOT_FOUND"
expect 404 b-deletes-record b good DELETE "/records/$REC"
check "body" "$LAST" "$NOT_FOUND"
expect 200 b-lists-categories b good GET /categories
check "A's category in B's list" "$(jq -r --argjson c "$CAT" 'any(.[]; .id==$c)' <<<"$LAST")" false
expect 200 a-record-intact a good GET "/records?itemId=$ITEM"
check "A's record" "$(field '[.records[0].name, .records[0].value] | join("|")')" "$REC_NAME|$NEW_VALUE"

log "== the HTTP layer: validator, error bodies, request ID, version 1 block"
TOKEN="$("$S/token.sh" a good)"
R="$(curl -sS -D - -o "$STATE/last_body" -X PUT -H "Authorization: Bearer $TOKEN" -H "Origin: $ALLOWED_ORIGIN" -H 'Content-Type: application/json' \
  -d '{"kdf_salt":"not-a-salt","verifier":"not-a-verifier"}' "$API/protected/keys/password")"
RID="$(grep -i '^x-request-id:' <<<"$R" | tr -d '\r' | awk '{print $2}')"
log "[malformed-body] PUT /keys/password -> $(head -1 <<<"$R" | awk '{print $2}') $(cat "$STATE/last_body") x-request-id=$RID"
check "status" "$(head -1 <<<"$R" | awk '{print $2}')" 400
check "body" "$(cat "$STATE/last_body")" "$INVALID"
check "X-Request-Id is a UUID" "$(grep -Ec '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' <<<"$RID")" 1
expect 404 unknown-path a good GET /nope
check "body" "$LAST" "$NOT_FOUND"
expect 400 enc-version-3 a good POST /categories '{"name":"x","color":"#fff","enc_version":3}'
check "body" "$LAST" "$INVALID"
expect 400 verifier-31-bytes a good PUT /keys/verifier "{\"verifier\":\"$(opaque 31)\"}"
check "body" "$LAST" "$INVALID"
expect 400 verifier-extra-field a good PUT /keys/verifier "{\"verifier\":\"$VERIFIER\",\"x\":1}"
check "body" "$LAST" "$INVALID"
expect 400 bundle-has-verifier-field b good POST /keys "$(jq -c '.has_verifier=true' <<<"$BUNDLE")"
check "body" "$LAST" "$INVALID"
expect 400 bundle-version-2 b good POST /keys "$(jq -c '.version=2' <<<"$BUNDLE")"
check "body" "$LAST" "$INVALID"
expect 400 bundle-short-wrapped-key b good POST /keys "$(jq -c '.wrapped_key_password="AAAA"' <<<"$BUNDLE")"
check "body" "$LAST" "$INVALID"
expect 400 bundle-extra-field b good POST /keys "$(jq -c '.vault_key="plain"' <<<"$BUNDLE")"
check "body" "$LAST" "$INVALID"
expect 404 b-has-no-bundle b good GET /keys
check "body" "$LAST" "$NOT_FOUND"
expect 409 version-1-write a good POST /categories "$(jq -cn --arg n "$(printf 'n%.0s' {1..256})" '{name:$n,color:"#fff"}')"
check "body" "$LAST" "$STALE"
check "the rejected write left no row" "$(psql_row "select count(*) from categories where char_length(name) = 256")" 0

log "== delete (A), then the soft delete in the database"
expect 204 delete-record a good DELETE "/records/$REC"
expect 204 delete-item a good DELETE "/items/$ITEM"
expect 204 delete-category a good DELETE "/categories/$CAT"
expect 404 delete-record-again a good DELETE "/records/$REC"
check "body" "$LAST" "$NOT_FOUND"
check "deleted_at set on the record, item and category" \
  "$(psql_row "select (select deleted_at is not null from records where id=$REC) and (select deleted_at is not null from items where id=$ITEM) and (select deleted_at is not null from categories where id=$CAT)")" t
expect 200 list-after-delete a good GET /categories
check "category gone from the list" "$(jq -r --argjson c "$CAT" 'any(.[]; .id==$c)' <<<"$LAST")" false

log "== server.log holds no sent value, and its lines carry a user ID"
check "log lines holding any of the $(wc -l < "$SENT" | tr -d ' ') strings sent" "$(grep -cFf "$SENT" "$EV/server.log" || true)" 0
forbidden="$(grep -c 'verifier missing or wrong' "$EV/server.log" || true)"
check "403 log lines" "$forbidden" 1
check "403 log lines with the user ID" "$(grep 'verifier missing or wrong' "$EV/server.log" | grep -c "$A_ID" || true)" 1

log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
