package middleware

import (
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"net/http"
	"time"
	"vault/config"
)

func Cors(envCfg config.EnvConfig) gin.HandlerFunc {
	corsCfg := cors.Config{
		AllowMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodDelete,
			http.MethodPatch,
			http.MethodOptions,
			http.MethodHead,
		},
		AllowCredentials: true,
		AllowHeaders: []string{
			"Accept",
			"Authorization",
			"Access-Control-Allow-Credentials",
			"Access-Control-Allow-Headers",
			"Access-Control-Allow-Origin",
			"Access-Control-Request-Headers",
			"Access-Control-Request-Method",
			"Origin",
			"Content-Length",
			"Content-Type",
			"X-Request-Id",
			"X-Requested-With",
		},
		MaxAge: 12 * time.Hour,
	}

	// Outside dev, allow the same origin set Auth checks azp against.
	corsCfg.AllowOriginFunc = parseOrigins(envCfg.FrontendOrigins).allows
	if envCfg.IsDev() {
		corsCfg.AllowOriginFunc = func(string) bool { return true }
	}

	return cors.New(corsCfg)
}
