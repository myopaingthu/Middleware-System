package response_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	m.Run()
}

func newContext() (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	return c, recorder
}

func TestNewMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		page               int
		perPage            int
		total              int64
		expectedTotalPages int
	}{
		{name: "exact fit", page: 1, perPage: 10, total: 30, expectedTotalPages: 3},
		{name: "partial last page", page: 1, perPage: 10, total: 31, expectedTotalPages: 4},
		{name: "no results", page: 1, perPage: 10, total: 0, expectedTotalPages: 0},
		{name: "single result", page: 1, perPage: 20, total: 1, expectedTotalPages: 1},
		{name: "zero page size", page: 1, perPage: 0, total: 5, expectedTotalPages: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			meta := response.NewMeta(tt.page, tt.perPage, tt.total)

			assert.Equal(t, tt.expectedTotalPages, meta.TotalPages)
		})
	}
}

func TestOK(t *testing.T) {
	t.Parallel()

	c, recorder := newContext()
	response.OK(c, map[string]string{"hello": "world"})

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"data":{"hello":"world"}}`, recorder.Body.String())
}

func TestCreated(t *testing.T) {
	t.Parallel()

	c, recorder := newContext()
	response.Created(c, map[string]int{"id": 1})

	assert.Equal(t, http.StatusCreated, recorder.Code)
	assert.JSONEq(t, `{"data":{"id":1}}`, recorder.Body.String())
}

func TestPaginated(t *testing.T) {
	t.Parallel()

	c, recorder := newContext()
	response.Paginated(c, []string{}, response.NewMeta(2, 10, 25))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(
		t,
		`{"data":[],"meta":{"page":2,"per_page":10,"total":25,"total_pages":3}}`,
		recorder.Body.String(),
	)
}

func TestFail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		err            error
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "validation error",
			err:            domain.NewValidationError("username", "must not be empty"),
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "wrapped validation error",
			err:            fmt.Errorf("registering staff: %w", domain.NewValidationError("password", "too short")),
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "invalid credentials",
			err:            domain.ErrInvalidCredentials,
			expectedStatus: http.StatusUnauthorized,
			expectedCode:   response.CodeInvalidCredentials,
		},
		{
			name:           "expired token",
			err:            token.ErrExpiredToken,
			expectedStatus: http.StatusUnauthorized,
			expectedCode:   response.CodeUnauthorized,
		},
		{
			name:           "invalid token",
			err:            fmt.Errorf("parsing: %w", token.ErrInvalidToken),
			expectedStatus: http.StatusUnauthorized,
			expectedCode:   response.CodeUnauthorized,
		},
		{
			name:           "duplicate staff",
			err:            domain.ErrStaffAlreadyExists,
			expectedStatus: http.StatusConflict,
			expectedCode:   response.CodeConflict,
		},
		{
			name:           "unknown hospital",
			err:            domain.ErrHospitalNotFound,
			expectedStatus: http.StatusUnprocessableEntity,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "patient not found",
			err:            domain.ErrPatientNotFound,
			expectedStatus: http.StatusNotFound,
			expectedCode:   response.CodeNotFound,
		},
		{
			name:           "his not configured",
			err:            domain.ErrHISNotConfigured,
			expectedStatus: http.StatusUnprocessableEntity,
			expectedCode:   response.CodeHISNotConfigured,
		},
		{
			name:           "his unavailable",
			err:            fmt.Errorf("fetching: %w", domain.ErrHISUnavailable),
			expectedStatus: http.StatusBadGateway,
			expectedCode:   response.CodeUpstreamFailure,
		},
		{
			name:           "his bad response",
			err:            domain.ErrHISBadResponse,
			expectedStatus: http.StatusBadGateway,
			expectedCode:   response.CodeUpstreamFailure,
		},
		{
			name:           "unknown error becomes a generic 500",
			err:            errors.New("pq: relation \"patients\" does not exist"),
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   response.CodeInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			c, recorder := newContext()
			response.Fail(c, tt.err)

			is.Equal(tt.expectedStatus, recorder.Code)
			is.Contains(recorder.Body.String(), `"code":"`+tt.expectedCode+`"`)
			is.True(c.IsAborted())
			is.Len(c.Errors, 1, "the error must be recorded once for the logging middleware")
		})
	}
}

func TestFail_DoesNotLeakInternalDetail(t *testing.T) {
	t.Parallel()

	c, recorder := newContext()
	response.Fail(c, errors.New("pq: password authentication failed for user \"postgres\""))

	assert.NotContains(t, recorder.Body.String(), "postgres")
}

func TestFailWith(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	c, recorder := newContext()
	response.FailWith(
		c,
		http.StatusBadRequest,
		response.CodeValidation,
		"request validation failed",
		[]response.FieldError{{Field: "email", Message: "must be a valid email address"}},
	)

	is.Equal(http.StatusBadRequest, recorder.Code)
	is.JSONEq(
		`{"error":{"code":"validation_error","message":"request validation failed",
			"details":[{"field":"email","message":"must be a valid email address"}]}}`,
		recorder.Body.String(),
	)
	is.True(c.IsAborted())
}
