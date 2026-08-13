package dto_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
)

func TestPatientSearchRequest_ToFilter(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	filter, err := dto.PatientSearchRequest{
		NationalID:  "  1234567890123 ",
		FirstName:   " Somchai ",
		LastName:    "Jaidee",
		DateOfBirth: "1990-05-21",
		Email:       " somchai@example.com ",
		Page:        2,
		PerPage:     50,
	}.ToFilter()
	must.NoError(err)

	is.Equal("1234567890123", filter.NationalID, "surrounding whitespace is trimmed")
	is.Equal("Somchai", filter.FirstName)
	is.Equal("somchai@example.com", filter.Email)
	is.Equal(2, filter.Page)
	is.Equal(50, filter.PerPage)

	must.NotNil(filter.DateOfBirth)
	is.Equal(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC), *filter.DateOfBirth)
}

func TestPatientSearchRequest_ToFilter_Empty(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	filter, err := dto.PatientSearchRequest{}.ToFilter()

	is.NoError(err)
	is.Nil(filter.DateOfBirth)
	is.Equal(1, filter.Page, "an empty request still gets a valid page")
	is.Equal(20, filter.PerPage)
}

func TestPatientSearchRequest_ToFilter_InvalidDate(t *testing.T) {
	t.Parallel()

	_, err := dto.PatientSearchRequest{DateOfBirth: "21-05-1990"}.ToFilter()

	var validation *domain.ValidationError
	require.ErrorAs(t, err, &validation)
	assert.Equal(t, "date_of_birth", validation.Field)
}

func TestNewPatientResponse(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	dob := time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)

	response := dto.NewPatientResponse(domain.Patient{
		ID:          7,
		HospitalID:  1,
		FirstNameTH: "สมชาย",
		FirstNameEN: "Somchai",
		DateOfBirth: &dob,
		PatientHN:   "HN-000123",
		Gender:      domain.GenderMale,
	})

	is.Equal(uint(7), response.ID)
	is.Equal("สมชาย", response.FirstNameTH)
	is.Equal("1990-05-21", response.DateOfBirth, "dates are rendered without a time component")
	is.Equal("M", response.Gender)
}

func TestNewPatientResponse_WithoutDateOfBirth(t *testing.T) {
	t.Parallel()

	response := dto.NewPatientResponse(domain.Patient{ID: 7, PatientHN: "HN-000123"})

	assert.Empty(t, response.DateOfBirth)
}

func TestNewPatientResponses(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	is.NotNil(dto.NewPatientResponses(nil), "an empty page must serialize as [] rather than null")
	is.Empty(dto.NewPatientResponses(nil))
	is.Len(dto.NewPatientResponses([]domain.Patient{{ID: 1}, {ID: 2}}), 2)
}
