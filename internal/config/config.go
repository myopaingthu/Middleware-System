// Package config loads and validates the whole runtime configuration from the
// environment, following the 12-factor convention.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the fully validated runtime configuration. It is built once at startup
// so no other package has to reach for the environment.
type Config struct {
	App  App
	HTTP HTTP
	DB   DB
	JWT  JWT
	HIS  HIS
}

// App identifies the running service and how loudly it logs.
type App struct {
	Name     string
	Env      string
	LogLevel slog.Level
}

// IsProduction reports whether the service runs with production defaults.
func (a App) IsProduction() bool { return a.Env == "production" }

// HTTP holds the listener settings and the timeouts that bound every request.
type HTTP struct {
	Port            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

// Addr is the listen address of the HTTP server.
func (h HTTP) Addr() string { return ":" + h.Port }

// DB holds the PostgreSQL coordinates and the connection pool limits.
type DB struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// DSN renders a lib/pq style connection string. Values are passed as separate
// key=value pairs rather than a URL so passwords with reserved characters survive.
func (d DB) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		d.Host,
		d.Port,
		d.User,
		d.Password,
		d.Name,
		d.SSLMode,
	)
}

// JWT holds the signing key and lifetime of the staff access tokens.
type JWT struct {
	Secret string
	TTL    time.Duration
	Issuer string
}

// HIS holds one base URL per hospital code. A hospital absent from the map has no
// upstream system and its staff cannot run HIS lookups.
type HIS struct {
	BaseURLs   map[string]string
	Timeout    time.Duration
	MaxRetries int
}

// minSecretLength is the shortest HS256 secret we accept; shorter keys weaken the MAC.
const minSecretLength = 32

// Load reads the environment, applies defaults and validates the result. It returns
// every problem at once so a misconfigured deployment fails on the first boot.
func Load() (Config, error) {
	cfg := Config{
		App: App{
			Name:     env("APP_NAME", "hospital-middleware"),
			Env:      env("APP_ENV", "development"),
			LogLevel: parseLogLevel(env("LOG_LEVEL", "info")),
		},
		HTTP: HTTP{
			Port:            env("HTTP_PORT", "8080"),
			ReadTimeout:     envDuration("HTTP_READ_TIMEOUT", 10*time.Second),
			WriteTimeout:    envDuration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:     envDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: envDuration("HTTP_SHUTDOWN_TIMEOUT", 15*time.Second),
		},
		// The database coordinates have no defaults on purpose: a wrong-but-plausible
		// fallback would let the service start and then fail on the first request.
		DB: DB{
			Host:            env("DB_HOST", ""),
			Port:            env("DB_PORT", "5432"),
			User:            env("DB_USER", ""),
			Password:        env("DB_PASSWORD", ""),
			Name:            env("DB_NAME", ""),
			SSLMode:         env("DB_SSLMODE", "disable"),
			MaxOpenConns:    envInt("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    envInt("DB_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: envDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),
			ConnMaxIdleTime: envDuration("DB_CONN_MAX_IDLE_TIME", time.Minute),
		},
		JWT: JWT{
			Secret: env("JWT_SECRET", ""),
			TTL:    envDuration("JWT_TTL", time.Hour),
			Issuer: env("JWT_ISSUER", "hospital-middleware"),
		},
		HIS: HIS{
			BaseURLs:   parseBaseURLs(env("HIS_BASE_URLS", "")),
			Timeout:    envDuration("HIS_TIMEOUT", 5*time.Second),
			MaxRetries: envInt("HIS_MAX_RETRIES", 2),
		},
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// validate reports every problem at once, so a misconfigured deployment is fixed in
// one pass instead of one restart per mistake.
func (c Config) validate() error {
	problems := make([]error, 0)

	if c.HTTP.Port == "" {
		problems = append(problems, errors.New("config: HTTP_PORT must not be empty"))
	}

	problems = append(problems, c.DB.validate()...)
	problems = append(problems, c.JWT.validate()...)
	problems = append(problems, c.HIS.validate()...)

	return errors.Join(problems...)
}

func (d DB) validate() []error {
	var problems []error

	if d.Name == "" || d.User == "" || d.Host == "" {
		problems = append(problems, errors.New("config: DB_HOST, DB_USER and DB_NAME are required"))
	}

	if d.MaxOpenConns < 1 {
		problems = append(problems, errors.New("config: DB_MAX_OPEN_CONNS must be at least 1"))
	}

	return problems
}

func (j JWT) validate() []error {
	var problems []error

	switch {
	case j.Secret == "":
		problems = append(problems, errors.New("config: JWT_SECRET is required"))
	case len(j.Secret) < minSecretLength:
		problems = append(problems, fmt.Errorf("config: JWT_SECRET must be at least %d characters", minSecretLength))
	}

	if j.TTL <= 0 {
		problems = append(problems, errors.New("config: JWT_TTL must be positive"))
	}

	return problems
}

func (h HIS) validate() []error {
	var problems []error

	if h.Timeout <= 0 {
		problems = append(problems, errors.New("config: HIS_TIMEOUT must be positive"))
	}

	if h.MaxRetries < 0 {
		problems = append(problems, errors.New("config: HIS_MAX_RETRIES must not be negative"))
	}

	for code, baseURL := range h.BaseURLs {
		if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
			problems = append(problems, fmt.Errorf("config: HIS base url for %q must start with http:// or https://", code))
		}
	}

	return problems
}

// parseBaseURLs reads "code=url,code=url" into a map.
func parseBaseURLs(raw string) map[string]string {
	urls := map[string]string{}

	for entry := range strings.SplitSeq(raw, ",") {
		code, baseURL, found := strings.Cut(strings.TrimSpace(entry), "=")
		if !found {
			continue
		}

		code = strings.TrimSpace(code)
		baseURL = strings.TrimSuffix(strings.TrimSpace(baseURL), "/")

		if code != "" && baseURL != "" {
			urls[code] = baseURL
		}
	}

	return urls
}

func parseLogLevel(raw string) slog.Level {
	level := slog.LevelInfo

	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	return level
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}

	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(env(key, ""))
	if err != nil {
		return fallback
	}

	return value
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(env(key, ""))
	if err != nil {
		return fallback
	}

	return value
}
