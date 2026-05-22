package main

import (
	"context"
	"log"

	"github.com/kitechsoftware/ldappy/internal/api/app"
	"github.com/kitechsoftware/ldappy/internal/api/handlers"
	"github.com/kitechsoftware/ldappy/internal/common/core"
)

func main() {
	ctx := context.Background()
	cfg, err := core.Load(ctx, "")
	if err != nil {
		log.Fatalf("❌ Failed to load config: %v", err)
	}
	if !cfg.API.Enabled {
		log.Printf("ldappy API disabled; set LDAPPY_API_ENABLED=true to start it")
		return
	}
	if cfg.API.Token == "" {
		log.Fatalf("❌ API enabled but no bearer token configured; set LDAPPY_API_TOKEN or LDAPPY_API_TOKEN_FILE")
	}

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

	// Start the server
	if err := application.Start(); err != nil {
		log.Fatalf("❌ Failed to start: %v", err)
	}
}
