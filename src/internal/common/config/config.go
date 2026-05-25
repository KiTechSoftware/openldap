package config

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/pelletier/go-toml/v2"
)

var (
	configDirMu     sync.Mutex
	cachedConfigDir string
	cachedConfigKey string
	osUserHomeDir   = os.UserHomeDir
)

// ---------- Types ----------

type Config struct {
	Version     string      `toml:"version" json:"version"`
	LDAP        LDAP        `toml:"ldap" json:"ldap"`
	Modules     Modules     `toml:"modules" json:"modules"`
	TLS         TLS         `toml:"tls" json:"tls"`
	Bootstrap   Bootstrap   `toml:"bootstrap" json:"bootstrap"`
	API         API         `toml:"api" json:"api"`
	Replication Replication `toml:"replication" json:"replication"`
}

type API struct {
	Enabled          bool   `toml:"enabled" json:"enabled"`
	Host             string `toml:"host" json:"host"`
	Port             int    `toml:"port" json:"port"`
	TLSCertFile      string `toml:"tls_cert_file,omitempty" json:"tls_cert_file,omitempty"`
	TLSKeyFile       string `toml:"tls_key_file,omitempty" json:"tls_key_file,omitempty"`
	ClientCAFile     string `toml:"client_ca_file,omitempty" json:"client_ca_file,omitempty"`
	RequireMTLS      bool   `toml:"require_mtls" json:"require_mtls"`
	Token            string `toml:"token,omitempty" json:"-"`
	TokenFile        string `toml:"token_file,omitempty" json:"token_file,omitempty"`
	ReadToken        string `toml:"read_token,omitempty" json:"-"`
	ReadTokenFile    string `toml:"read_token_file,omitempty" json:"read_token_file,omitempty"`
	WriteToken       string `toml:"write_token,omitempty" json:"-"`
	WriteTokenFile   string `toml:"write_token_file,omitempty" json:"write_token_file,omitempty"`
	AdminToken       string `toml:"admin_token,omitempty" json:"-"`
	AdminTokenFile   string `toml:"admin_token_file,omitempty" json:"admin_token_file,omitempty"`
	RequestTimeoutMS int    `toml:"request_timeout_ms" json:"request_timeout_ms"`
	MaxBodyBytes     int64  `toml:"max_body_bytes" json:"max_body_bytes"`
	MaxSearchResults int    `toml:"max_search_results" json:"max_search_results"`
	MaxFilterLength  int    `toml:"max_filter_length" json:"max_filter_length"`
}

type LDAP struct {
	Domain            string `toml:"domain" json:"domain"`
	Organization      string `toml:"organization" json:"organization"`
	BaseDN            string `toml:"base_dn" json:"base_dn"`
	AdminUser         string `toml:"admin_user" json:"admin_user"`
	AdminPassword     string `toml:"admin_password,omitempty" json:"-"`
	AdminPasswordFile string `toml:"admin_password_file,omitempty" json:"admin_password_file,omitempty"`
	PasswordHash      string `toml:"password_hash,omitempty" json:"password_hash,omitempty"`
	AllowSSHAFallback bool   `toml:"allow_ssha_fallback" json:"allow_ssha_fallback"`
}

type Modules struct {
	TLS             bool `toml:"tls" json:"tls"`
	PasswordHashing bool `toml:"password_hashing" json:"password_hashing"`
	ImportLDIF      bool `toml:"import_ldif" json:"import_ldif"`
	PAMIntegration  bool `toml:"pam_integration" json:"pam_integration"`
}

type TLS struct {
	Method   string `toml:"method" json:"method"`
	CertDays int    `toml:"cert_days" json:"cert_days"`
	Domain   string `toml:"domain" json:"domain"`
	CertFile string `toml:"cert_file,omitempty" json:"cert_file,omitempty"`
	KeyFile  string `toml:"key_file,omitempty" json:"key_file,omitempty"`
	CAFile   string `toml:"ca_file,omitempty" json:"ca_file,omitempty"`
}

type Bootstrap struct {
	SchemaDir string `toml:"schema_dir,omitempty" json:"schema_dir,omitempty"`
	LDIFDir   string `toml:"ldif_dir,omitempty" json:"ldif_dir,omitempty"`
	MarkerDir string `toml:"marker_dir,omitempty" json:"marker_dir,omitempty"`
}

