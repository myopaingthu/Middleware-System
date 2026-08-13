package patient_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
)

var errDatabase = errors.New("database is on fire")

var scopeA = patient.Scope{HospitalID: 1, HospitalCode: "hospital-a"}

type mockRepository struct {
	mock.Mock
}

func (m *mockRepository) Search(
	ctx context.Context,
	hospitalID uint,
	filter domain.PatientFilter,
) ([]domain.Patient, int64, error) {
	args := m.Called(ctx, hospitalID, filter)

	return args.Get(0).([]domain.Patient), args.Get(1).(int64), args.Error(2)
}

func (m *mockRepository) Upsert(ctx context.Context, p *domain.Patient) error {
	return m.Called(ctx, p).Error(0)
}

type mockHISClient struct {
	mock.Mock
}

func (m *mockHISClient) Supports(hospitalCode string) bool {
	return m.Called(hospitalCode).Bool(0)
}

func (m *mockHISClient) FetchPatient(ctx context.Context, hospitalCode, id string) (domain.HISPatient, error) {
	args := m.Called(ctx, hospitalCode, id)

	return args.Get(0).(domain.HISPatient), args.Error(1)
}

type fixture struct {
	service  *patient.Service
	patients *mockRepository
	his      *mockHISClient
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	patients := &mockRepository{}
	his := &mockHISClient{}

	t.Cleanup(func() {
		patients.AssertExpectations(t)
		his.AssertExpectations(t)
	})

	return fixture{service: patient.New(patients, his), patients: patients, his: his}
}

func upstreamPatient() domain.HISPatient {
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

func TestService_Search(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	stored := []domain.Patient{{ID: 1, HospitalID: 1, PatientHN: "HN-000123"}}

	f := newFixture(t)
	f.patients.On("Search", mock.Anything, uint(1), mock.AnythingOfType("domain.PatientFilter")).
		Return(stored, int64(1), nil).Once()

	result, err := f.service.Search(context.Background(), scopeA, domain.PatientFilter{FirstName: "Somchai"})
	must.NoError(err)

	is.Equal(stored, result.Patients)
	is.Equal(int64(1), result.Total)
	is.Equal(1, result.Page)
	is.Equal(20, result.PerPage)
}

// The hospital handed to the repository must always be the one from the caller's
// scope: this is the rule that keeps hospitals from reading each other's patients.
func TestService_Search_AlwaysScopedToCallerHospital(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.patients.On("Search", mock.Anything, uint(7), mock.Anything).
		Return([]domain.Patient{}, int64(0), nil).Once()

	_, err := f.service.Search(
		context.Background(),
		patient.Scope{HospitalID: 7, HospitalCode: "hospital-b"},
		domain.PatientFilter{},
	)

	assert.NoError(t, err)
	f.patients.AssertNotCalled(t, "Search", mock.Anything, uint(1), mock.Anything)
}

func TestService_Search_NormalizesPagination(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		filter          domain.PatientFilter
		expectedPage    int
		expectedPerPage int
	}{
		{name: "defaults applied", filter: domain.PatientFilter{}, expectedPage: 1, expectedPerPage: 20},
		{
			name:            "oversized page size clamped",
			filter:          domain.PatientFilter{Page: 2, PerPage: 10_000},
			expectedPage:    2,
			expectedPerPage: 100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			f := newFixture(t)
			f.patients.On("Search", mock.Anything, scopeA.HospitalID, mock.MatchedBy(
				func(filter domain.PatientFilter) bool {
					return filter.Page == tt.expectedPage && filter.PerPage == tt.expectedPerPage
				},
			)).Return([]domain.Patient{}, int64(0), nil).Once()

			result, err := f.service.Search(context.Background(), scopeA, tt.filter)

			is.NoError(err)
			is.Equal(tt.expectedPage, result.Page)
			is.Equal(tt.expectedPerPage, result.PerPage)
		})
	}
}

func TestService_Search_NoMatches(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	f := newFixture(t)
	f.patients.On("Search", mock.Anything, scopeA.HospitalID, mock.Anything).
		Return([]domain.Patient{}, int64(0), nil).Once()

	result, err := f.service.Search(context.Background(), scopeA, domain.PatientFilter{NationalID: "0000000000000"})

	is.NoError(err)
	is.Empty(result.Patients)
	is.Zero(result.Total)
}

