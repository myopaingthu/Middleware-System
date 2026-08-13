// Package patient implements the patient search and hospital-information-system sync
// use cases.
package patient

import (
	"context"
	"strings"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// Repository stores and queries the local patient copies.
type Repository interface {
	Search(ctx context.Context, hospitalID uint, filter domain.PatientFilter) ([]domain.Patient, int64, error)
	Upsert(ctx context.Context, patient *domain.Patient) error
}

// HISClient reads patients from the hospital information systems.
type HISClient interface {
	Supports(hospitalCode string) bool
	FetchPatient(ctx context.Context, hospitalCode, id string) (domain.HISPatient, error)
}

// Scope is the hospital a request is allowed to act on. It is built from the signed
// access token, never from request data, and is required by every method here.
type Scope struct {
	HospitalID   uint
	HospitalCode string
}

// Service performs the patient use cases.
type Service struct {
	patients Repository
	his      HISClient
}

// New wires the patient service to its storage and its upstream systems.
func New(patients Repository, his HISClient) *Service {
	return &Service{patients: patients, his: his}
}

// SearchResult is a page of patients together with the total number of matches.
type SearchResult struct {
	Patients []domain.Patient
	Total    int64
	Page     int
	PerPage  int
}

// Search returns the patients of the caller's hospital matching the filter. An empty
// filter is valid and returns the first page of that hospital's patients.
func (s *Service) Search(ctx context.Context, scope Scope, filter domain.PatientFilter) (SearchResult, error) {
	filter.Normalize()

	patients, total, err := s.patients.Search(ctx, scope.HospitalID, filter)
	if err != nil {
		return SearchResult{}, err
	}

	return SearchResult{
		Patients: patients,
		Total:    total,
		Page:     filter.Page,
		PerPage:  filter.PerPage,
	}, nil
}

// SyncFromHIS fetches a patient from the caller's hospital information system by
// national id or passport id, stores it locally and returns the stored record.
//
// The patient is filed under the caller's hospital, which is what later makes it
// visible to that hospital's staff — and only to them.
func (s *Service) SyncFromHIS(ctx context.Context, scope Scope, id string) (domain.Patient, error) {
	identifier := strings.TrimSpace(id)
	if identifier == "" {
		return domain.Patient{}, domain.NewValidationError("id", "must not be empty")
	}

	if !s.his.Supports(scope.HospitalCode) {
		return domain.Patient{}, domain.ErrHISNotConfigured
	}

	upstream, err := s.his.FetchPatient(ctx, scope.HospitalCode, identifier)
	if err != nil {
		return domain.Patient{}, err
	}

	patient, err := upstream.ToPatient(scope.HospitalID)
	if err != nil {
		return domain.Patient{}, err
	}

	if err := s.patients.Upsert(ctx, &patient); err != nil {
		return domain.Patient{}, err
	}

	return patient, nil
}