type Replication struct {
	Enabled          bool     `toml:"enabled" json:"enabled"`
	Mode             string   `toml:"mode" json:"mode"`
	ServerID         int      `toml:"server_id" json:"server_id"`
	ProviderURI      string   `toml:"provider_uri" json:"provider_uri,omitempty"`
	BindDN           string   `toml:"bind_dn" json:"bind_dn,omitempty"`
	BindPasswordFile string   `toml:"bind_password_file" json:"bind_password_file,omitempty"`
	SearchBase       string   `toml:"search_base" json:"search_base,omitempty"`
	Hosts            []string `toml:"hosts" json:"hosts,omitempty"`
}

func (a *API) Address() string {
	return fmt.Sprintf("%s:%d", a.Host, a.Port)
}

// ---------- Existence / Load / Save ----------

// Exist returns true if the config file exists.
func Exist(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// LoadCtx loads the configuration file while respecting context cancellation.
func LoadCtx(ctx context.Context, path string) (*Config, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return Load(path)
}

// Load loads and validates a TOML configuration file.
func Load(path string) (*Config, error) {
	cfg := &Config{}

	if !Exist(path) {
		return nil, fmt.Errorf("config not found at %s", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", path, err)
	}

	// Decode into a generic map first to detect unknown keys
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid TOML syntax in %s: %w", path, err)
	}

	// Now decode into typed struct
	if err := toml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to decode config structure: %w", err)
	}

	// Warn for unknown top-level keys
	for key := range raw {
		if key != "version" && key != "ldap" && key != "modules" && key != "tls" && key != "bootstrap" && key != "api" && key != "replication" {
			log.Warn("Unrecognized key in config: %s", key)
		}
	}

	cfg.fillDefaults()
	cfg.envOverride()

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	log.Success("Loaded configuration from %s", path)
	return cfg, nil
}

// SaveCtx saves a configuration while respecting cancellation.
func SaveCtx(ctx context.Context, path string, c *Config) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	return Save(path, c)
}

// Save writes the configuration atomically.
func Save(path string, c *Config) error {
	tmp := path + ".tmp"

	data, err := toml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("failed to write temp config: %w", err)
	}

	return os.Rename(tmp, path)
}

// ---------- Helpers ----------

func (c *Config) Save() error {
	path := ConfigPath()
	tmp := path + ".tmp"

	data, err := toml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("failed to write temp config: %w", err)
	}

	return os.Rename(tmp, path)
}

// fillDefaults populates sensible defaults for missing values.
func (c *Config) fillDefaults() {
	if c.Version == "" {
		c.Version = "v1"
	}
	if c.LDAP.Domain == "" {
		c.LDAP.Domain = "example.com"
	}
	if c.LDAP.Organization == "" {
		c.LDAP.Organization = "ExampleOrg"
	}
	if c.LDAP.BaseDN == "" && c.LDAP.Domain != "" {
		c.LDAP.BaseDN = domainToBaseDN(c.LDAP.Domain)
	}
	if c.Modules.TLS {
		if c.TLS.Method == "" {
			c.TLS.Method = "openssl"
		}
		if c.TLS.CertDays == 0 {
			c.TLS.CertDays = 365
		}
		if c.TLS.Domain == "" {
			c.TLS.Domain = c.LDAP.Domain
		}
	}

	if c.LDAP.AdminUser == "" {
		c.LDAP.AdminUser = "admin"
	}
	if c.LDAP.PasswordHash == "" {
		c.LDAP.PasswordHash = "{CRYPT}"
	}
	if c.Bootstrap.MarkerDir == "" {
		c.Bootstrap.MarkerDir = filepath.Join(ConfigDir(), "bootstrap.d")
	}

	if c.API.Host == "" {
		c.API.Host = "127.0.0.1"
	}
	if c.API.Port == 0 {
		c.API.Port = 8080
	}
	if c.API.RequestTimeoutMS == 0 {
		c.API.RequestTimeoutMS = 5000
	}
	if c.API.MaxBodyBytes == 0 {
		c.API.MaxBodyBytes = 1 << 20
	}
	if c.API.MaxSearchResults == 0 {
		c.API.MaxSearchResults = 1000
	}
	if c.API.MaxFilterLength == 0 {
		c.API.MaxFilterLength = 1024
	}
}

