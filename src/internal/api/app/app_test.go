package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kitechsoftware/ldappy/internal/common/config"
	"github.com/stretchr/testify/require"
)

func TestAuthorizeRequiresBearerToken(t *testing.T) {
	cfg := config.Default()
	cfg.API.Token = "secret"
	a := NewApp(context.Background(), &cfg)

	req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	_, err := a.Authorize(req, RoleRead)
	require.Error(t, err)

	req.Header.Set("Authorization", "Bearer wrong")
	_, err = a.Authorize(req, RoleRead)
	require.Error(t, err)

	req.Header.Set("Authorization", "Bearer secret")
	role, err := a.Authorize(req, RoleRead)
	require.NoError(t, err)
	require.Equal(t, RoleAdmin, role)
}

func TestAuthorizeEnforcesRouteRoles(t *testing.T) {
	cfg := config.Default()
	cfg.API.ReadToken = "read"
	cfg.API.WriteToken = "write"
	cfg.API.AdminToken = "admin"
	a := NewApp(context.Background(), &cfg)

	req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	req.Header.Set("Authorization", "Bearer read")
	role, err := a.Authorize(req, RoleRead)
	require.NoError(t, err)
	require.Equal(t, RoleRead, role)

	_, err = a.Authorize(req, RoleWrite)
	require.Error(t, err)

	req.Header.Set("Authorization", "Bearer write")
	role, err = a.Authorize(req, RoleRead)
	require.NoError(t, err)
	require.Equal(t, RoleWrite, role)
	role, err = a.Authorize(req, RoleWrite)
	require.NoError(t, err)
	require.Equal(t, RoleWrite, role)
	_, err = a.Authorize(req, RoleAdmin)
	require.Error(t, err)

	req.Header.Set("Authorization", "Bearer admin")
	role, err = a.Authorize(req, RoleAdmin)
	require.NoError(t, err)
	require.Equal(t, RoleAdmin, role)
}

func TestAddRouteWithPolicyRejectsWrongMethod(t *testing.T) {
	cfg := config.Default()
	cfg.API.Token = "secret"
	a := NewApp(context.Background(), &cfg)
	a.AddRouteWithPolicy("/v1/test", http.MethodPost, RoleWrite, func(a *App, w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/test", nil)
	req.Header.Set("Authorization", "Bearer secret")
	res := httptest.NewRecorder()

	a.Mux.ServeHTTP(res, req)
	require.Equal(t, http.StatusMethodNotAllowed, res.Code)
}

func TestCaptureAuditTargetPreservesBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/add", strings.NewReader(`{"dn":"ou=People,dc=example,dc=com"}`))

	target, err := captureAuditTarget(req)
	require.NoError(t, err)
	require.Equal(t, "ou=People,dc=example,dc=com", target)

	body, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"dn":"ou=People,dc=example,dc=com"}`, string(body))
}

func TestServerTLSConfigRequiresValidClientCAForMTLS(t *testing.T) {
	cfg := config.Default()
	cfg.API.RequireMTLS = true
	cfg.API.TLSCertFile = "/tmp/server.crt"
	cfg.API.TLSKeyFile = "/tmp/server.key"
	cfg.API.ClientCAFile = "/tmp/missing-ca.crt"
	a := NewApp(context.Background(), &cfg)

	_, err := a.serverTLSConfig()
	require.Error(t, err)
}
