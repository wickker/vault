package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwks"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"vault/openapi"
	"vault/reqctx"
)

type originSet map[string]struct{}

func parseOrigins(frontendOrigins string) originSet {
	origins := originSet{}
	for _, o := range strings.Split(frontendOrigins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins[o] = struct{}{}
		}
	}
	return origins
}

func (s originSet) allows(azp string) bool {
	_, ok := s[azp]
	return ok
}

// keyRefetchInterval is the least time between two fetches of Clerk's key
// set, so tokens with made-up kids can't make every request call Clerk.
const keyRefetchInterval = 5 * time.Second

// keyMaxAge is how long a fetched key set is trusted without fetching it again,
// so a key Clerk removes stops working within the hour even if no token with a
// new kid arrives. Clerk's own HTTP middleware caches keys for the same hour.
const keyMaxAge = time.Hour

// maxLoggedKidLen caps the kid in log lines; the token header is client input.
const maxLoggedKidLen = 64

var errUnknownKey = errors.New("no Clerk signing key for the token's kid")

// keyCache holds Clerk's signing keys by kid. An unknown kid, or a set older
// than keyMaxAge, fetches the whole set again, at most once per
// keyRefetchInterval, so a key rotation still works. If that fetch fails, a
// stale set keeps serving until a fetch succeeds.
type keyCache struct {
	fetch func(context.Context) (*clerk.JSONWebKeySet, error)
	now   func() time.Time

	keys atomic.Pointer[keySet]

	fetchMu   sync.Mutex
	lastFetch time.Time
}

type keySet struct {
	keys      map[string]*clerk.JSONWebKey
	fetchedAt time.Time
}

// fresh returns the key for kid from a set younger than keyMaxAge.
func (c *keyCache) fresh(kid string, now time.Time) *clerk.JSONWebKey {
	set := c.keys.Load()
	if set == nil || now.Sub(set.fetchedAt) >= keyMaxAge {
		return nil
	}
	return set.keys[kid]
}

func (c *keyCache) key(ctx context.Context, kid string) (*clerk.JSONWebKey, error) {
	if kid == "" {
		return nil, errors.New("token has no kid")
	}
	if k := c.fresh(kid, c.now()); k != nil {
		return k, nil
	}

	if set := c.keys.Load(); set != nil && set.keys[kid] != nil {
		// Stale but known: don't queue behind a refresh already in flight,
		// or a hanging Clerk would let one request through per fetch timeout.
		if !c.fetchMu.TryLock() {
			return set.keys[kid], nil
		}
	} else {
		c.fetchMu.Lock()
	}
	defer c.fetchMu.Unlock()
	now := c.now()
	// A fetch that finished while this request waited for the lock may have the key.
	if k := c.fresh(kid, now); k != nil {
		return k, nil
	}

	var fetchErr error
	if c.lastFetch.IsZero() || now.Sub(c.lastFetch) >= keyRefetchInterval {
		c.lastFetch = now
		// Requests queued on fetchMu wait for this fetch, so one caller hanging up must not fail it.
		set, err := c.fetch(context.WithoutCancel(ctx))
		// Start the window when the fetch ends too: otherwise, after a fetch that
		// hangs to the timeout, every queued request would start another one.
		c.lastFetch = c.now()
		if err != nil {
			fetchErr = fmt.Errorf("fetch Clerk's signing keys: %w", err)
		} else {
			keys := make(map[string]*clerk.JSONWebKey, len(set.Keys))
			for _, k := range set.Keys {
				if k != nil {
					keys[k.KeyID] = k
				}
			}
			c.keys.Store(&keySet{keys: keys, fetchedAt: now})
		}
	}

	// Either a fresh set, or a stale one that could not be refreshed yet.
	if set := c.keys.Load(); set != nil {
		if k := set.keys[kid]; k != nil {
			return k, nil
		}
	}
	if fetchErr != nil {
		return nil, fetchErr
	}
	return nil, errUnknownKey
}

func loggedKid(kid string) string {
	if len(kid) > maxLoggedKidLen {
		return kid[:maxLoggedKidLen] + "..."
	}
	return kid
}

// Auth verifies the Clerk session JWT against Clerk's cached signing keys and
// stores the user ID from its subject. A cached key means no call to Clerk.
func Auth(frontendOrigins string) gin.HandlerFunc {
	return authWithKeys(frontendOrigins, &keyCache{
		fetch: func(ctx context.Context) (*clerk.JSONWebKeySet, error) {
			return jwks.Get(ctx, &jwks.GetParams{})
		},
		now: time.Now,
	})
}

func authWithKeys(frontendOrigins string, keys *keyCache) gin.HandlerFunc {
	origins := parseOrigins(frontendOrigins)

	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("Authorization"))
		token = strings.TrimPrefix(token, "Bearer ")

		unverified, err := jwt.Decode(c, &jwt.DecodeParams{Token: token})
		if err != nil {
			log.Err(err).Msg("Unable to verify Clerk JWT.")
			abortUnauthorized(c)
			return
		}
		key, err := keys.key(c, unverified.KeyID)
		if err != nil {
			log.Err(err).Str("kid", loggedKid(unverified.KeyID)).Msg("Unable to get Clerk's signing key.")
			abortUnauthorized(c)
			return
		}

		claims, err := jwt.Verify(c, &jwt.VerifyParams{
			Token:                  token,
			JWK:                    key,
			AuthorizedPartyHandler: origins.allows,
		})
		if err != nil {
			log.Err(err).Msg("Unable to verify Clerk JWT.")
			abortUnauthorized(c)
			return
		}
		if claims.Subject == "" {
			log.Error().Msg("Clerk JWT has no subject.")
			abortUnauthorized(c)
			return
		}

		c.Request = c.Request.WithContext(reqctx.WithUserID(c.Request.Context(), claims.Subject))
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, openapi.Error{Message: "unauthorized"})
}
