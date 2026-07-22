package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/yourorg/url-shortener/internal/apierrors"
	"github.com/yourorg/url-shortener/internal/service"
	"github.com/yourorg/url-shortener/internal/validator"
)

// ShortenRequest is the JSON body for POST /shorten.
type ShortenRequest struct {
	URL   string `json:"url"`
	Alias string `json:"alias,omitempty"`
}

// ShortenResponse is the JSON body returned on successful shorten (201).
type ShortenResponse struct {
	ShortCode string `json:"short_code"`
	ShortURL  string `json:"short_url"`
}

// ErrorResponse is the JSON body for all 4xx/5xx responses.
type ErrorResponse struct {
	Error string `json:"error"`
}

// Handlers holds the dependencies for the HTTP handler methods.
type Handlers struct {
	Service   service.URLService
	Validator validator.Validator
	BaseURL   string
}

// ShortenHandler handles POST /shorten.
func (h *Handlers) ShortenHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "url field is required")
		return
	}

	if req.URL == "" {
		writeError(w, http.StatusBadRequest, "url field is required")
		return
	}

	if err := h.Validator.ValidateURL(req.URL); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	var (
		result service.ShortenResult
		err    error
	)

	if req.Alias != "" {
		if err = h.Validator.ValidateAlias(req.Alias); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		result, err = h.Service.ShortenWithAlias(ctx, req.URL, req.Alias)
	} else {
		result, err = h.Service.Shorten(ctx, req.URL)
	}

	if err != nil {
		var conflictErr *apierrors.ConflictError
		var validationErr *apierrors.ValidationError
		switch {
		case errors.As(err, &conflictErr):
			writeError(w, http.StatusConflict, err.Error())
		case errors.As(err, &validationErr):
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			slog.Error("unexpected error shortening URL", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	writeJSON(w, http.StatusCreated, ShortenResponse{
		ShortCode: result.ShortCode,
		ShortURL:  h.BaseURL + "/" + result.ShortCode,
	})
}

// RedirectHandler handles GET /{code}.
func (h *Handlers) RedirectHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	code := chi.URLParam(r, "code")

	originalURL, err := h.Service.Resolve(ctx, code)
	if err != nil {
		var notFoundErr *apierrors.NotFoundError
		if errors.As(err, &notFoundErr) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		slog.Error("unexpected error resolving short code", "code", code, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	http.Redirect(w, r, originalURL, http.StatusMovedPermanently)
}

// writeJSON sets Content-Type and writes v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes an ErrorResponse JSON body with the given status code.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}
