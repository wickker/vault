package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"vault/config"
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
