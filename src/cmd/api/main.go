package main

import (
	"context"
	"os"

	"github.com/kitechsoftware/ldappy/internal/api/app"
	"github.com/kitechsoftware/ldappy/internal/api/handlers"
	"github.com/kitechsoftware/ldappy/internal/common/core"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
)

func main() {
	ctx := context.Background()

	// Enable JSON logging if LDAPPY_API_JSON_LOGS=true or LDAPPY_JSON_LOGS=true
	if os.Getenv("LDAPPY_API_JSON_LOGS") == "true" || os.Getenv("LDAPPY_JSON_LOGS") == "true" {
		log.SetJSONOutput(true)
	}

	// Enable debug logging if LDAPPY_DEBUG=true
	if os.Getenv("LDAPPY_DEBUG") != "" {
		log.EnableDebug()
	}

	cfg, err := core.Load(ctx, "")
	if err != nil {
		log.ErrorCtx(ctx, "Failed to load config: %v", err)
		os.Exit(1)
	}
	if !cfg.API.Enabled {
		log.InfoCtx(ctx, "ldappy API disabled; set LDAPPY_API_ENABLED=true to start it")
		return
	}
	if cfg.API.Token == "" && cfg.API.ReadToken == "" && cfg.API.WriteToken == "" && cfg.API.AdminToken == "" {
		log.ErrorCtx(ctx, "API enabled but no bearer token configured; set LDAPPY_API_ADMIN_TOKEN, LDAPPY_API_TOKEN, or a token file")
		os.Exit(1)
	}

	log.SuccessCtx(ctx, "Loading configuration successful")

	application := app.NewApp(ctx, cfg)

	// CRUD operations
	application.AddRouteWithPolicy("/v1/ping", "GET", app.RoleRead, handlers.PingHandler)
	application.AddRouteWithPolicy("/v1/add", "POST", app.RoleWrite, handlers.AddHandler)
	application.AddRouteWithPolicy("/v1/modify", "POST", app.RoleWrite, handlers.ModifyHandler)
	application.AddRouteWithPolicy("/v1/delete", "POST", app.RoleAdmin, handlers.DeleteHandler)
	application.AddRouteWithPolicy("/v1/search", "POST", app.RoleRead, handlers.SearchHandler)

	// Password management
	application.AddRouteWithPolicy("/v1/password/hash", "POST", app.RoleWrite, handlers.PasswordHashHandler)
	application.AddRouteWithPolicy("/v1/password/reset", "POST", app.RoleAdmin, handlers.PasswordResetHandler)

	log.InfoCtx(ctx, "Starting API server on %s", cfg.API.Address())

	// Start the server
	if err := application.Start(); err != nil {
		log.ErrorCtx(ctx, "Failed to start: %v", err)
		os.Exit(1)
	}
}
