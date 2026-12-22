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

func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func WithLogger(ctx context.Context, l zerolog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, l)
}

func UserID(ctx context.Context) (id string, ok bool) {
	id, _ = ctx.Value(userIDKey).(string)
	return id, id != ""
}

func RequestID(ctx context.Context) (id string, ok bool) {
	id, ok = ctx.Value(requestIDKey).(string)
	return id, ok
}

func Logger(ctx context.Context) zerolog.Logger {
	if l, ok := ctx.Value(loggerKey).(zerolog.Logger); ok {
		return l
	}
	return log.Logger
}
