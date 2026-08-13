package handler_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHealth_Live(t *testing.T) {
	is := assert.New(t)

	server := newTestServer(t)
	server.ready = func(context.Context) error { return errors.New("database down") }

	recorder := server.do(t, request{method: http.MethodGet, path: "/healthz"})

	is.Equal(http.StatusOK, recorder.Code, "liveness must not depend on the database")
	is.Contains(recorder.Body.String(), `"status":"ok"`)
}

func TestHealth_Ready(t *testing.T) {
	tests := []struct {
		name           string
		ping           func(context.Context) error
		expectedStatus int
	}{
		{
			name:           "database reachable",
			ping:           func(context.Context) error { return nil },
			expectedStatus: http.StatusOK,
		},
		{
			name:           "database unreachable",
			ping:           func(context.Context) error { return errors.New("connection refused") },
			expectedStatus: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t)
			server.ready = tt.ping

			recorder := server.do(t, request{method: http.MethodGet, path: "/readyz"})

			assert.Equal(t, tt.expectedStatus, recorder.Code)
		})
	}
}
