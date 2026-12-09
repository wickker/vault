package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/gin-gonic/gin"
	ginmiddleware "github.com/oapi-codegen/gin-middleware"

	"vault/config"
	"vault/middleware"
	"vault/reqctx"
)

func TestSetupGinMode(t *testing.T) {
	tests := []struct {
		name    string
		env     string
		ginMode string
		want    string
	}{
		{"non-dev defaults to release", "prod", "", gin.ReleaseMode},
		{"dev stays debug", "dev", "", gin.DebugMode},
		{"GIN_MODE wins over non-dev", "prod", gin.DebugMode, gin.DebugMode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(func() { gin.SetMode(gin.TestMode) })
			t.Setenv(gin.EnvGinMode, tt.ginMode)
			// Gin applies GIN_MODE at init, so start from its default mode.
			gin.SetMode(gin.DebugMode)

			setupGin(config.EnvConfig{Env: tt.env, FrontendOrigins: "http://localhost:5173"})

			if got := gin.Mode(); got != tt.want {
				t.Errorf("gin.Mode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorHandlerKeepsClientMessageAndHidesServerError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		status int
		want   string
	}{
		{http.StatusBadRequest, `{"message":"invalid format for parameter itemId"}`},
		{http.StatusInternalServerError, `{"message":"internal error"}`},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

		errorHandler(c, errors.New("invalid format for parameter itemId"), tt.status)

		if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || got != tt.want {
			t.Errorf("status %d: got %d %s, want %s", tt.status, rec.Code, got, tt.want)
		}
	}
}

func TestValidationErrorHandlerHidesValidatorText(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
		msg    string
	}{
		{"bad body", http.MethodPut, "/protected/keys/password", `{"kdf_salt":"secret-not-base64"}`, http.StatusBadRequest, `{"message":"invalid request"}`},
		{"unknown path", http.MethodGet, "/protected/nope", ``, http.StatusNotFound, `{"message":"not found"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			swagger, err := getSwagger()
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			router.Use(middleware.RequestID())
			router.Use(ginmiddleware.OapiRequestValidatorWithOptions(swagger, &ginmiddleware.Options{ErrorHandler: validationErrorHandler}))
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.want || got != tt.msg {
				t.Errorf("got %d %s, want %d %s", rec.Code, got, tt.want, tt.msg)
			}
			if rec.Header().Get("X-Request-Id") == "" {
				t.Error("missing X-Request-Id header")
			}
		})
	}
}

func TestUnknownRouteReturnsOpenAPIError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := setupGin(config.EnvConfig{Env: "dev", FrontendOrigins: "http://localhost:5173"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/protected/nope", nil))

	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusNotFound || got != `{"message":"not found"}` {
		t.Errorf("got %d %s", rec.Code, got)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("missing X-Request-Id header")
	}
}

// A strict handler receives the *gin.Context as its context.Context. This
// drives that path through the real router setup.
func TestHandlersReadTypedContextValuesThroughGin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	type seen struct {
		userID    string
		userOK    bool
		requestID string
		idOK      bool
		logged    string
	}
	run := func(t *testing.T, router *gin.Engine) (seen, string) {
		var got seen
		var logs strings.Builder
		router.GET("/probe", func(c *gin.Context) {
			handler := func(ctx context.Context) {
				u, ok := reqctx.User(ctx)
				if ok {
					got.userID = u.ID
				}
				got.userOK = ok
				got.requestID, got.idOK = reqctx.RequestID(ctx)
				logger := reqctx.Logger(ctx).Output(&logs)
				logger.Info().Msg("probe")
				got.logged = logs.String()
			}
			handler(c)
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
		return got, rec.Header().Get("X-Request-Id")
	}
	storeUser := func(c *gin.Context) {
		c.Request = c.Request.WithContext(reqctx.WithUser(c.Request.Context(), &clerk.User{ID: "user_a"}))
	}

	t.Run("setupGin engine", func(t *testing.T) {
		router := setupGin(config.EnvConfig{Env: "dev", FrontendOrigins: "http://localhost:5173"})
		router.Use(storeUser)
		got, header := run(t, router)
		if !got.userOK || got.userID != "user_a" {
			t.Errorf("user = %q, %v", got.userID, got.userOK)
		}
		if !got.idOK || got.requestID == "" || got.requestID != header {
			t.Errorf("request ID = %q, header %q", got.requestID, header)
		}
		if !strings.Contains(got.logged, `"request_id":"`+header+`"`) {
			t.Errorf("logger lacks the request ID: %s", got.logged)
		}
	})

	t.Run("engine without ContextWithFallback sees nothing", func(t *testing.T) {
		router := gin.New()
		router.Use(middleware.RequestID(), storeUser)
		got, _ := run(t, router)
		if got.userOK || got.idOK {
			t.Errorf("got user %v, request ID %v, want neither", got.userOK, got.idOK)
		}
	})
}