// envOverride applies overrides from environment variables.
func (c *Config) envOverride() {
	get := os.Getenv

	if v := get("LDAP_ROOT_USER"); v != "" {
		c.LDAP.AdminUser = v
	}
	if v := get("LDAP_ROOT_PASSWORD"); v != "" {
		c.LDAP.AdminPassword = v
	}
	if v := get("LDAP_ADMIN_PASSWORD"); v != "" {
		c.LDAP.AdminPassword = v
	}
	if v := get("LDAP_ADMIN_PASSWORD_FILE"); v != "" {
		c.LDAP.AdminPasswordFile = v
	}
	if c.LDAP.AdminPasswordFile != "" {
		if secret, err := readSecretFile(c.LDAP.AdminPasswordFile); err == nil {
			c.LDAP.AdminPassword = secret
		} else {
			log.Warn("Unable to read LDAP admin password file %s: %v", c.LDAP.AdminPasswordFile, err)
		}
	}
	if v := get("LDAP_ORGANIZATION"); v != "" {
		c.LDAP.Organization = v
	}
	if v := get("LDAPPY_PASSWORD_HASH"); v != "" {
		c.LDAP.PasswordHash = v
	}
	if v := get("LDAPPY_ALLOW_SSHA_FALLBACK"); v != "" {
		c.LDAP.AllowSSHAFallback = parseBool(v)
	}

	domainChanged := false
	if v := get("LDAP_DOMAIN"); v != "" && v != c.LDAP.Domain {
		c.LDAP.Domain = v
		domainChanged = true
	}

	if v := get("LDAP_BASE_DN"); v != "" {
		c.LDAP.BaseDN = v
	} else if domainChanged {
		c.LDAP.BaseDN = domainToBaseDN(c.LDAP.Domain)
	}

	if v := get("LDAP_TLS"); v != "" {
		c.Modules.TLS = parseBool(v)
	}
	if v := get("LDAP_PASSWORD_HASHING"); v != "" {
		c.Modules.PasswordHashing = parseBool(v)
	}
	if v := get("LDAP_IMPORT_LDIF"); v != "" {
		c.Modules.ImportLDIF = parseBool(v)
	}
	if v := get("LDAP_PAM_INTEGRATION"); v != "" {
		c.Modules.PAMIntegration = parseBool(v)
	}

	if v := get("LDAP_TLS_METHOD"); v != "" {
		c.TLS.Method = v
	}
	if v := get("LDAP_TLS_CERT_DAYS"); v != "" {
		if days, err := strconv.Atoi(v); err == nil {
			c.TLS.CertDays = days
		}
	}
	if v := get("LDAP_TLS_DOMAIN"); v != "" {
		c.TLS.Domain = v
	}
	if v := get("LDAP_TLS_CERT_FILE"); v != "" {
		c.TLS.CertFile = v
	}
	if v := get("LDAP_TLS_KEY_FILE"); v != "" {
		c.TLS.KeyFile = v
	}
	if v := get("LDAP_CA_FILE"); v != "" {
		c.TLS.CAFile = v
	}
	if v := get("LDAP_TLS_CA_FILE"); v != "" {
		c.TLS.CAFile = v
	}
	if v := get("LDAPPY_SCHEMA_DIR"); v != "" {
		c.Bootstrap.SchemaDir = v
	}
	if v := get("LDAPPY_BOOTSTRAP_LDIF_DIR"); v != "" {
		c.Bootstrap.LDIFDir = v
	}
	if v := get("LDAPPY_BOOTSTRAP_MARKER_DIR"); v != "" {
		c.Bootstrap.MarkerDir = v
	}

	if v := get("LDAPPY_API_ENABLED"); v != "" {
		c.API.Enabled = parseBool(v)
	}
	if v := get("LDAPPY_API_HOST"); v != "" {
		c.API.Host = v
	}
	if v := get("LDAPPY_API_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			c.API.Port = port
		}
	}
	if v := get("LDAPPY_API_TLS_CERT_FILE"); v != "" {
		c.API.TLSCertFile = v
	}
	if v := get("LDAPPY_API_TLS_KEY_FILE"); v != "" {
		c.API.TLSKeyFile = v
	}
	if v := get("LDAPPY_API_CLIENT_CA_FILE"); v != "" {
		c.API.ClientCAFile = v
	}
	if v := get("LDAPPY_API_REQUIRE_MTLS"); v != "" {
		c.API.RequireMTLS = parseBool(v)
	}
	if v := get("LDAPPY_API_TOKEN"); v != "" {
		c.API.Token = v
	}
	if v := get("LDAPPY_API_TOKEN_FILE"); v != "" {
		c.API.TokenFile = v
	}
	if c.API.TokenFile != "" {
		if secret, err := readSecretFile(c.API.TokenFile); err == nil {
			c.API.Token = secret
		} else {
			log.Warn("Unable to read API token file %s: %v", c.API.TokenFile, err)
		}
	}
	if v := get("LDAPPY_API_READ_TOKEN"); v != "" {
		c.API.ReadToken = v
	}
	if v := get("LDAPPY_API_READ_TOKEN_FILE"); v != "" {
		c.API.ReadTokenFile = v
	}
	if c.API.ReadTokenFile != "" {
		if secret, err := readSecretFile(c.API.ReadTokenFile); err == nil {
			c.API.ReadToken = secret
		} else {
			log.Warn("Unable to read API read token file %s: %v", c.API.ReadTokenFile, err)
		}
	}
	if v := get("LDAPPY_API_WRITE_TOKEN"); v != "" {
		c.API.WriteToken = v
	}
	if v := get("LDAPPY_API_WRITE_TOKEN_FILE"); v != "" {
		c.API.WriteTokenFile = v
	}
	if c.API.WriteTokenFile != "" {
		if secret, err := readSecretFile(c.API.WriteTokenFile); err == nil {
			c.API.WriteToken = secret
		} else {
			log.Warn("Unable to read API write token file %s: %v", c.API.WriteTokenFile, err)
		}
	}
	if v := get("LDAPPY_API_ADMIN_TOKEN"); v != "" {
		c.API.AdminToken = v
	}
	if v := get("LDAPPY_API_ADMIN_TOKEN_FILE"); v != "" {
		c.API.AdminTokenFile = v
	}
	if c.API.AdminTokenFile != "" {
		if secret, err := readSecretFile(c.API.AdminTokenFile); err == nil {
			c.API.AdminToken = secret
		} else {
			log.Warn("Unable to read API admin token file %s: %v", c.API.AdminTokenFile, err)
		}
	}
	if v := get("LDAPPY_API_REQUEST_TIMEOUT_MS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.API.RequestTimeoutMS = n
		}
	}
	if v := get("LDAPPY_API_MAX_BODY_BYTES"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			c.API.MaxBodyBytes = n
		}
	}
	if v := get("LDAPPY_API_MAX_SEARCH_RESULTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.API.MaxSearchResults = n
		}
	}
	if v := get("LDAPPY_API_MAX_FILTER_LENGTH"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.API.MaxFilterLength = n
		}
	}

	if v := get("LDAPPY_REPLICATION_ENABLED"); v != "" {
		c.Replication.Enabled = parseBool(v)
	}
	if v := get("LDAPPY_REPLICATION_MODE"); v != "" {
		c.Replication.Mode = v
	}
	if v := get("LDAPPY_REPLICATION_SERVER_ID"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Replication.ServerID = n
		}
	}
	if v := get("LDAPPY_REPLICATION_PROVIDER_URI"); v != "" {
		c.Replication.ProviderURI = v
	}
	if v := get("LDAPPY_REPLICATION_BIND_DN"); v != "" {
		c.Replication.BindDN = v
	}
	if v := get("LDAPPY_REPLICATION_BIND_PASSWORD_FILE"); v != "" {
		c.Replication.BindPasswordFile = v
	}
	if v := get("LDAPPY_REPLICATION_SEARCH_BASE"); v != "" {
		c.Replication.SearchBase = v
	}
}

