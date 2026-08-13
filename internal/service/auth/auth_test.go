package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/pkg/hasher"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

var errDatabase = errors.New("database is on fire")

var hospitalA = domain.Hospital{ID: 1, Code: "hospital-a", Name: "Hospital A"}

type mockStaffRepository struct {
	mock.Mock
}

func (m *mockStaffRepository) Create(ctx context.Context, staff *domain.Staff) error {
	return m.Called(ctx, staff).Error(0)
}

func (m *mockStaffRepository) ByHospitalAndUsername(
	ctx context.Context,
	hospitalID uint,
	username string,
) (domain.Staff, error) {
	args := m.Called(ctx, hospitalID, username)

	return args.Get(0).(domain.Staff), args.Error(1)
}

type mockHospitalRepository struct {
	mock.Mock
}

func (m *mockHospitalRepository) ByCode(ctx context.Context, code string) (domain.Hospital, error) {
	args := m.Called(ctx, code)

	return args.Get(0).(domain.Hospital), args.Error(1)
}

// failingHasher exercises the paths where password hashing itself breaks.
type failingHasher struct{}

func (failingHasher) Hash(string) (string, error)  { return "", errors.New("hashing unavailable") }
func (failingHasher) Compare(string, string) error { return errors.New("hashing unavailable") }

type fixture struct {
	service   *auth.Service
	staff     *mockStaffRepository
	hospitals *mockHospitalRepository
	tokens    *token.Manager
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	staff := &mockStaffRepository{}
	hospitals := &mockHospitalRepository{}

	tokens, err := token.New("a-test-secret-that-is-long-enough-32", time.Hour, "test-issuer")
	require.NoError(t, err)

	// The real hasher is used at bcrypt's minimum cost: the tests then cover the
	// actual password verification instead of a stub that always agrees.
	service, err := auth.New(staff, hospitals, hasher.NewBcrypt(bcrypt.MinCost), tokens)
	require.NoError(t, err)

	t.Cleanup(func() {
		staff.AssertExpectations(t)
		hospitals.AssertExpectations(t)
	})

	return fixture{service: service, staff: staff, hospitals: hospitals, tokens: tokens}
}

func TestNew_HasherFailure(t *testing.T) {
	t.Parallel()

	tokens, err := token.New("a-test-secret-that-is-long-enough-32", time.Hour, "test-issuer")
	require.NoError(t, err)

	service, err := auth.New(&mockStaffRepository{}, &mockHospitalRepository{}, failingHasher{}, tokens)

	assert.Error(t, err)
	assert.Nil(t, service)
}

func TestService_Register(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	f := newFixture(t)
	f.hospitals.On("ByCode", mock.Anything, "hospital-a").Return(hospitalA, nil).Once()
	f.staff.On("Create", mock.Anything, mock.AnythingOfType("*domain.Staff")).
		Run(func(args mock.Arguments) {
			args.Get(1).(*domain.Staff).ID = 10
		}).
		Return(nil).
		Once()

	account, err := f.service.Register(context.Background(), auth.RegisterInput{
		Username:     "  SomChai ",
		Password:     "Str0ngPassw0rd",
		HospitalCode: " Hospital-A ",
	})
	must.NoError(err)

	is.Equal(uint(10), account.Staff.ID)
	is.Equal("somchai", account.Staff.Username, "usernames are normalized before storage")
	is.Equal(hospitalA.ID, account.Staff.HospitalID)
	is.Equal(hospitalA, account.Hospital)
	is.NotEmpty(account.Staff.PasswordHash)
	is.NotContains(account.Staff.PasswordHash, "Str0ngPassw0rd", "the password must never be stored in clear")
}

