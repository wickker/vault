#!/usr/bin/env bash
# Print a fresh Clerk session JWT for a test user, the way the frontend would get one.
#
#   token.sh ensure-users              create/lookup the two test users, print their ids
#   token.sh <a|b> <variant>           print a JWT; a minted one is cached under .verify/state/clerk/
#                                      and reused for 50s (Clerk session JWTs last 60s)
#
# variants:
#   good     azp = http://localhost:5173 (the allowed FRONTEND_ORIGINS)   via Frontend API ticket sign-in
#   wrong    azp = https://evil.example                                    via Frontend API ticket sign-in
#   prefix   azp = http://localhost (a substring of the allowed origin)    via Frontend API ticket sign-in
#   missing  no azp claim at all                                           via Backend API session
source "$(dirname "$0")/lib.sh"

SK="$(clerk_secret)"
mkdir -p "$STATE/clerk"

email_for() { echo "vault-verify-$1+clerk_test@example.com"; }

bapi() {
  local method="$1" path="$2" json="${3:-}"
  curl -sS -X "$method" -H "Authorization: Bearer $SK" -H 'Content-Type: application/json' "$CLERK_API$path" ${json:+-d "$json"}
}

user_id() {
  local u="$1" f="$STATE/clerk/user-$1"
  [[ -s "$f" ]] && { cat "$f"; return; }
  local email id; email="$(email_for "$u")"
  id="$(bapi GET "/users?email_address=$(jq -rn --arg e "$email" '$e|@uri')" | jq -r '.[0].id // empty')"
  if [[ -z "$id" ]]; then
    local up; up="$(echo "$u" | tr a-z A-Z)"
    id="$(bapi POST /users "{\"email_address\":[\"$email\"],\"first_name\":\"Verify\",\"last_name\":\"$up\",\"skip_password_requirement\":true}" | jq -r '.id // empty')"
  fi
  [[ -n "$id" ]] || { echo "could not find or create Clerk user $email" >&2; exit 1; }
  echo "$id" > "$f"; echo "$id"
}

fapi_url() {
  local f="$STATE/clerk/fapi"
  [[ -s "$f" ]] || bapi GET /domains | jq -r '.data[] | select(.is_satellite|not) | .frontend_api_url' | head -1 > "$f"
  cat "$f"
}

origin_for() {
  case "$1" in
    good) echo "$ALLOWED_ORIGIN" ;;
    wrong) echo "https://evil.example" ;;
    prefix) echo "http://localhost" ;;
    *) echo "unknown variant $1" >&2; exit 1 ;;
  esac
}

fapi_token() {
  local u="$1" v="$2" origin fapi cache uid
  origin="$(origin_for "$v")"; fapi="$(fapi_url)"; cache="$STATE/clerk/fapi-$u-$v"
  if [[ -s "$cache" ]]; then
    local db sid jwt; read -r db sid < "$cache"
    jwt="$(curl -sS -X POST "$fapi/v1/client/sessions/$sid/tokens?__clerk_db_jwt=$db" -H "Origin: $origin" | jq -r '.jwt // empty')"
    [[ -n "$jwt" ]] && { echo "$jwt"; return; }
  fi
  uid="$(user_id "$u")"
  local ticket db r sid jwt
  ticket="$(bapi POST /sign_in_tokens "{\"user_id\":\"$uid\",\"expires_in_seconds\":300}" | jq -r .token)"
  db="$(curl -sS -X POST "$fapi/v1/dev_browser" | jq -r .token)"
  r="$(curl -sS -X POST "$fapi/v1/client/sign_ins?__clerk_db_jwt=$db" -H "Origin: $origin" \
        --data-urlencode strategy=ticket --data-urlencode "ticket=$ticket")"
  sid="$(echo "$r" | jq -r '.response.created_session_id // empty')"
  [[ -n "$sid" ]] || { echo "ticket sign-in failed: $(echo "$r" | jq -c '.errors')" >&2; exit 1; }
  jwt="$(echo "$r" | jq -r --arg s "$sid" '.client.sessions[] | select(.id==$s) | .last_active_token.jwt // empty')"
  [[ -n "$jwt" ]] || { echo "ticket sign-in returned no token for session $sid" >&2; exit 1; }
  echo "$db $sid" > "$cache"; echo "$jwt"
}

bapi_token() {
  local u="$1" cache="$STATE/clerk/bapi-$1" sid jwt
  if [[ -s "$cache" ]]; then
    sid="$(cat "$cache")"; jwt="$(bapi POST "/sessions/$sid/tokens" '{}' | jq -r '.jwt // empty')"
    [[ -n "$jwt" ]] && { echo "$jwt"; return; }
  fi
  sid="$(bapi POST /sessions "{\"user_id\":\"$(user_id "$u")\"}" | jq -r '.id // empty')"
  [[ -n "$sid" ]] || { echo "backend session create failed" >&2; exit 1; }
  echo "$sid" > "$cache"
  bapi POST "/sessions/$sid/tokens" '{}' | jq -r .jwt
}

JWT_TTL=50

# Reuse a user+variant's JWT for JWT_TTL seconds; mint a new one after that.
cached_token() {
  local u="$1" v="$2" cache="$STATE/clerk/jwt-$1-$2" minted jwt now
  now="$(date +%s)"
  if [[ -s "$cache" ]]; then
    read -r minted jwt < "$cache"
    if [[ -n "$jwt" ]] && (( now - minted < JWT_TTL )); then echo "$jwt"; return; fi
  fi
  case "$v" in
    missing) jwt="$(bapi_token "$u")" ;;
    *) jwt="$(fapi_token "$u" "$v")" ;;
  esac
  [[ -n "$jwt" && "$jwt" != null ]] || exit 1
  echo "$now $jwt" > "$cache.tmp" && mv "$cache.tmp" "$cache"
  echo "$jwt"
}

case "${1:-}" in
  ensure-users) echo "a=$(user_id a) b=$(user_id b)" ;;
  a|b)
    case "${2:-good}" in
      good|wrong|prefix|missing) cached_token "$1" "${2:-good}" ;;
      *) echo "variant must be good|wrong|prefix|missing" >&2; exit 1 ;;
    esac ;;
  *) sed -n '2,11p' "$0"; exit 1 ;;
esac
