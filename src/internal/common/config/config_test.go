package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDefaultsAndEnvOverride(t *testing.T) {
	os.Setenv("LDAP_DOMAIN", "acme.org")
	defer os.Unsetenv("LDAP_DOMAIN")

	cfg := Default()
	cfg.envOverride()

	assert.Equal(t, "acme.org", cfg.LDAP.Domain)
	assert.Equal(t, "dc=acme,dc=org", cfg.LDAP.BaseDN)
}

func TestLDAPAdminPasswordEnvOverride(t *testing.T) {
	os.Setenv("LDAP_ADMIN_PASSWORD", "admin-secret")
	defer os.Unsetenv("LDAP_ADMIN_PASSWORD")

	cfg := Default()
	cfg.envOverride()

	assert.Equal(t, "admin-secret", cfg.LDAP.AdminPassword)
}

func TestSecretFileOverrides(t *testing.T) {
	dir := t.TempDir()
	adminSecret := filepath.Join(dir, "admin_password")
	apiSecret := filepath.Join(dir, "api_token")
	apiReadSecret := filepath.Join(dir, "api_read_token")
	assert.NoError(t, os.WriteFile(adminSecret, []byte("admin-secret\n"), 0o600))
	assert.NoError(t, os.WriteFile(apiSecret, []byte("api-secret\n"), 0o600))
	assert.NoError(t, os.WriteFile(apiReadSecret, []byte("api-read-secret\n"), 0o600))

	os.Setenv("LDAP_ADMIN_PASSWORD_FILE", adminSecret)
	os.Setenv("LDAPPY_API_TOKEN_FILE", apiSecret)
	os.Setenv("LDAPPY_API_READ_TOKEN_FILE", apiReadSecret)
	os.Setenv("LDAPPY_API_ENABLED", "true")
	defer os.Unsetenv("LDAP_ADMIN_PASSWORD_FILE")
	defer os.Unsetenv("LDAPPY_API_TOKEN_FILE")
	defer os.Unsetenv("LDAPPY_API_READ_TOKEN_FILE")
	defer os.Unsetenv("LDAPPY_API_ENABLED")

	cfg := Default()
	cfg.envOverride()

	assert.Equal(t, "admin-secret", cfg.LDAP.AdminPassword)
	assert.Equal(t, "api-secret", cfg.API.Token)
	assert.Equal(t, "api-read-secret", cfg.API.ReadToken)
	assert.NoError(t, cfg.Validate())
}

func TestBootstrapEnvOverridesAndValidation(t *testing.T) {
	schemaDir := t.TempDir()
	ldifDir := t.TempDir()
	markerDir := filepath.Join(t.TempDir(), "markers")

	os.Setenv("LDAPPY_SCHEMA_DIR", schemaDir)
	os.Setenv("LDAPPY_BOOTSTRAP_LDIF_DIR", ldifDir)
	os.Setenv("LDAPPY_BOOTSTRAP_MARKER_DIR", markerDir)
	defer os.Unsetenv("LDAPPY_SCHEMA_DIR")
	defer os.Unsetenv("LDAPPY_BOOTSTRAP_LDIF_DIR")
	defer os.Unsetenv("LDAPPY_BOOTSTRAP_MARKER_DIR")

	cfg := Default()
	cfg.envOverride()

	assert.Equal(t, schemaDir, cfg.Bootstrap.SchemaDir)
	assert.Equal(t, ldifDir, cfg.Bootstrap.LDIFDir)
	assert.Equal(t, markerDir, cfg.Bootstrap.MarkerDir)
	assert.NoError(t, cfg.Validate())
}

func TestValidatePasswordHashPolicy(t *testing.T) {
	cfg := Default()
	assert.Equal(t, "{CRYPT}", cfg.LDAP.PasswordHash)
	assert.NoError(t, cfg.Validate())

	cfg.LDAP.PasswordHash = "{SSHA}"
	assert.ErrorContains(t, cfg.Validate(), "allow_ssha_fallback")

	cfg.LDAP.AllowSSHAFallback = true
	assert.NoError(t, cfg.Validate())
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	cfg := Default()
	err := Save(path, &cfg)
	assert.NoError(t, err)

	loaded, err := Load(path)
	assert.NoError(t, err)
	assert.Equal(t, cfg.LDAP.Domain, loaded.LDAP.Domain)
	assert.Equal(t, cfg.LDAP.Organization, loaded.LDAP.Organization)
	assert.Equal(t, cfg.LDAP.BaseDN, loaded.LDAP.BaseDN)
	assert.NoError(t, loaded.Validate())
}

func TestSaveCtxAndLoadCtx(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ctx.toml")
	cfg := Default()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	assert.NoError(t, SaveCtx(ctx, path, &cfg))

	loaded, err := LoadCtx(ctx, path)
	assert.NoError(t, err)
	assert.Equal(t, cfg.LDAP.Domain, loaded.LDAP.Domain)
}

func TestLoadCtxCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := LoadCtx(ctx, "does-not-matter.toml")
	assert.ErrorIs(t, err, context.Canceled)
}

func TestValidateTLS(t *testing.T) {
	cfg := Default()
	cfg.TLS.Method = "invalid"
	err := cfg.Validate()
	assert.ErrorContains(t, err, "invalid tls.method")
}

func TestValidateAPIMTLS(t *testing.T) {
	cfg := Default()
	cfg.API.Enabled = true
	cfg.API.AdminToken = "admin"
	cfg.API.RequireMTLS = true
	assert.ErrorContains(t, cfg.Validate(), "api.require_mtls requires api.tls_cert_file")

	cfg.API.TLSCertFile = "/tmp/api.crt"
	cfg.API.TLSKeyFile = "/tmp/api.key"
	assert.ErrorContains(t, cfg.Validate(), "api.require_mtls requires api.client_ca_file")

	cfg.API.ClientCAFile = "/tmp/ca.crt"
	assert.NoError(t, cfg.Validate())
}

func TestConfigDirFallbacks(t *testing.T) {
	// 1. Default behavior (HOME-based)
	os.Unsetenv("LDAP_DATA_DIR")
	os.Unsetenv("XDG_CONFIG_HOME")
	dir := ConfigDir()
	assert.Contains(t, dir, ".config/ldappy")

	// 2. XDG_CONFIG_HOME
	xdgDir := t.TempDir()
	os.Setenv("XDG_CONFIG_HOME", xdgDir)
	assert.Equal(t, filepath.Join(xdgDir, "ldappy"), ConfigDir())
	os.Unsetenv("XDG_CONFIG_HOME")

	// 3. LDAP_DATA_DIR overrides everything
	ldapDataDir := t.TempDir()
	os.Setenv("LDAP_DATA_DIR", ldapDataDir)
	assert.Equal(t, ldapDataDir, ConfigDir())
	os.Unsetenv("LDAP_DATA_DIR")

	// 4. No HOME fallback (simulate container)
	oldHome := os.Getenv("HOME")
	os.Unsetenv("HOME")
	// Temporarily override os.UserHomeDir
	oldUserHomeDir := osUserHomeDir
	osUserHomeDir = func() (string, error) { return "", os.ErrNotExist }
	defer func() { osUserHomeDir = oldUserHomeDir; os.Setenv("HOME", oldHome) }()

	fallback := ConfigDir()
	assert.Equal(t, "/tmp/ldappy", fallback)
}

func TestDefaultSummary(t *testing.T) {
	cfg := Default()
	human := cfg.Summary()
	jsonOut := cfg.SummaryJSON()

	assert.Contains(t, human, "example.com")
	assert.Contains(t, jsonOut, `"domain": "example.com"`)
}
