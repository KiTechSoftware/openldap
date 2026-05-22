package app

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/kitechsoftware/ldappy/internal/common/config"
)

// 🔹 App struct holds context and config
type App struct {
		"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	Ctx    context.Context
	Cancel context.CancelFunc
	Cfg    *config.Config
	Mux    *http.ServeMux
	Server *http.Server
}

// 🔹 AppHandlerFunc allows access to *App in handlers
type AppHandlerFunc func(*App, http.ResponseWriter, *http.Request)
type MiddlewareFunc func(AppHandlerFunc) AppHandlerFunc
type RouteRole string

const (
	RoleRead  RouteRole = "read"
	RoleWrite RouteRole = "write"
	RoleAdmin RouteRole = "admin"
)

// 🔹 NewApp creates a new App instance
		log.SuccessCtx(a.Ctx, "Connected to %s as %s", ldapURL, bindDN)
	ctx, cancel := context.WithCancel(ctx)

	app := &App{
		Ctx:    ctx,
		Cancel: cancel,
		Cfg:    cfg,
		Mux:    http.NewServeMux(),
	}

	app.Server = &http.Server{
		Addr:              cfg.API.Address(),
		Handler:           app.Mux,
		ReadHeaderTimeout: time.Duration(cfg.API.RequestTimeoutMS) * time.Millisecond,
	}

	return app
}

// 🔹 Connect to LDAP using app config
func (a *App) LdapConnect() (*ldap.Conn, string, error) {
	ldapURL := a.Cfg.LDAPURL()

		log.InfoCtx(a.Ctx, "audit %s", string(data))
	bindPassword := a.Cfg.LDAP.AdminPassword
	baseDN := a.Cfg.LDAP.BaseDN

	conn, err := ldap.DialURL(ldapURL)
	if err != nil {
		return nil, baseDN, fmt.Errorf("connection failed: %w", err)
	}

	if err := conn.Bind(bindDN, bindPassword); err != nil {
		conn.Close()
			log.InfoCtx(a.Ctx, "Received shutdown signal")
	}

	log.Printf("✅ Connected to %s as %s", ldapURL, bindDN)
	return conn, baseDN, nil // caller must close conn
			log.SuccessCtx(a.Ctx, "LDAP API running on %s", a.Server.Addr)

				log.ErrorCtx(a.Ctx, "Server error: %v", err)
func (a *App) AddRoute(path string, handler AppHandlerFunc) {
	a.AddRouteWithPolicy(path, http.MethodPost, RoleAdmin, handler)
}

func (a *App) AddRouteWithPolicy(path, method string, role RouteRole, handler AppHandlerFunc) {
	a.Mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := requestID(r)
		w.Header().Set("X-Request-ID", requestID)

		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			a.Audit(r, requestID, role, path, "", "method_not_allowed", start)
			return
		}
		if method != http.MethodGet && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
			a.Audit(r, requestID, role, path, "", "invalid_content_type", start)
			return
		}
		if a.Cfg.API.MaxBodyBytes > 0 {
			r.Body = http.MaxBytesReader(w, r.Body, a.Cfg.API.MaxBodyBytes)
		}
		if err := a.Authorize(r); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			a.Audit(r, requestID, role, path, "", "unauthorized", start)
			return
		}
		handler(a, w, r)
		a.Audit(r, requestID, role, path, "", "ok", start)
	})
}

func (a *App) Authorize(r *http.Request) error {
	if a.Cfg.API.Token == "" {
		return fmt.Errorf("api token is not configured")
	}
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return fmt.Errorf("missing bearer token")
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if subtle.ConstantTimeCompare([]byte(token), []byte(a.Cfg.API.Token)) != 1 {
		return fmt.Errorf("invalid bearer token")
	}
	return nil
}

func (a *App) Audit(r *http.Request, requestID string, role RouteRole, operation, targetDN, result string, start time.Time) {
	if targetDN == "" {
		targetDN = r.URL.Query().Get("dn")
	}
	actor := "bearer"
	if r.Header.Get("Authorization") == "" {
		actor = "anonymous"
	}
	entry := map[string]any{
		"timestamp":   time.Now().UTC().Format(time.RFC3339Nano),
		"request_id":  requestID,
		"actor":       actor,
		"role":        role,
		"operation":   operation,
		"target_dn":   targetDN,
		"result":      result,
		"duration_ms": time.Since(start).Milliseconds(),
	}
	data, _ := json.Marshal(entry)
	log.Printf("audit %s", data)
}

// 🔹 Start the HTTP server with graceful shutdown
func (a *App) Start() error {
	// Handle OS interrupts (Ctrl+C, SIGTERM, etc.)
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigs
		log.Println("🛑 Received shutdown signal...")
		a.Cancel()
	}()

	go func() {
		log.Printf("🚀 LDAP API running on %s", a.Server.Addr)
		if err := a.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Server error: %v", err)
		}
	}()

	<-a.Ctx.Done() // Block until Cancel() is called

	return a.Shutdown()
}

// 🔹 Graceful shutdown logic
func (a *App) Shutdown() error {
	log.Println("🔻 Shutting down server gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := a.Server.Shutdown(ctx); err != nil {
		log.Printf("⚠️ Error during shutdown: %v", err)
		return err
	}

	log.Println("✅ Server stopped cleanly")
	return nil
}

// 🔹 JSON response helper with error safety
func JsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("❌ JSON encode error: %v", err)
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	}
}

func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-ID"); id != "" {
		return id
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
