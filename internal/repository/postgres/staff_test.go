package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
)

// errUniqueViolation is what PostgreSQL raises when (hospital_id, username) is taken.
var errUniqueViolation = &pgconn.PgError{Code: "23505", ConstraintName: "idx_staffs_hospital_username"}

func TestStaffRepository_Create(t *testing.T) {
	must := require.New(t)

	db, mock := newMockDB(t)

	mock.ExpectQuery(`INSERT INTO "staffs" .*RETURNING "id"`).
		WithArgs(1, "somchai", "$2a$12$hash", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))

	staff := domain.Staff{HospitalID: 1, Username: "somchai", PasswordHash: "$2a$12$hash"}

	must.NoError(postgres.NewStaffRepository(db).Create(context.Background(), &staff))
	must.Equal(uint(10), staff.ID)
}

func TestStaffRepository_Create_DuplicateUsername(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`INSERT INTO "staffs"`).WillReturnError(errUniqueViolation)

	staff := domain.Staff{HospitalID: 1, Username: "somchai", PasswordHash: "$2a$12$hash"}

	err := postgres.NewStaffRepository(db).Create(context.Background(), &staff)

	assert.ErrorIs(t, err, domain.ErrStaffAlreadyExists)
}

func TestStaffRepository_Create_UnexpectedFailure(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`INSERT INTO "staffs"`).WillReturnError(errors.New("connection reset"))

	err := postgres.NewStaffRepository(db).Create(context.Background(), &domain.Staff{})

	assert.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrStaffAlreadyExists)
}

func TestStaffRepository_ByHospitalAndUsername(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "staffs" WHERE hospital_id = \$1 AND username = \$2`).
		WithArgs(1, "somchai", 1).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "hospital_id", "username", "password_hash"}).
				AddRow(10, 1, "somchai", "$2a$12$hash"),
		)

	staff, err := postgres.NewStaffRepository(db).
		ByHospitalAndUsername(context.Background(), 1, "somchai")
	must.NoError(err)

	is.Equal(uint(10), staff.ID)
	is.Equal(uint(1), staff.HospitalID)
	is.Equal("$2a$12$hash", staff.PasswordHash)
}

func TestStaffRepository_ByHospitalAndUsername_NotFound(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "staffs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	_, err := postgres.NewStaffRepository(db).
		ByHospitalAndUsername(context.Background(), 1, "ghost")

	assert.ErrorIs(t, err, domain.ErrStaffNotFound)
}

func TestStaffRepository_ByHospitalAndUsername_UnexpectedFailure(t *testing.T) {
	db, mock := newMockDB(t)

	mock.ExpectQuery(`SELECT \* FROM "staffs"`).WillReturnError(errors.New("connection reset"))

	_, err := postgres.NewStaffRepository(db).
		ByHospitalAndUsername(context.Background(), 1, "somchai")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrStaffNotFound)
}
