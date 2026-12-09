package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"vault/config"
)

func preflight(t *testing.T, frontendOrigins, origin string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Cors(config.EnvConfig{Env: "prod", FrontendOrigins: frontendOrigins}))
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodOptions, "/", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Header().Get("Access-Control-Allow-Origin")
}

// FRONTEND_ORIGINS values that auth accepts must not crash CORS at startup,
// and CORS must allow exactly the origins auth allows.
func TestCorsAllowsTheOriginsAuthAllows(t *testing.T) {
	tests := []struct {
		name            string
		frontendOrigins string
		origin          string
		allowed         bool
	}{
		{"space after the comma, first", "https://a.example, https://b.example", "https://a.example", true},
		{"space after the comma, second", "https://a.example, https://b.example", "https://b.example", true},
		{"trailing comma", "https://a.example,", "https://a.example", true},
		{"unlisted origin", "https://a.example, https://b.example", "https://evil.example", false},
		{"prefix of a listed origin", "https://a.example", "https://a.exampl", false},
		{"no origins configured", "", "https://a.example", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := preflight(t, tt.frontendOrigins, tt.origin)
			if allowed := got == tt.origin; allowed != tt.allowed {
				t.Errorf("Access-Control-Allow-Origin = %q, want allowed %v", got, tt.allowed)
			}
			if auth := parseOrigins(tt.frontendOrigins).allows(tt.origin); auth != tt.allowed {
				t.Errorf("auth allows %v, CORS test expects %v", auth, tt.allowed)
			}
		})
	}
}
