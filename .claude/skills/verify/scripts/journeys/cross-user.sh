#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"
S="$(dirname "$0")/.."
EV="$(evidence_dir)"; OUT="$EV/cross-user.txt"; : > "$OUT"
fail=0
log() { echo "$*" | tee -a "$OUT"; }
call() { "$S/api.sh" "$@"; }
code() { cut -d' ' -f1 <<<"$1"; }
body() { cut -d' ' -f2- <<<"$1"; }

expect_2xx() {
  local step="$1" r; shift
  r="$(call "$@")"; log "[$step] $(tr a-z A-Z <<<"$1"): ${*:2} -> $r"
  [[ "$(code "$r")" == 2* ]] || { log "  SETUP FAIL: expected 2xx"; exit 1; }
  LAST="$(body "$r")"
}
expect_reject() {
  local attack="$1" r; shift
  r="$(call "$@")"; log "[$attack] B: ${*:2} -> $r"
  if [[ "$r" == '404 {"message":"not found"}' ]]; then log "  ok: rejected with 404"; else log "  FAIL: B got $(code "$r"), want 404 not found"; fail=1; fi
}

log "== setup as user A"
expect_2xx setup a good POST /categories '{"name":"verify-cat","color":"#ff0000","enc_version":2}';  CAT=$(jq -r .id <<<"$LAST")
expect_2xx setup a good POST /items "{\"name\":\"verify-item\",\"category_id\":$CAT,\"enc_version\":2}"; ITEM=$(jq -r .id <<<"$LAST")
expect_2xx setup a good POST /records "{\"name\":\"pin\",\"value\":\"s3cret-A\",\"item_id\":$ITEM,\"enc_version\":2}"; REC=$(jq -r .id <<<"$LAST")
log "A owns category=$CAT item=$ITEM record=$REC"

log "== setup as user B"
expect_2xx setup b good POST /categories '{"name":"b-cat","color":"#00ff00","enc_version":2}';  BCAT=$(jq -r .id <<<"$LAST")
expect_2xx setup b good POST /items "{\"name\":\"b-item\",\"category_id\":$BCAT,\"enc_version\":2}"; BITEM=$(jq -r .id <<<"$LAST")
log "B owns category=$BCAT item=$BITEM"

log "== user B goes after A's ids"
expect_reject read-records     b good GET    "/records?itemId=$ITEM"
expect_reject add-record       b good POST   /records "{\"name\":\"x\",\"value\":\"x\",\"item_id\":$ITEM,\"enc_version\":2}"
expect_reject update-record    b good PUT    "/records/$REC" '{"name":"pwned","value":"pwned","enc_version":2}'
expect_reject delete-record    b good DELETE "/records/$REC"
expect_reject update-item      b good PUT    "/items/$ITEM" "{\"name\":\"pwned\",\"category_id\":$CAT,\"enc_version\":2}"
expect_reject delete-item      b good DELETE "/items/$ITEM"
expect_reject create-item-in-a-category b good POST /items "{\"name\":\"pwned\",\"category_id\":$CAT,\"enc_version\":2}"
expect_reject move-item-to-a-category   b good PUT  "/items/$BITEM" "{\"name\":\"pwned\",\"category_id\":$CAT,\"enc_version\":2}"
expect_reject update-category  b good PUT    "/categories/$CAT" '{"name":"pwned","color":"#000","enc_version":2}'
expect_reject delete-category  b good DELETE "/categories/$CAT"

log "== B's own listings must not include A's data"
r="$(call b good GET '/items?order_by=name_asc')"; log "[list-items] B: -> $r"
jq -e --argjson i "$ITEM" 'any(.[]?; .id==$i)' <<<"$(body "$r")" >/dev/null && { log "  FAIL: A's item visible to B"; fail=1; } || log "  ok: not visible"
r="$(call b good GET /categories)"; log "[list-categories] B: -> $r"
jq -e --argjson c "$CAT" 'any(.[]?; .id==$c)' <<<"$(body "$r")" >/dev/null && { log "  FAIL: A's category visible to B"; fail=1; } || log "  ok: not visible"

log "== A's data afterwards (side effect check)"
r="$(call a good GET "/records?itemId=$ITEM")"; log "[after] A: GET /records?itemId=$ITEM -> $r"
if jq -e --argjson id "$REC" '.records | any(.id==$id and .name=="pin" and .value=="s3cret-A")' <<<"$(body "$r")" >/dev/null; then
  log "  ok: A's record intact"
else log "  FAIL: A's record changed or gone"; fail=1; fi
row="$(docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "select name, deleted_at is null, value = 's3cret-A' from records where id=$REC")"
log "[after] db row records.id=$REC (name|not_deleted|stored_value_equals_sent): $row"
[[ "$row" == "pin|t|t" ]] || { log "  FAIL: db row unexpected"; fail=1; }
row="$(docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "select string_agg(id || ':' || name, ',' order by id) from items where category_id=$CAT")"
log "[after] db items in A's category $CAT (id:name): $row"
[[ "$row" == "$ITEM:verify-item" ]] || { log "  FAIL: A's category holds an item it should not"; fail=1; }
row="$(docker exec "$PG_CONTAINER" psql -U vault -d vault -tAc "select name, category_id from items where id=$BITEM")"
log "[after] db row items.id=$BITEM (name|category_id): $row"
[[ "$row" == "b-item|$BCAT" ]] || { log "  FAIL: B's item changed"; fail=1; }

log "== result: $([[ $fail == 0 ]] && echo PASS || echo FAIL)"
exit $fail
