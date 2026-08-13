package hasher_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/myopaingthu/hospital-middleware/pkg/hasher"
)

func TestNewBcrypt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cost int
	}{
		{name: "supported cost", cost: bcrypt.MinCost},
		{name: "cost below minimum falls back", cost: 1},
		{name: "cost above maximum falls back", cost: 99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			must := require.New(t)

			subject := hasher.NewBcrypt(tt.cost)

			hash, err := subject.Hash("some-password")
			must.NoError(err)
			must.NotEmpty(hash)

			assert.NoError(t, subject.Compare(hash, "some-password"))
		})
	}
}

func TestBcrypt_Hash(t *testing.T) {
	t.Parallel()

	is := assert.New(t)
	must := require.New(t)

	subject := hasher.NewBcrypt(bcrypt.MinCost)

	first, err := subject.Hash("Str0ngPassw0rd")
	must.NoError(err)

	second, err := subject.Hash("Str0ngPassw0rd")
	must.NoError(err)

	is.NotEqual(first, second, "bcrypt must salt each hash")
	is.NotContains(first, "Str0ngPassw0rd")
}

func TestBcrypt_Hash_TooLongPassword(t *testing.T) {
	t.Parallel()

	subject := hasher.NewBcrypt(bcrypt.MinCost)

	_, err := subject.Hash(strings.Repeat("x", 100))

	assert.Error(t, err, "bcrypt rejects passwords longer than 72 bytes")
}

func TestBcrypt_Compare(t *testing.T) {
	t.Parallel()

	subject := hasher.NewBcrypt(bcrypt.MinCost)

	hash, err := subject.Hash("correct-horse")
	require.NoError(t, err)

	tests := []struct {
		name        string
		hash        string
		password    string
		expectedErr error
	}{
		{name: "matching password", hash: hash, password: "correct-horse"},
		{name: "wrong password", hash: hash, password: "wrong-horse", expectedErr: hasher.ErrMismatch},
		{name: "empty password", hash: hash, password: "", expectedErr: hasher.ErrMismatch},
		{name: "malformed hash", hash: "not-a-bcrypt-hash", password: "correct-horse", expectedErr: bcrypt.ErrHashTooShort},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			is := assert.New(t)

			err := subject.Compare(tt.hash, tt.password)

			if tt.expectedErr != nil {
				is.ErrorIs(err, tt.expectedErr)

				return
			}

			is.NoError(err)
		})
	}
}
