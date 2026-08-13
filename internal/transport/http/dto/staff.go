// Package dto holds the request and response shapes of the HTTP API. Keeping them
// separate from the domain entities means storage columns never leak into the API.
package dto

import (
	"time"

	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
)

// CreateStaffRequest is the body of POST /staff/create.
type CreateStaffRequest struct {
	Username string `json:"username" binding:"required,min=3,max=64" example:"somchai"`
	Password string `json:"password" binding:"required,min=8,max=72" example:"Str0ngPassw0rd"`
	Hospital string `json:"hospital" binding:"required,min=1,max=64" example:"hospital-a"`
}

// LoginRequest is the body of POST /staff/login.
type LoginRequest struct {
	Username string `json:"username" binding:"required,max=64" example:"somchai"`
	Password string `json:"password" binding:"required,max=72" example:"Str0ngPassw0rd"`
	Hospital string `json:"hospital" binding:"required,max=64" example:"hospital-a"`
}

// StaffResponse is the public view of a staff account. The password hash has no
// representation here at all.
type StaffResponse struct {
	ID           uint   `json:"id" example:"1"`
	Username     string `json:"username" example:"somchai"`
	HospitalCode string `json:"hospital" example:"hospital-a"`
	HospitalName string `json:"hospital_name" example:"Hospital A"`
}

// NewStaffResponse renders a staff account.
func NewStaffResponse(account auth.Account) StaffResponse {
	return StaffResponse{
		ID:           account.Staff.ID,
		Username:     account.Staff.Username,
		HospitalCode: account.Hospital.Code,
		HospitalName: account.Hospital.Name,
	}
}

// LoginResponse is the access token handed to a staff member.
type LoginResponse struct {
	AccessToken string        `json:"access_token" example:"eyJhbGciOiJIUzI1NiIs..."`
	TokenType   string        `json:"token_type" example:"Bearer"`
	ExpiresIn   int           `json:"expires_in" example:"3600"`
	ExpiresAt   time.Time     `json:"expires_at" example:"2026-08-13T12:00:00Z"`
	Staff       StaffResponse `json:"staff"`
}

// NewLoginResponse renders a session.
func NewLoginResponse(session auth.Session) LoginResponse {
	return LoginResponse{
		AccessToken: session.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(session.ExpiresIn.Seconds()),
		ExpiresAt:   session.ExpiresAt,
		Staff:       NewStaffResponse(session.Account),
	}
}
