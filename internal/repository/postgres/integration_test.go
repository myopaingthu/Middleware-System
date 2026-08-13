//go:build integration

// These tests run against a real PostgreSQL instance: `make test-integration`.
// They cover what a mocked driver cannot — that the migration actually applies, that
// the constraints hold, and that the hospital scoping is enforced by real SQL.
package postgres_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/repository/postgres"
)

func migratedDB(t *testing.T) *gorm.DB {
	t.Helper()

	cfg, err := config.Load()
	require.NoError(t, err, "set DB_* and JWT_SECRET before running the integration tests")

	ctx := context.Background()

	db, err := postgres.Open(ctx, cfg.DB, slog.LevelWarn)
	require.NoError(t, err)

	require.NoError(t, postgres.Migrate(ctx, db, slog.New(slog.DiscardHandler)))
	require.NoError(t, postgres.SeedHospitals(ctx, db))

	t.Cleanup(func() {
		db.Exec(`TRUNCATE TABLE patients, staffs RESTART IDENTITY CASCADE`)
	})

	return db
}

func hospitalIDs(t *testing.T, db *gorm.DB) (uint, uint) {
	t.Helper()

	hospitals := postgres.NewHospitalRepository(db)

	a, err := hospitals.ByCode(context.Background(), "hospital-a")
	require.NoError(t, err)

	b, err := hospitals.ByCode(context.Background(), "hospital-b")
	require.NoError(t, err)

	return a.ID, b.ID
}

func TestIntegration_MigrateIsIdempotent(t *testing.T) {
	db := migratedDB(t)

	// Re-running the migration is what happens on every deploy and on every replica.
	assert.NoError(t, postgres.Migrate(context.Background(), db, slog.New(slog.DiscardHandler)))
	assert.NoError(t, postgres.SeedHospitals(context.Background(), db))
}

func TestIntegration_SearchNeverCrossesHospitals(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	ctx := context.Background()
	db := migratedDB(t)
	hospitalA, hospitalB := hospitalIDs(t, db)

	patients := postgres.NewPatientRepository(db)
	dob := time.Date(1990, time.May, 21, 0, 0, 0, 0, time.UTC)

	somchaiAtA := domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1",
		FirstNameTH: "สมชาย", LastNameTH: "ใจดี",
		FirstNameEN: "Somchai", LastNameEN: "Jaidee",
		NationalID: "1234567890123", DateOfBirth: &dob, Gender: domain.GenderMale,
	}
	somchaiAtB := domain.Patient{
		HospitalID: hospitalB, PatientHN: "HN-B-1",
		FirstNameEN: "Somchai", LastNameEN: "Other",
		NationalID: "9999999999999", Gender: domain.GenderMale,
	}

	must.NoError(patients.Upsert(ctx, &somchaiAtA))
	must.NoError(patients.Upsert(ctx, &somchaiAtB))

	found, total, err := patients.Search(ctx, hospitalA, domain.PatientFilter{FirstName: "Somchai"})
	must.NoError(err)

	is.Equal(int64(1), total, "hospital A must only see its own Somchai")
	must.Len(found, 1)
	is.Equal("HN-A-1", found[0].PatientHN)

	// The national id of hospital A's patient is invisible from hospital B.
	found, total, err = patients.Search(ctx, hospitalB, domain.PatientFilter{NationalID: "1234567890123"})
	must.NoError(err)

	is.Zero(total)
	is.Empty(found)
}

