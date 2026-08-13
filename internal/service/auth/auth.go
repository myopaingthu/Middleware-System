// Package auth implements staff registration and login.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/myopaingthu/hospital-middleware/internal/domain"
	"github.com/myopaingthu/hospital-middleware/pkg/token"
)

// Username and password bounds. They are enforced here as well as at the transport
// layer so the rules hold for every caller of the service.
const (
	MinUsernameLength = 3
	MaxUsernameLength = 64
	MinPasswordLength = 8
	MaxPasswordLength = 72 // bcrypt silently ignores anything beyond 72 bytes
)

// StaffRepository stores and retrieves staff accounts.
type StaffRepository interface {
	Create(ctx context.Context, staff *domain.Staff) error
	ByHospitalAndUsername(ctx context.Context, hospitalID uint, username string) (domain.Staff, error)
}

// HospitalRepository resolves the hospital a staff member belongs to.
type HospitalRepository interface {
	ByCode(ctx context.Context, code string) (domain.Hospital, error)
}

// Hasher hashes and verifies passwords.
type Hasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

// TokenIssuer signs the access tokens handed out on login.
type TokenIssuer interface {
	Generate(claims token.Claims) (string, time.Time, error)
	TTL() time.Duration
}

// Service performs the staff account use cases.
type Service struct {
	staff     StaffRepository
	hospitals HospitalRepository
	hasher    Hasher
	tokens    TokenIssuer

	// decoyHash is compared against when a username does not exist, so a failed login
	// costs the same time whether or not the account is real. Without it, response
	// latency alone would let an attacker enumerate valid staff usernames.
	decoyHash string
}

// New wires the service and prepares the decoy password hash.
func New(
	staff StaffRepository,
	hospitals HospitalRepository,
	hasher Hasher,
	tokens TokenIssuer,
) (*Service, error) {
	decoy, err := hasher.Hash(randomSecret())
	if err != nil {
		return nil, fmt.Errorf("auth: preparing decoy hash: %w", err)
	}

	return &Service{
		staff:     staff,
		hospitals: hospitals,
		hasher:    hasher,
		tokens:    tokens,
		decoyHash: decoy,
	}, nil
}

// RegisterInput is the payload of POST /staff/create.
type RegisterInput struct {
	Username     string
	Password     string
	HospitalCode string
}

// LoginInput is the payload of POST /staff/login.
type LoginInput struct {
	Username     string
	Password     string
	HospitalCode string
}

// Account is a staff member together with the hospital they work for.
type Account struct {
	Staff    domain.Staff
	Hospital domain.Hospital
}

// Session is a successful login: the access token and who it belongs to.
type Session struct {
	AccessToken string
	ExpiresAt   time.Time
	ExpiresIn   time.Duration
	Account     Account
}

// Register creates a staff account for an existing hospital.
func (s *Service) Register(ctx context.Context, in RegisterInput) (Account, error) {
	username, err := normalizeUsername(in.Username)
	if err != nil {
		return Account{}, err
	}

	if err := validatePassword(in.Password); err != nil {
		return Account{}, err
	}

	hospitalCode := normalizeHospitalCode(in.HospitalCode)
	if hospitalCode == "" {
		return Account{}, domain.NewValidationError("hospital", "must not be empty")
	}

	hospital, err := s.hospitals.ByCode(ctx, hospitalCode)
	if err != nil {
		return Account{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return Account{}, fmt.Errorf("auth: hashing password: %w", err)
	}

	staff := domain.Staff{
		HospitalID:   hospital.ID,
		Username:     username,
		PasswordHash: hash,
	}

	if err := s.staff.Create(ctx, &staff); err != nil {
		return Account{}, err
	}

	return Account{Staff: staff, Hospital: hospital}, nil
}

// Login verifies credentials and issues an access token.
//
// Every failure — unknown hospital, unknown username, wrong password — returns
// domain.ErrInvalidCredentials so the response cannot be used to discover which
// hospitals exist or which usernames are taken.
func (s *Service) Login(ctx context.Context, in LoginInput) (Session, error) {
	username := strings.ToLower(strings.TrimSpace(in.Username))
	hospitalCode := normalizeHospitalCode(in.HospitalCode)

	if username == "" || in.Password == "" || hospitalCode == "" {
		return Session{}, domain.ErrInvalidCredentials
	}

	hospital, err := s.hospitals.ByCode(ctx, hospitalCode)
	if err != nil {
		if errors.Is(err, domain.ErrHospitalNotFound) {
			s.burnDecoy(in.Password)

			return Session{}, domain.ErrInvalidCredentials
		}

		return Session{}, err
	}

	staff, err := s.staff.ByHospitalAndUsername(ctx, hospital.ID, username)
	if err != nil {
		if errors.Is(err, domain.ErrStaffNotFound) {
			s.burnDecoy(in.Password)

			return Session{}, domain.ErrInvalidCredentials
		}

		return Session{}, err
	}

	if err := s.hasher.Compare(staff.PasswordHash, in.Password); err != nil {
		return Session{}, domain.ErrInvalidCredentials
	}

	accessToken, expiresAt, err := s.tokens.Generate(token.Claims{
		StaffID:      staff.ID,
		Username:     staff.Username,
		HospitalID:   hospital.ID,
		HospitalCode: hospital.Code,
	})
	if err != nil {
		return Session{}, fmt.Errorf("auth: issuing token: %w", err)
	}

	return Session{
		AccessToken: accessToken,
		ExpiresAt:   expiresAt,
		ExpiresIn:   s.tokens.TTL(),
		Account:     Account{Staff: staff, Hospital: hospital},
	}, nil
}

// burnDecoy spends the same time a real password check would.
func (s *Service) burnDecoy(password string) {
	_ = s.hasher.Compare(s.decoyHash, password)
}

func normalizeUsername(raw string) (string, error) {
	username := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case len(username) < MinUsernameLength:
		return "", domain.NewValidationError("username", fmt.Sprintf("must be at least %d characters", MinUsernameLength))
	case len(username) > MaxUsernameLength:
		return "", domain.NewValidationError("username", fmt.Sprintf("must be at most %d characters", MaxUsernameLength))
	}

	for _, r := range username {
		isAllowed := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-'
		if !isAllowed {
			return "", domain.NewValidationError("username", "may only contain letters, digits, dot, underscore and hyphen")
		}
	}

	return username, nil
}

func validatePassword(password string) error {
	switch {
	case len(password) < MinPasswordLength:
		return domain.NewValidationError("password", fmt.Sprintf("must be at least %d characters", MinPasswordLength))
	case len(password) > MaxPasswordLength:
		return domain.NewValidationError("password", fmt.Sprintf("must be at most %d characters", MaxPasswordLength))
	}

	return nil
}

func normalizeHospitalCode(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func randomSecret() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "hospital-middleware-decoy-secret"
	}

	return hex.EncodeToString(buf)
}
