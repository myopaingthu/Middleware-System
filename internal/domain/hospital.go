package domain

import "time"

// Hospital is the tenant boundary of the whole system: staff belong to exactly one
// hospital and may only ever read patients of that same hospital.
type Hospital struct {
	ID        uint   `gorm:"primaryKey"`
	Code      string `gorm:"column:code;size:64;not null;uniqueIndex:idx_hospitals_code"`
	Name      string `gorm:"column:name;size:255;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName pins the table name so renaming the Go type cannot rename the table.
func (Hospital) TableName() string { return "hospitals" }
