// Package handler contains the HTTP handlers of the API. Handlers only bind input,
// call a service and render the result; business rules live in the services.
package handler

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// failBinding renders a binding failure as a 400 listing the offending fields.
func failBinding(c *gin.Context, err error) {
	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) {
		details := make([]response.FieldError, 0, len(validationErrs))
		for _, fieldErr := range validationErrs {
			details = append(details, response.FieldError{
				Field:   fieldErr.Field(),
				Message: describe(fieldErr),
			})
		}

		response.FailWith(c, http.StatusBadRequest, response.CodeValidation, "request validation failed", details)

		return
	}

	response.FailWith(c, http.StatusBadRequest, response.CodeValidation, "request body is not valid json", nil)
}

// describe turns a validator tag into a message a client can act on.
func describe(fieldErr validator.FieldError) string {
	switch fieldErr.Tag() {
	case "required":
		return "is required"
	case "min":
		return "must be at least " + limit(fieldErr)
	case "max":
		return "must be at most " + limit(fieldErr)
	case "email":
		return "must be a valid email address"
	case "datetime":
		return fmt.Sprintf("must use the %s format", fieldErr.Param())
	default:
		return fmt.Sprintf("failed the %q rule", fieldErr.Tag())
	}
}

// limit words a min/max bound according to what is being bounded: a string is
// measured in characters, a number is simply compared.
func limit(fieldErr validator.FieldError) string {
	switch fieldErr.Kind() {
	case reflect.String:
		return fieldErr.Param() + " characters"
	case reflect.Slice, reflect.Array, reflect.Map:
		return fieldErr.Param() + " items"
	default:
		return fieldErr.Param()
	}
}
