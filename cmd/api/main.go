// Command api runs the hospital middleware HTTP service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/hisclient"
	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/handler"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/router"
	"github.com/myopaingthu/hospital-middleware/pkg/hasher"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

// version is stamped at build time via -ldflags.
var version = "dev"

// @title                       Hospital Middleware API
// @version                     1.0
// @description                 Middleware that lets hospital staff search patient records coming from Hospital Information Systems (HIS). A staff member only ever sees the patients of their own hospital.
// @BasePath                    /
// @schemes                     http https
// @securityDefinitions.apikey  Bearer
// @in                          header
// @name                        Authorization
func main() {
	if err := run(); err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading configuration: %w", err)
	}

	logger := newLogger(cfg)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DB, cfg.App.LogLevel)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer closeDatabase(db, logger)

	if err := postgres.Migrate(ctx, db, logger); err != nil {
		return fmt.Errorf("migrating database: %w", err)
	}

	if err := postgres.SeedHospitals(ctx, db); err != nil {
		return fmt.Errorf("seeding hospitals: %w", err)
	}

	engine, err := buildRouter(cfg, logger, db)
	if err != nil {
		return fmt.Errorf("building router: %w", err)
	}

	server := &http.Server{
		Addr:              cfg.HTTP.Addr(),
		Handler:           engine,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		ReadHeaderTimeout: cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	return serve(ctx, server, cfg, logger)
}

// buildRouter wires the dependency graph by hand: repositories, then services, then
// handlers. Constructor injection keeps the graph visible in one readable place.
func buildRouter(cfg config.Config, logger *slog.Logger, db *gorm.DB) (*gin.Engine, error) {
	hospitals := postgres.NewHospitalRepository(db)
	staffRepo := postgres.NewStaffRepository(db)
	patients := postgres.NewPatientRepository(db)

	tokens, err := token.New(cfg.JWT.Secret, cfg.JWT.TTL, cfg.JWT.Issuer)
	if err != nil {
		return nil, fmt.Errorf("building token manager: %w", err)
	}

	authService, err := auth.New(staffRepo, hospitals, hasher.NewBcrypt(hasher.DefaultCost), tokens)
	if err != nil {
		return nil, fmt.Errorf("building auth service: %w", err)
	}

	his := hisclient.New(cfg.HIS)
	patientService := patient.New(patients, his)

	logger.Info("hospital information systems configured", "hospitals", len(cfg.HIS.BaseURLs))

	return router.New(router.Deps{
		Config:      cfg,
		Logger:      logger,
		TokenParser: tokens,
		Staff:       handler.NewStaff(authService),
		Patient:     handler.NewPatient(patientService),
		Health: handler.NewHealth(func(ctx context.Context) error {
			return postgres.Ping(ctx, db)
		}),
	})
}

func newLogger(cfg config.Config) *slog.Logger {
	jsonHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.App.LogLevel})

	return slog.New(jsonHandler).With("service", cfg.App.Name, "version", version)
}

func closeDatabase(db *gorm.DB, logger *slog.Logger) {
	if err := postgres.Close(db); err != nil {
		logger.Error("closing database", "error", err)
	}
}

// serve runs the server until the context is cancelled, then drains in-flight
// requests within the shutdown budget.
func serve(ctx context.Context, server *http.Server, cfg config.Config, logger *slog.Logger) error {
	errs := make(chan error, 1)

	go func() {
		logger.Info("http server listening", "addr", server.Addr, "env", cfg.App.Env)

		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- fmt.Errorf("serving http: %w", err)

			return
		}

		errs <- nil
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received", "timeout", cfg.HTTP.ShutdownTimeout.String())
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down http server: %w", err)
	}

	return nil
}
