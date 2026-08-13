package postgres

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// StaffRepository persists hospital staff accounts.
type StaffRepository struct {
	db *gorm.DB
}

// NewStaffRepository returns a staff repository backed by db.
func NewStaffRepository(db *gorm.DB) *StaffRepository {
	return &StaffRepository{db: db}
}

// Create stores a new staff account, translating the unique violation on
// (hospital_id, username) into a domain conflict.
func (r *StaffRepository) Create(ctx context.Context, staff *domain.Staff) error {
	err := r.db.WithContext(ctx).Omit("Hospital").Create(staff).Error
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return domain.ErrStaffAlreadyExists
		}

		return fmt.Errorf("postgres: creating staff: %w", err)
	}

	return nil
}

// ByHospitalAndUsername looks up the single account a (hospital, username) pair maps to.
func (r *StaffRepository) ByHospitalAndUsername(ctx context.Context, hospitalID uint, username string) (domain.Staff, error) {
	var staff domain.Staff

	err := r.db.WithContext(ctx).
		Where("hospital_id = ? AND username = ?", hospitalID, username).
		First(&staff).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Staff{}, domain.ErrStaffNotFound
		}

		return domain.Staff{}, fmt.Errorf("postgres: finding staff %q: %w", username, err)
	}

	return staff, nil
}
