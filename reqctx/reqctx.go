// Package reqctx owns the context keys for what the middleware knows about a
// request: the signed-in user's ID, the request ID and the request-scoped logger.
//
// Values live in the request's context.Context under unexported typed keys.
// Gin hands its own *gin.Context to the handlers as their context.Context, and
// that only reads the request context when the engine sets ContextWithFallback.
// setupGin in main.go sets it.
package reqctx

import (
	"context"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

type key int

const (
	userIDKey key = iota
	requestIDKey
	loggerKey
)

// WithUserID stores the signed-in user's Clerk ID, the verified token's subject.
func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func WithLogger(ctx context.Context, l zerolog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, l)
}

// UserID returns the signed-in user's Clerk ID. ok is false when none was stored.
func UserID(ctx context.Context) (id string, ok bool) {
	id, _ = ctx.Value(userIDKey).(string)
	return id, id != ""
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
