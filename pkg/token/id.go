package token

import (
	"crypto/rand"
	"encoding/hex"
)

// newTokenID returns a random JWT ID. crypto/rand is used because the value is a
// session identifier; math/rand would make it predictable.
func newTokenID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}

	return hex.EncodeToString(buf)
}
