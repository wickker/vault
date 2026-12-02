#!/usr/bin/env bash
# Call the running API as a test user, the way the frontend's axios client does
# (base /protected, Authorization: Bearer <Clerk session JWT>, Origin header).
#
#   api.sh <a|b|none> <good|wrong|prefix|missing> METHOD PATH [JSON_BODY]
#
# Prints "<status> <body>" on one line and appends the call to <evidence>/calls.log.
# PATH is the spec path without /protected, e.g. /records?itemId=1
source "$(dirname "$0")/lib.sh"

[[ $# -ge 4 ]] || { sed -n '2,8p' "$0"; exit 1; }
who="$1" variant="$2" method="$3" path="$4" body="${5:-}"

auth=()
if [[ "$who" != none ]]; then
  auth=(-H "Authorization: Bearer $("$(dirname "$0")/token.sh" "$who" "$variant")")
fi
args=(-sS -o "$STATE/last_body" -w '%{http_code}' -X "$method" ${auth[@]+"${auth[@]}"} -H "Origin: $ALLOWED_ORIGIN")
[[ -n "$body" ]] && args+=(-H 'Content-Type: application/json' -d "$body")

status="$(curl "${args[@]}" "$API/protected$path")"
resp="$(tr -d '\n' < "$STATE/last_body")"
printf '%s %s\n' "$status" "$resp"
printf '%s user=%s token=%s %s %s body=%s -> %s %s\n' "$(date +%H:%M:%S)" "$who" "$variant" "$method" "$path" "${body:-}" "$status" "$resp" >> "$(evidence_dir)/calls.log"
