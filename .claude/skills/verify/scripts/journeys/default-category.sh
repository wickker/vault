#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/default-category.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }
psql_row() { docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "$1"; }
apply_migration() { docker exec -i "$PG_CONTAINER" psql -U vault -d vault -v ON_ERROR_STOP=1 -q < "$REPO/db/schemas/v5.sql"; }
check() { if [[ "$2" == "$3" ]]; then log "  ok: $1"; else log "  FAIL: $1 (got '$2', want '$3')"; fail=1; fi; }
expect() {
  local want="$1" step="$2" r; shift 2
  r="$("$S/api.sh" "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): $2 $3 -> $r"
  check "status $want" "$(code "$r")" "$want"
  LAST="$(body "$r")"
}
OWNER_COUNT="select count(*) as items, count(distinct i.clerk_user_id) as users from items i join categories c on c.id = i.category_id where i.deleted_at is null and c.clerk_user_id <> i.clerk_user_id"
fingerprint() {
  psql_row "select md5(coalesce(string_agg(c::text, '|' order by c.id), '')) from categories c" \
    | tr -d '\n'; psql_row "select md5(coalesce(string_agg(i::text, '|' order by i.id), '')) from items i"
}

read -r A_ID B_ID <<<"$("$S/token.sh" ensure-users | sed 's/[ab]=//g')"
log "user A=$A_ID user B=$B_ID"
psql_row "delete from user_keys where clerk_user_id in ('$A_ID','$B_ID')" >/dev/null

log "== seed: B has items that point at A's category, as row 1 did before ownership checks"
expect 201 a-category a good POST /categories '{"name":"dc-a-cat","color":"#584566","enc_version":2}'; A_CAT="$(jq -r .id <<<"$LAST")"
expect 201 a-item a good POST /items "{\"name\":\"dc-a-item\",\"category_id\":$A_CAT,\"enc_version\":2}"; A_ITEM="$(jq -r .id <<<"$LAST")"
expect 201 b-category b good POST /categories '{"name":"dc-b-own-cat","color":"#BF5268","enc_version":2}'; B_CAT="$(jq -r .id <<<"$LAST")"
expect 201 b-item-stray-1 b good POST /items "{\"name\":\"dc-b-stray-1\",\"category_id\":$B_CAT,\"enc_version\":2}"; B_S1="$(jq -r .id <<<"$LAST")"
expect 201 b-item-stray-2 b good POST /items "{\"name\":\"dc-b-stray-2\",\"category_id\":$B_CAT,\"enc_version\":2}"; B_S2="$(jq -r .id <<<"$LAST")"
expect 201 b-item-deleted b good POST /items "{\"name\":\"dc-b-deleted\",\"category_id\":$B_CAT,\"enc_version\":2}"; B_DEL="$(jq -r .id <<<"$LAST")"
expect 201 b-item-own b good POST /items "{\"name\":\"dc-b-own\",\"category_id\":$B_CAT,\"enc_version\":2}"; B_OWN="$(jq -r .id <<<"$LAST")"
expect 204 b-delete-item b good DELETE "/items/$B_DEL"
psql_row "update items set category_id=$A_CAT where id in ($B_S1,$B_S2,$B_DEL)" >/dev/null
log "[psql] B's items $B_S1, $B_S2 and the soft-deleted $B_DEL now point at A's category $A_CAT"
expect 404 b-reads-stray-category b good PUT "/items/$B_S1" "{\"name\":\"dc-b-stray-1\",\"category_id\":$A_CAT,\"enc_version\":2}"

log "== the owner's read-only count, before"
BEFORE_COUNT="$(psql_row "$OWNER_COUNT")"; log "[count] items|users = $BEFORE_COUNT"
check "count sees B's two live stray items and one user" "$BEFORE_COUNT" "2|1"
A_CAT_ROW="$(psql_row "select c::text from categories c where id=$A_CAT")"
A_ITEM_ROW="$(psql_row "select i::text from items i where id=$A_ITEM")"
B_OWN_ROW="$(psql_row "select i::text from items i where id=$B_OWN")"
B_DEL_CAT="$(psql_row "select category_id from items where id=$B_DEL")"
B_DEFAULTS_BEFORE="$(psql_row "select count(*) from categories where clerk_user_id='$B_ID' and name='Default'")"

log "== first run of db/schemas/v5.sql"
apply_migration
B_DEF="$(psql_row "select id from categories where clerk_user_id='$B_ID' and name='Default' and deleted_at is null")"
log "[db] B's Default is category $B_DEF: $(psql_row "select id,name,color,enc_version,clerk_user_id from categories where id='${B_DEF:-0}'")"
check "B has exactly one Default and had none" "$(psql_row "select count(*) from categories where clerk_user_id='$B_ID' and name='Default'")/$B_DEFAULTS_BEFORE" "1/0"
check "the Default is version 1, owned by B, with the frontend's yellow" "$(psql_row "select enc_version||'|'||color||'|'||clerk_user_id from categories where id='${B_DEF:-0}'")" "1|#F4C578|$B_ID"
check "B's stray item 1 points at B's Default" "$(psql_row "select category_id from items where id=$B_S1")" "$B_DEF"
check "B's stray item 2 points at B's Default" "$(psql_row "select category_id from items where id=$B_S2")" "$B_DEF"
check "A's category row is unchanged" "$(psql_row "select c::text from categories c where id=$A_CAT")" "$A_CAT_ROW"
check "A's item row is unchanged" "$(psql_row "select i::text from items i where id=$A_ITEM")" "$A_ITEM_ROW"
check "B's item in B's own category is unchanged" "$(psql_row "select i::text from items i where id=$B_OWN")" "$B_OWN_ROW"
check "B's soft-deleted item is untouched" "$(psql_row "select category_id from items where id=$B_DEL")" "$B_DEL_CAT"
check "A got no Default" "$(psql_row "select count(*) from categories where clerk_user_id='$A_ID' and name='Default'")" 0
check "the owner's count is now 0|0" "$(psql_row "$OWNER_COUNT")" "0|0"

log "== the API agrees, as each user"
expect 200 b-items b good GET '/items?order_by=name_asc'
check "B's stray items report B's Default as their category" "$(jq -r "[.[] | select(.name|startswith(\"dc-b-stray\")) | .category_id] | unique | join(\",\")" <<<"$LAST")" "$B_DEF"
expect 200 b-categories b good GET /categories
check "B lists its Default" "$(jq -r '[.[] | select(.name=="Default")] | length' <<<"$LAST")" 1
expect 200 a-categories a good GET /categories
check "A does not list a Default" "$(jq -r '[.[] | select(.name=="Default")] | length' <<<"$LAST")" 0
expect 201 b-saves-to-default b good POST /items "{\"name\":\"dc-b-after\",\"category_id\":$B_DEF,\"enc_version\":2}"

log "== second run changes nothing"
FP1="$(fingerprint)"; apply_migration; FP2="$(fingerprint)"
check "categories and items hash the same after a second run" "$FP2" "$FP1"
check "B still has exactly one Default" "$(psql_row "select count(*) from categories where clerk_user_id='$B_ID' and name='Default'")" 1

psql_row "delete from user_keys where clerk_user_id in ('$A_ID','$B_ID')" >/dev/null
log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
