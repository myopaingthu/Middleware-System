package dto_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
)

var testAccount = auth.Account{
	Staff: domain.Staff{
		ID:           10,
		Username:     "somchai",
		HospitalID:   1,
		PasswordHash: "$2a$12$secret-hash-value",
	},
	Hospital: domain.Hospital{ID: 1, Code: "hospital-a", Name: "Hospital A"},
}

func TestNewStaffResponse(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	response := dto.NewStaffResponse(testAccount)

	is.Equal(uint(10), response.ID)
	is.Equal("somchai", response.Username)
	is.Equal("hospital-a", response.HospitalCode)
	is.Equal("Hospital A", response.HospitalName)
}

// The password hash has no field on the response type, so it cannot be serialized
// even by accident.
func TestNewStaffResponse_NeverExposesTheHash(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(dto.NewStaffResponse(testAccount))
	require.NoError(t, err)

	assert.NotContains(t, string(encoded), "secret-hash-value")
	assert.NotContains(t, string(encoded), "password")
}

func TestNewLoginResponse(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	expiresAt := time.Date(2026, time.August, 13, 12, 0, 0, 0, time.UTC)

	response := dto.NewLoginResponse(auth.Session{
		AccessToken: "signed.jwt.value",
		ExpiresAt:   expiresAt,
		ExpiresIn:   90 * time.Minute,
		Account:     testAccount,
	})

	is.Equal("signed.jwt.value", response.AccessToken)
	is.Equal("Bearer", response.TokenType)
	is.Equal(5400, response.ExpiresIn, "the lifetime is reported in seconds")
	is.Equal(expiresAt, response.ExpiresAt)
	is.Equal("somchai", response.Staff.Username)
}
