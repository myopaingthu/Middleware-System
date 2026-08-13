// Package token issues and verifies the HS256 access tokens carried by staff sessions.
package token

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Errors returned when a presented token cannot be trusted.
var (
	ErrInvalidToken = errors.New("token: invalid token")
	ErrExpiredToken = errors.New("token: token expired")
)

// Claims are the staff identity carried by an access token. HospitalID is the
// authority for every hospital-scoped query, which is why it is signed rather than
// read from the request.
type Claims struct {
	StaffID      uint   `json:"staff_id"`
	Username     string `json:"username"`
	HospitalID   uint   `json:"hospital_id"`
	HospitalCode string `json:"hospital_code"`

	jwt.RegisteredClaims
}

// Manager signs and verifies access tokens with a single symmetric key.
type Manager struct {
	secret []byte
	ttl    time.Duration
	issuer string
	now    func() time.Time
}

// New builds a Manager. The secret must be non-empty; length is validated by config.
func New(secret string, ttl time.Duration, issuer string) (*Manager, error) {
	if secret == "" {
		return nil, errors.New("token: secret must not be empty")
	}

	if ttl <= 0 {
		return nil, errors.New("token: ttl must be positive")
	}

	return &Manager{
		secret: []byte(secret),
		ttl:    ttl,
		issuer: issuer,
		now:    time.Now,
	}, nil
}

// TTL is the lifetime granted to newly issued tokens.
func (m *Manager) TTL() time.Duration { return m.ttl }

// Generate signs a token for the given identity and returns it with its expiry.
func (m *Manager) Generate(claims Claims) (string, time.Time, error) {
	issuedAt := m.now().UTC()
	expiresAt := issuedAt.Add(m.ttl)

	claims.RegisteredClaims = jwt.RegisteredClaims{
		Issuer:    m.issuer,
		Subject:   strconv.FormatUint(uint64(claims.StaffID), 10),
		ID:        newTokenID(),
		IssuedAt:  jwt.NewNumericDate(issuedAt),
		NotBefore: jwt.NewNumericDate(issuedAt),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &claims).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("token: signing: %w", err)
	}

	return signed, expiresAt, nil
}

// Parse verifies signature, algorithm and expiry, then returns the claims.
//
// The signing method is pinned to HS256 so a token forged with "none" — or an RS256
// token whose "public key" is our HMAC secret — is rejected instead of trusted.
func (m *Manager) Parse(raw string) (*Claims, error) {
	claims := &Claims{}

	parsed, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("%w: unexpected signing method %v", ErrInvalidToken, t.Header["alg"])
			}

			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}

		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}

	if !parsed.Valid {
		return nil, ErrInvalidToken
	}

	if claims.StaffID == 0 || claims.HospitalID == 0 {
		return nil, fmt.Errorf("%w: missing staff or hospital claim", ErrInvalidToken)
	}

	return claims, nil
}
