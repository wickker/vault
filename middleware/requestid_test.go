package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDAcceptsOnlyCanonicalUUIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const valid = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	tests := []struct {
		name, header string
		keep         bool
	}{
		{"canonical uuid kept", valid, true},
		{"free text replaced", "fake log line\nlevel=error", false},
		{"braced uuid replaced", "{" + valid + "}", false},
		{"urn uuid replaced", "urn:uuid:" + valid, false},
		{"unhyphenated uuid replaced", "0190a1b2c3d47e5f8a9b0c1d2e3f4a5b", false},
		{"empty replaced", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.Use(RequestID())
			r.GET("/x", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			if tt.header != "" {
				req.Header["X-Request-Id"] = []string{tt.header}
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			got := w.Header().Get("X-Request-Id")
			if tt.keep && got != tt.header {
				t.Errorf("got %q, want %q", got, tt.header)
			}
			if !tt.keep && (got == tt.header || len(got) != 36) {
				t.Errorf("got %q, want a fresh uuid", got)
			}
		})
	}
}
