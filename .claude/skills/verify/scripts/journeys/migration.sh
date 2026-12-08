#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/migration.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
opaque() { openssl rand "$1" | openssl base64 -A; }
check() { if [[ "$2" == "$3" ]]; then log "  ok: $1"; else log "  FAIL: $1 (got '$2', want '$3')"; fail=1; fi; }
STALE='{"message":"This version of Vault is out of date. Reload the app."}'

expect() {
  local want="$1" step="$2" r; shift 2
  r="$("$S/api.sh" "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): $2 $3 -> $r"
  check "status $want" "$(code "$r")" "$want"
  LAST="$(body "$r")"
}
expect_stale() {
  local step="$1"; shift
  expect 409 "$step" "$@"; check "stale-client message" "$LAST" "$STALE"
}
db_counts() {
  psql_row "select
    (select count(*) from categories where clerk_user_id='$1' and enc_version=1 and deleted_at is null),
    (select count(*) from items where clerk_user_id='$1' and enc_version=1 and deleted_at is null),
    (select count(*) from records r join items i on i.id=r.item_id where i.clerk_user_id='$1' and r.enc_version=1 and r.deleted_at is null and i.deleted_at is null)" | tr '|' ','
}
status_counts() { jq -r '[.categories, .items, .records] | join(",")' <<<"$LAST"; }
check_status() {
  local step="$1" who="$2" id="$3" want="${4:-}"
  expect 200 "$step" "$who" good GET /migration/status
  local got; got="$(status_counts)"
  check "$who total equals the sum of its parts" "$(jq -r '.total' <<<"$LAST")" "$(jq -r '.categories + .items + .records' <<<"$LAST")"
  check "$who counts equal the database's own version 1 rows" "$got" "$(db_counts "$id")"
  [[ -z "$want" ]] || check "$who counts are $want" "$got" "$want"
}
sum() { awk -F, -v a="$1" -v b="$2" 'BEGIN{split(a,x,",");split(b,y,",");printf "%d,%d,%d", x[1]+y[1], x[2]+y[2], x[3]+y[3]}'; }

read -r A_ID B_ID <<<"$("$S/token.sh" ensure-users | sed 's/[ab]=//g')"
log "user A=$A_ID user B=$B_ID"
psql_row "delete from user_keys where clerk_user_id in ('$A_ID','$B_ID')" >/dev/null

seed() {
  psql_row "insert into $1 ($2) values ($3) returning id" | head -1
}
stale_writes() {
  local who="$1" tag="$2" cat="$3" item="$4" rec="$5"
  expect_stale "$tag-create-category-absent" "$who" good POST /categories '{"name":"blocked","color":"#fff"}'
  expect_stale "$tag-create-category-explicit" "$who" good POST /categories '{"name":"blocked","color":"#fff","enc_version":1}'
  expect_stale "$tag-create-item" "$who" good POST /items "{\"name\":\"blocked\",\"category_id\":$cat}"
  expect_stale "$tag-create-record" "$who" good POST /records "{\"name\":\"blocked\",\"value\":\"blocked-secret\",\"item_id\":$item}"
  expect_stale "$tag-create-record-explicit" "$who" good POST /records "{\"name\":\"blocked\",\"value\":\"blocked-secret\",\"item_id\":$item,\"enc_version\":1}"
  expect_stale "$tag-update-category" "$who" good PUT "/categories/$cat" '{"name":"blocked","color":"#000"}'
  expect_stale "$tag-update-item" "$who" good PUT "/items/$item" "{\"name\":\"blocked\",\"category_id\":$cat}"
  expect_stale "$tag-update-record" "$who" good PUT "/records/$rec" '{"name":"blocked","value":"blocked-secret"}'
}
rows() {
  psql_row "select (select count(*) from categories where clerk_user_id='$1'), (select count(*) from items where clerk_user_id='$1'), (select count(*) from records r join items i on i.id=r.item_id where i.clerk_user_id='$1')"
}

log "== seed version 1 rows with SQL, because the API no longer writes them"
expect 200 base-a a good GET /migration/status; BASE_A="$(status_counts)"
expect 200 base-b b good GET /migration/status; BASE_B="$(status_counts)"
expect 401 status-without-token none - GET /migration/status
CAT1="$(seed categories 'name, color, clerk_user_id, enc_version' "'mig-cat-1', '#fff', '$A_ID', 1")"
CAT2="$(seed categories 'name, color, clerk_user_id, enc_version' "'mig-cat-2', '#fff', '$A_ID', 1")"
ITEM1="$(seed items 'name, clerk_user_id, category_id, enc_version' "'mig-item-1', '$A_ID', $CAT1, 1")"
REC1="$(seed records 'name, value, item_id, enc_version' "'pin', 'mig-secret-1', $ITEM1, 1")"
REC2="$(seed records 'name, value, item_id, enc_version' "'pin2', 'mig-secret-2', $ITEM1, 1")"
BCAT="$(seed categories 'name, color, clerk_user_id, enc_version' "'mig-b-cat', '#fff', '$B_ID', 1")"
BITEM="$(seed items 'name, clerk_user_id, category_id, enc_version' "'mig-b-item', '$B_ID', $BCAT, 1")"
BREC="$(seed records 'name, value, item_id, enc_version' "'pin', 'mig-secret-b', $BITEM, 1")"
check_status a-counts a "$A_ID" "$(sum "$BASE_A" 2,1,2)"
check_status b-counts b "$B_ID" "$(sum "$BASE_B" 1,1,1)"

