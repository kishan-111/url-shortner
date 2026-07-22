package validator

import (
	"fmt"
	"net/url"
	"regexp"

	"github.com/yourorg/url-shortener/internal/apierrors"
)

// aliasRegexp enforces the [A-Za-z0-9_-] character set for aliases.
var aliasRegexp = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Validator validates URL strings and alias strings.
type Validator interface {
	ValidateURL(url string) error
	ValidateAlias(alias string) error
}

type defaultValidator struct{}

// New returns a new Validator.
func New() Validator {
	return &defaultValidator{}
}

// ValidateURL validates that the given string is an http or https URL with a
// non-empty host. Returns *apierrors.ValidationError on failure.
func (v *defaultValidator) ValidateURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return &apierrors.ValidationError{
			Message: fmt.Sprintf("invalid URL: %s", err.Error()),
		}
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return &apierrors.ValidationError{
			Message: fmt.Sprintf("invalid URL scheme %q: must be http or https", parsed.Scheme),
		}
	}

	if parsed.Host == "" {
		return &apierrors.ValidationError{
			Message: "invalid URL: host must not be empty",
		}
	}

	return nil
}

// ValidateAlias validates that the given alias consists only of [A-Za-z0-9_-]
// and has a length between 6 and 12 characters inclusive. Returns
// *apierrors.ValidationError on failure.
func (v *defaultValidator) ValidateAlias(alias string) error {
	if len(alias) < 6 || len(alias) > 12 {
		return &apierrors.ValidationError{
			Message: "alias must match [A-Za-z0-9_-]{6,12}",
		}
	}

	if !aliasRegexp.MatchString(alias) {
		return &apierrors.ValidationError{
			Message: "alias must match [A-Za-z0-9_-]{6,12}",
		}
	}

	return nil
}
