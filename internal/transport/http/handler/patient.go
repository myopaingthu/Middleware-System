package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/middleware"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// PatientService is the patient behaviour the handler depends on.
type PatientService interface {
	Search(ctx context.Context, scope patient.Scope, filter domain.PatientFilter) (patient.SearchResult, error)
	SyncFromHIS(ctx context.Context, scope patient.Scope, id string) (domain.Patient, error)
}

// Patient serves the patient endpoints. Every route it exposes requires a login.
type Patient struct {
	patients PatientService
}

// NewPatient returns the patient handler.
func NewPatient(patients PatientService) *Patient {
	return &Patient{patients: patients}
}

// Search godoc
// @Summary      Search patients of your hospital
// @Description  Returns the patients matching the given criteria. All criteria are optional.
// @Description  Results are always restricted to the hospital of the authenticated staff member.
// @Description  The same criteria may be sent as a JSON body (POST) or as query parameters (GET).
// @Tags         patients
// @Accept       json
// @Produce      json
// @Param        request  body      dto.PatientSearchRequest  false  "Search criteria"
// @Success      200      {object}  response.Envelope{data=[]dto.PatientResponse,meta=response.Meta}
// @Failure      400      {object}  response.ErrorEnvelope  "Validation failed"
// @Failure      401      {object}  response.ErrorEnvelope  "Missing or invalid access token"
// @Failure      500      {object}  response.ErrorEnvelope  "Internal error"
// @Security     Bearer
// @Router       /patient/search [post]
func (h *Patient) Search(c *gin.Context) {
	scope, ok := middleware.ScopeFrom(c)
	if !ok {
		response.FailWith(c, http.StatusUnauthorized, response.CodeUnauthorized, "authentication required", nil)

		return
	}

	var req dto.PatientSearchRequest
	if err := h.bindSearch(c, &req); err != nil {
		failBinding(c, err)

		return
	}

	filter, err := req.ToFilter()
	if err != nil {
		response.Fail(c, err)

		return
	}

	result, err := h.patients.Search(c.Request.Context(), scope, filter)
	if err != nil {
		response.Fail(c, err)

		return
	}

	response.Paginated(
		c,
		dto.NewPatientResponses(result.Patients),
		response.NewMeta(result.Page, result.PerPage, result.Total),
	)
}

// SearchByQuery godoc
// @Summary      Search patients of your hospital (query string)
// @Description  Query-string variant of the patient search. Identical behaviour and response.
// @Tags         patients
// @Produce      json
// @Param        national_id    query     string  false  "National id"
// @Param        passport_id    query     string  false  "Passport id"
// @Param        first_name     query     string  false  "First name, Thai or English"
// @Param        middle_name    query     string  false  "Middle name, Thai or English"
// @Param        last_name      query     string  false  "Last name, Thai or English"
// @Param        date_of_birth  query     string  false  "Date of birth (YYYY-MM-DD)"
// @Param        phone_number   query     string  false  "Phone number"
// @Param        email          query     string  false  "Email address"
// @Param        page           query     int     false  "Page number"           default(1)
// @Param        per_page       query     int     false  "Results per page"      default(20)
// @Success      200            {object}  response.Envelope{data=[]dto.PatientResponse,meta=response.Meta}
// @Failure      400            {object}  response.ErrorEnvelope  "Validation failed"
// @Failure      401            {object}  response.ErrorEnvelope  "Missing or invalid access token"
// @Failure      500            {object}  response.ErrorEnvelope  "Internal error"
// @Security     Bearer
// @Router       /patient/search [get]
func (h *Patient) SearchByQuery(c *gin.Context) {
	h.Search(c)
}

// bindSearch accepts the criteria from a JSON body or from the query string, so the
// same filter logic serves both verbs.
func (h *Patient) bindSearch(c *gin.Context, req *dto.PatientSearchRequest) error {
	if c.Request.Method == http.MethodGet {
		return c.ShouldBindQuery(req)
	}

	if c.Request.ContentLength == 0 {
		return nil
	}

	return c.ShouldBindJSON(req)
}

// SyncFromHIS godoc
// @Summary      Look up a patient in the hospital information system
// @Description  Fetches a patient from the information system of the authenticated staff member's
// @Description  hospital by national id or passport id, stores it locally and returns it.
// @Tags         patients
// @Produce      json
// @Param        id   path      string  true  "National id or passport id"
// @Success      200  {object}  response.Envelope{data=dto.PatientResponse}
// @Failure      400  {object}  response.ErrorEnvelope  "Validation failed"
// @Failure      401  {object}  response.ErrorEnvelope  "Missing or invalid access token"
// @Failure      404  {object}  response.ErrorEnvelope  "Patient unknown to the hospital information system"
// @Failure      422  {object}  response.ErrorEnvelope  "Hospital has no information system configured"
// @Failure      502  {object}  response.ErrorEnvelope  "Hospital information system unreachable"
// @Security     Bearer
// @Router       /patient/his/{id} [get]
func (h *Patient) SyncFromHIS(c *gin.Context) {
	scope, ok := middleware.ScopeFrom(c)
	if !ok {
		response.FailWith(c, http.StatusUnauthorized, response.CodeUnauthorized, "authentication required", nil)

		return
	}

	stored, err := h.patients.SyncFromHIS(c.Request.Context(), scope, c.Param("id"))
	if err != nil {
		response.Fail(c, err)

		return
	}

	response.OK(c, dto.NewPatientResponse(stored))
}
