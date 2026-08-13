package handler_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

var errUnexpected = errors.New("something broke")

var testAccount = auth.Account{
	Staff:    domain.Staff{ID: 10, Username: "somchai", HospitalID: 1},
	Hospital: domain.Hospital{ID: 1, Code: "hospital-a", Name: "Hospital A"},
}

func TestStaff_Create(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	server := newTestServer(t)
	server.auth.On("Register", mock.Anything, auth.RegisterInput{
		Username:     "somchai",
		Password:     "Str0ngPassw0rd",
		HospitalCode: "hospital-a",
	}).Return(testAccount, nil).Once()

	recorder := server.do(t, request{
		method: http.MethodPost,
		path:   "/staff/create",
		body:   `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
	})

	must.Equal(http.StatusCreated, recorder.Code)

	body := decodeData[dto.StaffResponse](t, recorder)
	is.Equal(uint(10), body.ID)
	is.Equal("somchai", body.Username)
	is.Equal("hospital-a", body.HospitalCode)
	is.NotContains(recorder.Body.String(), "password", "no password field may appear in the response")
}

func TestStaff_Create_Failures(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		serviceErr     error
		expectedStatus int
		expectedCode   string
		expectedField  string
	}{
		{
			name:           "malformed json",
			body:           `{"username":`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "missing username",
			body:           `{"password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
			expectedField:  "username",
		},
		{
			name:           "password too short",
			body:           `{"username":"somchai","password":"short","hospital":"hospital-a"}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
			expectedField:  "password",
		},
		{
			name:           "missing hospital",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd"}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
			expectedField:  "hospital",
		},
		{
			name:           "username already taken",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
			serviceErr:     domain.ErrStaffAlreadyExists,
			expectedStatus: http.StatusConflict,
			expectedCode:   response.CodeConflict,
		},
		{
			name:           "unknown hospital",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-z"}`,
			serviceErr:     domain.ErrHospitalNotFound,
			expectedStatus: http.StatusUnprocessableEntity,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "service rejects the username",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
			serviceErr:     domain.NewValidationError("username", "may only contain letters"),
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
			expectedField:  "username",
		},
		{
			name:           "unexpected failure is not leaked",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
			serviceErr:     errUnexpected,
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   response.CodeInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			server := newTestServer(t)
			if tt.serviceErr != nil {
				server.auth.On("Register", mock.Anything, mock.Anything).
					Return(auth.Account{}, tt.serviceErr).Once()
			}

			recorder := server.do(t, request{method: http.MethodPost, path: "/staff/create", body: tt.body})

			is.Equal(tt.expectedStatus, recorder.Code)

			body := decodeError(t, recorder)
			is.Equal(tt.expectedCode, body.Code)
			is.NotContains(recorder.Body.String(), errUnexpected.Error())

			if tt.expectedField != "" {
				require.NotEmpty(t, body.Details)
				is.Equal(tt.expectedField, body.Details[0].Field)
			}
		})
	}
}

func TestStaff_Login(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	session := auth.Session{
		AccessToken: "signed.jwt.value",
		ExpiresAt:   time.Now().Add(time.Hour),
		ExpiresIn:   time.Hour,
		Account:     testAccount,
	}

	server := newTestServer(t)
	server.auth.On("Login", mock.Anything, auth.LoginInput{
		Username:     "somchai",
		Password:     "Str0ngPassw0rd",
		HospitalCode: "hospital-a",
	}).Return(session, nil).Once()

	recorder := server.do(t, request{
		method: http.MethodPost,
		path:   "/staff/login",
		body:   `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
	})

	must.Equal(http.StatusOK, recorder.Code)

	body := decodeData[dto.LoginResponse](t, recorder)
	is.Equal("signed.jwt.value", body.AccessToken)
	is.Equal("Bearer", body.TokenType)
	is.Equal(3600, body.ExpiresIn)
	is.Equal("hospital-a", body.Staff.HospitalCode)
}

func TestStaff_Login_Failures(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		serviceErr     error
		expectedStatus int
		expectedCode   string
	}{
		{
			name:           "malformed json",
			body:           `not json at all`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "missing password",
			body:           `{"username":"somchai","hospital":"hospital-a"}`,
			expectedStatus: http.StatusBadRequest,
			expectedCode:   response.CodeValidation,
		},
		{
			name:           "wrong credentials",
			body:           `{"username":"somchai","password":"wrong-password","hospital":"hospital-a"}`,
			serviceErr:     domain.ErrInvalidCredentials,
			expectedStatus: http.StatusUnauthorized,
			expectedCode:   response.CodeInvalidCredentials,
		},
		{
			name:           "unexpected failure is not leaked",
			body:           `{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}`,
			serviceErr:     errUnexpected,
			expectedStatus: http.StatusInternalServerError,
			expectedCode:   response.CodeInternal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			server := newTestServer(t)
			if tt.serviceErr != nil {
				server.auth.On("Login", mock.Anything, mock.Anything).
					Return(auth.Session{}, tt.serviceErr).Once()
			}

			recorder := server.do(t, request{method: http.MethodPost, path: "/staff/login", body: tt.body})

			is.Equal(tt.expectedStatus, recorder.Code)
			is.Equal(tt.expectedCode, decodeError(t, recorder).Code)
			is.NotContains(recorder.Body.String(), "access_token")
		})
	}
}
