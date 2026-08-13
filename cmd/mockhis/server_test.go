package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)

	m.Run()
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	newEngine().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

	return recorder
}

func TestSearchByNationalID(t *testing.T) {
	is := assert.New(t)
	must := require.New(t)

	recorder := get(t, "/patient/search/1234567890123")
	must.Equal(http.StatusOK, recorder.Code)

	var patient domain.HISPatient
	must.NoError(json.Unmarshal(recorder.Body.Bytes(), &patient))

	is.Equal("HN-000123", patient.PatientHN)
	is.Equal("Somchai", patient.FirstNameEN)
	is.Equal("สมชาย", patient.FirstNameTH)
	is.Equal("M", patient.Gender)
}

// A patient without a national id must still be reachable by passport id.
func TestSearchByPassportID(t *testing.T) {
	must := require.New(t)

	recorder := get(t, "/patient/search/AA1234567")
	must.Equal(http.StatusOK, recorder.Code)

	var patient domain.HISPatient
	must.NoError(json.Unmarshal(recorder.Body.Bytes(), &patient))

	must.Equal("HN-000789", patient.PatientHN)
	must.Empty(patient.NationalID)
}

// Every fixture must survive the mapping the middleware applies to it.
func TestFixturesAreConvertible(t *testing.T) {
	for id, fixture := range patients {
		t.Run(id, func(t *testing.T) {
			patient, err := fixture.ToPatient(1)

			require.NoError(t, err)
			assert.NotEmpty(t, patient.PatientHN)
			assert.True(t, patient.Gender.IsValid())
			assert.NotNil(t, patient.DateOfBirth)
		})
	}
}

func TestSearchUnknownPatient(t *testing.T) {
	assert.Equal(t, http.StatusNotFound, get(t, "/patient/search/0000000000001").Code)
}

func TestSearchUnavailableUpstream(t *testing.T) {
	assert.Equal(t, http.StatusInternalServerError, get(t, "/patient/search/"+unavailableID).Code)
}

func TestHealthz(t *testing.T) {
	recorder := get(t, "/healthz")

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"status":"ok"`)
}