log "== with no bundle, every version 1 write gets 409, for A and for B"
BEFORE_A="$(rows "$A_ID")"; BEFORE_B="$(rows "$B_ID")"
stale_writes a a-nobundle "$CAT1" "$ITEM1" "$REC1"
stale_writes b b-nobundle "$BCAT" "$BITEM" "$BREC"
check "A's blocked writes left no new rows" "$(rows "$A_ID")" "$BEFORE_A"
check "B's blocked writes left no new rows" "$(rows "$B_ID")" "$BEFORE_B"

log "== after A creates a bundle, A's version 1 writes still get 409"
BUNDLE="$(jq -cn --arg s "$(opaque 16)" --arg p "$(opaque 60)" --arg r "$(opaque 60)" \
  '{version:1,kdf_params:{algorithm:"argon2id",memory_kib:19456,iterations:2,parallelism:1},kdf_salt:$s,wrapped_key_password:$p,wrapped_key_recovery:$r}')"
expect 201 a-creates-bundle a good POST /keys "$BUNDLE"
stale_writes a a-bundle "$CAT1" "$ITEM1" "$REC1"
check "blocked writes left no new rows" "$(rows "$A_ID")" "$BEFORE_A"
check "blocked updates changed nothing" "$(psql_row "select (select name from categories where id=$CAT1) || '|' || (select name from items where id=$ITEM1) || '|' || (select name from records where id=$REC1)")" "mig-cat-1|mig-item-1|pin"
check_status a-counts-unchanged a "$A_ID" "$(sum "$BASE_A" 2,1,2)"
check_status b-counts-unchanged b "$B_ID" "$(sum "$BASE_B" 1,1,1)"

log "== version 1 reads still work for A"
expect 200 a-reads-categories a good GET /categories
expect 200 a-reads-v1-record a good GET "/records?itemId=$ITEM1"
check "v1 record values come back as stored" "$(jq -r '.records | map(.value) | sort | join(",")' <<<"$LAST")" "mig-secret-1,mig-secret-2"

log "== A's version 2 writes pass"
V2_CAT="$(opaque 48)"; V2_ITEM="$(opaque 48)"; V2_REC="$(opaque 40)"; V2_VAL="$(opaque 64)"
expect 201 v2-create-category a good POST /categories "$(jq -cn --arg n "$V2_CAT" '{name:$n,color:"#fff",enc_version:2}')"; V2C="$(jq -r .id <<<"$LAST")"
expect 201 v2-create-item a good POST /items "$(jq -cn --arg n "$V2_ITEM" --argjson c "$V2C" '{name:$n,category_id:$c,enc_version:2}')"; V2I="$(jq -r .id <<<"$LAST")"
expect 201 v2-create-record a good POST /records "$(jq -cn --arg n "$V2_REC" --arg v "$V2_VAL" --argjson i "$V2I" '{name:$n,value:$v,item_id:$i,enc_version:2}')"; V2R="$(jq -r .id <<<"$LAST")"
expect 200 v2-update-category a good PUT "/categories/$V2C" "$(jq -cn --arg n "$(opaque 48)" '{name:$n,color:"#000",enc_version:2}')"
expect 200 v2-update-item a good PUT "/items/$V2I" "$(jq -cn --arg n "$(opaque 48)" --argjson c "$V2C" '{name:$n,category_id:$c,enc_version:2}')"
expect 200 v2-update-record a good PUT "/records/$V2R" "$(jq -cn --arg n "$V2_REC" --arg v "$(opaque 64)" '{name:$n,value:$v,enc_version:2}')"
check_status v2-writes-add-no-v1 a "$A_ID" "$(sum "$BASE_A" 2,1,2)"

log "== each v2 rewrite drops A's count by one"
step() {
  local label="$1" delta="$2"; shift 2
  expect 200 "$label" a good "$@"
  WANT="$(sum "$WANT" "$delta")"
  check_status "after-$label" a "$A_ID" "$WANT"
}
WANT="$(sum "$BASE_A" 2,1,2)"
step rewrite-record-1 0,0,-1 PUT "/records/$REC1" "$(jq -cn --arg n "$(opaque 40)" --arg v "$(opaque 64)" '{name:$n,value:$v,enc_version:2}')"
step rewrite-record-2 0,0,-1 PUT "/records/$REC2" "$(jq -cn --arg n "$(opaque 40)" --arg v "$(opaque 64)" '{name:$n,value:$v,enc_version:2}')"
step rewrite-item 0,-1,0 PUT "/items/$ITEM1" "$(jq -cn --arg n "$(opaque 48)" --argjson c "$CAT1" '{name:$n,category_id:$c,enc_version:2}')"
step rewrite-category-1 -1,0,0 PUT "/categories/$CAT1" "$(jq -cn --arg n "$(opaque 48)" '{name:$n,color:"#000",enc_version:2}')"
expect 204 delete-v1-category a good DELETE "/categories/$CAT2"
WANT="$(sum "$WANT" -1,0,0)"
check_status after-delete-v1-category a "$A_ID" "$WANT"
check "A's rows from this journey are all version 2 or deleted" "$(psql_row "select count(*) from categories where id in ($CAT1,$CAT2) and enc_version=1 and deleted_at is null")" 0
check_status b-counts-untouched b "$B_ID" "$(sum "$BASE_B" 1,1,1)"

log "== server.log holds no sent value"
leaks=0
for v in mig-secret-1 mig-secret-2 mig-secret-b blocked-secret "$V2_VAL"; do grep -qF "$v" "$EV/server.log" && leaks=$((leaks + 1)); done
log "[server.log] values found: $leaks"
check "no value in server.log" "$leaks" 0

psql_row "delete from user_keys where clerk_user_id in ('$A_ID','$B_ID')" >/dev/null
log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
