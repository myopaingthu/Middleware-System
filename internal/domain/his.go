package domain

import (
	"fmt"
	"strings"
	"time"
)

// HISPatient is the payload returned by a hospital information system, matching the
// Hospital A contract: GET {base}/patient/search/{id}.
type HISPatient struct {
	FirstNameTH  string `json:"first_name_th"`
	MiddleNameTH string `json:"middle_name_th"`
	LastNameTH   string `json:"last_name_th"`
	FirstNameEN  string `json:"first_name_en"`
	MiddleNameEN string `json:"middle_name_en"`
	LastNameEN   string `json:"last_name_en"`
	DateOfBirth  string `json:"date_of_birth"`
	PatientHN    string `json:"patient_hn"`
	NationalID   string `json:"national_id"`
	PassportID   string `json:"passport_id"`
	PhoneNumber  string `json:"phone_number"`
	Email        string `json:"email"`
	Gender       string `json:"gender"`
}

// dateOfBirthLayouts are the formats observed across hospital information systems.
var dateOfBirthLayouts = []string{time.DateOnly, time.RFC3339, "02/01/2006"}

// ToPatient converts an upstream payload into a storable patient owned by hospitalID.
func (p HISPatient) ToPatient(hospitalID uint) (Patient, error) {
	hn := strings.TrimSpace(p.PatientHN)
	if hn == "" {
		return Patient{}, fmt.Errorf("%w: missing patient_hn", ErrHISBadResponse)
	}

	gender := Gender(strings.ToUpper(strings.TrimSpace(p.Gender)))
	if !gender.IsValid() {
		return Patient{}, fmt.Errorf("%w: unsupported gender %q", ErrHISBadResponse, p.Gender)
	}

	dob, err := parseDateOfBirth(p.DateOfBirth)
	if err != nil {
		return Patient{}, err
	}

	return Patient{
		HospitalID:   hospitalID,
		FirstNameTH:  strings.TrimSpace(p.FirstNameTH),
		MiddleNameTH: strings.TrimSpace(p.MiddleNameTH),
		LastNameTH:   strings.TrimSpace(p.LastNameTH),
		FirstNameEN:  strings.TrimSpace(p.FirstNameEN),
		MiddleNameEN: strings.TrimSpace(p.MiddleNameEN),
		LastNameEN:   strings.TrimSpace(p.LastNameEN),
		DateOfBirth:  dob,
		PatientHN:    hn,
		NationalID:   strings.TrimSpace(p.NationalID),
		PassportID:   strings.TrimSpace(p.PassportID),
		PhoneNumber:  strings.TrimSpace(p.PhoneNumber),
		Email:        strings.TrimSpace(p.Email),
		Gender:       gender,
	}, nil
}

func parseDateOfBirth(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}

	for _, layout := range dateOfBirthLayouts {
		parsed, err := time.Parse(layout, trimmed)
		if err != nil {
			continue
		}

		day := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)

		return &day, nil
	}

	return nil, fmt.Errorf("%w: unrecognized date_of_birth %q", ErrHISBadResponse, raw)
}
