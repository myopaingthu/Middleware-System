package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
)

// newPingableDB gives a GORM handle whose driver records ping expectations.
func newPingableDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	require.NoError(t, err)

	// gorm.Open verifies the connection before returning.
	mock.ExpectPing()

	db, err := gorm.Open(
		gormpostgres.New(gormpostgres.Config{Conn: sqlDB, DriverName: "postgres"}),
		&gorm.Config{SkipDefaultTransaction: true},
	)
	require.NoError(t, err)

	return db, mock
}

func TestPing(t *testing.T) {
	db, mock := newPingableDB(t)

	mock.ExpectPing()

	assert.NoError(t, postgres.Ping(context.Background(), db))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestPing_Unreachable(t *testing.T) {
	db, mock := newPingableDB(t)

	mock.ExpectPing().WillReturnError(errors.New("connection refused"))

	assert.Error(t, postgres.Ping(context.Background(), db))
}

func TestClose(t *testing.T) {
	db, mock := newPingableDB(t)

	mock.ExpectClose()

	assert.NoError(t, postgres.Close(db))
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestClose_Failure(t *testing.T) {
	db, mock := newPingableDB(t)

	mock.ExpectClose().WillReturnError(errors.New("already closed"))

	assert.Error(t, postgres.Close(db))
}
