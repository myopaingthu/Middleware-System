package dto

import (
	"strings"
	"time"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// PatientSearchRequest is the filter of GET/POST /patient/search. Every field is
// optional; an empty request returns the first page of the hospital's patients.
//
// It carries both json and form tags because the endpoint accepts a JSON body and a
// query string, and both bind to this one struct.
type PatientSearchRequest struct {
	NationalID  string `json:"national_id" form:"national_id" binding:"omitempty,max=32" example:"1234567890123"`
	PassportID  string `json:"passport_id" form:"passport_id" binding:"omitempty,max=32" example:"AA1234567"`
	FirstName   string `json:"first_name" form:"first_name" binding:"omitempty,max=128" example:"Somchai"`
	MiddleName  string `json:"middle_name" form:"middle_name" binding:"omitempty,max=128"`
	LastName    string `json:"last_name" form:"last_name" binding:"omitempty,max=128" example:"Jaidee"`
	DateOfBirth string `json:"date_of_birth" form:"date_of_birth" binding:"omitempty,datetime=2006-01-02" example:"1990-05-21"`
	PhoneNumber string `json:"phone_number" form:"phone_number" binding:"omitempty,max=32" example:"0812345678"`
	Email       string `json:"email" form:"email" binding:"omitempty,email,max=255" example:"somchai@example.com"`

	Page    int `json:"page" form:"page" binding:"omitempty,min=1" example:"1"`
	PerPage int `json:"per_page" form:"per_page" binding:"omitempty,min=1,max=100" example:"20"`
}

// ToFilter converts the request into the domain filter, parsing the date of birth.
func (r PatientSearchRequest) ToFilter() (domain.PatientFilter, error) {
	filter := domain.PatientFilter{
		NationalID:  strings.TrimSpace(r.NationalID),
		PassportID:  strings.TrimSpace(r.PassportID),
		FirstName:   strings.TrimSpace(r.FirstName),
		MiddleName:  strings.TrimSpace(r.MiddleName),
		LastName:    strings.TrimSpace(r.LastName),
		PhoneNumber: strings.TrimSpace(r.PhoneNumber),
		Email:       strings.TrimSpace(r.Email),
		Page:        r.Page,
		PerPage:     r.PerPage,
	}

	if raw := strings.TrimSpace(r.DateOfBirth); raw != "" {
		parsed, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return domain.PatientFilter{}, domain.NewValidationError("date_of_birth", "must use the YYYY-MM-DD format")
		}

		filter.DateOfBirth = &parsed
	}

	filter.Normalize()

	return filter, nil
}

// PatientResponse is the public view of a patient.
type PatientResponse struct {
	ID           uint      `json:"id" example:"1"`
	HospitalID   uint      `json:"hospital_id" example:"1"`
	FirstNameTH  string    `json:"first_name_th" example:"สมชาย"`
	MiddleNameTH string    `json:"middle_name_th"`
	LastNameTH   string    `json:"last_name_th" example:"ใจดี"`
	FirstNameEN  string    `json:"first_name_en" example:"Somchai"`
	MiddleNameEN string    `json:"middle_name_en"`
	LastNameEN   string    `json:"last_name_en" example:"Jaidee"`
	DateOfBirth  string    `json:"date_of_birth" example:"1990-05-21"`
	PatientHN    string    `json:"patient_hn" example:"HN-000123"`
	NationalID   string    `json:"national_id" example:"1234567890123"`
	PassportID   string    `json:"passport_id" example:""`
	PhoneNumber  string    `json:"phone_number" example:"0812345678"`
	Email        string    `json:"email" example:"somchai@example.com"`
	Gender       string    `json:"gender" enums:"M,F" example:"M"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// NewPatientResponse renders a patient.
func NewPatientResponse(patient domain.Patient) PatientResponse {
	dateOfBirth := ""
	if patient.DateOfBirth != nil {
		dateOfBirth = patient.DateOfBirth.Format(time.DateOnly)
	}

	return PatientResponse{
		ID:           patient.ID,
		HospitalID:   patient.HospitalID,
		FirstNameTH:  patient.FirstNameTH,
		MiddleNameTH: patient.MiddleNameTH,
		LastNameTH:   patient.LastNameTH,
		FirstNameEN:  patient.FirstNameEN,
		MiddleNameEN: patient.MiddleNameEN,
		LastNameEN:   patient.LastNameEN,
		DateOfBirth:  dateOfBirth,
		PatientHN:    patient.PatientHN,
		NationalID:   patient.NationalID,
		PassportID:   patient.PassportID,
		PhoneNumber:  patient.PhoneNumber,
		Email:        patient.Email,
		Gender:       string(patient.Gender),
		CreatedAt:    patient.CreatedAt,
		UpdatedAt:    patient.UpdatedAt,
	}
}

// NewPatientResponses renders a page of patients, always as a list and never as null.
func NewPatientResponses(patients []domain.Patient) []PatientResponse {
	responses := make([]PatientResponse, 0, len(patients))
	for _, patient := range patients {
		responses = append(responses, NewPatientResponse(patient))
	}

	return responses
}
