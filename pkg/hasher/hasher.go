// Package hasher wraps password hashing so the algorithm and cost live in one place.
package hasher

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// ErrMismatch reports a password that does not match the stored hash.
var ErrMismatch = errors.New("hasher: password does not match")

// DefaultCost is deliberately above bcrypt's default (10): it costs the server a few
// hundred milliseconds per login and costs an offline attacker four times as much.
const DefaultCost = 12

// Bcrypt hashes and verifies passwords with bcrypt.
type Bcrypt struct {
	cost int
}

// NewBcrypt returns a hasher at the given cost, falling back to DefaultCost when the
// value is outside what bcrypt supports.
func NewBcrypt(cost int) Bcrypt {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = DefaultCost
	}

	return Bcrypt{cost: cost}
}

// Hash derives a storable hash from a plaintext password.
func (b Bcrypt) Hash(password string) (string, error) {
	digest, err := bcrypt.GenerateFromPassword([]byte(password), b.cost)
	if err != nil {
		return "", fmt.Errorf("hasher: generating hash: %w", err)
	}

	return string(digest), nil
}

// Compare reports whether password matches hash. bcrypt's own comparison is constant
// time with respect to the hash contents.
func (b Bcrypt) Compare(hash, password string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return ErrMismatch
		}

		return fmt.Errorf("hasher: comparing hash: %w", err)
	}

	return nil
}
