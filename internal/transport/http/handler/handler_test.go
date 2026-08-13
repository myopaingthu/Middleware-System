package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/handler"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/middleware"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

const (
	testSecret = "a-test-secret-that-is-long-enough-32"
	testIssuer = "hospital-middleware-test"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	dto.UseJSONFieldNames()

	m.Run()
}

type mockAuthService struct {
	mock.Mock
}

func (m *mockAuthService) Register(ctx context.Context, in auth.RegisterInput) (auth.Account, error) {
	args := m.Called(ctx, in)

	return args.Get(0).(auth.Account), args.Error(1)
}

func (m *mockAuthService) Login(ctx context.Context, in auth.LoginInput) (auth.Session, error) {
	args := m.Called(ctx, in)

	return args.Get(0).(auth.Session), args.Error(1)
}

type mockPatientService struct {
	mock.Mock
}

func (m *mockPatientService) Search(
	ctx context.Context,
	scope patient.Scope,
	filter domain.PatientFilter,
) (patient.SearchResult, error) {
	args := m.Called(ctx, scope, filter)

	return args.Get(0).(patient.SearchResult), args.Error(1)
}

func (m *mockPatientService) SyncFromHIS(
	ctx context.Context,
	scope patient.Scope,
	id string,
) (domain.Patient, error) {
	args := m.Called(ctx, scope, id)

	return args.Get(0).(domain.Patient), args.Error(1)
}

type testServer struct {
	engine      *gin.Engine
	auth        *mockAuthService
	patients    *mockPatientService
	accessToken string
	ready       func(ctx context.Context) error
}

// newTestServer wires the handlers behind the real authentication middleware, so the
// tests exercise the same protection the production router applies.
func newTestServer(t *testing.T) *testServer {
	t.Helper()

	authService := &mockAuthService{}
	patientService := &mockPatientService{}

	server := &testServer{
		auth:     authService,
		patients: patientService,
		ready:    func(context.Context) error { return nil },
	}

	tokens, err := token.New(testSecret, time.Hour, testIssuer)
	require.NoError(t, err)

	accessToken, _, err := tokens.Generate(token.Claims{
		StaffID:      10,
		Username:     "somchai",
		HospitalID:   1,
		HospitalCode: "hospital-a",
	})
	require.NoError(t, err)

	server.accessToken = accessToken

	staffHandler := handler.NewStaff(authService)
	patientHandler := handler.NewPatient(patientService)
	healthHandler := handler.NewHealth(func(ctx context.Context) error { return server.ready(ctx) })

	engine := gin.New()
	engine.GET("/healthz", healthHandler.Live)
	engine.GET("/readyz", healthHandler.Ready)
	engine.POST("/staff/create", staffHandler.Create)
	engine.POST("/staff/login", staffHandler.Login)

	protected := engine.Group("/patient")
	protected.Use(middleware.Auth(tokens))
	protected.GET("/search", patientHandler.SearchByQuery)
	protected.POST("/search", patientHandler.Search)
	protected.GET("/his/:id", patientHandler.SyncFromHIS)

	server.engine = engine

	t.Cleanup(func() {
		authService.AssertExpectations(t)
		patientService.AssertExpectations(t)
	})

	return server
}

type request struct {
	method string
	path   string
	body   string
	token  string
}

func (s *testServer) do(t *testing.T, req request) *httptest.ResponseRecorder {
	t.Helper()

	var body io.Reader
	if req.body != "" {
		body = strings.NewReader(req.body)
	}

	httpReq := httptest.NewRequest(req.method, req.path, body)
	httpReq.Header.Set("Content-Type", "application/json")

	if req.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+req.token)
	}

	recorder := httptest.NewRecorder()
	s.engine.ServeHTTP(recorder, httpReq)

	return recorder
}

// authenticated issues a request carrying the valid staff token.
func (s *testServer) authenticated(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	return s.do(t, request{method: method, path: path, body: body, token: s.accessToken})
}

func decodeData[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()

	var envelope struct {
		Data T               `json:"data"`
		Meta json.RawMessage `json:"meta"`
	}

	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))

	return envelope.Data
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"details"`
}

func decodeError(t *testing.T, recorder *httptest.ResponseRecorder) errorBody {
	t.Helper()

	var envelope struct {
		Error errorBody `json:"error"`
	}

	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))

	return envelope.Error
}
