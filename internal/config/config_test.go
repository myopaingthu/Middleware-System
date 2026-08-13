package config_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/config"
)

const validSecret = "a-secret-that-is-at-least-32-chars"

// setMinimalEnv sets only what Load requires; every other value falls back to its default.
func setMinimalEnv(t *testing.T) {
	t.Helper()

	t.Setenv("JWT_SECRET", validSecret)
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_NAME", "hospital_middleware")
}

func TestLoad_Defaults(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	setMinimalEnv(t)

	cfg, err := config.Load()
	must.NoError(err)

	is.Equal("development", cfg.App.Env)
	is.Equal(slog.LevelInfo, cfg.App.LogLevel)
	is.False(cfg.App.IsProduction())
	is.Equal(":8080", cfg.HTTP.Addr())
	is.Equal(time.Hour, cfg.JWT.TTL)
	is.Equal(25, cfg.DB.MaxOpenConns)
	is.Empty(cfg.HIS.BaseURLs)
}

func TestLoad_ReadsEnvironment(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	setMinimalEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("HTTP_PORT", "9000")
	t.Setenv("JWT_TTL", "15m")
	t.Setenv("DB_MAX_OPEN_CONNS", "50")
	t.Setenv("HIS_BASE_URLS", "hospital-a=http://mockhis:9090/, hospital-b=https://his-b.example.com")

	cfg, err := config.Load()
	must.NoError(err)

	is.True(cfg.App.IsProduction())
	is.Equal(slog.LevelDebug, cfg.App.LogLevel)
	is.Equal(":9000", cfg.HTTP.Addr())
	is.Equal(15*time.Minute, cfg.JWT.TTL)
	is.Equal(50, cfg.DB.MaxOpenConns)
	is.Equal("http://mockhis:9090", cfg.HIS.BaseURLs["hospital-a"], "trailing slashes are trimmed")
	is.Equal("https://his-b.example.com", cfg.HIS.BaseURLs["hospital-b"])
}

func TestLoad_IgnoresUnparseableValues(t *testing.T) {
	is := assert.New(t)

	setMinimalEnv(t)
	t.Setenv("JWT_TTL", "fifteen minutes")
	t.Setenv("DB_MAX_OPEN_CONNS", "many")
	t.Setenv("LOG_LEVEL", "chatty")

	cfg, err := config.Load()
	require.NoError(t, err)

	is.Equal(time.Hour, cfg.JWT.TTL)
	is.Equal(25, cfg.DB.MaxOpenConns)
	is.Equal(slog.LevelInfo, cfg.App.LogLevel)
}

func TestLoad_Rejects(t *testing.T) {
	tests := []struct {
		name            string
		env             map[string]string
		expectedMessage string
	}{
		{
			name:            "missing jwt secret",
			env:             map[string]string{"JWT_SECRET": ""},
			expectedMessage: "JWT_SECRET is required",
		},
		{
			name:            "short jwt secret",
			env:             map[string]string{"JWT_SECRET": "too-short"},
			expectedMessage: "JWT_SECRET must be at least 32 characters",
		},
		{
			name:            "missing database name",
			env:             map[string]string{"DB_NAME": ""},
			expectedMessage: "DB_HOST, DB_USER and DB_NAME are required",
		},
		{
			name:            "negative jwt ttl",
			env:             map[string]string{"JWT_TTL": "-1h"},
			expectedMessage: "JWT_TTL must be positive",
		},
		{
			name:            "zero connection pool",
			env:             map[string]string{"DB_MAX_OPEN_CONNS": "0"},
			expectedMessage: "DB_MAX_OPEN_CONNS must be at least 1",
		},
		{
			name:            "his base url without scheme",
			env:             map[string]string{"HIS_BASE_URLS": "hospital-a=mockhis:9090"},
			expectedMessage: "must start with http:// or https://",
		},
		{
			name:            "negative his timeout",
			env:             map[string]string{"HIS_TIMEOUT": "-5s"},
			expectedMessage: "HIS_TIMEOUT must be positive",
		},
		{
			name: "several problems are reported together",
			env: map[string]string{
				"JWT_SECRET":        "too-short",
				"HIS_TIMEOUT":       "-5s",
				"DB_MAX_OPEN_CONNS": "0",
			},
			expectedMessage: "JWT_SECRET must be at least 32 characters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setMinimalEnv(t)

			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			_, err := config.Load()

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedMessage)
		})
	}
}

func TestDB_DSN(t *testing.T) {
	setMinimalEnv(t)
	t.Setenv("DB_PASSWORD", "p@ss word/with:reserved")
	t.Setenv("DB_SSLMODE", "require")

	cfg, err := config.Load()
	require.NoError(t, err)

	assert.Equal(
		t,
		"host=postgres port=5432 user=postgres password=p@ss word/with:reserved "+
			"dbname=hospital_middleware sslmode=require",
		cfg.DB.DSN(),
	)
}
