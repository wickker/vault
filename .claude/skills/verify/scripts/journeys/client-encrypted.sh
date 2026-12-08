#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/client-encrypted.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
opaque() { openssl rand "$1" | openssl base64 -A; }
hex() { printf '%s' "$1" | xxd -p | tr -d '\n'; }
check() { if [[ "$2" == "$3" ]]; then log "  ok: $1"; else log "  FAIL: $1 (got '$2', want '$3')"; fail=1; fi; }

expect() {
  local want="$1" step="$2" r; shift 2
  r="$("$S/api.sh" "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): $2 $3 -> $r"
  check "status $want" "$(code "$r")" "$want"
  LAST="$(body "$r")"
}
stored() { psql_row "select enc_version || '|' || encode(convert_to($2,'UTF8'),'hex') from $1 where id=$3"; }
check_stored() {
  local step="$1" table="$2" column="$3" id="$4" version="$5" sent="$6" got
  got="$(stored "$table" "$column" "$id")"
  log "[$step] db $table.$column id=$id (enc_version|hex): $got"
  check "$table.$column holds the sent bytes with enc_version $version" "$got" "$version|$(hex "$sent")"
}

CAT_NAME="$(opaque 48)"; ITEM_NAME="$(opaque 300)"; REC_NAME="$(opaque 40)"; REC_VALUE="$(opaque 64)"
log "sent opaque strings: category name ${#CAT_NAME} chars, item name ${#ITEM_NAME} chars, record name ${#REC_NAME} chars, record value ${#REC_VALUE} chars"

log "== version 2 rows store and return names and values as sent"
expect 201 create-category a good POST /categories "$(jq -cn --arg n "$CAT_NAME" '{name:$n,color:"#fff",enc_version:2}')"
CAT="$(jq -r .id <<<"$LAST")"; check "201 body name and enc_version" "$(jq -r '.name, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$CAT_NAME|2"
check_stored category-row categories name "$CAT" 2 "$CAT_NAME"

expect 201 create-item a good POST /items "$(jq -cn --arg n "$ITEM_NAME" --argjson c "$CAT" '{name:$n,category_id:$c,enc_version:2}')"
ITEM="$(jq -r .id <<<"$LAST")"; check "201 body name and enc_version" "$(jq -r '.name, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$ITEM_NAME|2"
check_stored item-row items name "$ITEM" 2 "$ITEM_NAME"

expect 201 create-record a good POST /records "$(jq -cn --arg n "$REC_NAME" --arg v "$REC_VALUE" --argjson i "$ITEM" '{name:$n,value:$v,item_id:$i,enc_version:2}')"
REC="$(jq -r .id <<<"$LAST")"; check "201 body value and enc_version" "$(jq -r '.value, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$REC_VALUE|2"
check_stored record-name records name "$REC" 2 "$REC_NAME"
check_stored record-value records value "$REC" 2 "$REC_VALUE"

expect 200 read-records a good GET "/records?itemId=$ITEM"
check "item name and enc_version" "$(jq -r '.name, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$ITEM_NAME|2"
check "record name, value and enc_version" "$(jq -r '.records[0] | .name, .value, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$REC_NAME|$REC_VALUE|2"
expect 200 read-categories a good GET /categories
check "category read back" "$(jq -r --argjson c "$CAT" '.[] | select(.id==$c) | .name, .enc_version' <<<"$LAST" | paste -sd'|' -)" "$CAT_NAME|2"

log "== a version 1 item holds a version 1 and a version 2 record, and reads return them as stored"
read -r A_ID _ <<<"$("$S/token.sh" ensure-users | sed 's/[ab]=//g')"
V1_ITEM="$(psql_row "insert into items (name, clerk_user_id, category_id, enc_version) values ('plain-item-verify', '$A_ID', $CAT, 1) returning id" | head -1)"
V1_REC="$(psql_row "insert into records (name, value, item_id, enc_version) values ('password', 'legacy-stored-verify', $V1_ITEM, 1) returning id" | head -1)"
expect 201 create-v2-record a good POST /records "$(jq -cn --arg v "$REC_VALUE" --argjson i "$V1_ITEM" '{name:"opaque",value:$v,item_id:$i,enc_version:2}')"
expect 200 read-mixed a good GET "/records?itemId=$V1_ITEM"
check "mixed read" "$(jq -r '.enc_version, (.records | map("\(.name)=\(.value)@\(.enc_version)") | join(","))' <<<"$LAST" | paste -sd'|' -)" "1|opaque=$REC_VALUE@2,password=legacy-stored-verify@1"

log "== a PUT with enc_version 2 moves a version 1 record to version 2"
NEW_VALUE="$(opaque 64)"
expect 200 migrate-record a good PUT "/records/$V1_REC" "$(jq -cn --arg v "$NEW_VALUE" '{name:"password",value:$v,enc_version:2}')"
check_stored migrated-value records value "$V1_REC" 2 "$NEW_VALUE"

log "== search_phrase filters version 1 names only, version 2 rows always pass"
psql_row "insert into items (name, clerk_user_id, category_id, enc_version) values ('other-verify', '$A_ID', $CAT, 1)" >/dev/null
expect 200 search a good GET "/items?search_phrase=plain&order_by=name_asc&category_id=$CAT"
check "search returns the matching v1 item and the v2 item" "$(jq -r 'map(.id) | sort | join(",")' <<<"$LAST")" "$(printf '%s\n' "$ITEM" "$V1_ITEM" | sort -n | paste -sd, -)"

log "== shape and length checks"
expect 400 enc-version-3 a good POST /categories '{"name":"x","color":"#fff","enc_version":3}'
expect 409 v1-name-over-255 a good POST /categories "$(jq -cn --arg n "$(printf 'n%.0s' {1..256})" '{name:$n,color:"#fff"}')"
check "the 409 carries the stale-client message" "$LAST" '{"message":"This version of Vault is out of date. Reload the app."}'
check "the rejected name left no row" "$(psql_row "select count(*) from categories where char_length(name) = 256")" 0

log "== user B cannot read A's version 2 record"
expect 404 b-reads b good GET "/records?itemId=$ITEM"

log "== server.log holds no sent value"
leaks=0
for v in "$REC_VALUE" "$NEW_VALUE" legacy-stored-verify; do grep -qF "$v" "$EV/server.log" && leaks=$((leaks + 1)); done
log "[server.log] values found: $leaks"
check "no value in server.log" "$leaks" 0

log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
