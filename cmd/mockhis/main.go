// Command mockhis is a stand-in for a hospital information system.
package main

import (
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "mock-his")

	gin.SetMode(gin.ReleaseMode)

	port := os.Getenv("MOCK_HIS_PORT")
	if port == "" {
		port = "9090"
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           newEngine(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info("mock hospital information system listening", "addr", server.Addr)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("mock his stopped", "error", err)
		os.Exit(1)
	}
}
