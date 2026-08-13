package token_test

import (
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

const (
	testSecret = "a-test-secret-that-is-long-enough-32"
	testIssuer = "hospital-middleware-test"
)

func newManager(t *testing.T, ttl time.Duration) *token.Manager {
	t.Helper()

	manager, err := token.New(testSecret, ttl, testIssuer)
	require.NoError(t, err)

	return manager
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		secret    string
		ttl       time.Duration
		expectErr bool
	}{
		{name: "valid", secret: testSecret, ttl: time.Hour},
		{name: "empty secret", secret: "", ttl: time.Hour, expectErr: true},
		{name: "zero ttl", secret: testSecret, ttl: 0, expectErr: true},
		{name: "negative ttl", secret: testSecret, ttl: -time.Second, expectErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			manager, err := token.New(tt.secret, tt.ttl, testIssuer)

			if tt.expectErr {
				is.Error(err)
				is.Nil(manager)

				return
			}

			is.NoError(err)
			is.NotNil(manager)
			is.Equal(tt.ttl, manager.TTL())
		})
	}
}

func TestManager_Generate(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	manager := newManager(t, time.Hour)

	raw, expiresAt, err := manager.Generate(token.Claims{
		StaffID:      7,
		Username:     "somchai",
		HospitalID:   3,
		HospitalCode: "hospital-a",
	})
	must.NoError(err)
	must.NotEmpty(raw)

	is.WithinDuration(time.Now().Add(time.Hour), expiresAt, 5*time.Second)

	claims, err := manager.Parse(raw)
	must.NoError(err)

	is.Equal(uint(7), claims.StaffID)
	is.Equal("somchai", claims.Username)
	is.Equal(uint(3), claims.HospitalID)
	is.Equal("hospital-a", claims.HospitalCode)
	is.Equal(testIssuer, claims.Issuer)
	is.NotEmpty(claims.ID, "every token should carry a unique jti")
}

func TestManager_Generate_UniqueTokenIDs(t *testing.T) {
	t.Parallel()

	must := require.New(t)
	manager := newManager(t, time.Hour)

	first, _, err := manager.Generate(token.Claims{StaffID: 1, HospitalID: 1})
	must.NoError(err)

	second, _, err := manager.Generate(token.Claims{StaffID: 1, HospitalID: 1})
	must.NoError(err)

	firstClaims, err := manager.Parse(first)
	must.NoError(err)

	secondClaims, err := manager.Parse(second)
	must.NoError(err)

	assert.NotEqual(t, firstClaims.ID, secondClaims.ID)
}

func TestManager_Parse(t *testing.T) {
	t.Parallel()

	manager := newManager(t, time.Hour)

	valid, _, err := manager.Generate(token.Claims{StaffID: 1, HospitalID: 2, HospitalCode: "hospital-a"})
	require.NoError(t, err)

	tests := []struct {
		name        string
		token       func(t *testing.T) string
		expectedErr error
	}{
		{
			name:  "valid token",
			token: func(*testing.T) string { return valid },
		},
		{
			name:        "empty token",
			token:       func(*testing.T) string { return "" },
			expectedErr: token.ErrInvalidToken,
		},
		{
			name:        "garbage token",
			token:       func(*testing.T) string { return "not-a-jwt" },
			expectedErr: token.ErrInvalidToken,
		},
		{
			name:        "tampered payload",
			token:       func(*testing.T) string { return valid[:len(valid)-3] + "abc" },
			expectedErr: token.ErrInvalidToken,
		},
		{
			name: "signed with another secret",
			token: func(t *testing.T) string {
				t.Helper()

				other, err := token.New("a-completely-different-secret-key-32", time.Hour, testIssuer)
				require.NoError(t, err)

				raw, _, err := other.Generate(token.Claims{StaffID: 1, HospitalID: 2})
				require.NoError(t, err)

				return raw
			},
			expectedErr: token.ErrInvalidToken,
		},
		{
			name: "unsigned alg none token",
			token: func(t *testing.T) string {
				t.Helper()

				unsigned := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, jwtlib.MapClaims{
					"staff_id":    1,
					"hospital_id": 2,
					"iss":         testIssuer,
					"exp":         time.Now().Add(time.Hour).Unix(),
				})

				raw, err := unsigned.SignedString(jwtlib.UnsafeAllowNoneSignatureType)
				require.NoError(t, err)

				return raw
			},
			expectedErr: token.ErrInvalidToken,
		},
		{
			name: "expired token",
			token: func(t *testing.T) string {
				t.Helper()

				expired := newManager(t, time.Nanosecond)

				raw, _, err := expired.Generate(token.Claims{StaffID: 1, HospitalID: 2})
				require.NoError(t, err)

				time.Sleep(2 * time.Millisecond)

				return raw
			},
			expectedErr: token.ErrExpiredToken,
		},
		{
			name: "wrong issuer",
			token: func(t *testing.T) string {
				t.Helper()

				other, err := token.New(testSecret, time.Hour, "another-issuer")
				require.NoError(t, err)

				raw, _, err := other.Generate(token.Claims{StaffID: 1, HospitalID: 2})
				require.NoError(t, err)

				return raw
			},
			expectedErr: token.ErrInvalidToken,
		},
		{
			name: "missing hospital claim",
			token: func(t *testing.T) string {
				t.Helper()

				raw, _, err := manager.Generate(token.Claims{StaffID: 1})
				require.NoError(t, err)

				return raw
			},
			expectedErr: token.ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := assert.New(t)

			claims, err := manager.Parse(tt.token(t))

			if tt.expectedErr != nil {
				is.ErrorIs(err, tt.expectedErr)
				is.Nil(claims)

				return
			}

			is.NoError(err)
			is.NotNil(claims)
		})
	}
}
