package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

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
