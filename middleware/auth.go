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

var errUnknownKey = errors.New("no Clerk signing key for the token's kid")

// keyCache holds Clerk's signing keys by kid. An unknown kid fetches the whole
// set again, at most once per keyRefetchInterval, so a key rotation still works.
type keyCache struct {
	fetch func(context.Context) (*clerk.JSONWebKeySet, error)
	now   func() time.Time

	keys atomic.Pointer[map[string]*clerk.JSONWebKey]

	fetchMu   sync.Mutex
	lastFetch time.Time
}

func (c *keyCache) cached(kid string) *clerk.JSONWebKey {
	if keys := c.keys.Load(); keys != nil {
		return (*keys)[kid]
	}
	return nil
}

func (c *keyCache) key(ctx context.Context, kid string) (*clerk.JSONWebKey, error) {
	if kid == "" {
		return nil, errors.New("token has no kid")
	}
	if k := c.cached(kid); k != nil {
		return k, nil
	}

	c.fetchMu.Lock()
	defer c.fetchMu.Unlock()
	// A fetch that finished while this request waited for the lock may have the key.
	if k := c.cached(kid); k != nil {
		return k, nil
	}
	now := c.now()
	if !c.lastFetch.IsZero() && now.Sub(c.lastFetch) < keyRefetchInterval {
		return nil, errUnknownKey
	}
	c.lastFetch = now

	// Requests queued on fetchMu wait for this fetch, so one caller hanging up must not fail it.
	set, err := c.fetch(context.WithoutCancel(ctx))
	if err != nil {
		return nil, fmt.Errorf("fetch Clerk's signing keys: %w", err)
	}
	keys := make(map[string]*clerk.JSONWebKey, len(set.Keys))
	for _, k := range set.Keys {
		if k != nil {
			keys[k.KeyID] = k
		}
	}
	c.keys.Store(&keys)
	if k := keys[kid]; k != nil {
		return k, nil
	}
	return nil, errUnknownKey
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
			log.Err(err).Str("kid", unverified.KeyID).Msg("Unable to get Clerk's signing key.")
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
