package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/service/auth"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// AuthService is the staff account behaviour the handler depends on.
type AuthService interface {
	Register(ctx context.Context, in auth.RegisterInput) (auth.Account, error)
	Login(ctx context.Context, in auth.LoginInput) (auth.Session, error)
}

// Staff serves the staff account endpoints.
type Staff struct {
	auth AuthService
}

// NewStaff returns the staff account handler.
func NewStaff(authService AuthService) *Staff {
	return &Staff{auth: authService}
}

// Create godoc
// @Summary      Create a hospital staff member
// @Description  Registers a staff account with login credentials, bound to one hospital.
// @Tags         staff
// @Accept       json
// @Produce      json
// @Param        request  body      dto.CreateStaffRequest  true  "Staff to create"
// @Success      201      {object}  response.Envelope{data=dto.StaffResponse}
// @Failure      400      {object}  response.ErrorEnvelope  "Validation failed"
// @Failure      409      {object}  response.ErrorEnvelope  "Username already used at this hospital"
// @Failure      422      {object}  response.ErrorEnvelope  "Unknown hospital"
// @Failure      500      {object}  response.ErrorEnvelope  "Internal error"
// @Router       /staff/create [post]
//
//nolint:dupl // deliberately parallel to Login; folding them together would hide the two request shapes
func (h *Staff) Create(c *gin.Context) {
	var req dto.CreateStaffRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		failBinding(c, err)

		return
	}

	account, err := h.auth.Register(c.Request.Context(), auth.RegisterInput{
		Username:     req.Username,
		Password:     req.Password,
		HospitalCode: req.Hospital,
	})
	if err != nil {
		response.Fail(c, err)

		return
	}

	response.Created(c, dto.NewStaffResponse(account))
}

// Login godoc
// @Summary      Staff login
// @Description  Exchanges username, password and hospital for a bearer access token.
// @Tags         staff
// @Accept       json
// @Produce      json
// @Param        request  body      dto.LoginRequest  true  "Credentials"
// @Success      200      {object}  response.Envelope{data=dto.LoginResponse}
// @Failure      400      {object}  response.ErrorEnvelope  "Validation failed"
// @Failure      401      {object}  response.ErrorEnvelope  "Invalid credentials"
// @Failure      500      {object}  response.ErrorEnvelope  "Internal error"
// @Router       /staff/login [post]
//
//nolint:dupl // deliberately parallel to Create; folding them together would hide the two request shapes
func (h *Staff) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		failBinding(c, err)

		return
	}

	session, err := h.auth.Login(c.Request.Context(), auth.LoginInput{
		Username:     req.Username,
		Password:     req.Password,
		HospitalCode: req.Hospital,
	})
	if err != nil {
		response.Fail(c, err)

		return
	}

	response.OK(c, dto.NewLoginResponse(session))
}
