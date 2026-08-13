package domain

import "time"

// Staff is a hospital employee allowed to search the patients of their own hospital.
//
// Username is unique per hospital rather than globally: the login payload carries the
// hospital, so two hospitals may independently employ a "somchai" without colliding.
type Staff struct {
	ID           uint   `gorm:"primaryKey"`
	HospitalID   uint   `gorm:"column:hospital_id;not null;uniqueIndex:idx_staffs_hospital_username,priority:1"`
	Username     string `gorm:"column:username;size:64;not null;uniqueIndex:idx_staffs_hospital_username,priority:2"`
	PasswordHash string `gorm:"column:password_hash;size:255;not null"`
	CreatedAt    time.Time
	UpdatedAt    time.Time

	Hospital *Hospital `gorm:"foreignKey:HospitalID;constraint:OnDelete:RESTRICT"`
}

// TableName pins the table name so renaming the Go type cannot rename the table.
func (Staff) TableName() string { return "staffs" }
