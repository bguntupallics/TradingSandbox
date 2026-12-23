package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// Server
	Port   int    `env:"PORT" envDefault:"8080"`
	AppEnv string `env:"APP_ENV" envDefault:"dev"`

	// Database (dev style)
	PostgresURL      string `env:"POSTGRES_URL" envDefault:""`
	PostgresUser     string `env:"POSTGRES_USER" envDefault:"postgres"`
	PostgresPassword string `env:"POSTGRES_PASSWORD" envDefault:"postgres"`
	PostgresDB       string `env:"POSTGRES_DB" envDefault:"tradingsandbox"`

	// Database (prod style - RDS)
	RDSHostname string `env:"RDS_HOSTNAME" envDefault:""`
	RDSPort     string `env:"RDS_PORT" envDefault:"5432"`
	RDSDBName   string `env:"RDS_DB_NAME" envDefault:""`
	RDSUsername string `env:"RDS_USERNAME" envDefault:""`
	RDSPassword string `env:"RDS_PASSWORD" envDefault:""`

	// DB Pool
	DBMaxOpenConns int `env:"DB_MAX_OPEN_CONNS" envDefault:"5"`
	DBMaxIdleConns int `env:"DB_MAX_IDLE_CONNS" envDefault:"2"`

	// JWT
	JWTSecret       string `env:"JWT_SECRET,required"`
	JWTExpirationMs int64  `env:"JWT_EXPIRATION_MS" envDefault:"3600000"`

	// Admin seed
	AdminUsername  string `env:"ADMIN_USERNAME" envDefault:"admin"`
	AdminPassword  string `env:"ADMIN_PASSWORD" envDefault:"changeme"`
	AdminFirstName string `env:"ADMIN_FIRST_NAME" envDefault:"Admin"`
	AdminLastName  string `env:"ADMIN_LAST_NAME" envDefault:"User"`
	AdminEmail     string `env:"ADMIN_EMAIL" envDefault:"admin@example.com"`

	// FastAPI
	FastAPIBaseURL  string `env:"FASTAPI_BASE_URL" envDefault:"http://localhost:8000"`
	FastAPIAccessKey string `env:"FASTAPI_ACCESS_KEY" envDefault:""`

	// Frontend / Backend URLs
	FrontendURL string `env:"APP_FRONTEND_URL" envDefault:"http://localhost:5173"`
	BackendURL  string `env:"APP_BACKEND_URL" envDefault:"http://localhost:8080"`

	// Cookie
	CookieSecure bool   `env:"APP_COOKIE_SECURE" envDefault:"false"`
	CookieDomain string `env:"APP_COOKIE_DOMAIN" envDefault:""`

	// Google OAuth2
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID" envDefault:""`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET" envDefault:""`

	// Rate limiting (IP-based, for auth endpoints)
	RateLimitMaxRequests int   `env:"RATE_LIMIT_MAX_REQUESTS" envDefault:"10"`
	RateLimitWindowMs    int64 `env:"RATE_LIMIT_WINDOW_MS" envDefault:"60000"`

	// Rate limiting (per-user, for authenticated endpoints)
	UserRateLimitMaxRequests int   `env:"USER_RATE_LIMIT_MAX_REQUESTS" envDefault:"300"`
	UserRateLimitWindowMs    int64 `env:"USER_RATE_LIMIT_WINDOW_MS" envDefault:"60000"`

	// CORS
	CORSAllowedOrigins []string `env:"CORS_ALLOWED_ORIGINS" envSeparator:"," envDefault:"http://localhost:5173,http://127.0.0.1:5173"`

	// Trust proxy
	TrustProxy bool `env:"TRUST_PROXY" envDefault:"false"`
}

func (c *Config) DSN() string {
	// If RDS hostname is set (prod), build DSN from RDS vars
	if c.RDSHostname != "" {
		return fmt.Sprintf(
			"postgres://%s:%s@%s:%s/%s?sslmode=disable",
			c.RDSUsername, c.RDSPassword, c.RDSHostname, c.RDSPort, c.RDSDBName,
		)
	}
	// If a full POSTGRES_URL is set, use it (but it might be JDBC format)
	if c.PostgresURL != "" {
		return c.PostgresURL
	}
	// Default: build from individual vars (dev)
	return fmt.Sprintf(
		"postgres://%s:%s@localhost:5432/%s?sslmode=disable",
		c.PostgresUser, c.PostgresPassword, c.PostgresDB,
	)
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	return cfg, nil
}
