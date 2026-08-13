package postgres

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// HospitalRepository reads the hospital reference data.
type HospitalRepository struct {
	db *gorm.DB
}

// NewHospitalRepository returns a hospital repository backed by db.
func NewHospitalRepository(db *gorm.DB) *HospitalRepository {
	return &HospitalRepository{db: db}
}

// ByCode returns the hospital identified by its public code.
func (r *HospitalRepository) ByCode(ctx context.Context, code string) (domain.Hospital, error) {
	var hospital domain.Hospital

	err := r.db.WithContext(ctx).Where("code = ?", code).First(&hospital).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Hospital{}, domain.ErrHospitalNotFound
		}

		return domain.Hospital{}, fmt.Errorf("postgres: finding hospital %q: %w", code, err)
	}

	return hospital, nil
}
