package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/middleware"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

const (
	testSecret = "a-test-secret-that-is-long-enough-32"
	testIssuer = "hospital-middleware-test"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	m.Run()
}

// protectedEngine mounts a route behind the auth middleware that echoes the scope the
// middleware derived, so the tests can assert what the handlers would receive.
func protectedEngine(t *testing.T) (*gin.Engine, *token.Manager) {
	t.Helper()

	tokens, err := token.New(testSecret, time.Hour, testIssuer)
	require.NoError(t, err)

	engine := gin.New()
	engine.Use(middleware.RequestID())

	protected := engine.Group("/protected")
	protected.Use(middleware.Auth(tokens))
	protected.GET("", func(c *gin.Context) {
		scope, ok := middleware.ScopeFrom(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "scope missing"})

			return
		}

		c.JSON(http.StatusOK, gin.H{
			"hospital_id":   scope.HospitalID,
			"hospital_code": scope.HospitalCode,
			"request_id":    middleware.RequestIDFrom(c),
		})
	})

	return engine, tokens
}

func TestAuth(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	engine, tokens := protectedEngine(t)

	accessToken, _, err := tokens.Generate(token.Claims{
		StaffID:      10,
		Username:     "somchai",
		HospitalID:   3,
		HospitalCode: "hospital-a",
	})
	must.NoError(err)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)

	must.Equal(http.StatusOK, recorder.Code)

	is.Contains(recorder.Body.String(), `"hospital_id":3`)
	is.Contains(recorder.Body.String(), `"hospital_code":"hospital-a"`)
	is.NotEmpty(recorder.Header().Get(middleware.HeaderRequestID))
}

func TestAuth_LowercaseScheme(t *testing.T) {
	engine, tokens := protectedEngine(t)

	accessToken, _, err := tokens.Generate(token.Claims{StaffID: 1, HospitalID: 1, HospitalCode: "hospital-a"})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "bearer "+accessToken)

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code, "the scheme is case-insensitive per RFC 7235")
}

func TestAuth_Rejects(t *testing.T) {
	engine, tokens := protectedEngine(t)

	expired, err := token.New(testSecret, time.Nanosecond, testIssuer)
	require.NoError(t, err)

	expiredToken, _, err := expired.Generate(token.Claims{StaffID: 1, HospitalID: 1})
	require.NoError(t, err)

	valid, _, err := tokens.Generate(token.Claims{StaffID: 1, HospitalID: 1, HospitalCode: "hospital-a"})
	require.NoError(t, err)

	tests := []struct {
		name   string
		header string
	}{
		{name: "no authorization header", header: ""},
		{name: "empty bearer", header: "Bearer "},
		{name: "wrong scheme", header: "Basic " + valid},
		{name: "raw token without scheme", header: valid},
		{name: "garbage token", header: "Bearer not-a-jwt"},
		{name: "tampered token", header: "Bearer " + valid[:len(valid)-4] + "aaaa"},
		{name: "expired token", header: "Bearer " + expiredToken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}

			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)

			is.Equal(http.StatusUnauthorized, recorder.Code)
			is.Contains(recorder.Body.String(), `"code":"unauthorized"`)
		})
	}
}

func TestScopeFrom_WithoutAuthentication(t *testing.T) {
	is := assert.New(t)

	engine := gin.New()
	engine.GET("/open", func(c *gin.Context) {
		_, hasClaims := middleware.ClaimsFrom(c)
		_, hasScope := middleware.ScopeFrom(c)

		c.JSON(http.StatusOK, gin.H{"claims": hasClaims, "scope": hasScope})
	})

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/open", nil))

	is.Equal(http.StatusOK, recorder.Code)
	is.Contains(recorder.Body.String(), `"claims":false`)
	is.Contains(recorder.Body.String(), `"scope":false`)
}

func TestRequestID_PropagatesIncomingHeader(t *testing.T) {
	engine, _ := protectedEngine(t)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set(middleware.HeaderRequestID, "trace-from-nginx")

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)

	assert.Equal(t, "trace-from-nginx", recorder.Header().Get(middleware.HeaderRequestID))
}
