package middleware_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/middleware"
)

func TestRecovery(t *testing.T) {
	is := assert.New(t)

	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.Logger(logger), middleware.Recovery(logger))
	engine.GET("/boom", func(*gin.Context) {
		panic("database driver exploded")
	})

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/boom", nil))

	is.Equal(http.StatusInternalServerError, recorder.Code)
	is.Contains(recorder.Body.String(), `"code":"internal_error"`)
	is.NotContains(recorder.Body.String(), "database driver exploded", "the panic detail stays server-side")
	is.Contains(logs.String(), "database driver exploded", "the panic detail must reach the logs")
}

func TestLogger_RecordsRequests(t *testing.T) {
	is := assert.New(t)

	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.Logger(logger))
	engine.GET("/patient/his/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/patient/his/1234567890123", nil))

	is.Equal(http.StatusOK, recorder.Code)
	is.Contains(logs.String(), `"route":"/patient/his/:id"`)
	is.NotContains(logs.String(), "1234567890123", "identifiers must not be written to the logs")
}
