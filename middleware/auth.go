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

const keyRefetchInterval = 5 * time.Second

const keyRefreshAge = time.Hour

const maxLoggedKidLen = 64

var errUnknownKey = errors.New("no Clerk signing key for the token's kid")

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

func (c *keyCache) fresh(kid string, now time.Time) *clerk.JSONWebKey {
	set := c.keys.Load()
	if set == nil || now.Sub(set.fetchedAt) >= keyRefreshAge {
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
		if !c.fetchMu.TryLock() {
			return set.keys[kid], nil
		}
	} else {
		c.fetchMu.Lock()
	}
	defer c.fetchMu.Unlock()
	now := c.now()
	if k := c.fresh(kid, now); k != nil {
		return k, nil
	}

	var fetchErr error
	if c.lastFetch.IsZero() || now.Sub(c.lastFetch) >= keyRefetchInterval {
		c.lastFetch = now
		set, err := c.fetch(context.WithoutCancel(ctx))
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
