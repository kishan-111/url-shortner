package codegen

import (
	"context"
	"crypto/rand"
	"fmt"
)

const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	codeLength     = 7
	randBytes      = 6
)

// CodeGenerator produces unique short codes.
type CodeGenerator interface {
	// Generate returns a URL-safe short code that passes the isAvailable check.
	// It retries when isAvailable returns false, up to the configured maximum.
	Generate(ctx context.Context, isAvailable func(string) bool) (string, error)
}

type randomCodeGenerator struct {
	maxRetries int
}

// New returns a CodeGenerator that retries up to maxRetries times when the
// generated candidate is already taken.
func New(maxRetries int) CodeGenerator {
	return &randomCodeGenerator{maxRetries: maxRetries}
}

// Generate draws 6 random bytes from crypto/rand, base62-encodes them as a
// 48-bit integer, and truncates to 7 characters (~42 bits of entropy).
// It retries up to maxRetries times when isAvailable returns false.
func (g *randomCodeGenerator) Generate(ctx context.Context, isAvailable func(string) bool) (string, error) {
	for attempt := 0; attempt <= g.maxRetries; attempt++ {
		code, err := generateCandidate()
		if err != nil {
			return "", fmt.Errorf("codegen: failed to read random bytes: %w", err)
		}

		if isAvailable(code) {
			return code, nil
		}
	}

	return "", fmt.Errorf("codegen: exceeded max retries (%d) generating a unique short code", g.maxRetries)
}

// generateCandidate creates a single base62-encoded short code candidate from
// 6 random bytes treated as a 48-bit big-endian integer.
func generateCandidate() (string, error) {
	buf := make([]byte, randBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	// Interpret the 6 bytes as a 48-bit unsigned integer.
	var n uint64
	for _, b := range buf {
		n = n*256 + uint64(b)
	}

	// Base62-encode, producing up to 8 characters for 48 bits; truncate to 7.
	result := make([]byte, codeLength)
	base := uint64(len(base62Alphabet))
	for i := codeLength - 1; i >= 0; i-- {
		result[i] = base62Alphabet[n%base]
		n /= base
	}

	return string(result), nil
}
