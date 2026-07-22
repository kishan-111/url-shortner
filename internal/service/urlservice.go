package service

import (
	"context"
	"errors"
	"time"

	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/codegen"
	"github.com/yourorg/url-shortener/internal/store"
)

type urlService struct {
	store store.Datastore
	gen   codegen.CodeGenerator
}

// New returns a URLService backed by the given Datastore and CodeGenerator.
func New(s store.Datastore, gen codegen.CodeGenerator) URLService {
	return &urlService{store: s, gen: gen}
}

// Shorten shortens a URL with an auto-generated short code.
// If the URL is already mapped, the existing code is returned with IsNew: false.
func (svc *urlService) Shorten(ctx context.Context, originalURL string) (ShortenResult, error) {
	// Check for an existing mapping first.
	existing, err := svc.store.FindByURL(ctx, originalURL)
	if err != nil {
		return ShortenResult{}, err
	}
	if existing != nil {
		return ShortenResult{ShortCode: existing.ShortCode, IsNew: false}, nil
	}

	// Generate a new unique short code.
	code, err := svc.gen.Generate(ctx, func(candidate string) bool {
		avail, _ := svc.store.IsCodeAvailable(ctx, candidate)
		return avail
	})
	if err != nil {
		return ShortenResult{}, err
	}

	// Persist the new mapping.
	m := &store.Mapping{
		ShortCode:   code,
		OriginalURL: originalURL,
		CreatedAt:   time.Now().UTC(),
	}
	if insertErr := svc.store.Insert(ctx, m); insertErr != nil {
		// Handle race condition: another goroutine inserted the same original URL.
		var storageErr *apierrors.StorageError
		if errors.As(insertErr, &storageErr) {
			// Retry the lookup — the concurrent insert may have won.
			retry, findErr := svc.store.FindByURL(ctx, originalURL)
			if findErr != nil {
				return ShortenResult{}, findErr
			}
			if retry != nil {
				return ShortenResult{ShortCode: retry.ShortCode, IsNew: false}, nil
			}
		}
		return ShortenResult{}, insertErr
	}

	return ShortenResult{ShortCode: code, IsNew: true}, nil
}

// ShortenWithAlias shortens a URL using the supplied alias as the short code.
// Returns ConflictError if the alias is already in use by a different URL.
func (svc *urlService) ShortenWithAlias(ctx context.Context, originalURL, alias string) (ShortenResult, error) {
	// Check whether this URL is already mapped.
	existing, err := svc.store.FindByURL(ctx, originalURL)
	if err != nil {
		return ShortenResult{}, err
	}
	if existing != nil {
		// If the existing code matches the requested alias, it is already correct.
		if existing.ShortCode == alias {
			return ShortenResult{ShortCode: alias, IsNew: false}, nil
		}
		// The URL is already mapped to a different code — conflict on alias.
		return ShortenResult{}, &apierrors.ConflictError{Alias: alias}
	}

	// Check whether the alias itself is available.
	avail, err := svc.store.IsCodeAvailable(ctx, alias)
	if err != nil {
		return ShortenResult{}, err
	}
	if !avail {
		// Alias is taken by a different URL.
		return ShortenResult{}, &apierrors.ConflictError{Alias: alias}
	}

	// Persist the new mapping.
	m := &store.Mapping{
		ShortCode:   alias,
		OriginalURL: originalURL,
		CreatedAt:   time.Now().UTC(),
	}
	if insertErr := svc.store.Insert(ctx, m); insertErr != nil {
		// Translate any duplicate-key violation to a ConflictError.
		var storageErr *apierrors.StorageError
		if errors.As(insertErr, &storageErr) {
			return ShortenResult{}, &apierrors.ConflictError{Alias: alias}
		}
		return ShortenResult{}, insertErr
	}

	return ShortenResult{ShortCode: alias, IsNew: true}, nil
}

// Resolve returns the original URL for a given short code.
// Returns NotFoundError if the code does not exist.
func (svc *urlService) Resolve(ctx context.Context, code string) (string, error) {
	mapping, err := svc.store.FindByCode(ctx, code)
	if err != nil {
		return "", err
	}
	if mapping == nil {
		return "", &apierrors.NotFoundError{Code: code}
	}
	return mapping.OriginalURL, nil
}
