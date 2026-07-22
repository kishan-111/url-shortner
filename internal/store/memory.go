package store

import (
	"context"
	"fmt"
	"sync"

	"github.com/yourorg/url-shortener/internal/apierrors"
)

// InMemoryDatastore is a thread-safe, in-memory implementation of Datastore.
// It is intended for use in tests and local development.
type InMemoryDatastore struct {
	mu     sync.RWMutex
	byCode map[string]*Mapping // keyed by short code
	byURL  map[string]*Mapping // keyed by original URL
}

// NewInMemoryDatastore returns a new, empty InMemoryDatastore.
func NewInMemoryDatastore() Datastore {
	return &InMemoryDatastore{
		byCode: make(map[string]*Mapping),
		byURL:  make(map[string]*Mapping),
	}
}

// FindByURL returns the mapping for a given original URL, or nil if not found.
func (s *InMemoryDatastore) FindByURL(_ context.Context, url string) (*Mapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.byURL[url]
	if !ok {
		return nil, nil
	}
	cp := *m
	return &cp, nil
}

// FindByCode returns the mapping for a given short code, or nil if not found.
func (s *InMemoryDatastore) FindByCode(_ context.Context, code string) (*Mapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.byCode[code]
	if !ok {
		return nil, nil
	}
	cp := *m
	return &cp, nil
}

// Insert persists a new mapping.
// Returns *apierrors.StorageError if the short code or original URL already exists.
func (s *InMemoryDatastore) Insert(_ context.Context, mapping *Mapping) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.byCode[mapping.ShortCode]; exists {
		return &apierrors.StorageError{
			Cause: fmt.Errorf("duplicate short_code: %s", mapping.ShortCode),
		}
	}
	if _, exists := s.byURL[mapping.OriginalURL]; exists {
		return &apierrors.StorageError{
			Cause: fmt.Errorf("duplicate original_url: %s", mapping.OriginalURL),
		}
	}

	stored := *mapping
	s.byCode[mapping.ShortCode] = &stored
	s.byURL[mapping.OriginalURL] = &stored
	return nil
}

// IsCodeAvailable returns true iff no mapping uses the given short code.
func (s *InMemoryDatastore) IsCodeAvailable(_ context.Context, code string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, exists := s.byCode[code]
	return !exists, nil
}
