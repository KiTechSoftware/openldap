package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kitechsoftware/ldappy/internal/common/config"
	"github.com/stretchr/testify/require"
)

func TestAuthorizeRequiresBearerToken(t *testing.T) {
	cfg := config.Default()
	cfg.API.Token = "secret"
	a := NewApp(context.Background(), &cfg)

	req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
	require.Error(t, a.Authorize(req))

	req.Header.Set("Authorization", "Bearer wrong")
	require.Error(t, a.Authorize(req))

	req.Header.Set("Authorization", "Bearer secret")
	require.NoError(t, a.Authorize(req))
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

