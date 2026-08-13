package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// migrationLockID guards the migration so that concurrently starting replicas take
// turns instead of racing on CREATE INDEX.
const migrationLockID int64 = 4713_2025

// constraint is a schema rule GORM's struct tags cannot express.
type constraint struct {
	name string
	sql  string
	// optional statements may fail without aborting startup — they buy query
	// performance but the system is correct without them.
	optional bool
}

// constraints complete the schema created by AutoMigrate.
//
// The partial unique indexes encode a real hospital rule: a patient is identified by
// a national id OR a passport id, so uniqueness may only be enforced on the rows
// where the identifier is actually present.
var constraints = []constraint{
	{
		name: "patients gender check",
		sql: `DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_patients_gender') THEN
				ALTER TABLE patients ADD CONSTRAINT chk_patients_gender CHECK (gender IN ('M', 'F'));
			END IF;
		END $$;`,
	},
	{
		name: "patients unique national id per hospital",
		sql: `CREATE UNIQUE INDEX IF NOT EXISTS uq_patients_hospital_national_id
			ON patients (hospital_id, national_id) WHERE national_id <> '';`,
	},
	{
		name: "patients unique passport id per hospital",
		sql: `CREATE UNIQUE INDEX IF NOT EXISTS uq_patients_hospital_passport_id
			ON patients (hospital_id, passport_id) WHERE passport_id <> '';`,
	},
	{
		name:     "trigram extension",
		sql:      `CREATE EXTENSION IF NOT EXISTS pg_trgm;`,
		optional: true,
	},
	{
		name: "patients name trigram indexes",
		sql: `CREATE INDEX IF NOT EXISTS idx_patients_names_trgm ON patients USING gin (
				first_name_th gin_trgm_ops,
				last_name_th gin_trgm_ops,
				first_name_en gin_trgm_ops,
				last_name_en gin_trgm_ops
			);`,
		optional: true,
	},
}

// Migrate creates the schema and the constraints GORM cannot express. It is safe to
// run on every boot and on every replica.
func Migrate(ctx context.Context, db *gorm.DB, logger *slog.Logger) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(?)`, migrationLockID).Error; err != nil {
			return fmt.Errorf("postgres: acquiring migration lock: %w", err)
		}

		models := []any{&domain.Hospital{}, &domain.Staff{}, &domain.Patient{}}
		if err := tx.AutoMigrate(models...); err != nil {
			return fmt.Errorf("postgres: running auto migration: %w", err)
		}

		for _, c := range constraints {
			err := tx.Exec(c.sql).Error
			if err == nil {
				continue
			}

			if !c.optional {
				return fmt.Errorf("postgres: applying %s: %w", c.name, err)
			}

			logger.WarnContext(ctx, "skipping optional schema object", "object", c.name, "reason", err.Error())
		}

		return nil
	})
}
