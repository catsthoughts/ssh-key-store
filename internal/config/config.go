package config

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds all application configuration
type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	Database DatabaseConfig `mapstructure:"database"`
	Keycloak KeycloakConfig `mapstructure:"keycloak"`
	Logging  LoggingConfig  `mapstructure:"logging"`
	Export   ExportConfig   `mapstructure:"export"`
	Security SecurityConfig `mapstructure:"security"`
}

// SecurityConfig groups runtime-security-related settings.
type SecurityConfig struct {
	// CORSAllowedOrigins is a whitelist of origins allowed to call the API
	// from browsers. Empty list means no cross-origin browser access.
	CORSAllowedOrigins []string `mapstructure:"cors_allowed_origins"`

	// RateLimitRPS is the steady-state requests-per-second allowed per client IP.
	// Zero or negative disables the limiter (not recommended for production).
	RateLimitRPS float64 `mapstructure:"rate_limit_rps"`
	// RateLimitBurst is the bucket size for short bursts above RateLimitRPS.
	RateLimitBurst int `mapstructure:"rate_limit_burst"`

	// MaxRequestBodyBytes caps the JSON/form body size we accept. Default 1 MiB.
	MaxRequestBodyBytes int64 `mapstructure:"max_request_body_bytes"`

	// DebugErrors controls whether handlers include raw error text in 5xx
	// responses. Must NEVER be true in production (leaks schema / stack info).
	DebugErrors bool `mapstructure:"debug_errors"`
}

type ServerConfig struct {
	Port               int    `mapstructure:"port"`
	Host               string `mapstructure:"host"`
	ReadTimeoutSec     int    `mapstructure:"read_timeout_sec"`
	WriteTimeoutSec    int    `mapstructure:"write_timeout_sec"`
	ShutdownTimeoutSec int    `mapstructure:"shutdown_timeout_sec"`
	GracefulTimeoutSec int    `mapstructure:"graceful_timeout_sec"`
}

// ReadTimeout returns the read timeout as time.Duration
func (s *ServerConfig) ReadTimeout() time.Duration {
	return time.Duration(s.ReadTimeoutSec) * time.Second
}

// WriteTimeout returns the write timeout as time.Duration
func (s *ServerConfig) WriteTimeout() time.Duration {
	return time.Duration(s.WriteTimeoutSec) * time.Second
}

// ShutdownTimeout returns the shutdown timeout as time.Duration
func (s *ServerConfig) ShutdownTimeout() time.Duration {
	return time.Duration(s.ShutdownTimeoutSec) * time.Second
}

// GracefulTimeout returns the graceful timeout as time.Duration
func (s *ServerConfig) GracefulTimeout() time.Duration {
	return time.Duration(s.GracefulTimeoutSec) * time.Second
}

type DatabaseConfig struct {
	Host            string `mapstructure:"host"`
	Port            int    `mapstructure:"port"`
	Name            string `mapstructure:"name"`
	User            string `mapstructure:"user"`
	Password        string `mapstructure:"password"`
	SSLMode         string `mapstructure:"sslmode"`
	MaxOpenConns    int    `mapstructure:"max_open_conns"`
	MaxIdleConns    int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetime int    `mapstructure:"conn_max_lifetime_sec"`
	MigrateURL      string `mapstructure:"migrate_url"`
	MigratePath     string `mapstructure:"migrate_path"`
}

// DSN builds a libpq connection URL from DatabaseConfig values.
// It uses `postgres://` URL form with per-field `url.QueryEscape` so
// that special characters in the password (spaces, quotes, backslashes,
// `&`, `?`, etc.) cannot inject extra connection parameters. Using the
// key=value form would require manual libpq quoting, which is easy to
// get wrong — the URL form is safer.
func (d *DatabaseConfig) DSN() string {
	sslmode := d.SSLMode
	if sslmode == "" {
		sslmode = "require"
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(d.User, d.Password),
		Host:   d.Host + ":" + strconv.Itoa(d.Port),
		Path:   "/" + d.Name,
	}
	q := u.Query()
	q.Set("sslmode", sslmode)
	u.RawQuery = q.Encode()
	return u.String()
}

type KeycloakConfig struct {
	URL       string `mapstructure:"url"`
	Realm     string `mapstructure:"realm"`
	ClientID  string `mapstructure:"client_id"`
	AdminRole string `mapstructure:"admin_role"`
	JWKSURL   string `mapstructure:"jwks_url"` // optional override
	Issuer    string `mapstructure:"issuer"`
}

type LoggingConfig struct {
	Level      string `mapstructure:"level"`     // debug, info, warn, error
	Format     string `mapstructure:"format"`    // json, console
	Output     string `mapstructure:"output"`    // stdout, file
	FilePath   string `mapstructure:"file_path"` // if output=file
	TimeFormat string `mapstructure:"time_format"`
}

type ExportConfig struct {
	AllowUnauthenticated bool `mapstructure:"allow_unauthenticated"`
	RateLimitRPS         int  `mapstructure:"rate_limit_rps"`
	MaxKeysPerUser       int  `mapstructure:"max_keys_per_user"`
}

