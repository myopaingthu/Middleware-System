package dto_test

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/dto"
)

// Validation errors must name the field as the client wrote it, otherwise an API
// consumer is told to fix "Username" when they sent "username".
func TestUseJSONFieldNames(t *testing.T) {
	dto.UseJSONFieldNames()

	err := binding.Validator.ValidateStruct(&dto.CreateStaffRequest{})

	var validationErrs validator.ValidationErrors
	require.ErrorAs(t, err, &validationErrs)

	fields := make([]string, 0, len(validationErrs))
	for _, fieldErr := range validationErrs {
		fields = append(fields, fieldErr.Field())
	}

	assert.ElementsMatch(t, []string{"username", "password", "hospital"}, fields)
}

func TestUseJSONFieldNames_IsIdempotent(t *testing.T) {
	dto.UseJSONFieldNames()
	dto.UseJSONFieldNames()

	err := binding.Validator.ValidateStruct(&dto.LoginRequest{Username: "somchai"})

	assert.ErrorAs(t, err, &validator.ValidationErrors{})
}