func TestService_Register_InvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         auth.RegisterInput
		expectedField string
	}{
		{
			name:          "username too short",
			input:         auth.RegisterInput{Username: "ab", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedField: "username",
		},
		{
			name: "username too long",
			input: auth.RegisterInput{
				Username:     "somchaisomchaisomchaisomchaisomchaisomchaisomchaisomchaisomchaisomchai",
				Password:     "Str0ngPassw0rd",
				HospitalCode: "hospital-a",
			},
			expectedField: "username",
		},
		{
			name:          "username with spaces inside",
			input:         auth.RegisterInput{Username: "som chai", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedField: "username",
		},
		{
			name:          "username with sql metacharacters",
			input:         auth.RegisterInput{Username: "som';--", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedField: "username",
		},
		{
			name:          "password too short",
			input:         auth.RegisterInput{Username: "somchai", Password: "short", HospitalCode: "hospital-a"},
			expectedField: "password",
		},
		{
			name:          "empty hospital",
			input:         auth.RegisterInput{Username: "somchai", Password: "Str0ngPassw0rd", HospitalCode: "  "},
			expectedField: "hospital",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			f := newFixture(t)

			_, err := f.service.Register(context.Background(), tt.input)

			var validation *domain.ValidationError
			is.ErrorAs(err, &validation)
			is.Equal(tt.expectedField, validation.Field)
		})
	}
}

func TestService_Register_RepositoryErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		arrange     func(f fixture)
		expectedErr error
	}{
		{
			name: "unknown hospital",
			arrange: func(f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-z").
					Return(domain.Hospital{}, domain.ErrHospitalNotFound).Once()
			},
			expectedErr: domain.ErrHospitalNotFound,
		},
		{
			name: "username already taken at this hospital",
			arrange: func(f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-z").Return(hospitalA, nil).Once()
				f.staff.On("Create", mock.Anything, mock.Anything).Return(domain.ErrStaffAlreadyExists).Once()
			},
			expectedErr: domain.ErrStaffAlreadyExists,
		},
		{
			name: "database failure is propagated",
			arrange: func(f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-z").Return(hospitalA, nil).Once()
				f.staff.On("Create", mock.Anything, mock.Anything).Return(errDatabase).Once()
			},
			expectedErr: errDatabase,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			tt.arrange(f)

			_, err := f.service.Register(context.Background(), auth.RegisterInput{
				Username:     "somchai",
				Password:     "Str0ngPassw0rd",
				HospitalCode: "hospital-z",
			})

			assert.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

// storedStaff returns a staff row whose hash matches password.
func storedStaff(t *testing.T, password string) domain.Staff {
	t.Helper()

	hash, err := hasher.NewBcrypt(bcrypt.MinCost).Hash(password)
	require.NoError(t, err)

	return domain.Staff{ID: 10, HospitalID: hospitalA.ID, Username: "somchai", PasswordHash: hash}
}

func TestService_Login(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	f := newFixture(t)
	f.hospitals.On("ByCode", mock.Anything, "hospital-a").Return(hospitalA, nil).Once()
	f.staff.On("ByHospitalAndUsername", mock.Anything, hospitalA.ID, "somchai").
		Return(storedStaff(t, "Str0ngPassw0rd"), nil).Once()

	session, err := f.service.Login(context.Background(), auth.LoginInput{
		Username:     "SomChai",
		Password:     "Str0ngPassw0rd",
		HospitalCode: "Hospital-A",
	})
	must.NoError(err)
	must.NotEmpty(session.AccessToken)

	is.Equal(hospitalA.Code, session.Account.Hospital.Code)
	is.WithinDuration(time.Now().Add(time.Hour), session.ExpiresAt, 5*time.Second)

	claims, err := f.tokens.Parse(session.AccessToken)
	must.NoError(err)

	is.Equal(uint(10), claims.StaffID)
	is.Equal(hospitalA.ID, claims.HospitalID, "the token must carry the hospital that scopes every later query")
	is.Equal(hospitalA.Code, claims.HospitalCode)
}

func TestService_Login_Failures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		arrange     func(t *testing.T, f fixture)
		input       auth.LoginInput
		expectedErr error
	}{
		{
			name:        "empty username",
			arrange:     func(*testing.T, fixture) {},
			input:       auth.LoginInput{Username: " ", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name:        "empty password",
			arrange:     func(*testing.T, fixture) {},
			input:       auth.LoginInput{Username: "somchai", Password: "", HospitalCode: "hospital-a"},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name:        "empty hospital",
			arrange:     func(*testing.T, fixture) {},
			input:       auth.LoginInput{Username: "somchai", Password: "Str0ngPassw0rd", HospitalCode: ""},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name: "unknown hospital does not reveal itself",
			arrange: func(_ *testing.T, f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-z").
					Return(domain.Hospital{}, domain.ErrHospitalNotFound).Once()
			},
			input:       auth.LoginInput{Username: "somchai", Password: "Str0ngPassw0rd", HospitalCode: "hospital-z"},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name: "unknown username does not reveal itself",
			arrange: func(_ *testing.T, f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-a").Return(hospitalA, nil).Once()
				f.staff.On("ByHospitalAndUsername", mock.Anything, hospitalA.ID, "ghost").
					Return(domain.Staff{}, domain.ErrStaffNotFound).Once()
			},
			input:       auth.LoginInput{Username: "ghost", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name: "wrong password",
			arrange: func(t *testing.T, f fixture) {
				t.Helper()

				f.hospitals.On("ByCode", mock.Anything, "hospital-a").Return(hospitalA, nil).Once()
				f.staff.On("ByHospitalAndUsername", mock.Anything, hospitalA.ID, "somchai").
					Return(storedStaff(t, "Str0ngPassw0rd"), nil).Once()
			},
			input:       auth.LoginInput{Username: "somchai", Password: "WrongPassw0rd", HospitalCode: "hospital-a"},
			expectedErr: domain.ErrInvalidCredentials,
		},
		{
			name: "database failure is propagated",
			arrange: func(_ *testing.T, f fixture) {
				f.hospitals.On("ByCode", mock.Anything, "hospital-a").Return(hospitalA, nil).Once()
				f.staff.On("ByHospitalAndUsername", mock.Anything, hospitalA.ID, "somchai").
					Return(domain.Staff{}, errDatabase).Once()
			},
			input:       auth.LoginInput{Username: "somchai", Password: "Str0ngPassw0rd", HospitalCode: "hospital-a"},
			expectedErr: errDatabase,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			f := newFixture(t)
			tt.arrange(t, f)

			session, err := f.service.Login(context.Background(), tt.input)

			is.ErrorIs(err, tt.expectedErr)
			is.Empty(session.AccessToken)
		})
	}
}

// A staff member of hospital A must not be able to log in by naming hospital B, even
// with the correct password: credentials are scoped to one hospital.
func TestService_Login_WrongHospitalForValidCredentials(t *testing.T) {
	t.Parallel()

	hospitalB := domain.Hospital{ID: 2, Code: "hospital-b", Name: "Hospital B"}

	f := newFixture(t)
	f.hospitals.On("ByCode", mock.Anything, "hospital-b").Return(hospitalB, nil).Once()
	f.staff.On("ByHospitalAndUsername", mock.Anything, hospitalB.ID, "somchai").
		Return(domain.Staff{}, domain.ErrStaffNotFound).Once()

	_, err := f.service.Login(context.Background(), auth.LoginInput{
		Username:     "somchai",
		Password:     "Str0ngPassw0rd",
		HospitalCode: "hospital-b",
	})

	assert.ErrorIs(t, err, domain.ErrInvalidCredentials)
}