func TestService_Search_RepositoryFailure(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.patients.On("Search", mock.Anything, scopeA.HospitalID, mock.Anything).
		Return([]domain.Patient{}, int64(0), errDatabase).Once()

	_, err := f.service.Search(context.Background(), scopeA, domain.PatientFilter{})

	assert.ErrorIs(t, err, errDatabase)
}

func TestService_SyncFromHIS(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	f := newFixture(t)
	f.his.On("Supports", scopeA.HospitalCode).Return(true).Once()
	f.his.On("FetchPatient", mock.Anything, scopeA.HospitalCode, "1234567890123").
		Return(upstreamPatient(), nil).Once()
	f.patients.On("Upsert", mock.Anything, mock.AnythingOfType("*domain.Patient")).
		Run(func(args mock.Arguments) {
			args.Get(1).(*domain.Patient).ID = 55
		}).
		Return(nil).Once()

	stored, err := f.service.SyncFromHIS(context.Background(), scopeA, " 1234567890123 ")
	must.NoError(err)

	is.Equal(uint(55), stored.ID)
	is.Equal(scopeA.HospitalID, stored.HospitalID, "the patient is filed under the caller's hospital")
	is.Equal("HN-000123", stored.PatientHN)
	is.Equal(domain.GenderMale, stored.Gender)

	must.NotNil(stored.DateOfBirth)
	is.Equal(time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC), *stored.DateOfBirth)
}

func TestService_SyncFromHIS_Failures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		id          string
		arrange     func(f fixture)
		expectedErr error
	}{
		{
			name:        "empty identifier",
			id:          "   ",
			arrange:     func(fixture) {},
			expectedErr: &domain.ValidationError{},
		},
		{
			name: "hospital has no information system",
			id:   "1234567890123",
			arrange: func(f fixture) {
				f.his.On("Supports", scopeA.HospitalCode).Return(false).Once()
			},
			expectedErr: domain.ErrHISNotConfigured,
		},
		{
			name: "patient unknown upstream",
			id:   "1234567890123",
			arrange: func(f fixture) {
				f.his.On("Supports", scopeA.HospitalCode).Return(true).Once()
				f.his.On("FetchPatient", mock.Anything, scopeA.HospitalCode, "1234567890123").
					Return(domain.HISPatient{}, domain.ErrPatientNotFound).Once()
			},
			expectedErr: domain.ErrPatientNotFound,
		},
		{
			name: "upstream unavailable",
			id:   "1234567890123",
			arrange: func(f fixture) {
				f.his.On("Supports", scopeA.HospitalCode).Return(true).Once()
				f.his.On("FetchPatient", mock.Anything, scopeA.HospitalCode, "1234567890123").
					Return(domain.HISPatient{}, domain.ErrHISUnavailable).Once()
			},
			expectedErr: domain.ErrHISUnavailable,
		},
		{
			name: "unusable upstream payload is not stored",
			id:   "1234567890123",
			arrange: func(f fixture) {
				broken := upstreamPatient()
				broken.Gender = "X"

				f.his.On("Supports", scopeA.HospitalCode).Return(true).Once()
				f.his.On("FetchPatient", mock.Anything, scopeA.HospitalCode, "1234567890123").
					Return(broken, nil).Once()
			},
			expectedErr: domain.ErrHISBadResponse,
		},
		{
			name: "storing the patient fails",
			id:   "1234567890123",
			arrange: func(f fixture) {
				f.his.On("Supports", scopeA.HospitalCode).Return(true).Once()
				f.his.On("FetchPatient", mock.Anything, scopeA.HospitalCode, "1234567890123").
					Return(upstreamPatient(), nil).Once()
				f.patients.On("Upsert", mock.Anything, mock.Anything).Return(errDatabase).Once()
			},
			expectedErr: errDatabase,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			f := newFixture(t)
			tt.arrange(f)

			_, err := f.service.SyncFromHIS(context.Background(), scopeA, tt.id)

			var validation *domain.ValidationError
			if errors.As(tt.expectedErr, &validation) {
				is.ErrorAs(err, &validation)

				return
			}

			is.ErrorIs(err, tt.expectedErr)
		})
	}
}
