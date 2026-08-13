package domain

import "time"

// Gender mirrors the two values the hospital information systems emit.
type Gender string

// The gender values accepted by the system. The zero value is deliberately the
// unknown one, so an unset field never passes for a real answer.
const (
	GenderUnknown Gender = ""
	GenderMale    Gender = "M"
	GenderFemale  Gender = "F"
)

// IsValid reports whether the gender is one the hospital systems actually emit.
func (g Gender) IsValid() bool {
	return g == GenderMale || g == GenderFemale
}

// Patient is the middleware's local copy of a record owned by a hospital information
// system. HospitalID is what makes a row visible to a staff member; it is never
// derived from client input.
type Patient struct {
	ID         uint `gorm:"primaryKey"`
	HospitalID uint `gorm:"column:hospital_id;not null;uniqueIndex:idx_patients_hospital_hn,priority:1"`

	FirstNameTH  string `gorm:"column:first_name_th;size:128"`
	MiddleNameTH string `gorm:"column:middle_name_th;size:128"`
	LastNameTH   string `gorm:"column:last_name_th;size:128"`
	FirstNameEN  string `gorm:"column:first_name_en;size:128"`
	MiddleNameEN string `gorm:"column:middle_name_en;size:128"`
	LastNameEN   string `gorm:"column:last_name_en;size:128"`

	DateOfBirth *time.Time `gorm:"column:date_of_birth;type:date;index:idx_patients_date_of_birth"`
	PatientHN   string     `gorm:"column:patient_hn;size:64;not null;uniqueIndex:idx_patients_hospital_hn,priority:2"`
	NationalID  string     `gorm:"column:national_id;size:32;index:idx_patients_national_id"`
	PassportID  string     `gorm:"column:passport_id;size:32;index:idx_patients_passport_id"`
	PhoneNumber string     `gorm:"column:phone_number;size:32;index:idx_patients_phone_number"`
	Email       string     `gorm:"column:email;size:255;index:idx_patients_email"`
	Gender      Gender     `gorm:"column:gender;type:varchar(1);not null"`

	CreatedAt time.Time
	UpdatedAt time.Time

	Hospital *Hospital `gorm:"foreignKey:HospitalID;constraint:OnDelete:RESTRICT"`
}

// TableName pins the table name so renaming the Go type cannot rename the table.
func (Patient) TableName() string { return "patients" }

// PatientFilter carries the optional criteria of a patient search. Every field is
// optional; an empty filter matches every patient of the staff member's hospital.
//
// It deliberately has no hospital field — the hospital is passed separately to the
// repository so scoping can never be forgotten or overridden by request data.
type PatientFilter struct {
	NationalID  string
	PassportID  string
	FirstName   string
	MiddleName  string
	LastName    string
	DateOfBirth *time.Time
	PhoneNumber string
	Email       string

	Page    int
	PerPage int
}

// Pagination bounds applied to every search.
const (
	DefaultPage    = 1
	DefaultPerPage = 20
	MaxPerPage     = 100
)

// Normalize clamps pagination into the supported range so callers cannot ask the
// database for an unbounded result set.
func (f *PatientFilter) Normalize() {
	if f.Page < 1 {
		f.Page = DefaultPage
	}

	switch {
	case f.PerPage < 1:
		f.PerPage = DefaultPerPage
	case f.PerPage > MaxPerPage:
		f.PerPage = MaxPerPage
	}
}

// Offset is the SQL offset matching the normalized pagination.
func (f PatientFilter) Offset() int {
	return (f.Page - 1) * f.PerPage
}
