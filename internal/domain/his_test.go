package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

func validHISPatient() domain.HISPatient {
	return domain.HISPatient{
		FirstNameTH: "สมชาย",
		LastNameTH:  "ใจดี",
		FirstNameEN: "Somchai",
		LastNameEN:  "Jaidee",
		DateOfBirth: "1990-05-21",
		PatientHN:   "HN-000123",
		NationalID:  "1234567890123",
		PhoneNumber: "0812345678",
		Email:       "somchai@example.com",
		Gender:      "M",
	}
}

func TestHISPatient_ToPatient(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	patient, err := validHISPatient().ToPatient(42)
	must.NoError(err)

	is.Equal(uint(42), patient.HospitalID)
	is.Equal("HN-000123", patient.PatientHN)
	is.Equal("Somchai", patient.FirstNameEN)
	is.Equal("สมชาย", patient.FirstNameTH)
	is.Equal(domain.GenderMale, patient.Gender)
	is.Equal("1234567890123", patient.NationalID)

	must.NotNil(patient.DateOfBirth)
	is.Equal(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC), *patient.DateOfBirth)
}

func TestHISPatient_ToPatient_DateFormats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		expected *time.Time
		wantErr  bool
	}{
		{
			name:     "iso date",
			raw:      "1990-05-21",
			expected: pointer(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)),
		},
		{
			name:     "rfc3339 timestamp",
			raw:      "1990-05-21T08:30:00Z",
			expected: pointer(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)),
		},
		{
			name:     "day first",
			raw:      "21/05/1990",
			expected: pointer(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)),
		},
		{name: "empty is allowed", raw: "", expected: nil},
		{name: "unparseable", raw: "the nineties", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			upstream := validHISPatient()
			upstream.DateOfBirth = tt.raw

			patient, err := upstream.ToPatient(1)

			if tt.wantErr {
				require.ErrorIs(t, err, domain.ErrHISBadResponse)

				return
			}

			is.NoError(err)

			if tt.expected == nil {
				is.Nil(patient.DateOfBirth)

				return
			}

			is.Equal(*tt.expected, *patient.DateOfBirth)
		})
	}
}

func TestHISPatient_ToPatient_Rejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*domain.HISPatient)
	}{
		{
			name:   "missing patient hn",
			mutate: func(p *domain.HISPatient) { p.PatientHN = "  " },
		},
		{
			name:   "empty gender",
			mutate: func(p *domain.HISPatient) { p.Gender = "" },
		},
		{
			name:   "unsupported gender",
			mutate: func(p *domain.HISPatient) { p.Gender = "X" },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			upstream := validHISPatient()
			tt.mutate(&upstream)

			_, err := upstream.ToPatient(1)

			assert.ErrorIs(t, err, domain.ErrHISBadResponse)
		})
	}
}

func TestHISPatient_ToPatient_NormalizesInput(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	upstream := validHISPatient()
	upstream.Gender = " f "
	upstream.FirstNameEN = "  Suda  "
	upstream.NationalID = " 9876543210987 "

	patient, err := upstream.ToPatient(1)
	require.NoError(t, err)

	is.Equal(domain.GenderFemale, patient.Gender)
	is.Equal("Suda", patient.FirstNameEN)
	is.Equal("9876543210987", patient.NationalID)
}

func TestGender_IsValid(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	is.True(domain.GenderMale.IsValid())
	is.True(domain.GenderFemale.IsValid())
	is.False(domain.GenderUnknown.IsValid())
	is.False(domain.Gender("m").IsValid())
}

func pointer[T any](value T) *T { return &value }
