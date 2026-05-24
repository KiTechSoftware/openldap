package app

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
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

type App struct {
	Ctx    context.Context
	Cancel context.CancelFunc
	Cfg    *config.Config
	Mux    *http.ServeMux
	Server *http.Server
}

type AppHandlerFunc func(*App, http.ResponseWriter, *http.Request)
type MiddlewareFunc func(AppHandlerFunc) AppHandlerFunc
type RouteRole string

const (
	RoleRead  RouteRole = "read"
	RoleWrite RouteRole = "write"
	RoleAdmin RouteRole = "admin"
)

func NewApp(ctx context.Context, cfg *config.Config) *App {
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
		ReadTimeout:       time.Duration(cfg.API.RequestTimeoutMS) * time.Millisecond,
		WriteTimeout:      time.Duration(cfg.API.RequestTimeoutMS) * time.Millisecond,
	}

	return app
}

func (a *App) LdapConnect() (*ldap.Conn, string, error) {
	ldapURL := a.Cfg.LDAPURL()
	bindDN := fmt.Sprintf("cn=%s,%s", a.Cfg.LDAP.AdminUser, a.Cfg.LDAP.BaseDN)
	bindPassword := a.Cfg.LDAP.AdminPassword
	baseDN := a.Cfg.LDAP.BaseDN

	conn, err := ldap.DialURL(ldapURL)
	if err != nil {
		return nil, baseDN, fmt.Errorf("connection failed: %w", err)
	}

	if err := conn.Bind(bindDN, bindPassword); err != nil {
		conn.Close()
		return nil, baseDN, fmt.Errorf("bind failed: %w", err)
	}

	log.Printf("Connected to %s as %s", ldapURL, bindDN)
	return conn, baseDN, nil
}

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
		targetDN, err := captureAuditTarget(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			a.Audit(r, requestID, role, path, "", "invalid_body", start)
			return
		}
		if _, err := a.Authorize(r, role); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			a.Audit(r, requestID, role, path, targetDN, "unauthorized", start)
			return
		}
		recorder := &auditResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		handler(a, recorder, r)
		a.Audit(r, requestID, role, path, targetDN, auditResult(recorder.statusCode), start)
	})
}

func (a *App) Authorize(r *http.Request, requiredRole RouteRole) (RouteRole, error) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return "", fmt.Errorf("missing bearer token")
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))

	candidates := a.allowedTokens(requiredRole)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no bearer token is configured for %s routes", requiredRole)
	}
	for _, candidate := range candidates {
		if candidate.token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(candidate.token)) == 1 {
			return candidate.role, nil
		}
	}
	return "", fmt.Errorf("invalid bearer token")
}

type tokenCandidate struct {
	role  RouteRole
	token string
}

func (a *App) allowedTokens(requiredRole RouteRole) []tokenCandidate {
	adminToken := a.Cfg.API.AdminToken
	if adminToken == "" {
		adminToken = a.Cfg.API.Token
	}

	tokens := []tokenCandidate{{role: RoleAdmin, token: adminToken}}
	if requiredRole == RoleWrite || requiredRole == RoleRead {
		tokens = append(tokens, tokenCandidate{role: RoleWrite, token: a.Cfg.API.WriteToken})
	}
	if requiredRole == RoleRead {
		tokens = append(tokens, tokenCandidate{role: RoleRead, token: a.Cfg.API.ReadToken})
	}
	return tokens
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

func (a *App) Start() error {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigs
		log.Println("Received shutdown signal")
		a.Cancel()
	}()

	go func() {
		log.Printf("LDAP API running on %s", a.Server.Addr)
		err := a.listenAndServe()
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	<-a.Ctx.Done()
	return a.Shutdown()
}

func (a *App) listenAndServe() error {
	if a.Cfg.API.TLSCertFile == "" && a.Cfg.API.TLSKeyFile == "" {
		return a.Server.ListenAndServe()
	}
	tlsConfig, err := a.serverTLSConfig()
	if err != nil {
		return err
	}
	a.Server.TLSConfig = tlsConfig
	return a.Server.ListenAndServeTLS(a.Cfg.API.TLSCertFile, a.Cfg.API.TLSKeyFile)
}

func (a *App) serverTLSConfig() (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if !a.Cfg.API.RequireMTLS {
		return cfg, nil
	}

	caPEM, err := os.ReadFile(a.Cfg.API.ClientCAFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read API client CA file: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("failed to parse API client CA file")
	}
	cfg.ClientCAs = pool
	cfg.ClientAuth = tls.RequireAndVerifyClientCert
	return cfg, nil
}

func (a *App) Shutdown() error {
	log.Println("Shutting down server gracefully")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := a.Server.Shutdown(ctx); err != nil {
		log.Printf("Error during shutdown: %v", err)
		return err
	}

	log.Println("Server stopped cleanly")
	return nil
}

func JsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("JSON encode error: %v", err)
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
	}
}

func requestID(r *http.Request) string {
	if id := r.Header.Get("X-Request-ID"); id != "" {
		return id
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func captureAuditTarget(r *http.Request) (string, error) {
	if r.Method == http.MethodGet || r.Body == nil {
		return "", nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return "", fmt.Errorf("invalid request body: %w", err)
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	if len(bytes.TrimSpace(body)) == 0 {
		return "", nil
	}
	var payload struct {
		DN string `json:"dn"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", nil
	}
	return payload.DN, nil
}

type auditResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *auditResponseWriter) WriteHeader(statusCode int) {
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func auditResult(statusCode int) string {
	if statusCode >= 200 && statusCode < 400 {
		return "ok"
	}
	return fmt.Sprintf("error_%d", statusCode)
}
