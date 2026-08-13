package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
)

func TestHospitalRepository_ByCode(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "hospitals" WHERE code = \$1`).
		WithArgs("hospital-a", 1).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "code", "name"}).AddRow(1, "hospital-a", "Hospital A"),
		)

	hospital, err := postgres.NewHospitalRepository(db).ByCode(context.Background(), "hospital-a")
	must.NoError(err)

	is.Equal(uint(1), hospital.ID)
	is.Equal("hospital-a", hospital.Code)
	is.Equal("Hospital A", hospital.Name)
}

func TestHospitalRepository_ByCode_NotFound(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "hospitals"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	_, err := postgres.NewHospitalRepository(db).ByCode(context.Background(), "hospital-z")

	assert.ErrorIs(t, err, domain.ErrHospitalNotFound)
}

func TestHospitalRepository_ByCode_UnexpectedFailure(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "hospitals"`).WillReturnError(errors.New("connection reset"))

	_, err := postgres.NewHospitalRepository(db).ByCode(context.Background(), "hospital-a")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrHospitalNotFound)
}

func TestSeedHospitals(t *testing.T) {
	db, mock := newMockDB(t)

	// Reference data is inserted with ON CONFLICT DO NOTHING, so restarting the
	// service never disturbs hospitals that already exist.
	mock.ExpectQuery(`INSERT INTO "hospitals" .*ON CONFLICT \("code"\) DO NOTHING`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2))

	assert.NoError(t, postgres.SeedHospitals(context.Background(), db))
}

func TestSeedHospitals_Failure(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`INSERT INTO "hospitals"`).WillReturnError(errors.New("read-only transaction"))

	assert.Error(t, postgres.SeedHospitals(context.Background(), db))
}
