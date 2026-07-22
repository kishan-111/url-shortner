package store

import (
	"context"
	"time"
)

// Mapping is the domain object representing a short-code-to-URL association.
type Mapping struct {
	ShortCode   string    `bson:"short_code"`
	OriginalURL string    `bson:"original_url"`
	CreatedAt   time.Time `bson:"created_at"`
}

// Datastore abstracts persistence of URL mappings.
type Datastore interface {
	// FindByURL returns the mapping for a given original URL, or nil if not found.
	FindByURL(ctx context.Context, url string) (*Mapping, error)

	// FindByCode returns the mapping for a given short code, or nil if not found.
	FindByCode(ctx context.Context, code string) (*Mapping, error)

	// Insert persists a new mapping. Returns StorageError on a uniqueness violation.
	Insert(ctx context.Context, mapping *Mapping) error

	// IsCodeAvailable returns true iff no mapping uses the given short code.
	IsCodeAvailable(ctx context.Context, code string) (bool, error)
}
