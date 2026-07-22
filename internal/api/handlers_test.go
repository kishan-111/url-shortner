package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yourorg/url-shortener/internal/api"
	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/codegen"
	"github.com/yourorg/url-shortener/internal/service"
	"github.com/yourorg/url-shortener/internal/store"
	"github.com/yourorg/url-shortener/internal/validator"
)

// mockService is a stub URLService for handler tests.
type mockService struct {
	shortenFn          func(ctx context.Context, url string) (service.ShortenResult, error)
	shortenWithAliasFn func(ctx context.Context, url, alias string) (service.ShortenResult, error)
	resolveFn          func(ctx context.Context, code string) (string, error)
}

func (m *mockService) Shorten(ctx context.Context, url string) (service.ShortenResult, error) {
	return m.shortenFn(ctx, url)
}
func (m *mockService) ShortenWithAlias(ctx context.Context, url, alias string) (service.ShortenResult, error) {
	return m.shortenWithAliasFn(ctx, url, alias)
}
func (m *mockService) Resolve(ctx context.Context, code string) (string, error) {
	return m.resolveFn(ctx, code)
}

func newHandlers(svc service.URLService) *api.Handlers {
	return &api.Handlers{
		Service:   svc,
		Validator: validator.New(),
		BaseURL:   "http://localhost:8080",
	}
}

func doPost(t *testing.T, h *api.Handlers, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/shorten", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router := api.NewRouter(h)
	router.ServeHTTP(w, req)
	return w
}

func doGet(t *testing.T, h *api.Handlers, code string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/"+code, nil)
	w := httptest.NewRecorder()
	router := api.NewRouter(h)
	router.ServeHTTP(w, req)
	return w
}

// --- POST /shorten tests ---

func TestShortenHandler_201(t *testing.T) {
	svc := &mockService{
		shortenFn: func(ctx context.Context, url string) (service.ShortenResult, error) {
			return service.ShortenResult{ShortCode: "abc1234", IsNew: true}, nil
		},
	}
	w := doPost(t, newHandlers(svc), map[string]string{"url": "https://example.com"})

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
	var resp api.ShortenResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.ShortCode != "abc1234" {
		t.Errorf("expected short_code %q, got %q", "abc1234", resp.ShortCode)
	}
	if resp.ShortURL != "http://localhost:8080/abc1234" {
		t.Errorf("unexpected short_url %q", resp.ShortURL)
	}
}

func TestShortenHandler_400_MissingURL(t *testing.T) {
	svc := &mockService{}
	w := doPost(t, newHandlers(svc), map[string]string{})

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

func TestShortenHandler_422_InvalidURL(t *testing.T) {
	svc := &mockService{}
	w := doPost(t, newHandlers(svc), map[string]string{"url": "ftp://bad.url"})

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

func TestShortenHandler_422_InvalidAlias(t *testing.T) {
	svc := &mockService{}
	w := doPost(t, newHandlers(svc), map[string]any{
		"url":   "https://example.com",
		"alias": "!bad",
	})

	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("expected 422, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

func TestShortenHandler_409_AliasConflict(t *testing.T) {
	svc := &mockService{
		shortenWithAliasFn: func(ctx context.Context, url, alias string) (service.ShortenResult, error) {
			return service.ShortenResult{}, &apierrors.ConflictError{Alias: alias}
		},
	}
	w := doPost(t, newHandlers(svc), map[string]any{
		"url":   "https://example.com",
		"alias": "myali1",
	})

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

func TestShortenHandler_500_UnexpectedError(t *testing.T) {
	svc := &mockService{
		shortenFn: func(ctx context.Context, url string) (service.ShortenResult, error) {
			return service.ShortenResult{}, &apierrors.StorageError{}
		},
	}
	w := doPost(t, newHandlers(svc), map[string]string{"url": "https://example.com"})

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

// --- GET /{code} tests ---

func TestRedirectHandler_301(t *testing.T) {
	svc := &mockService{
		resolveFn: func(ctx context.Context, code string) (string, error) {
			return "https://example.com", nil
		},
	}
	w := doGet(t, newHandlers(svc), "abc1234")

	if w.Code != http.StatusMovedPermanently {
		t.Errorf("expected 301, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "https://example.com" {
		t.Errorf("expected Location %q, got %q", "https://example.com", loc)
	}
}

func TestRedirectHandler_404_UnknownCode(t *testing.T) {
	svc := &mockService{
		resolveFn: func(ctx context.Context, code string) (string, error) {
			return "", &apierrors.NotFoundError{Code: code}
		},
	}
	w := doGet(t, newHandlers(svc), "noexist")

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
	assertJSONContentType(t, w)
}

// --- integration smoke test ---

func TestRoundTrip_ShortenThenRedirect(t *testing.T) {
	ds := store.NewInMemoryDatastore()
	gen := codegen.New(10)
	svc := service.New(ds, gen)
	h := newHandlers(svc)

	// Shorten
	w := doPost(t, h, map[string]string{"url": "https://example.com/long/path"})
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var resp api.ShortenResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}

	// Redirect
	w2 := doGet(t, h, resp.ShortCode)
	if w2.Code != http.StatusMovedPermanently {
		t.Errorf("expected 301, got %d", w2.Code)
	}
	if loc := w2.Header().Get("Location"); loc != "https://example.com/long/path" {
		t.Errorf("expected Location %q, got %q", "https://example.com/long/path", loc)
	}
}

func assertJSONContentType(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
}
