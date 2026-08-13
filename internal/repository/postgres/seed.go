package postgres

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// seedHospitals is the reference data the system ships with. Hospitals are not
// created through the API: a hospital exists because it has an integration contract,
// which is a business decision rather than a runtime one.
var seedHospitals = []domain.Hospital{
	{Code: "hospital-a", Name: "Hospital A"},
	{Code: "hospital-b", Name: "Hospital B"},
}

// SeedHospitals inserts the reference hospitals, leaving existing rows untouched.
func SeedHospitals(ctx context.Context, db *gorm.DB) error {
	err := db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "code"}}, DoNothing: true}).
		Create(&seedHospitals).Error
	if err != nil {
		return fmt.Errorf("postgres: seeding hospitals: %w", err)
	}

	return nil
}
