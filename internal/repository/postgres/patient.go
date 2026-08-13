package postgres

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// PatientRepository persists and queries the local patient copies.
type PatientRepository struct {
	db *gorm.DB
}

// NewPatientRepository returns a patient repository backed by db.
func NewPatientRepository(db *gorm.DB) *PatientRepository {
	return &PatientRepository{db: db}
}

// upsertColumns are refreshed when a patient already exists locally. The identity
// columns (id, hospital_id, patient_hn, created_at) are intentionally excluded.
var upsertColumns = []string{
	"first_name_th", "middle_name_th", "last_name_th",
	"first_name_en", "middle_name_en", "last_name_en",
	"date_of_birth", "national_id", "passport_id",
	"phone_number", "email", "gender", "updated_at",
}

// Upsert stores the patient, refreshing the existing row when the hospital already
// sent that hospital number before. The returned patient carries its database id.
func (r *PatientRepository) Upsert(ctx context.Context, patient *domain.Patient) error {
	err := r.db.WithContext(ctx).
		Omit("Hospital").
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "hospital_id"}, {Name: "patient_hn"}},
			DoUpdates: clause.AssignmentColumns(upsertColumns),
		}).
		Create(patient).Error
	if err != nil {
		return fmt.Errorf("postgres: upserting patient: %w", err)
	}

	return nil
}

// Search returns the page of patients of hospitalID matching the filter, plus the
// total number of matches.
//
// hospitalID is a separate argument rather than a filter field so that scoping is a
// required part of the call and cannot be dropped by an empty request body.
func (r *PatientRepository) Search(
	ctx context.Context,
	hospitalID uint,
	filter domain.PatientFilter,
) ([]domain.Patient, int64, error) {
	filter.Normalize()

	var total int64
	if err := r.scoped(ctx, hospitalID, filter).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("postgres: counting patients: %w", err)
	}

	patients := []domain.Patient{}
	if total == 0 {
		return patients, 0, nil
	}

	err := r.scoped(ctx, hospitalID, filter).
		Order("id ASC").
		Limit(filter.PerPage).
		Offset(filter.Offset()).
		Find(&patients).Error
	if err != nil {
		return nil, 0, fmt.Errorf("postgres: searching patients: %w", err)
	}

	return patients, total, nil
}

// scoped builds a fresh query for the hospital and filter. A new query is built per
// call so that Count and Find never share mutated statement state.
func (r *PatientRepository) scoped(ctx context.Context, hospitalID uint, filter domain.PatientFilter) *gorm.DB {
	query := r.db.WithContext(ctx).
		Model(&domain.Patient{}).
		Where("hospital_id = ?", hospitalID)

	if filter.NationalID != "" {
		query = query.Where("national_id = ?", filter.NationalID)
	}

	if filter.PassportID != "" {
		query = query.Where("passport_id = ?", filter.PassportID)
	}

	if filter.PhoneNumber != "" {
		query = query.Where("phone_number = ?", filter.PhoneNumber)
	}

	if filter.Email != "" {
		query = query.Where("LOWER(email) = LOWER(?)", filter.Email)
	}

	if filter.DateOfBirth != nil {
		query = query.Where("date_of_birth = ?", filter.DateOfBirth.Format("2006-01-02"))
	}

	// A name may be recorded in Thai or in English depending on the source system, so
	// each name filter has to match either column.
	if filter.FirstName != "" {
		pattern := contains(filter.FirstName)
		query = query.Where("(first_name_th ILIKE ? OR first_name_en ILIKE ?)", pattern, pattern)
	}

	if filter.MiddleName != "" {
		pattern := contains(filter.MiddleName)
		query = query.Where("(middle_name_th ILIKE ? OR middle_name_en ILIKE ?)", pattern, pattern)
	}

	if filter.LastName != "" {
		pattern := contains(filter.LastName)
		query = query.Where("(last_name_th ILIKE ? OR last_name_en ILIKE ?)", pattern, pattern)
	}

	return query
}

func contains(value string) string {
	return "%" + escapeLike(value) + "%"
}

// escapeLike neutralizes the LIKE wildcards a caller could otherwise inject to widen
// their own query, e.g. searching "%" to enumerate every patient of the hospital.
func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

	return replacer.Replace(value)
}
