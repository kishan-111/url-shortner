package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/store"
)

func newMapping(code, url string) *store.Mapping {
	return &store.Mapping{
		ShortCode:   code,
		OriginalURL: url,
		CreatedAt:   time.Now(),
	}
}

func TestInMemoryDatastore_InsertAndFindByCode(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	m := newMapping("abc123", "https://example.com")
	if err := ds.Insert(ctx, m); err != nil {
		t.Fatalf("Insert failed: %v", err)
	}

	got, err := ds.FindByCode(ctx, "abc123")
	if err != nil {
		t.Fatalf("FindByCode failed: %v", err)
	}
	if got == nil {
		t.Fatal("expected mapping, got nil")
	}
	if got.OriginalURL != "https://example.com" {
		t.Errorf("expected original URL %q, got %q", "https://example.com", got.OriginalURL)
	}
}

func TestInMemoryDatastore_InsertAndFindByURL(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	m := newMapping("abc123", "https://example.com")
	if err := ds.Insert(ctx, m); err != nil {
		t.Fatalf("Insert failed: %v", err)
	}

	got, err := ds.FindByURL(ctx, "https://example.com")
	if err != nil {
		t.Fatalf("FindByURL failed: %v", err)
	}
	if got == nil {
		t.Fatal("expected mapping, got nil")
	}
	if got.ShortCode != "abc123" {
		t.Errorf("expected short code %q, got %q", "abc123", got.ShortCode)
	}
}

func TestInMemoryDatastore_FindByCode_NotFound(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	got, err := ds.FindByCode(ctx, "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
}

func TestInMemoryDatastore_DuplicateShortCode(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	if err := ds.Insert(ctx, newMapping("abc123", "https://example.com")); err != nil {
		t.Fatalf("first Insert failed: %v", err)
	}

	err := ds.Insert(ctx, newMapping("abc123", "https://other.com"))
	if err == nil {
		t.Fatal("expected StorageError for duplicate short code, got nil")
	}
	var storageErr *apierrors.StorageError
	if _, ok := err.(*apierrors.StorageError); !ok {
		t.Errorf("expected *StorageError, got %T", storageErr)
	}
}

func TestInMemoryDatastore_DuplicateOriginalURL(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	if err := ds.Insert(ctx, newMapping("abc123", "https://example.com")); err != nil {
		t.Fatalf("first Insert failed: %v", err)
	}

	err := ds.Insert(ctx, newMapping("xyz789", "https://example.com"))
	if err == nil {
		t.Fatal("expected StorageError for duplicate original URL, got nil")
	}
	if _, ok := err.(*apierrors.StorageError); !ok {
		t.Errorf("expected *StorageError, got %T", err)
	}
}

func TestInMemoryDatastore_IsCodeAvailable(t *testing.T) {
	ctx := context.Background()
	ds := store.NewInMemoryDatastore()

	avail, err := ds.IsCodeAvailable(ctx, "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !avail {
		t.Error("expected code to be available before insert")
	}

	if err := ds.Insert(ctx, newMapping("abc123", "https://example.com")); err != nil {
		t.Fatalf("Insert failed: %v", err)
	}

	avail, err = ds.IsCodeAvailable(ctx, "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if avail {
		t.Error("expected code to be unavailable after insert")
	}
}
