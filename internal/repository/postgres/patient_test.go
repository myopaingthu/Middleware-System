package postgres_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
)

// newMockDB gives a GORM handle over a mocked driver, so the tests assert on the SQL
// the repository actually generates.
func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, mock.ExpectationsWereMet())

		_ = sqlDB.Close()
	})

	db, err := gorm.Open(
		gormpostgres.New(gormpostgres.Config{Conn: sqlDB, DriverName: "postgres"}),
		&gorm.Config{SkipDefaultTransaction: true, TranslateError: true},
	)
	require.NoError(t, err)

	return db, mock
}

func TestPatientRepository_Search_AlwaysScopesToHospital(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "patients" WHERE hospital_id = \$1`).
		WithArgs(7).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(`SELECT \* FROM "patients" WHERE hospital_id = \$1 ORDER BY id ASC LIMIT \$2`).
		WithArgs(7, 20).
		WillReturnRows(sqlmock.NewRows([]string{"id", "hospital_id", "patient_hn"}).AddRow(1, 7, "HN-000123"))

	patients, total, err := postgres.NewPatientRepository(db).
		Search(context.Background(), 7, domain.PatientFilter{})
	must.NoError(err)

	is.Equal(int64(1), total)
	must.Len(patients, 1)
	is.Equal(uint(7), patients[0].HospitalID)
}

func TestPatientRepository_Search_BuildsFilterPredicates(t *testing.T) {
	must := require.New(t)

	db, mock := newMockDB(t)

	dob := time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)

	countPattern := regexp.QuoteMeta(`SELECT count(*) FROM "patients" WHERE hospital_id = $1 `+
		`AND national_id = $2 AND phone_number = $3 AND LOWER(email) = LOWER($4) AND date_of_birth = $5`) +
		`.*first_name_th ILIKE \$6 OR first_name_en ILIKE \$7` +
		`.*last_name_th ILIKE \$8 OR last_name_en ILIKE \$9`

	mock.ExpectQuery(countPattern).
		WithArgs(
			1,
			"1234567890123",
			"0812345678",
			"somchai@example.com",
			"1990-05-21",
			"%Somchai%", "%Somchai%",
			"%Jaidee%", "%Jaidee%",
		).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	patients, total, err := postgres.NewPatientRepository(db).Search(context.Background(), 1, domain.PatientFilter{
		NationalID:  "1234567890123",
		PhoneNumber: "0812345678",
		Email:       "somchai@example.com",
		DateOfBirth: &dob,
		FirstName:   "Somchai",
		LastName:    "Jaidee",
	})
	must.NoError(err)

	// No rows matched, so the repository must not issue a second round trip.
	must.Empty(patients)
	must.Zero(total)
}

// A caller must not be able to widen their own search by sending LIKE wildcards.
func TestPatientRepository_Search_EscapesLikeWildcards(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "patients"`).
		WithArgs(1, `%\%\_%`, `%\%\_%`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	_, _, err := postgres.NewPatientRepository(db).
		Search(context.Background(), 1, domain.PatientFilter{LastName: "%_"})

	assert.NoError(t, err)
}

func TestPatientRepository_Search_Paginates(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "patients"`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(100))

	mock.ExpectQuery(`ORDER BY id ASC LIMIT \$2 OFFSET \$3`).
		WithArgs(1, 10, 20).
		WillReturnRows(sqlmock.NewRows([]string{"id", "hospital_id"}))

	_, total, err := postgres.NewPatientRepository(db).
		Search(context.Background(), 1, domain.PatientFilter{Page: 3, PerPage: 10})

	assert.NoError(t, err)
	assert.Equal(t, int64(100), total)
}

func TestPatientRepository_Upsert(t *testing.T) {
	must := require.New(t)

	db, mock := newMockDB(t)

	mock.ExpectQuery(`INSERT INTO "patients" .* ON CONFLICT \("hospital_id","patient_hn"\) DO UPDATE SET`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))

	patient := domain.Patient{HospitalID: 1, PatientHN: "HN-000123", Gender: domain.GenderMale}

	must.NoError(postgres.NewPatientRepository(db).Upsert(context.Background(), &patient))
	must.Equal(uint(42), patient.ID)
}
