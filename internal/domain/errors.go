// Package domain holds the entities and business rules of the middleware. It has
// no knowledge of HTTP, and only the storage tags tie it to the database.
package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors describing business outcomes. Transport layers translate them
// into HTTP status codes; nothing below the transport layer should know about HTTP.
var (
	ErrHospitalNotFound = errors.New("domain: hospital not found")

	ErrStaffNotFound      = errors.New("domain: staff not found")
	ErrStaffAlreadyExists = errors.New("domain: staff already exists")
	ErrInvalidCredentials = errors.New("domain: invalid credentials")

	ErrPatientNotFound = errors.New("domain: patient not found")

	ErrHISNotConfigured = errors.New("domain: hospital has no information system configured")
	ErrHISUnavailable   = errors.New("domain: hospital information system unavailable")
	ErrHISBadResponse   = errors.New("domain: hospital information system returned an unreadable response")
)

// ValidationError reports input that the business rules reject. It carries the
// offending field so the API can answer with something a client can act on.
type ValidationError struct {
	Field   string
	Message string
}

// NewValidationError builds a validation failure for a named field.
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("domain: invalid %s: %s", e.Field, e.Message)
}
