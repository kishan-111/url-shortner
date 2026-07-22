# Design Document: URL Shortener & Link Analytics

## Overview

The URL Shortener service is a stateless HTTP API that maps long URLs to compact short codes and redirects clients back to the originals. It exposes two primary endpoints:

- `POST /shorten` — accepts a long URL (and optional custom alias) and returns a short code.
- `GET /{code}` — resolves a short code to its original URL and responds with an HTTP 301 redirect.

The service is designed around three clearly separated concerns: **validation**, **short-code generation**, and **persistence**. Each concern is encapsulated in its own component to allow independent testing and future replacement (e.g., swapping MongoDB for another database, or changing the generation algorithm).

The implementation targets a **Go** stack using the standard library `net/http` (with a lightweight `chi` router) as the HTTP framework and **MongoDB** (via `go.mongodb.org/mongo-driver`) as the persistence layer, making it straightforward to run locally with a MongoDB instance and easy to deploy to any container-based environment.

---

## Architecture

```mermaid
graph TD
    Client -->|POST /shorten| API[HTTP API Layer]
    Client -->|GET /:code| API
    API --> Validator
    API --> CodeGenerator[Code Generator]
    API --> UrlService[URL Service]
    UrlService --> Datastore[(Datastore / MongoDB)]
    Validator -->|valid / error| API
    CodeGenerator -->|short code| UrlService
```

**Request flow — shorten:**

1. Client sends `POST /shorten` with `{ url, alias? }`.
2. API layer calls `Validator.ValidateURL(url)` — returns error on failure.
3. If `alias` supplied, API calls `UrlService.ShortenWithAlias(ctx, url, alias)`.
4. If no alias, API calls `CodeGenerator.Generate(ctx)` then `UrlService.Shorten(ctx, url, code)`.
5. `UrlService` checks for an existing mapping before writing; returns existing code for duplicate URLs.
6. API returns `201 Created` with `{ short_code, short_url }`.

**Request flow — redirect:**

1. Client sends `GET /:code`.
2. API layer calls `UrlService.Resolve(ctx, code)`.
3. On hit: returns `301` with `Location: <original_url>`.
4. On miss: returns `404` with JSON error body.

---

## Components and Interfaces

### HTTP API Layer (`internal/api/`)

Thin route handlers — no business logic. Responsible only for parsing HTTP input, calling service methods, and serialising responses.

```go
// POST /shorten — request body
type ShortenRequest struct {
    URL   string `json:"url"`
    Alias string `json:"alias,omitempty"`
}

// POST /shorten — success response
type ShortenResponse struct {
    ShortCode string `json:"short_code"`
    ShortURL  string `json:"short_url"`
}

// All 4xx / 5xx responses
type ErrorResponse struct {
    Error string `json:"error"`
}
```

Routes (registered with `chi.Router`):
- `POST /shorten` → delegates to `URLService`
- `GET /{code}` → delegates to `URLService`

### Validator (`internal/validator/`)

Pure functions — no I/O.

```go
// Validator validates URL strings and alias strings.
type Validator interface {
    ValidateURL(url string) error
    ValidateAlias(alias string) error
}
```

Rules enforced by `ValidateURL`:
- URL must be parseable as a valid URI per RFC 3986 (using `net/url.Parse`).
- Scheme must be `http` or `https`.
- Host component must be present and non-empty.

Rules enforced by `ValidateAlias`:
- Characters restricted to `[A-Za-z0-9_-]`.
- Length between 6 and 12 characters (inclusive).

### Code Generator (`internal/codegen/`)

Pure function — no I/O, but accepts a collision-check callback.

```go
// CodeGenerator produces unique short codes.
type CodeGenerator interface {
    // Generate returns a URL-safe short code not present in the datastore.
    Generate(ctx context.Context, isAvailable func(code string) bool) (string, error)
}
```

Implementation strategy:
- Generate a candidate using 6 random bytes from `crypto/rand`, base62-encoded and truncated to 7 characters (≈ 42 bits of entropy).
- Check availability via the supplied callback.
- Retry up to a configurable maximum (default: 10) if the candidate is taken. This bound is practically unreachable at any realistic scale.

### URL Service (`internal/service/`)

Orchestrates the business logic. Depends on `Datastore` and `CodeGenerator`.

```go
// URLService is the core business logic layer.
type URLService interface {
    // Shorten shortens a URL with an auto-generated code.
    // Returns the existing code if the URL is already mapped.
    Shorten(ctx context.Context, originalURL string) (ShortenResult, error)

    // ShortenWithAlias shortens a URL using the supplied alias as the short code.
    // Returns ConflictError if the alias is already in use.
    ShortenWithAlias(ctx context.Context, originalURL, alias string) (ShortenResult, error)

    // Resolve returns the original URL for a given short code.
    // Returns NotFoundError if the code does not exist.
    Resolve(ctx context.Context, code string) (string, error)
}

// ShortenResult holds the outcome of a shorten operation.
type ShortenResult struct {
    ShortCode string
    IsNew     bool // false when an existing mapping was reused
}
```

