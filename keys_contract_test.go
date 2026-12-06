package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	ginmiddleware "github.com/oapi-codegen/gin-middleware"
)

func validBundle() map[string]any {
	return map[string]any{
		"version": 1,
		"kdf_params": map[string]any{
			"algorithm":   "argon2id",
			"memory_kib":  19456,
			"iterations":  2,
			"parallelism": 1,
		},
		"kdf_salt":             base64.StdEncoding.EncodeToString(make([]byte, 16)),
		"wrapped_key_password": base64.StdEncoding.EncodeToString(make([]byte, 60)),
		"wrapped_key_recovery": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("\xff", 60))),
	}
}

func validPasswordUpdate() map[string]any {
	b := validBundle()
	delete(b, "version")
	delete(b, "wrapped_key_recovery")
	return b
}

func TestKeyBundleContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(ginmiddleware.OapiRequestValidatorWithOptions(getSwagger(), &ginmiddleware.Options{ErrorHandler: validationErrorHandler}))
	accept := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	router.POST("/protected/keys", accept)
	router.PUT("/protected/keys/password", accept)

	tests := []struct {
		name   string
		method string
		path   string
		body   map[string]any
		change func(map[string]any)
		want   int
	}{
		{"valid bundle", http.MethodPost, "/protected/keys", validBundle(), func(map[string]any) {}, http.StatusNoContent},
		{"salt with nonzero padding bits", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["kdf_salt"] = "AAAAAAAAAAAAAAAAAAAAAR==" }, http.StatusBadRequest},
		{"salt of 17 bytes", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["kdf_salt"] = base64.StdEncoding.EncodeToString(make([]byte, 17)) }, http.StatusBadRequest},
		{"wrapped key of 59 bytes", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) {
			b["wrapped_key_password"] = base64.StdEncoding.EncodeToString(make([]byte, 59))
		}, http.StatusBadRequest},
		{"wrapped key in url-safe base64", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) {
			b["wrapped_key_recovery"] = base64.URLEncoding.EncodeToString([]byte(strings.Repeat("\xff", 60)))
		}, http.StatusBadRequest},
		{"unknown version", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["version"] = 2 }, http.StatusBadRequest},
		{"other kdf", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["kdf_params"].(map[string]any)["algorithm"] = "pbkdf2" }, http.StatusBadRequest},
		{"memory below floor", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["kdf_params"].(map[string]any)["memory_kib"] = 1024 }, http.StatusBadRequest},
		{"missing recovery copy", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { delete(b, "wrapped_key_recovery") }, http.StatusBadRequest},
		{"extra field", http.MethodPost, "/protected/keys", validBundle(), func(b map[string]any) { b["vault_key"] = "plaintext" }, http.StatusBadRequest},
		{"valid password update", http.MethodPut, "/protected/keys/password", validPasswordUpdate(), func(map[string]any) {}, http.StatusNoContent},
		{"password update touching recovery copy", http.MethodPut, "/protected/keys/password", validPasswordUpdate(), func(b map[string]any) { b["wrapped_key_recovery"] = b["wrapped_key_password"] }, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.change(tt.body)
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("got %d %s, want %d", rec.Code, rec.Body.String(), tt.want)
			}
		})
	}
}
