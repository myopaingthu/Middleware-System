package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/service/patient"
	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

const contextKeyClaims = "staff_claims"

// TokenParser verifies an access token.
type TokenParser interface {
	Parse(raw string) (*token.Claims, error)
}

// Auth rejects requests without a valid Bearer token and publishes the staff identity
// to the handlers.
func Auth(parser TokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			response.FailWith(
				c,
				http.StatusUnauthorized,
				response.CodeUnauthorized,
				"authorization header must be a bearer token",
				nil,
			)

			return
		}

		claims, err := parser.Parse(raw)
		if err != nil {
			response.Fail(c, err)

			return
		}

		c.Set(contextKeyClaims, claims)

		c.Next()
	}
}

// ClaimsFrom returns the verified staff identity of the current request.
func ClaimsFrom(c *gin.Context) (*token.Claims, bool) {
	value, exists := c.Get(contextKeyClaims)
	if !exists {
		return nil, false
	}

	claims, ok := value.(*token.Claims)

	return claims, ok
}

// ScopeFrom builds the hospital scope of the current request from the signed claims.
//
// This is the only place a scope is created: a hospital is never taken from the body,
// the query string or a header, so a staff member cannot ask for another hospital's
// patients by editing their request.
func ScopeFrom(c *gin.Context) (patient.Scope, bool) {
	claims, ok := ClaimsFrom(c)
	if !ok {
		return patient.Scope{}, false
	}

	return patient.Scope{HospitalID: claims.HospitalID, HospitalCode: claims.HospitalCode}, true
}

func bearerToken(header string) (string, bool) {
	scheme, credentials, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	credentials = strings.TrimSpace(credentials)

	return credentials, credentials != ""
}
