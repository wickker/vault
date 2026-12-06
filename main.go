package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	ginmiddleware "github.com/oapi-codegen/gin-middleware"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"vault/config"
	"vault/db/sqlc"
	"vault/middleware"
	"vault/openapi"
	"vault/services"
)

func main() {
	setupLogger()

	envCfg := loadEnv()

	pool, err := pgxpool.New(context.Background(), envCfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("Unable to connect to database.")
	}
	defer pool.Close()
	queries := sqlc.New(pool)

	clerk.SetKey(envCfg.ClerkSecretKey)

	router := setupGin(envCfg)

	protectedRoutes := router.Group("protected", middleware.Auth(envCfg.FrontendOrigins), ginmiddleware.OapiRequestValidatorWithOptions(getSwagger(), &ginmiddleware.Options{ErrorHandler: validationErrorHandler}))
	vaultService := services.NewVaultService(queries, pool, envCfg.EncryptionKey)
	vaultHandler := openapi.NewStrictHandler(vaultService, nil)
	openapi.RegisterHandlersWithOptions(protectedRoutes, vaultHandler, openapi.GinServerOptions{
		ErrorHandler: errorHandler,
	})

	server := &http.Server{
		Addr:    ":9000",
		Handler: router,
	}

	// initializing the server in a goroutine so that it does not block graceful shutdown
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Err(err).Msg("Unable to initialise server.")
		}
	}()

	gracefulShutdown(server)
}

func setupLogger() {
	log.Logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout}).With().Timestamp().Caller().Logger()
	zerolog.ErrorStackMarshaler = func(err error) interface{} {
		return string(debug.Stack())
	}
	log.Info().Msg("Setup zerolog.")
}

func setupGin(envCfg config.EnvConfig) *gin.Engine {
	// Gin reads GIN_MODE at init, so an explicit value already took effect. Default to release outside dev.
	if !envCfg.IsDev() && os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.Default()
	r.Use(middleware.Cors(envCfg))
	r.Use(middleware.RequestID())

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, "Vault is up!")
	})

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, openapi.Error{Message: "not found"})
	})

	return r
}

func gracefulShutdown(server *http.Server) {
	channel := make(chan os.Signal, 1)
	signal.Notify(channel, syscall.SIGINT, syscall.SIGTERM)
	<-channel
	log.Info().Msg("Shutting down server.")

	// the context is used to inform the server it has 10 seconds to finish the request it is currently handling
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatal().Err(err).Msg("Unable to shutdown server.")
	}
}

func requestLogger(c *gin.Context) zerolog.Logger {
	if l, ok := c.Get("logger"); ok {
		if rl, ok := l.(zerolog.Logger); ok {
			return rl
		}
	}
	return log.Logger
}

func validationErrorHandler(c *gin.Context, message string, statusCode int) {
	logger := requestLogger(c)
	logger.Warn().Str("method", c.Request.Method).Int("status", statusCode).Str("validator", message).Msg("Request failed OpenAPI validation.")

	clientMessage := "invalid request"
	if statusCode == http.StatusNotFound {
		clientMessage = "not found"
	}
	c.AbortWithStatusJSON(statusCode, openapi.Error{Message: clientMessage})
}

func errorHandler(c *gin.Context, err error, statusCode int) {
	logger := requestLogger(c)
	logger.Err(err).Str("method", c.Request.Method).Msg("Error occurred on request.")

	message := err.Error()
	if statusCode >= http.StatusInternalServerError {
		message = "internal error"
	}
	c.JSON(statusCode, openapi.Error{Message: message})
}

func loadEnv() config.EnvConfig {
	if err := godotenv.Load(); err != nil {
		log.Warn().Msg("Unable to read from .env file.")
	}

	var envCfg config.EnvConfig
	if err := env.Parse(&envCfg); err != nil {
		log.Err(err).Msg("Unable to parse environment variables to struct.")
	}
	return envCfg
}

func getSwagger() *openapi3.T {
	spec, err := os.ReadFile("openapi/openapi.yaml")
	if err != nil {
		log.Err(err).Msg("Unable to open and read openapi yaml.")
		return nil
	}

	swagger, err := openapi3.NewLoader().LoadFromData(spec)
	if err != nil {
		log.Err(err).Msg("Unable to load Swagger.")
		return nil
	}

	updatedPaths := &openapi3.Paths{}
	for k, v := range swagger.Paths.Map() {
		updatedPaths.Set(fmt.Sprintf("/protected%s", k), v)
	}
	swagger.Paths = updatedPaths
	return swagger
}
