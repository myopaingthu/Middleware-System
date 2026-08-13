package router_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/handler"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/router"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	m.Run()
}

// newRouter builds the production route table over handlers with no live
// dependencies, which is enough to assert the routing and middleware wiring.
func newRouter(t *testing.T) *gin.Engine {
	t.Helper()

	tokens, err := token.New("a-test-secret-that-is-long-enough-32", time.Hour, "test-issuer")
	require.NoError(t, err)

	engine, err := router.New(router.Deps{
		Config:      config.Config{App: config.App{Env: "test"}},
		Logger:      slog.New(slog.DiscardHandler),
		TokenParser: tokens,
		Staff:       handler.NewStaff(nil),
		Patient:     handler.NewPatient(nil),
		Health:      handler.NewHealth(func(context.Context) error { return nil }),
	})
	require.NoError(t, err)

	return engine
}

func TestNew_RegistersTheAssignmentRoutes(t *testing.T) {
	routes := map[string]bool{}
	for _, route := range newRouter(t).Routes() {
		routes[route.Method+" "+route.Path] = true
	}

	for _, expected := range []string{
		"POST /staff/create",
		"POST /staff/login",
		"GET /patient/search",
		"POST /patient/search",
		"GET /patient/his/:id",
		"GET /healthz",
		"GET /readyz",
	} {
		assert.True(t, routes[expected], "route %q must be registered", expected)
	}
}

func TestNew_ProtectsPatientRoutes(t *testing.T) {
	engine := newRouter(t)

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "search by query", method: http.MethodGet, path: "/patient/search"},
		{name: "search by body", method: http.MethodPost, path: "/patient/search"},
		{name: "hospital information system lookup", method: http.MethodGet, path: "/patient/his/123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, httptest.NewRequest(tt.method, tt.path, nil))

			// A nil service would panic if the request ever reached the handler, so a
			// 401 also proves the middleware stopped it first.
			assert.Equal(t, http.StatusUnauthorized, recorder.Code)
		})
	}
}

func TestNew_HealthProbesAreOpen(t *testing.T) {
	engine := newRouter(t)

	for _, path := range []string{"/healthz", "/readyz"} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		assert.Equal(t, http.StatusOK, recorder.Code, path)
	}
}

func TestNew_UnknownRouteUsesTheErrorEnvelope(t *testing.T) {
	is := assert.New(t)

	recorder := httptest.NewRecorder()
	newRouter(t).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))

	is.Equal(http.StatusNotFound, recorder.Code)
	is.JSONEq(`{"error":{"code":"not_found","message":"route not found"}}`, recorder.Body.String())
}

func TestNew_ServesTheOpenAPISpecification(t *testing.T) {
	recorder := httptest.NewRecorder()
	newRouter(t).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Hospital Middleware API")
}
