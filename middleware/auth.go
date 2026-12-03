package middleware

import (
	"net/http"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"vault/openapi"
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

func Auth(frontendOrigins string) gin.HandlerFunc {
	origins := parseOrigins(frontendOrigins)

	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader("Authorization"))
		token = strings.TrimPrefix(token, "Bearer ")

		claims, err := jwt.Verify(c, &jwt.VerifyParams{
			Token:                  token,
			AuthorizedPartyHandler: origins.allows,
		})
		if err != nil {
			log.Err(err).Msg("Unable to verify Clerk JWT.")
			c.AbortWithStatusJSON(http.StatusUnauthorized, openapi.Error{
				Message: err.Error(),
			})
			return
		}

		u, err := user.Get(c, claims.Subject)
		if err != nil {
			log.Err(err).Msg("Unable to get user from Clerk.")
			c.AbortWithStatusJSON(http.StatusUnauthorized, openapi.Error{
				Message: err.Error(),
			})
			return
		}
		if u == nil {
			log.Error().Msg("Clerk user is nil.")
			c.AbortWithStatusJSON(http.StatusUnauthorized, openapi.Error{
				Message: "Clerk user is nil",
			})
			return
		}

		c.Set("user", u)
		c.Next()
	}
}
