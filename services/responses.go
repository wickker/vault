package services

import (
	"context"
	"fmt"
	"net/http"

	"vault/openapi"
	"vault/reqctx"
)

type errorResponse struct {
	Body       openapi.Error
	StatusCode int
}

func clientError(status int, message string) errorResponse {
	return errorResponse{Body: openapi.Error{Message: message}, StatusCode: status}
}

func unauthorized() errorResponse { return clientError(http.StatusUnauthorized, "unauthorized") }

func forbidden() errorResponse { return clientError(http.StatusForbidden, "forbidden") }

func notFound() errorResponse { return clientError(http.StatusNotFound, "not found") }

func conflict(message string) errorResponse { return clientError(http.StatusConflict, message) }

func serverError(ctx context.Context) errorResponse {
	message := "internal error"
	if id, ok := reqctx.RequestID(ctx); ok {
		message = fmt.Sprintf("internal error (request ID %s)", id)
	}
	return clientError(http.StatusInternalServerError, message)
}
