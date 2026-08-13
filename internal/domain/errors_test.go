package domain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

func TestValidationError(t *testing.T) {
	t.Parallel()

	err := domain.NewValidationError("username", "must be at least 3 characters")

	assert.Equal(t, "username", err.Field)
	assert.Equal(t, "domain: invalid username: must be at least 3 characters", err.Error())
}

// The transport layer recognizes validation failures through the error chain, so
// wrapping must not hide them.
func TestValidationError_SurvivesWrapping(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf("registering staff: %w", domain.NewValidationError("password", "too short"))

	var validation *domain.ValidationError
	require.ErrorAs(t, wrapped, &validation)

	assert.Equal(t, "password", validation.Field)
}

func TestSentinelErrors_AreDistinct(t *testing.T) {
	t.Parallel()

	sentinels := []error{
		domain.ErrHospitalNotFound,
		domain.ErrStaffNotFound,
		domain.ErrStaffAlreadyExists,
		domain.ErrInvalidCredentials,
		domain.ErrPatientNotFound,
		domain.ErrHISNotConfigured,
		domain.ErrHISUnavailable,
		domain.ErrHISBadResponse,
	}

	for i, outer := range sentinels {
		for j, inner := range sentinels {
			if i == j {
				continue
			}

			assert.NotErrorIs(t, outer, inner, "%v must not match %v", outer, inner)
		}
	}
}

// GORM derives table names by pluralizing the type name; the explicit TableName
// methods pin them so a rename of the Go type cannot silently rename a table.
func TestTableNames(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hospitals", domain.Hospital{}.TableName())
	assert.Equal(t, "staffs", domain.Staff{}.TableName())
	assert.Equal(t, "patients", domain.Patient{}.TableName())
}