// domainToBaseDN converts "example.com" → "dc=example,dc=com"
func domainToBaseDN(domain string) string {
	parts := strings.Split(domain, ".")
	dcs := make([]string, len(parts))
	for i, p := range parts {
		dcs[i] = fmt.Sprintf("dc=%s", p)
	}
	return strings.Join(dcs, ",")
}

// parseBool accepts flexible truthy values.
func parseBool(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func readSecretFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

// Validate checks required fields and consistency.
func (c *Config) Validate() error {
	if c.LDAP.Domain == "" {
		return fmt.Errorf("missing ldap.domain")
	}
	if c.LDAP.Organization == "" {
		return fmt.Errorf("missing ldap.organization")
	}
	if c.LDAP.BaseDN == "" {
		return fmt.Errorf("missing ldap.base_dn")
	}
	if c.Modules.TLS {
		if c.TLS.Domain == "" {
			return fmt.Errorf("missing tls.domain")
		}
	}
	switch c.LDAP.PasswordHash {
	case "{CRYPT}", "{SSHA512}", "{SHA512}", "{SSHA}":
	default:
		return fmt.Errorf("invalid ldap.password_hash: %s", c.LDAP.PasswordHash)
	}
	if c.LDAP.PasswordHash == "{SSHA}" && !c.LDAP.AllowSSHAFallback {
		return fmt.Errorf("ldap.password_hash {SSHA} requires ldap.allow_ssha_fallback=true")
	}
	if c.TLS.Method != "" && c.TLS.Method != "openssl" && c.TLS.Method != "letsencrypt" {
		return fmt.Errorf("invalid tls.method: %s", c.TLS.Method)
	}
	if c.Bootstrap.SchemaDir != "" {
		if info, err := os.Stat(c.Bootstrap.SchemaDir); err != nil {
			return fmt.Errorf("bootstrap.schema_dir is not readable: %w", err)
		} else if !info.IsDir() {
			return fmt.Errorf("bootstrap.schema_dir must be a directory")
		}
	}
	if c.Bootstrap.LDIFDir != "" {
		if info, err := os.Stat(c.Bootstrap.LDIFDir); err != nil {
			return fmt.Errorf("bootstrap.ldif_dir is not readable: %w", err)
		} else if !info.IsDir() {
			return fmt.Errorf("bootstrap.ldif_dir must be a directory")
		}
	}
	if c.API.Enabled && c.API.Token == "" && c.API.ReadToken == "" && c.API.WriteToken == "" && c.API.AdminToken == "" {
		return fmt.Errorf("api.enabled requires at least one readable API bearer token")
	}
	if c.API.RequireMTLS {
		if c.API.TLSCertFile == "" || c.API.TLSKeyFile == "" {
			return fmt.Errorf("api.require_mtls requires api.tls_cert_file and api.tls_key_file")
		}
		if c.API.ClientCAFile == "" {
			return fmt.Errorf("api.require_mtls requires api.client_ca_file")
		}
	}
	if (c.API.TLSCertFile == "") != (c.API.TLSKeyFile == "") {
		return fmt.Errorf("api.tls_cert_file and api.tls_key_file must be configured together")
	}
	if c.API.RequestTimeoutMS < 0 {
		return fmt.Errorf("api.request_timeout_ms cannot be negative")
	}
	if c.API.MaxBodyBytes < 1 {
		return fmt.Errorf("api.max_body_bytes must be positive")
	}
	if c.API.MaxSearchResults < 1 {
		return fmt.Errorf("api.max_search_results must be positive")
	}
	if c.API.MaxFilterLength < 1 {
		return fmt.Errorf("api.max_filter_length must be positive")
	}
	if c.Replication.Enabled {
		if c.Replication.Mode != "provider-consumer" && c.Replication.Mode != "mirror" {
			return fmt.Errorf("invalid replication.mode: %s", c.Replication.Mode)
		}
		if c.Replication.ServerID <= 0 {
			return fmt.Errorf("replication.server_id must be positive")
		}
		if c.Replication.SearchBase == "" {
			return fmt.Errorf("missing replication.search_base")
		}
		if c.Replication.Mode == "provider-consumer" && c.Replication.ProviderURI == "" {
			return fmt.Errorf("missing replication.provider_uri")
		}
		if c.Replication.Mode == "mirror" && len(c.Replication.Hosts) < 2 {
			return fmt.Errorf("replication.hosts requires at least two hosts for mirror mode")
		}
	}
	return nil
}

// Summary prints a human-readable configuration overview.
func (c Config) Summary() string {
	return fmt.Sprintf(
		"%s (%s) — BaseDN: %s\nModules: TLS=%t, Hashing=%t, LDIF=%t, PAM=%t",
		c.LDAP.Domain,
		c.LDAP.Organization,
		c.LDAP.BaseDN,
		c.Modules.TLS,
		c.Modules.PasswordHashing,
		c.Modules.ImportLDIF,
		c.Modules.PAMIntegration,
	)
}

// SummaryJSON returns a machine-readable summary for JSON mode.
func (c Config) SummaryJSON() string {
	data, _ := json.MarshalIndent(c, "", "  ")
	return string(data)
}

func (c *Config) LDAPURL() string {
	return ldapUrl("localhost", c.Modules.TLS)
}

// Default returns a valid default configuration.
func Default() Config {
	return Config{
		Version: "v1",
		LDAP: LDAP{
			Domain:        "example.com",
			Organization:  "Example Org",
			BaseDN:        "dc=example,dc=com",
			AdminUser:     "admin",
			AdminPassword: "",
			PasswordHash:  "{CRYPT}",
		},
		Modules: Modules{
			TLS:             false,
			PasswordHashing: true,
			ImportLDIF:      false,
			PAMIntegration:  false,
		},
		TLS: TLS{
			Method:   "openssl",
			CertDays: 365,
			Domain:   "example.com",
			CertFile: "",
			KeyFile:  "",
			CAFile:   "",
		},
		Bootstrap: Bootstrap{
			MarkerDir: filepath.Join(ConfigDir(), "bootstrap.d"),
		},
		API: API{
			Enabled:          false,
			Host:             "127.0.0.1",
			Port:             8080,
			RequestTimeoutMS: 5000,
			MaxBodyBytes:     1 << 20,
			MaxSearchResults: 1000,
			MaxFilterLength:  1024,
		},
		Replication: Replication{
			Mode: "provider-consumer",
		},
	}
}

// ConfigPath returns the standard ldappy config file path.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.toml")
}

