package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// isCanonicalUUID accepts only the hyphenated 36-character form, so a client
// cannot put free text into the logs through the request ID.
func isCanonicalUUID(s string) bool {
	u, err := uuid.Parse(s)
	return err == nil && len(s) == 36 && strings.EqualFold(u.String(), s)
}

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/" {
			return
		}
		requestId := c.GetHeader("X-Request-Id")
		if !isCanonicalUUID(requestId) {
			requestId = uuid.Must(uuid.NewV7()).String()
		}
		c.Set("requestId", requestId)
		c.Header("X-Request-Id", requestId)

		logger := log.With().Str("request_id", requestId).Str("path", c.Request.URL.Path).Logger()
		c.Set("logger", logger)

		c.Next()
	}
}
