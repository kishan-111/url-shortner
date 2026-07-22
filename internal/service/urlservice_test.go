package service_test

import (
	"context"
	"testing"

	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/codegen"
	"github.com/yourorg/url-shortener/internal/service"
	"github.com/yourorg/url-shortener/internal/store"
)

func newService() service.URLService {
	ds := store.NewInMemoryDatastore()
	gen := codegen.New(10)
	return service.New(ds, gen)
}

func TestShorten_NewURL(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	result, err := svc.Shorten(ctx, "https://example.com")
	if err != nil {
		t.Fatalf("Shorten failed: %v", err)
	}
	if !result.IsNew {
		t.Error("expected IsNew to be true for a new URL")
	}
	if result.ShortCode == "" {
		t.Error("expected a non-empty short code")
	}
}

func TestShorten_DuplicateURL_ReturnsSameCode(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	r1, err := svc.Shorten(ctx, "https://example.com")
	if err != nil {
		t.Fatalf("first Shorten failed: %v", err)
	}

	r2, err := svc.Shorten(ctx, "https://example.com")
	if err != nil {
		t.Fatalf("second Shorten failed: %v", err)
	}

	if r2.IsNew {
		t.Error("expected IsNew to be false for duplicate URL")
	}
	if r1.ShortCode != r2.ShortCode {
		t.Errorf("expected same short code; got %q and %q", r1.ShortCode, r2.ShortCode)
	}
}

func TestResolve_KnownCode(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	result, err := svc.Shorten(ctx, "https://example.com")
	if err != nil {
		t.Fatalf("Shorten failed: %v", err)
	}

	resolved, err := svc.Resolve(ctx, result.ShortCode)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if resolved != "https://example.com" {
		t.Errorf("expected %q, got %q", "https://example.com", resolved)
	}
}

func TestResolve_UnknownCode_ReturnsNotFoundError(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	_, err := svc.Resolve(ctx, "notexist")
	if err == nil {
		t.Fatal("expected NotFoundError, got nil")
	}
	if _, ok := err.(*apierrors.NotFoundError); !ok {
		t.Errorf("expected *NotFoundError, got %T: %v", err, err)
	}
}

func TestShortenWithAlias_NewAlias(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	result, err := svc.ShortenWithAlias(ctx, "https://example.com", "myalias")
	if err != nil {
		t.Fatalf("ShortenWithAlias failed: %v", err)
	}
	if result.ShortCode != "myalias" {
		t.Errorf("expected short code %q, got %q", "myalias", result.ShortCode)
	}
	if !result.IsNew {
		t.Error("expected IsNew to be true")
	}
}

func TestShortenWithAlias_ConflictOnExistingAlias(t *testing.T) {
	ctx := context.Background()
	svc := newService()

	if _, err := svc.ShortenWithAlias(ctx, "https://example.com", "myalias"); err != nil {
		t.Fatalf("first ShortenWithAlias failed: %v", err)
	}

	_, err := svc.ShortenWithAlias(ctx, "https://other.com", "myalias")
	if err == nil {
		t.Fatal("expected ConflictError, got nil")
	}
	if _, ok := err.(*apierrors.ConflictError); !ok {
		t.Errorf("expected *ConflictError, got %T: %v", err, err)
	}
}