// ConfigDir returns the base configuration directory for ldappy.
// Explicit environment settings win; otherwise user config paths are preferred
// before falling back to /tmp for minimal environments.
func ConfigDir() string {
	key := strings.Join([]string{
		os.Getenv("LDAPPY_DIR"),
		os.Getenv("LDAP_DATA_DIR"),
		os.Getenv("XDG_CONFIG_HOME"),
		os.Getenv("HOME"),
	}, "\x00")

	configDirMu.Lock()
	defer configDirMu.Unlock()

	if cachedConfigDir == "" || cachedConfigKey != key {
		cachedConfigDir = resolveConfigDir()
		cachedConfigKey = key
		log.Debug("Using configuration directory: %s", cachedConfigDir)
	}
	return cachedConfigDir
}

func resolveConfigDir() string {
	// 1. Explicit override
	if dir := os.Getenv("LDAPPY_DIR"); dir != "" {
		if ensureDirWritableSafe(dir) == nil {
			return dir
		}
	}
	if dir := os.Getenv("LDAP_DATA_DIR"); dir != "" {
		if ensureDirWritableSafe(dir) == nil {
			return dir
		}
	}

	// 2. User-specific config dirs
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		userDir := filepath.Join(dir, "ldappy")
		if ensureDirWritableSafe(userDir) == nil {
			return userDir
		}
	}

	if home, err := osUserHomeDir(); err == nil && home != "" {
		userDir := filepath.Join(home, ".config", "ldappy")
		if ensureDirWritableSafe(userDir) == nil {
			return userDir
		}
	}

	// 3. Last resort for minimal containers
	fallback := "/tmp/ldappy"
	_ = ensureDirWritableSafe(fallback)
	return fallback
}

// ensureDirWritableSafe atomically ensures a directory exists and is writable.
// It tolerates concurrent creations (no race conditions).
func ensureDirWritableSafe(dir string) error {
	// Try to stat first
	info, err := os.Stat(dir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s exists but is not a directory", dir)
		}
		// Directory exists; test write access
		testFile := filepath.Join(dir, ".writetest")
		if err := os.WriteFile(testFile, []byte{}, 0o600); err == nil {
			_ = os.Remove(testFile)
			return nil
		}
		return fmt.Errorf("no write permission for %s", dir)
	}

	if !os.IsNotExist(err) {
		return err // stat error other than ENOENT
	}

	// Attempt atomic directory creation.
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		// Retry once — another process may have created it simultaneously.
		if st, stErr := os.Stat(dir); stErr == nil && st.IsDir() {
			return nil
		}
		return fmt.Errorf("failed to create directory %s: %w", dir, mkErr)
	}
	return nil
}

func ldapUrl(domain string, tls bool) string {
	if tls {
		return fmt.Sprintf("ldaps://%s:636", domain)
	}
	return fmt.Sprintf("ldap://%s:389", domain)
}
