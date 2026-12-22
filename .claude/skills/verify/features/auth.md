# Authentication

Every call to a route in `openapi/openapi.yaml` under `/protected` needs a valid Clerk session token that Clerk issued to the Vault frontend. The API must return 401 for a token from another origin, a token with no origin, and a call with no token. `GET /` is the health check, and it needs no token.

## Sub-features

- `auth-good`: A token whose `azp` equals an entry in `FRONTEND_ORIGINS` gets in.
- `auth-none`: A call with no `Authorization` header gets 401.
- `auth-garbage`: A bearer value that is not a JWT gets 401.
- `auth-azp-missing`: A valid token with no `azp` claim gets 401.
- `auth-azp-wrong`: A valid token from another origin gets 401.
- `auth-azp-prefix`: A valid token whose `azp` is only a substring of an allowed origin gets 401.

`journeys/auth.sh` proves every case above on real Clerk tokens. `middleware/auth_test.go` proves the signing key cache, and the `azp`, expiry and signature checks, on tokens it signs with keys it generates, with no Clerk.

## How to get to it (user POV)

- A user signs in on the frontend. Every API call from the frontend then carries the Clerk session token.
- An attacker sends a token to the API that Clerk issued to another site or through the Backend API.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0.

Steps:

- **Run every case.** Run `scripts/journeys/auth.sh`. Each line starts with `ok` or `FAIL`. A failed line shows the expected code and the actual response. The script exits with 0 only when every case matches. It writes `<evidence>/auth.txt`.
- **Run one case.** Run `scripts/api.sh a missing GET /categories`. The output must start with `401`.
- **Send no header.** Run `scripts/api.sh none - GET /categories`. The output must start with `401`.
- **Check the health route.** Run `curl -s localhost:9000/`. The output is `"Vault is up!"`.

## Gotchas

- Every 401 body is `{"message":"unauthorized"}`. It never holds Clerk's error text, so the body does not tell a bad signature from an expired token.
- A token expires after 60 seconds. Get each token through `api.sh` or `token.sh` just before the call. `token.sh` reuses a minted token for 50 seconds. An old copied token gets 401 for the wrong reason.
- The `missing` variant comes from the Clerk Backend API. It is a real token with a valid signature. A 200 for it is a real security hole.
- `middleware/auth.go` splits `FRONTEND_ORIGINS` on commas, trims each entry and skips empty ones, then accepts an `azp` only when it equals one entry exactly. Case and substrings don't match. `TestOriginSetAllows` proves the spaces, the trailing comma, case, prefixes and an empty `azp`.
- Outside dev, `middleware/cors.go` allows the same origin set, so a value auth accepts can't crash CORS at startup. `TestCorsAllowsTheOriginsAuthAllows` proves it. In dev, CORS allows any origin.
- Auth calls Clerk only to fetch its signing keys (`GET /v1/jwks`), and caches them by `kid`. A token with an unknown `kid` fetches the set again, at most once every 5 s. The window runs from the end of the last fetch. Inside it an unknown `kid` gets 401 with no fetch, and one that arrives while a fetch is in flight waits for that fetch, so a token signed with a newly rotated key can get 401 for up to 5 s after the previous fetch. The set is also fetched again once it is an hour old, so a key Clerk removes stops working within the hour. If that refresh fails, the cached keys keep working until a fetch succeeds, and a request with a cached `kid` never waits for a refresh another request has in flight. A caller that hangs up mid-fetch doesn't cancel it, because other requests may be waiting on it. A failed fetch with no usable cached key is a 401. A token with no `kid` gets 401 with no fetch. `TestAuth*` in `middleware/auth_test.go` proves each case. The logged `kid` is cut to 64 characters, which `TestLoggedKidIsCapped` proves.
- Auth takes the user ID from the verified token's `sub` and never looks the user up. A user deleted in Clerk keeps access until their token expires, at most 60 s. A token with no `sub` gets 401, which the `no subject` case of `TestAuthRejectsTokensTheCachedKeyDoesNotAccept` proves.
- To count Clerk calls in a live run, log each request the SDK sends from a scratch `http.RoundTripper` set with `clerk.SetBackend`, and never commit it. On 2026-12-09, `auth.sh` and `smoke.sh` on a fresh `up.sh` made one `GET /v1/jwks` and no user lookup for 44 protected calls.
- `main.go` attaches the auth middleware to the `protected` route group. A route registered outside that group gets no auth check. A `/protected` path that matches no spec route is not in the group either: `curl -s localhost:9000/protected/nope` gets `404 {"message":"not found"}` with no token, not 401.