### Datastore (`internal/store/`)

Abstracts all persistence. Two concrete implementations are provided: `MongoDatastore` (production default) and `InMemoryDatastore` (test helper).

```go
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

// Mapping is the domain object representing a short-code-to-URL association.
type Mapping struct {
    ShortCode   string    `bson:"short_code"`
    OriginalURL string    `bson:"original_url"`
    CreatedAt   time.Time `bson:"created_at"`
}
```

---

## Data Models

### Mapping (domain / transfer object)

```go
// Mapping holds a short_code → original_url association.
type Mapping struct {
    ShortCode   string    // PK, [A-Za-z0-9_-]{6,12}
    OriginalURL string    // unique — deduplication key
    CreatedAt   time.Time
}
```

### MongoDB Collection Design

**Collection:** `mappings`

Each document in the collection corresponds to one `Mapping`:

```json
{
  "_id":          "<MongoDB ObjectID (auto)>",
  "short_code":   "aB3xYz7",
  "original_url": "https://example.com/very/long/url",
  "created_at":   "2024-01-15T12:34:56Z"
}
```

**Indexes:**

```js
// Unique index on short_code — enforces Short_Code uniqueness at the storage level
db.mappings.createIndex({ short_code: 1 }, { unique: true })

// Unique index on original_url — enforces deduplication (same URL → same code)
db.mappings.createIndex({ original_url: 1 }, { unique: true })
```

The unique index on `original_url` enforces deduplication at the storage level: inserting the same URL twice will trigger a duplicate-key error, which `MongoDatastore.Insert` translates to a `StorageError` that `URLService` handles by returning the existing mapping. The unique index on `short_code` enforces code uniqueness at the storage level (Requirement 5.3).

### HTTP Request / Response Shapes

**`POST /shorten` — success (201)**
```json
{
  "short_code": "aB3xYz7",
  "short_url": "https://sho.rt/aB3xYz7"
}
```

**Error body (all 4xx / 5xx)**
```json
{
  "error": "<descriptive message>"
}
```

**`GET /{code}` — success (301)**
```
HTTP/1.1 301 Moved Permanently
Location: https://example.com/very/long/url
```

---

## Correctness Properties

*A property is a characteristic or behavior that should hold true across all valid executions of a system — essentially, a formal statement about what the system should do. Properties serve as the bridge between human-readable specifications and machine-verifiable correctness guarantees.*

### Property 1: Short-code character-set and length invariant

*For any* Original_URL submitted to `POST /shorten` (with or without an alias), the returned Short_Code SHALL consist exclusively of characters from `[A-Za-z0-9_-]` and SHALL have length in `[6, 12]`.

**Validates: Requirements 1.4, 2.3**

---

### Property 2: Shorten → redirect round-trip

*For any* valid Original_URL, shortening it and then resolving the returned Short_Code SHALL yield the same Original_URL that was submitted.

**Validates: Requirements 6.4, 8.1**

---

### Property 3: Duplicate URL idempotence

*For any* valid Original_URL, submitting it to `POST /shorten` N times (N ≥ 1) SHALL always return the same Short_Code on every call.

**Validates: Requirements 1.2, 8.2**

---

### Property 4: Redirect idempotence

*For any* Short_Code stored in the Datastore, calling `GET /{code}` any number of times SHALL always resolve to the same Original_URL.

**Validates: Requirements 8.3**

---

### Property 5: Short-code uniqueness invariant

*For any* two distinct Original_URLs that have each been successfully shortened, their respective Short_Codes SHALL be distinct — no two mappings share a Short_Code.

**Validates: Requirements 6.3**

---

### Property 6: Invalid URL rejection

*For any* string that is not a valid `http`/`https` URL (wrong scheme, missing host, malformed syntax, or empty), submitting it to `POST /shorten` SHALL never create a Mapping and SHALL return a 4xx response.

**Validates: Requirements 4.1, 4.2, 4.3, 4.4**

---

### Property 7: Alias conflict detection

*For any* existing Short_Code C already stored in the Datastore, a `POST /shorten` request supplying C as an alias for a *different* Original_URL SHALL always return HTTP 409 and SHALL leave the existing Mapping unchanged.

**Validates: Requirements 2.2**

---

## Error Handling

