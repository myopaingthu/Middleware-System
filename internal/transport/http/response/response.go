// Package response renders the single JSON envelope every endpoint answers with and
// owns the translation from domain errors to HTTP status codes.
package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

// Envelope wraps every successful response.
type Envelope struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

// Meta carries pagination information for list endpoints.
type Meta struct {
	Page       int   `json:"page" example:"1"`
	PerPage    int   `json:"per_page" example:"20"`
	Total      int64 `json:"total" example:"42"`
	TotalPages int   `json:"total_pages" example:"3"`
}

// NewMeta derives the page count from the page size and total.
func NewMeta(page, perPage int, total int64) Meta {
	totalPages := 0
	if perPage > 0 {
		totalPages = int((total + int64(perPage) - 1) / int64(perPage))
	}

	return Meta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

// ErrorEnvelope wraps every failed response.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody is a machine-readable code, a human-readable message, and optional details.
type ErrorBody struct {
	Code    string `json:"code" example:"validation_error"`
	Message string `json:"message" example:"request validation failed"`
	Details any    `json:"details,omitempty"`
}

// FieldError names the request field a validation failure belongs to.
type FieldError struct {
	Field   string `json:"field" example:"username"`
	Message string `json:"message" example:"must be at least 3 characters"`
}

// Error codes returned by the API.
const (
	CodeValidation = "validation_error"
	//nolint:gosec // G101 false positive: this is the error code sent to clients, not a credential
	CodeInvalidCredentials = "invalid_credentials"
	CodeUnauthorized       = "unauthorized"
	CodeNotFound           = "not_found"
	CodeConflict           = "conflict"
	CodeHISNotConfigured   = "his_not_configured"
	CodeUpstreamFailure    = "upstream_failure"
	CodeInternal           = "internal_error"
)

// OK writes 200 with the payload.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{Data: data})
}

// Created writes 201 with the payload.
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Envelope{Data: data})
}

// Paginated writes 200 with the payload and its pagination meta.
func Paginated(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, Envelope{Data: data, Meta: &meta})
}

// Fail writes the response matching err and records it on the request so the logging
// middleware emits exactly one log line for it.
func Fail(c *gin.Context, err error) {
	status, body := translate(err)

	_ = c.Error(err)

	c.AbortWithStatusJSON(status, ErrorEnvelope{Error: body})
}

// FailWith writes an explicit failure, for cases with no domain error behind them
// such as a malformed request body.
func FailWith(c *gin.Context, status int, code, message string, details any) {
	c.AbortWithStatusJSON(status, ErrorEnvelope{Error: ErrorBody{Code: code, Message: message, Details: details}})
}

// translate maps a domain error to its HTTP representation. Unknown errors become a
// generic 500: internal failures must never leak database or upstream detail.
func translate(err error) (int, ErrorBody) {
	var validation *domain.ValidationError
	if errors.As(err, &validation) {
		return http.StatusBadRequest, ErrorBody{
			Code:    CodeValidation,
			Message: "request validation failed",
			Details: []FieldError{{Field: validation.Field, Message: validation.Message}},
		}
	}

	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized, ErrorBody{
			Code:    CodeInvalidCredentials,
			Message: "invalid username, password or hospital",
		}

	case errors.Is(err, token.ErrExpiredToken):
		return http.StatusUnauthorized, ErrorBody{Code: CodeUnauthorized, Message: "access token has expired"}

	case errors.Is(err, token.ErrInvalidToken):
		return http.StatusUnauthorized, ErrorBody{Code: CodeUnauthorized, Message: "access token is invalid"}

	case errors.Is(err, domain.ErrStaffAlreadyExists):
		return http.StatusConflict, ErrorBody{
			Code:    CodeConflict,
			Message: "a staff member with this username already exists at this hospital",
		}

	case errors.Is(err, domain.ErrHospitalNotFound):
		return http.StatusUnprocessableEntity, ErrorBody{Code: CodeValidation, Message: "unknown hospital"}

	case errors.Is(err, domain.ErrPatientNotFound), errors.Is(err, domain.ErrStaffNotFound):
		return http.StatusNotFound, ErrorBody{Code: CodeNotFound, Message: "resource not found"}

	case errors.Is(err, domain.ErrHISNotConfigured):
		return http.StatusUnprocessableEntity, ErrorBody{
			Code:    CodeHISNotConfigured,
			Message: "this hospital has no information system configured",
		}

	case errors.Is(err, domain.ErrHISUnavailable), errors.Is(err, domain.ErrHISBadResponse):
		return http.StatusBadGateway, ErrorBody{
			Code:    CodeUpstreamFailure,
			Message: "the hospital information system could not be reached",
		}

	default:
		return http.StatusInternalServerError, ErrorBody{Code: CodeInternal, Message: "internal server error"}
	}
}
