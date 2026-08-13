package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

func TestPatientFilter_Normalize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		page            int
		perPage         int
		expectedPage    int
		expectedPerPage int
	}{
		{name: "zero values get defaults", expectedPage: 1, expectedPerPage: 20},
		{name: "negative page", page: -5, perPage: 10, expectedPage: 1, expectedPerPage: 10},
		{name: "explicit values kept", page: 3, perPage: 50, expectedPage: 3, expectedPerPage: 50},
		{name: "per page clamped to maximum", page: 1, perPage: 5000, expectedPage: 1, expectedPerPage: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			filter := domain.PatientFilter{Page: tt.page, PerPage: tt.perPage}
			filter.Normalize()

			is.Equal(tt.expectedPage, filter.Page)
			is.Equal(tt.expectedPerPage, filter.PerPage)
		})
	}
}

func TestPatientFilter_Offset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		page     int
		perPage  int
		expected int
	}{
		{name: "first page", page: 1, perPage: 20, expected: 0},
		{name: "second page", page: 2, perPage: 20, expected: 20},
		{name: "tenth page of five", page: 10, perPage: 5, expected: 45},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filter := domain.PatientFilter{Page: tt.page, PerPage: tt.perPage}

			assert.Equal(t, tt.expected, filter.Offset())
		})
	}
}
