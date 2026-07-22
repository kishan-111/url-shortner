package validator_test

import (
	"testing"

	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/validator"
)

func TestValidateURL_ValidURLs(t *testing.T) {
	v := validator.New()

	validURLs := []string{
		"http://example.com",
		"https://example.com",
		"https://example.com/path?query=1#fragment",
		"http://subdomain.example.co.uk/path",
	}

	for _, u := range validURLs {
		if err := v.ValidateURL(u); err != nil {
			t.Errorf("expected %q to be valid, got error: %v", u, err)
		}
	}
}

func TestValidateURL_InvalidURLs(t *testing.T) {
	v := validator.New()

	cases := []struct {
		url  string
		desc string
	}{
		{"ftp://example.com", "ftp scheme"},
		{"javascript:alert(1)", "javascript scheme"},
		{"relative/path", "relative path"},
		{"", "empty string"},
		{"://missing-scheme.com", "missing scheme"},
		{"http://", "missing host"},
	}

	for _, tc := range cases {
		err := v.ValidateURL(tc.url)
		if err == nil {
			t.Errorf("expected %q (%s) to be invalid, got nil error", tc.url, tc.desc)
			continue
		}
		var ve *apierrors.ValidationError
		if !isValidationError(err, &ve) {
			t.Errorf("expected *ValidationError for %q, got %T", tc.url, err)
		}
	}
}

func TestValidateAlias_ValidAliases(t *testing.T) {
	v := validator.New()

	valid := []string{
		"abcdef",       // exactly 6
		"abcdefghijkl", // exactly 12
		"ABC123",
		"abc-DEF",
		"abc_DEF",
	}

	for _, a := range valid {
		if err := v.ValidateAlias(a); err != nil {
			t.Errorf("expected alias %q to be valid, got error: %v", a, err)
		}
	}
}

func TestValidateAlias_InvalidAliases(t *testing.T) {
	v := validator.New()

	cases := []struct {
		alias string
		desc  string
	}{
		{"abc12", "length 5 (too short)"},
		{"abcdefghijklm", "length 13 (too long)"},
		{"abc!ef", "invalid char !"},
		{"abc ef", "space in alias"},
		{"abc.ef", "dot in alias"},
		{"", "empty"},
	}

	for _, tc := range cases {
		err := v.ValidateAlias(tc.alias)
		if err == nil {
			t.Errorf("expected alias %q (%s) to be invalid, got nil error", tc.alias, tc.desc)
		}
	}
}

// isValidationError checks whether err is (or wraps) a *apierrors.ValidationError.
func isValidationError(err error, target **apierrors.ValidationError) bool {
	if err == nil {
		return false
	}
	// Direct type assert.
	if ve, ok := err.(*apierrors.ValidationError); ok {
		*target = ve
		return true
	}
	return false
}
