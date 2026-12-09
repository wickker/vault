// Package reqctx owns the context keys for what the middleware knows about a
// request: the signed-in user, the request ID and the request-scoped logger.
//
// Values live in the request's context.Context under unexported typed keys.
// Gin hands its own *gin.Context to the handlers as their context.Context, and
// that only reads the request context when the engine sets ContextWithFallback.
// setupGin in main.go sets it.
package reqctx

import (
	"context"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type key int

const (
	userKey key = iota
	requestIDKey
	loggerKey
)

func WithUser(ctx context.Context, u *clerk.User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func WithLogger(ctx context.Context, l zerolog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, l)
}

// User returns the signed-in user. ok is false when no user was stored.
func User(ctx context.Context) (u *clerk.User, ok bool) {
	u, ok = ctx.Value(userKey).(*clerk.User)
	return u, ok && u != nil
}

// RequestID returns the request ID. ok is false when none was stored.
func RequestID(ctx context.Context) (id string, ok bool) {
	id, ok = ctx.Value(requestIDKey).(string)
	return id, ok
}

// Logger returns the request-scoped logger, or the global logger when none was stored.
func Logger(ctx context.Context) zerolog.Logger {
	if l, ok := ctx.Value(loggerKey).(zerolog.Logger); ok {
		return l
	}
	return log.Logger
}
