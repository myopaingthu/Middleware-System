package hisclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/internal/hisclient"
)

const hospitalA = "hospital-a"

const patientBody = `{
	"first_name_th": "สมชาย",
	"middle_name_th": "",
	"last_name_th": "ใจดี",
	"first_name_en": "Somchai",
	"middle_name_en": "",
	"last_name_en": "Jaidee",
	"date_of_birth": "1990-05-21",
	"patient_hn": "HN-000123",
	"national_id": "1234567890123",
	"passport_id": "",
	"phone_number": "0812345678",
	"email": "somchai@example.com",
	"gender": "M"
}`

// newClient points a client at the test server and keeps retries fast.
func newClient(t *testing.T, server *httptest.Server, retries int) *hisclient.Client {
	t.Helper()

	return hisclient.New(
		config.HIS{
			BaseURLs:   map[string]string{hospitalA: server.URL},
			Timeout:    2 * time.Second,
			MaxRetries: retries,
		},
		hisclient.WithBaseDelay(time.Millisecond),
	)
}

func TestClient_Supports(t *testing.T) {
	t.Parallel()

	is := assert.New(t)

	client := hisclient.New(config.HIS{
		BaseURLs: map[string]string{hospitalA: "http://his.internal"},
		Timeout:  time.Second,
	})

	is.True(client.Supports(hospitalA))
	is.False(client.Supports("hospital-z"))
}

func TestClient_FetchPatient(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	var requestedPath atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath.Store(r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(patientBody))
	}))
	defer server.Close()

	patient, err := newClient(t, server, 2).FetchPatient(context.Background(), hospitalA, "1234567890123")
	must.NoError(err)

	is.Equal("/patient/search/1234567890123", requestedPath.Load())
	is.Equal("HN-000123", patient.PatientHN)
	is.Equal("Somchai", patient.FirstNameEN)
	is.Equal("M", patient.Gender)
}

func TestClient_FetchPatient_EscapesIdentifier(t *testing.T) {
	t.Parallel()

	var requestedPath atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPath.Store(r.URL.EscapedPath())

		_, _ = w.Write([]byte(patientBody))
	}))
	defer server.Close()

	_, err := newClient(t, server, 0).FetchPatient(context.Background(), hospitalA, "../../admin")
	require.NoError(t, err)

	// The separators are percent-encoded, so the identifier stays a single path
	// segment and cannot walk out of /patient/search/.
	assert.Equal(t, "/patient/search/..%2F..%2Fadmin", requestedPath.Load())
}

func TestNew_WithHTTPClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(patientBody))
	}))
	defer server.Close()

	client := hisclient.New(
		config.HIS{BaseURLs: map[string]string{hospitalA: server.URL}, Timeout: time.Second},
		hisclient.WithHTTPClient(server.Client()),
	)

	patient, err := client.FetchPatient(context.Background(), hospitalA, "1234567890123")

	require.NoError(t, err)
	assert.Equal(t, "HN-000123", patient.PatientHN)
}

// The configured base URLs are copied, so a later change to the caller's map cannot
// redirect traffic at runtime.
func TestNew_CopiesTheConfiguredBaseURLs(t *testing.T) {
	t.Parallel()

	baseURLs := map[string]string{hospitalA: "http://his.internal"}

	client := hisclient.New(config.HIS{BaseURLs: baseURLs, Timeout: time.Second})

	delete(baseURLs, hospitalA)

	assert.True(t, client.Supports(hospitalA))
}

func TestClient_FetchPatient_UnknownHospital(t *testing.T) {
	t.Parallel()

	client := hisclient.New(config.HIS{BaseURLs: map[string]string{}, Timeout: time.Second})

	_, err := client.FetchPatient(context.Background(), "hospital-z", "1234567890123")

	assert.ErrorIs(t, err, domain.ErrHISNotConfigured)
}

func TestClient_FetchPatient_UpstreamStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		status           int
		body             string
		retries          int
		expectedErr      error
		expectedAttempts int32
	}{
		{
			name:             "patient not found is not retried",
			status:           http.StatusNotFound,
			body:             `{"message":"not found"}`,
			retries:          2,
			expectedErr:      domain.ErrPatientNotFound,
			expectedAttempts: 1,
		},
		{
			name:             "server error is retried then reported unavailable",
			status:           http.StatusInternalServerError,
			body:             `{"message":"boom"}`,
			retries:          2,
			expectedErr:      domain.ErrHISUnavailable,
			expectedAttempts: 3,
		},
		{
			name:             "gateway timeout is retried",
			status:           http.StatusGatewayTimeout,
			body:             ``,
			retries:          1,
			expectedErr:      domain.ErrHISUnavailable,
			expectedAttempts: 2,
		},
		{
			name:             "client error is not retried",
			status:           http.StatusBadRequest,
			body:             `{"message":"bad request"}`,
			retries:          2,
			expectedErr:      domain.ErrHISBadResponse,
			expectedAttempts: 1,
		},
		{
			name:             "malformed json is not retried",
			status:           http.StatusOK,
			body:             `{"first_name_en":`,
			retries:          2,
			expectedErr:      domain.ErrHISBadResponse,
			expectedAttempts: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			var attempts atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempts.Add(1)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			_, err := newClient(t, server, tt.retries).FetchPatient(context.Background(), hospitalA, "1234567890123")

			is.ErrorIs(err, tt.expectedErr)
			is.Equal(tt.expectedAttempts, attempts.Load())
		})
	}
}

func TestClient_FetchPatient_RecoversOnRetry(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	var attempts atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		_, _ = w.Write([]byte(patientBody))
	}))
	defer server.Close()

	patient, err := newClient(t, server, 2).FetchPatient(context.Background(), hospitalA, "1234567890123")
	must.NoError(err)

	is.Equal("HN-000123", patient.PatientHN)
	is.Equal(int32(2), attempts.Load())
}

func TestClient_FetchPatient_CancelledContext(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(patientBody))
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newClient(t, server, 2).FetchPatient(ctx, hospitalA, "1234567890123")

	assert.ErrorIs(t, err, context.Canceled)
}

func TestClient_FetchPatient_Unreachable(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL := server.URL
	server.Close() // nothing is listening on baseURL any more

	client := hisclient.New(
		config.HIS{
			BaseURLs:   map[string]string{hospitalA: baseURL},
			Timeout:    500 * time.Millisecond,
			MaxRetries: 1,
		},
		hisclient.WithBaseDelay(time.Millisecond),
	)

	_, err := client.FetchPatient(context.Background(), hospitalA, "1234567890123")

	assert.ErrorIs(t, err, domain.ErrHISUnavailable)
}
