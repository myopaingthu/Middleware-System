package handler_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// scopeOfTestToken matches the claims newTestServer signs into the access token.
var scopeOfTestToken = patient.Scope{HospitalID: 1, HospitalCode: "hospital-a"}

func storedPatient() domain.Patient {
	dob := time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)

	return domain.Patient{
		ID:          7,
		HospitalID:  1,
		FirstNameTH: "สมชาย",
		LastNameTH:  "ใจดี",
		FirstNameEN: "Somchai",
		LastNameEN:  "Jaidee",
		DateOfBirth: &dob,
		PatientHN:   "HN-000123",
		NationalID:  "1234567890123",
		PhoneNumber: "0812345678",
		Email:       "somchai@example.com",
		Gender:      domain.GenderMale,
	}
}

func TestPatient_Search(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	server := newTestServer(t)
	server.patients.On("Search", mock.Anything, scopeOfTestToken, mock.MatchedBy(
		func(filter domain.PatientFilter) bool {
			return filter.FirstName == "Somchai" && filter.NationalID == "1234567890123"
		},
	)).Return(patient.SearchResult{
		Patients: []domain.Patient{storedPatient()},
		Total:    1,
		Page:     1,
		PerPage:  20,
	}, nil).Once()

	recorder := server.authenticated(
		t,
		http.MethodPost,
		"/patient/search",
		`{"first_name":"Somchai","national_id":"1234567890123"}`,
	)

	must.Equal(http.StatusOK, recorder.Code)

	patients := decodeData[[]dto.PatientResponse](t, recorder)
	must.Len(patients, 1)

	is.Equal("HN-000123", patients[0].PatientHN)
	is.Equal("1990-05-21", patients[0].DateOfBirth)
	is.Equal("M", patients[0].Gender)
	is.Contains(recorder.Body.String(), `"total":1`)
}

func TestPatient_Search_QueryString(t *testing.T) {
	is := assert.New(t)

	server := newTestServer(t)
	server.patients.On("Search", mock.Anything, scopeOfTestToken, mock.MatchedBy(
		func(filter domain.PatientFilter) bool {
			return filter.LastName == "Jaidee" &&
				filter.Page == 2 &&
				filter.PerPage == 5 &&
				filter.DateOfBirth != nil
		},
	)).Return(patient.SearchResult{Patients: []domain.Patient{}, Total: 0, Page: 2, PerPage: 5}, nil).Once()

	recorder := server.authenticated(
		t,
		http.MethodGet,
		"/patient/search?last_name=Jaidee&date_of_birth=1990-05-21&page=2&per_page=5",
		"",
	)

	is.Equal(http.StatusOK, recorder.Code)
	is.Contains(recorder.Body.String(), `"data":[]`, "an empty page must serialize as a list, not null")
}

func TestPatient_Search_EmptyBodyMatchesEveryPatientOfTheHospital(t *testing.T) {
	server := newTestServer(t)
	server.patients.On("Search", mock.Anything, scopeOfTestToken, mock.MatchedBy(
		func(filter domain.PatientFilter) bool {
			return filter == domain.PatientFilter{Page: 1, PerPage: 20}
		},
	)).Return(patient.SearchResult{Patients: []domain.Patient{}, Page: 1, PerPage: 20}, nil).Once()

	recorder := server.authenticated(t, http.MethodPost, "/patient/search", "")

	assert.Equal(t, http.StatusOK, recorder.Code)
}

func TestPatient_Search_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		path    string
		body    string
		message string
	}{
		{
			name:   "malformed json body",
			method: http.MethodPost,
			path:   "/patient/search",
			body:   `{"first_name":`,
		},
		{
			name:   "invalid date format",
			method: http.MethodGet,
			path:   "/patient/search?date_of_birth=21-05-1990",
		},
		{
			name:    "page size beyond the maximum",
			method:  http.MethodGet,
			path:    "/patient/search?per_page=1000",
			message: "must be at most 100",
		},
		{
			name:   "negative page",
			method: http.MethodGet,
			path:   "/patient/search?page=-1",
		},
		{
			name:   "non numeric page",
			method: http.MethodGet,
			path:   "/patient/search?page=first",
		},
		{
			name:   "invalid email",
			method: http.MethodGet,
			path:   "/patient/search?email=not-an-email",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			server := newTestServer(t)

			recorder := server.authenticated(t, tt.method, tt.path, tt.body)

			body := decodeError(t, recorder)

			is.Equal(http.StatusBadRequest, recorder.Code)
			is.Equal(response.CodeValidation, body.Code)

			if tt.message != "" {
				require.NotEmpty(t, body.Details)
				is.Equal(tt.message, body.Details[0].Message, "a numeric bound must not be worded in characters")
			}
		})
	}
}

