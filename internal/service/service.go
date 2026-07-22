package service

import "context"

// ShortenResult holds the outcome of a shorten operation.
type ShortenResult struct {
	ShortCode string
	IsNew     bool // false when an existing mapping was reused
}

// URLService is the core business logic layer.
type URLService interface {
	// Shorten shortens a URL with an auto-generated code.
	// Returns the existing code if the URL is already mapped.
	Shorten(ctx context.Context, originalURL string) (ShortenResult, error)

	// ShortenWithAlias shortens a URL using the supplied alias as the short code.
	// Returns ConflictError if the alias is already in use by a different URL.
	ShortenWithAlias(ctx context.Context, originalURL, alias string) (ShortenResult, error)

	// Resolve returns the original URL for a given short code.
	// Returns NotFoundError if the code does not exist.
	Resolve(ctx context.Context, code string) (string, error)
}
