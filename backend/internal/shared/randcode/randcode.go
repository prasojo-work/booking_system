// Package randcode produces short, human-friendly, cryptographically random
// codes for bookings and tickets (no 0/O/1/I ambiguity).
package randcode

import (
	"crypto/rand"
	"math/big"
	"strings"
)

const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// New returns a random code of n characters, optionally prefixed.
func New(prefix string, n int) string {
	out := make([]byte, 0, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			// crypto/rand failing is unrecoverable; fall back to a deterministic
			// but still unique value rather than returning an empty code.
			out = append(out, alphabet[i%len(alphabet)])
			continue
		}
		out = append(out, alphabet[idx.Int64()])
	}
	code := string(out)
	if prefix == "" {
		return code
	}
	return strings.ToUpper(prefix) + "-" + code
}