func TestIntegration_SearchMatchesThaiAndEnglishNames(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	ctx := context.Background()
	db := migratedDB(t)
	hospitalA, _ := hospitalIDs(t, db)

	patients := postgres.NewPatientRepository(db)

	must.NoError(patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1",
		FirstNameTH: "สมชาย", LastNameTH: "ใจดี",
		FirstNameEN: "Somchai", LastNameEN: "Jaidee",
		Gender: domain.GenderMale,
	}))

	tests := []struct {
		name   string
		filter domain.PatientFilter
	}{
		{name: "thai first name", filter: domain.PatientFilter{FirstName: "สมชาย"}},
		{name: "english first name", filter: domain.PatientFilter{FirstName: "Somchai"}},
		{name: "case insensitive", filter: domain.PatientFilter{FirstName: "somCHAI"}},
		{name: "partial match", filter: domain.PatientFilter{LastName: "aide"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, total, err := patients.Search(ctx, hospitalA, tt.filter)

			require.NoError(t, err)
			assert.Equal(t, int64(1), total)
		})
	}

	// A wildcard sent by the client must be matched literally, not expanded.
	_, total, err := patients.Search(ctx, hospitalA, domain.PatientFilter{LastName: "%"})
	must.NoError(err)
	is.Zero(total)
}

func TestIntegration_UpsertRefreshesTheExistingRow(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	ctx := context.Background()
	db := migratedDB(t)
	hospitalA, _ := hospitalIDs(t, db)

	patients := postgres.NewPatientRepository(db)

	first := domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1",
		FirstNameEN: "Somchai", PhoneNumber: "0812345678", Gender: domain.GenderMale,
	}
	must.NoError(patients.Upsert(ctx, &first))

	second := domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1",
		FirstNameEN: "Somchai", PhoneNumber: "0899999999", Gender: domain.GenderMale,
	}
	must.NoError(patients.Upsert(ctx, &second))

	found, total, err := patients.Search(ctx, hospitalA, domain.PatientFilter{})
	must.NoError(err)

	is.Equal(int64(1), total, "a second sync of the same hospital number must not duplicate the patient")
	must.Len(found, 1)
	is.Equal("0899999999", found[0].PhoneNumber)
	is.Equal(first.ID, found[0].ID)
}

func TestIntegration_StaffUsernamesAreUniquePerHospital(t *testing.T) {
	ctx := context.Background()
	db := migratedDB(t)
	hospitalA, hospitalB := hospitalIDs(t, db)

	staff := postgres.NewStaffRepository(db)

	require.NoError(t, staff.Create(ctx, &domain.Staff{
		HospitalID: hospitalA, Username: "somchai", PasswordHash: "hash",
	}))

	// The same username at another hospital is a different person, and allowed.
	require.NoError(t, staff.Create(ctx, &domain.Staff{
		HospitalID: hospitalB, Username: "somchai", PasswordHash: "hash",
	}))

	err := staff.Create(ctx, &domain.Staff{
		HospitalID: hospitalA, Username: "somchai", PasswordHash: "hash",
	})

	assert.ErrorIs(t, err, domain.ErrStaffAlreadyExists)
}

func TestIntegration_PatientIdentifiersAreUniquePerHospital(t *testing.T) {
	ctx := context.Background()
	db := migratedDB(t)
	hospitalA, hospitalB := hospitalIDs(t, db)

	patients := postgres.NewPatientRepository(db)

	require.NoError(t, patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1", NationalID: "1234567890123", Gender: domain.GenderMale,
	}))

	// The partial unique index only covers rows that carry the identifier, so two
	// passport-only patients with no national id must both be storable.
	require.NoError(t, patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-2", PassportID: "AA1", Gender: domain.GenderMale,
	}))
	require.NoError(t, patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-3", PassportID: "AA2", Gender: domain.GenderFemale,
	}))

	// The same national id at another hospital is a different record, and allowed.
	require.NoError(t, patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalB, PatientHN: "HN-B-1", NationalID: "1234567890123", Gender: domain.GenderMale,
	}))

	err := patients.Upsert(ctx, &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-9", NationalID: "1234567890123", Gender: domain.GenderMale,
	})

	assert.Error(t, err, "the same national id must not appear twice within one hospital")
}

func TestIntegration_GenderIsConstrained(t *testing.T) {
	db := migratedDB(t)
	hospitalA, _ := hospitalIDs(t, db)

	err := postgres.NewPatientRepository(db).Upsert(context.Background(), &domain.Patient{
		HospitalID: hospitalA, PatientHN: "HN-A-1", Gender: domain.Gender("X"),
	})

	assert.Error(t, err, "the database must reject a gender the domain does not allow")
}