// page=0 is treated as "not supplied" rather than an error, which keeps naive
// clients working instead of failing them on an off-by-one.
func TestPatient_Search_ZeroPageFallsBackToTheFirstPage(t *testing.T) {
	server := newTestServer(t)
	server.patients.On("Search", mock.Anything, scopeOfTestToken, mock.MatchedBy(
		func(filter domain.PatientFilter) bool {
			return filter.Page == 1 && filter.PerPage == 20
		},
	)).Return(patient.SearchResult{Patients: []domain.Patient{}, Page: 1, PerPage: 20}, nil).Once()

	recorder := server.authenticated(t, http.MethodGet, "/patient/search?page=0&per_page=0", "")

	assert.Equal(t, http.StatusOK, recorder.Code)
}

func TestPatient_Search_RequiresAuthentication(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{name: "no token"},
		{name: "token signed by someone else", token: "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.bogus-signature"},
		{name: "not a token at all", token: "abc123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			server := newTestServer(t)

			recorder := server.do(t, request{
				method: http.MethodPost,
				path:   "/patient/search",
				body:   `{}`,
				token:  tt.token,
			})

			is.Equal(http.StatusUnauthorized, recorder.Code)
			is.Equal(response.CodeUnauthorized, decodeError(t, recorder).Code)

			server.patients.AssertNotCalled(t, "Search", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestPatient_Search_ServiceFailure(t *testing.T) {
	is := assert.New(t)

	server := newTestServer(t)
	server.patients.On("Search", mock.Anything, mock.Anything, mock.Anything).
		Return(patient.SearchResult{}, errUnexpected).Once()

	recorder := server.authenticated(t, http.MethodPost, "/patient/search", `{}`)

	is.Equal(http.StatusInternalServerError, recorder.Code)
	is.Equal(response.CodeInternal, decodeError(t, recorder).Code)
	is.NotContains(recorder.Body.String(), errUnexpected.Error())
}

func TestPatient_SyncFromHIS(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	server := newTestServer(t)
	server.patients.On("SyncFromHIS", mock.Anything, scopeOfTestToken, "1234567890123").
		Return(storedPatient(), nil).Once()

	recorder := server.authenticated(t, http.MethodGet, "/patient/his/1234567890123", "")

	must.Equal(http.StatusOK, recorder.Code)

	body := decodeData[dto.PatientResponse](t, recorder)
	is.Equal(uint(7), body.ID)
	is.Equal("HN-000123", body.PatientHN)
	is.Equal("Somchai", body.FirstNameEN)
}

func TestPatient_SyncFromHIS_Failures(t *testing.T) {
	tests := []struct {
		name           string
		serviceErr     error
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "patient unknown upstream",
			serviceErr:     domain.ErrPatientNotFound,
			expectedStatus: http.StatusNotFound,
			expectedCode:   response.CodeNotFound,
		},
		{
			name:           "hospital has no information system",
			serviceErr:     domain.ErrHISNotConfigured,
			expectedStatus: http.StatusUnprocessableEntity,
			expectedCode:   response.CodeHISNotConfigured,
		},
		{
			name:           "upstream unreachable",
			serviceErr:     domain.ErrHISUnavailable,
			expectedStatus: http.StatusBadGateway,
			expectedCode:   response.CodeUpstreamFailure,
		},
		{
			name:           "upstream payload unusable",
			serviceErr:     domain.ErrHISBadResponse,
			expectedStatus: http.StatusBadGateway,
			expectedCode:   response.CodeUpstreamFailure,
		},
		{
			name:           "empty identifier",
			serviceErr:     domain.NewValidationError("id", "must not be empty"),
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "unexpected failure is not leaked",
			serviceErr:     errUnexpected,
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   response.CodeInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			server := newTestServer(t)
			server.patients.On("SyncFromHIS", mock.Anything, mock.Anything, mock.Anything).
				Return(domain.Patient{}, tt.serviceErr).Once()

			recorder := server.authenticated(t, http.MethodGet, "/patient/his/1234567890123", "")

			is.Equal(tt.expectedStatus, recorder.Code)
			is.Equal(tt.expectedCode, decodeError(t, recorder).Code)
		})
	}
}

func TestPatient_SyncFromHIS_RequiresAuthentication(t *testing.T) {
	server := newTestServer(t)

	recorder := server.do(t, request{method: http.MethodGet, path: "/patient/his/1234567890123"})

	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
	server.patients.AssertNotCalled(t, "SyncFromHIS", mock.Anything, mock.Anything, mock.Anything)
}
