// Package ids generates identifiers and secret tokens.
package ids

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// UUID is a 16 byte RFC 9562 identifier.
type UUID = pgtype.UUID

// New returns a random, time-ordered UUIDv7.
func New() UUID {
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	ms := uint64(time.Now().UnixMilli())
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], ms)
	copy(u[0:6], ts[2:8])
	u[6] = (u[6] & 0x0f) | 0x70
	u[8] = (u[8] & 0x3f) | 0x80
	return UUID{Bytes: u, Valid: true}
}

// String formats a UUID in canonical form, "" when invalid.
func String(u UUID) string {
	if !u.Valid {
		return ""
	}
	v, _ := u.Value()
	s, _ := v.(string)
	return s
}

// Parse parses a canonical UUID string.
func Parse(s string) (UUID, bool) {
	var u UUID
	if len(s) != 36 {
		return u, false
	}
	if err := u.Scan(s); err != nil {
		return UUID{}, false
	}
	return u, u.Valid
}

// MustParse parses or panics; for tests and constants only.
func MustParse(s string) UUID {
	u, ok := Parse(s)
	if !ok {
		panic("invalid uuid " + s)
	}
	return u
}

// Token returns a URL-safe random secret with n bytes of entropy.
func Token(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Hash returns the SHA-256 digest of a high-entropy secret token.
// Only hashes of tokens are persisted.
func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Equal compares byte slices in constant time.
func Equal(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