// Load reads configuration from file and environment
func Load(env, configPath string) (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("json")

	if configPath != "" {
		viper.AddConfigPath(configPath)
	}

	viper.AddConfigPath(".")
	viper.AddConfigPath("./config")

	// Environment-specific config
	if env != "" {
		viper.SetConfigName("config-" + env)
		viper.AddConfigPath(".")
	}

	// Environment variables override
	// Map database.port → DATABASE_PORT (with prefix)
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.SetEnvPrefix("SSH_KEY_STORE")
	viper.AutomaticEnv()

	// Defaults
	setDefaults()

	// Read config file (if exists)
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
		// Config file not found is OK, using defaults + env
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	// Workaround: Viper Unmarshal doesn't populate nested Database fields properly in some cases.
	// Fill them manually from viper if empty.
	if cfg.Database.Host == "" {
		cfg.Database.Host = viper.GetString("database.host")
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = viper.GetInt("database.port")
	}
	if cfg.Database.Name == "" {
		cfg.Database.Name = viper.GetString("database.name")
	}
	if cfg.Database.User == "" {
		cfg.Database.User = viper.GetString("database.user")
	}
	if cfg.Database.Password == "" {
		cfg.Database.Password = viper.GetString("database.password")
	}

	// Workaround: explicitly read Keycloak fields from Viper (same issue as Database)
	if cfg.Keycloak.URL == "" {
		cfg.Keycloak.URL = viper.GetString("keycloak.url")
	}
	if cfg.Keycloak.Realm == "" {
		cfg.Keycloak.Realm = viper.GetString("keycloak.realm")
	}
	if cfg.Keycloak.ClientID == "" {
		cfg.Keycloak.ClientID = viper.GetString("keycloak.client_id")
	}
	if cfg.Keycloak.AdminRole == "" {
		cfg.Keycloak.AdminRole = viper.GetString("keycloak.admin_role")
	}
	if cfg.Keycloak.JWKSURL == "" {
		cfg.Keycloak.JWKSURL = viper.GetString("keycloak.jwks_url")
	}

	// Build Keycloak issuer if not provided
	if cfg.Keycloak.Issuer == "" {
		cfg.Keycloak.Issuer = cfg.Keycloak.URL + "/realms/" + cfg.Keycloak.Realm
	}

	// Build JWKS URL if not provided
	if cfg.Keycloak.JWKSURL == "" {
		cfg.Keycloak.JWKSURL = cfg.Keycloak.Issuer + "/protocol/openid-connect/certs"
	}

	// Security: env variables are strings. For list-valued settings we accept
	// a comma-separated form like
	//   SSH_KEY_STORE_SECURITY_CORS_ALLOWED_ORIGINS="http://a,http://b"
	// Viper already parses JSON-config arrays, so only apply this when the
	// structured unmarshal produced an empty slice AND the env var is set.
	if len(cfg.Security.CORSAllowedOrigins) == 0 {
		if raw := viper.GetString("security.cors_allowed_origins"); raw != "" {
			parts := strings.Split(raw, ",")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				if s := strings.TrimSpace(p); s != "" {
					out = append(out, s)
				}
			}
			cfg.Security.CORSAllowedOrigins = out
		}
	}

	// Note: we intentionally do NOT create a zap logger here. The caller owns
	// logging configuration; this function is a pure loader. Creating a logger
	// per Load() call leaked file descriptors in tests that reload config.

	return &cfg, nil
}

func setDefaults() {
	viper.SetDefault("server.port", 8080)
	viper.SetDefault("server.host", "0.0.0.0")
	viper.SetDefault("server.read_timeout_sec", 30)
	viper.SetDefault("server.write_timeout_sec", 30)
	viper.SetDefault("server.shutdown_timeout_sec", 10)
	viper.SetDefault("server.graceful_timeout_sec", 5)

	// Default to `require` so that a misconfigured deployment doesn't
	// silently send credentials in plaintext. Local dev explicitly opts
	// out via config.json (sslmode=disable).
	viper.SetDefault("database.sslmode", "require")
	viper.SetDefault("database.max_open_conns", 25)
	viper.SetDefault("database.max_idle_conns", 10)
	viper.SetDefault("database.conn_max_lifetime_sec", 3600)

	viper.SetDefault("logging.level", "info")
	viper.SetDefault("logging.format", "json")
	viper.SetDefault("logging.output", "stdout")
	viper.SetDefault("logging.time_format", time.RFC3339)

	viper.SetDefault("export.allow_unauthenticated", true)
	viper.SetDefault("export.rate_limit_rps", 10)
	viper.SetDefault("export.max_keys_per_user", 5)

	// Security defaults: sane, conservative, production-ready.
	// CORS is deny-by-default — you must explicitly list allowed origins.
	viper.SetDefault("security.cors_allowed_origins", []string{})
	viper.SetDefault("security.rate_limit_rps", 20.0)
	viper.SetDefault("security.rate_limit_burst", 40)
	viper.SetDefault("security.max_request_body_bytes", 1<<20) // 1 MiB
	viper.SetDefault("security.debug_errors", false)
}

// MustLoad loads config or panics (used by main)
func MustLoad(env, configPath string) *Config {
	cfg, err := Load(env, configPath)
	if err != nil {
		panic("failed to load config: " + err.Error())
	}
	return cfg
}
