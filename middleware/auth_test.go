package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestOriginSetAllows(t *testing.T) {
	tests := []struct {
		name    string
		origins string
		azp     string
		want    bool
	}{
		{"exact match", "http://localhost:5173", "http://localhost:5173", true},
		{"empty azp", "http://localhost:5173", "", false},
		{"prefix of an origin", "http://localhost:5173", "http://localhost", false},
		{"origin is a prefix of azp", "http://localhost:5173", "http://localhost:5173.evil.example", false},
		{"different case", "http://localhost:5173", "HTTP://LOCALHOST:5173", false},
		{"spaces around commas", " http://localhost:5173 , https://vault.example ", "https://vault.example", true},
		{"first of two origins", "http://localhost:5173,https://vault.example", "http://localhost:5173", true},
		{"second of two origins", "http://localhost:5173,https://vault.example", "https://vault.example", true},
		{"two origins joined", "http://localhost:5173,https://vault.example", "http://localhost:5173,https://vault.example", false},
		{"empty azp with trailing comma", "http://localhost:5173,", "", false},
		{"no origins configured", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseOrigins(tt.origins).allows(tt.azp); got != tt.want {
				t.Errorf("parseOrigins(%q).allows(%q) = %v, want %v", tt.origins, tt.azp, got, tt.want)
			}
		})
	}
}

func TestAuthRejectionHidesClerkError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(Auth("http://localhost:5173"))
	router.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"message":"unauthorized"}` {
		t.Errorf("body = %s, want the generic unauthorized message", got)
	}
}
