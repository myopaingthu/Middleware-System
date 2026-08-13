// Package postgres contains the PostgreSQL persistence layer: connection handling,
// schema migration and the repositories consumed by the services.
package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/myopaingthu/hospital-middleware/internal/config"
)

// Open connects to PostgreSQL, applies the pool settings and verifies the connection.
func Open(ctx context.Context, cfg config.DB, level slog.Level) (*gorm.DB, error) {
	gormLevel := gormlogger.Warn
	if level <= slog.LevelDebug {
		gormLevel = gormlogger.Info
	}

	db, err := gorm.Open(
		postgres.Open(cfg.DSN()),
		&gorm.Config{
			Logger:                 gormlogger.Default.LogMode(gormLevel),
			SkipDefaultTransaction: true,
			TranslateError:         true,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: opening connection: %w", err)
	}

	pool, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("postgres: accessing connection pool: %w", err)
	}

	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	pool.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	if err := pool.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("postgres: pinging database: %w", err)
	}

	return db, nil
}

// Close releases the underlying connection pool.
func Close(db *gorm.DB) error {
	pool, err := db.DB()
	if err != nil {
		return fmt.Errorf("postgres: accessing connection pool: %w", err)
	}

	if err := pool.Close(); err != nil {
		return fmt.Errorf("postgres: closing connection pool: %w", err)
	}

	return nil
}

// Ping reports whether the database is reachable, backing the readiness probe.
func Ping(ctx context.Context, db *gorm.DB) error {
	pool, err := db.DB()
	if err != nil {
		return fmt.Errorf("postgres: accessing connection pool: %w", err)
	}

	if err := pool.PingContext(ctx); err != nil {
		return fmt.Errorf("postgres: pinging database: %w", err)
	}

	return nil
}
