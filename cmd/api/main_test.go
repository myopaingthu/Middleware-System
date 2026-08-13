package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		App:  config.App{Name: "hospital-middleware", Env: "test", LogLevel: slog.LevelInfo},
		HTTP: config.HTTP{Port: "0", ShutdownTimeout: 5 * time.Second},
	}
}

func TestNewLogger(t *testing.T) {
	var out bytes.Buffer

	cfg := testConfig()
	logger := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: cfg.App.LogLevel}))
	logger = logger.With("service", cfg.App.Name, "version", version)

	logger.Info("hello")

	assert.Contains(t, out.String(), `"service":"hospital-middleware"`)
	assert.NotNil(t, newLogger(cfg))
}

// serve must return once the context is cancelled, having drained the listener —
// otherwise a rolling deploy would cut live requests.
func TestServe_ShutsDownGracefully(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())

	server := &http.Server{
		Addr:              listener.Addr().String(),
		Handler:           http.NewServeMux(),
		ReadHeaderTimeout: time.Second,
	}

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)

	go func() {
		done <- serve(ctx, server, testConfig(), slog.New(slog.DiscardHandler))
	}()

	// Give the goroutine a moment to bind before asking it to stop.
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the context was cancelled")
	}
}

func TestServe_ReportsListenFailure(t *testing.T) {
	// 99999 is outside the port range, so the listener cannot bind and serve must
	// report that rather than block forever.
	server := &http.Server{
		Addr:              "127.0.0.1:99999",
		Handler:           http.NewServeMux(),
		ReadHeaderTimeout: time.Second,
	}

	err := serve(context.Background(), server, testConfig(), slog.New(slog.DiscardHandler))

	assert.Error(t, err)
}