| Scenario | HTTP Status | Response |
|---|---|---|
| Missing / empty `url` field | 400 Bad Request | `{ "error": "url field is required" }` |
| Malformed URL / wrong scheme / no host | 422 Unprocessable Entity | `{ "error": "<reason>" }` |
| Alias violates character-set or length | 422 Unprocessable Entity | `{ "error": "alias must match [A-Za-z0-9_-]{6,12}" }` |
| Alias already in use | 409 Conflict | `{ "error": "alias '<alias>' is already taken" }` |
| Short code not found | 404 Not Found | `{ "error": "short code '<code>' not found" }` |
| Unexpected internal error | 500 Internal Server Error | `{ "error": "internal server error" }` (details logged server-side only) |

All error responses include `Content-Type: application/json`.

Errors are modelled as Go sentinel error types in `internal/apierrors/`:

```go
// ValidationError is returned when request input fails validation (HTTP 422).
type ValidationError struct{ Message string }
func (e *ValidationError) Error() string { return e.Message }

// ConflictError is returned when an alias is already in use (HTTP 409).
type ConflictError struct{ Alias string }
func (e *ConflictError) Error() string {
    return fmt.Sprintf("alias '%s' is already taken", e.Alias)
}

// NotFoundError is returned when a short code cannot be resolved (HTTP 404).
type NotFoundError struct{ Code string }
func (e *NotFoundError) Error() string {
    return fmt.Sprintf("short code '%s' not found", e.Code)
}

// StorageError wraps unexpected persistence-layer failures (HTTP 500).
type StorageError struct{ Cause error }
func (e *StorageError) Error() string { return "storage error" }
func (e *StorageError) Unwrap() error { return e.Cause }
```

The API layer uses `errors.As` to inspect the concrete error type returned by `URLService` and maps it to the appropriate HTTP status code, logging unexpected errors (anything not matched above) via the standard `log/slog` package before returning a 500 with a generic message.

---

## Testing Strategy

### Unit Tests (example-based)

Written using Go's standard `testing` package. Focused on specific examples, edge cases, and integration points between components.

- `Validator`:
  - Valid `http` and `https` URLs pass.
  - URLs with `ftp://`, `javascript:`, relative paths, and empty strings are rejected.
  - Alias character-set and length boundary conditions (length 5 rejected, 6 accepted, 12 accepted, 13 rejected; invalid chars rejected).
- `CodeGenerator`:
  - Generated codes match `[A-Za-z0-9_-]{6,12}`.
  - Retries when `isAvailable` returns false the first time.
  - Returns error after exceeding maximum retries.
- `URLService`:
  - Shortening a new URL returns a new code and `IsNew: true`.
  - Shortening a duplicate URL returns the existing code and `IsNew: false`.
  - Resolving a known code returns the correct URL.
  - Resolving an unknown code returns `NotFoundError`.
  - Conflict on alias collision returns `ConflictError`.
- `InMemoryDatastore`:
  - Insert then find round-trip.
  - Uniqueness violation returns error.
- HTTP routes:
  - 201 on successful shorten.
  - 409 on alias conflict.
  - 422 on bad URL.
  - 400 on missing URL field.
  - 301 on successful redirect.
  - 404 on unknown code.
  - 500 on unexpected internal error (mock returns error).
  - `Content-Type: application/json` on all error responses.

### Property-Based Tests

Using **`pgregory.net/rapid`** (Go property-based testing library). Each test runs a minimum of **100 iterations** (rapid's default; raised via `rapid.Settings{MaxRuns: 100}` where needed).

Each test is tagged with a comment in the format:
`// Feature: url-shortener, Property N: <property_text>`

All property tests use `InMemoryDatastore` so they are fast and free of I/O.

- **Property 1** — Generate arbitrary valid URLs and arbitrary valid aliases; assert that every returned short code matches the regexp `^[A-Za-z0-9_-]{6,12}$`.
- **Property 2** — Generate arbitrary valid URLs; shorten then resolve; assert the resolved URL equals the input.
- **Property 3** — Generate arbitrary valid URLs and a repeat count N (1–10); shorten the same URL N times; assert all returned short codes are identical.
- **Property 4** — Generate arbitrary short codes already present in the `InMemoryDatastore`; resolve them multiple times; assert all results are identical.
- **Property 5** — Generate slices of distinct valid URLs; shorten each; collect all returned codes; assert the collected codes are all distinct.
- **Property 6** — Generate arbitrary strings that are not valid `http`/`https` URLs; assert that each shorten attempt returns a non-nil error (`ValidationError`) and creates no new mapping.
- **Property 7** — Insert an existing mapping into the `InMemoryDatastore`, then attempt to shorten a *different* URL with the existing code as alias; assert `ConflictError` is returned and the original mapping is unchanged.
