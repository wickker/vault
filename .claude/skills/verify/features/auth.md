# Authentication

Every `/protected` call needs a valid Clerk session token that Clerk issued to the Vault frontend. The API must return 401 for a token from another origin, a token with no origin, and a call with no token. `GET /` is the health check, and it needs no token.

## Sub-features

- `auth-good`: A token whose `azp` equals an entry in `FRONTEND_ORIGINS` gets in.
- `auth-none`: A call with no `Authorization` header gets 401.
- `auth-garbage`: A bearer value that is not a JWT gets 401.
- `auth-azp-missing`: A valid token with no `azp` claim gets 401.
- `auth-azp-wrong`: A valid token from another origin gets 401.
- `auth-azp-prefix`: A valid token whose `azp` is only a substring of an allowed origin gets 401.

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

- A token expires after 60 seconds. Get each token through `api.sh` or `token.sh` just before the call. An old copied token gets 401 for the wrong reason.
- The `missing` variant comes from the Clerk Backend API. It is a real token with a valid signature. A 200 for it is a real security hole.
- At commit 7eed43b, `auth-azp-missing` and `auth-azp-prefix` return 200. The cause is a substring match on `azp` in `middleware/auth.go`, not a problem in the scripts.
- The auth middleware runs only on paths that contain `protected`. If routes move, check that the middleware still covers the new paths.
