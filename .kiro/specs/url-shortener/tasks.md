# Implementation Plan: URL Shortener & Link Analytics

## Overview

Implement a Go HTTP service that shortens URLs and redirects short codes back to the original URLs. The implementation follows a bottom-up approach: project scaffolding → typed errors → validation → code generation → in-memory datastore → URL service → MongoDB datastore → HTTP routes → app wiring. Property-based tests using `pgregory.net/rapid` are placed directly alongside the components they verify.

## Tasks

- [x] 1. Initialise project and define shared types
  - Initialise Go module (`go.mod`) with module path (e.g. `github.com/yourorg/url-shortener`)
  - Add dependencies: `github.com/go-chi/chi/v5`, `go.mongodb.org/mongo-driver`, `pgregory.net/rapid`
  - Create `internal/apierrors/errors.go` with the four typed error types: `ValidationError`, `ConflictError`, `NotFoundError`, `StorageError`
  - Each error type must implement the `error` interface; `StorageError` must implement `Unwrap()`
  - Create `internal/store/store.go` defining the `Datastore` interface and `Mapping` struct (fields: `ShortCode`, `OriginalURL`, `CreatedAt`)
  - Create `internal/service/service.go` defining the `URLService` interface and `ShortenResult` struct
  - _Requirements: 1.4, 5.3, 7.1_

- [x] 2. Implement URL and alias validator
  - [x] 2.1 Create `internal/validator/validator.go`
    - Define `Validator` interface with `ValidateURL(url string) error` and `ValidateAlias(alias string) error`
    - Implement `defaultValidator` struct satisfying the interface
    - `ValidateURL`: use `net/url.Parse`, require `http` or `https` scheme, require non-empty host; return `*apierrors.ValidationError` on failure
    - `ValidateAlias`: enforce `[A-Za-z0-9_-]` character set and length `[6, 12]`; return `*apierrors.ValidationError` on failure
    - Export a `New()` constructor returning a `Validator`
    - _Requirements: 4.1, 4.2, 4.3, 2.3_

  - [ ]* 2.2 Write unit tests for validator (`internal/validator/validator_test.go`)
    - Valid `http` and `https` URLs pass `ValidateURL`
    - `ftp://`, `javascript:`, relative paths, and empty string are rejected with `*ValidationError`
    - Alias boundary conditions: length 5 rejected, 6 accepted, 12 accepted, 13 rejected
    - Invalid alias characters (e.g. `!`, space) are rejected
    - _Requirements: 4.1, 4.2, 4.3, 2.3_

  - [ ]* 2.3 Write property test for validator — Property 6
    - `// Feature: url-shortener, Property 6: Invalid URL rejection`
    - Generate arbitrary strings that are NOT valid `http`/`https` URLs using `rapid`
    - Assert `ValidateURL` returns a non-nil `*ValidationError` for every generated input
    - Assert `ValidateURL` returns nil for inputs that ARE structurally valid `http`/`https` URLs
    - _Requirements: 4.1, 4.2, 4.3, 4.4_

- [x] 3. Implement short-code generator
  - [x] 3.1 Create `internal/codegen/codegen.go`
    - Define `CodeGenerator` interface with `Generate(ctx context.Context, isAvailable func(string) bool) (string, error)`
    - Implement `randomCodeGenerator` struct: draw 6 random bytes from `crypto/rand`, base62-encode and truncate to 7 characters
    - Retry up to a configurable maximum (default 10) when `isAvailable` returns false
    - Return an error when the retry limit is exceeded
    - Export a `New(maxRetries int) CodeGenerator` constructor
    - _Requirements: 1.3, 1.4, 1.5, 6.1, 6.2_

  - [ ]* 3.2 Write unit tests for code generator (`internal/codegen/codegen_test.go`)
    - Single call with always-available callback returns a code matching `^[A-Za-z0-9_-]{6,12}$`
    - Generator retries correctly when `isAvailable` returns false for the first N calls then true
    - Generator returns an error after exceeding `maxRetries`
    - _Requirements: 1.4, 6.2_

  - [ ]* 3.3 Write property test for code generator — Property 1 (partial)
    - `// Feature: url-shortener, Property 1: Short-code character-set and length invariant`
    - Use `rapid` to call `Generate` with an always-available callback many times
    - Assert every returned code matches `^[A-Za-z0-9_-]{6,12}$`
    - _Requirements: 1.4, 2.3_

- [x] 4. Implement in-memory datastore
  - [x] 4.1 Create `internal/store/memory.go`
    - Implement `InMemoryDatastore` struct with mutex-protected `map[string]*Mapping` (keyed by short code) and `map[string]*Mapping` (keyed by original URL)
    - Implement all four `Datastore` methods: `FindByURL`, `FindByCode`, `Insert`, `IsCodeAvailable`
    - `Insert` must return a `*StorageError` when either uniqueness constraint (short code or original URL) is violated
    - Export `NewInMemoryDatastore() Datastore` constructor
    - _Requirements: 5.2, 5.3_

  - [ ]* 4.2 Write unit tests for in-memory datastore (`internal/store/memory_test.go`)
    - Insert then `FindByCode` round-trip returns the same mapping
    - Insert then `FindByURL` round-trip returns the same mapping
    - Inserting a duplicate short code returns `*StorageError`
    - Inserting a duplicate original URL returns `*StorageError`
    - `IsCodeAvailable` returns true before insert, false after insert
    - _Requirements: 5.2, 5.3_

- [x] 5. Implement URL service
  - [x] 5.1 Create `internal/service/urlservice.go`
    - Implement `urlService` struct with dependencies `Datastore` and `CodeGenerator`
    - Implement `Shorten(ctx, originalURL) (ShortenResult, error)`:
      - Call `FindByURL`; if found, return existing code with `IsNew: false`
      - Generate new code via `CodeGenerator.Generate` using `IsCodeAvailable` as the availability callback
      - Call `Insert`; if `StorageError` on original URL uniqueness, retry `FindByURL` (handles race)
      - Return new code with `IsNew: true`
    - Implement `ShortenWithAlias(ctx, originalURL, alias) (ShortenResult, error)`:
      - Call `FindByURL`; if found and alias matches existing code, return it with `IsNew: false`
      - If alias is taken by a different URL, return `*ConflictError`
      - Otherwise call `Insert`; translate uniqueness violations to `*ConflictError`
    - Implement `Resolve(ctx, code) (string, error)`:
      - Call `FindByCode`; if nil, return `*NotFoundError`
    - Export `New(store Datastore, gen CodeGenerator) URLService` constructor
    - _Requirements: 1.1, 1.2, 2.1, 2.2, 3.1, 3.2_

  - [ ]* 5.2 Write unit tests for URL service (`internal/service/urlservice_test.go`)
    - Shortening a new URL returns a new code and `IsNew: true`
    - Shortening a duplicate URL returns the existing code and `IsNew: false`
    - Resolving a known code returns the correct URL
    - Resolving an unknown code returns `*NotFoundError`
    - Alias collision returns `*ConflictError`
    - Valid alias for a new URL succeeds with `IsNew: true`
    - _Requirements: 1.1, 1.2, 2.1, 2.2, 3.1, 3.2_

  - [ ]* 5.3 Write property test for URL service — Property 2 (shorten → redirect round-trip)
    - `// Feature: url-shortener, Property 2: Shorten → redirect round-trip`
    - Use `rapid` to generate arbitrary valid `http`/`https` URLs
    - For each: call `Shorten`, then `Resolve` with the returned code; assert resolved URL equals the original input
    - Uses `InMemoryDatastore`
    - _Requirements: 6.4, 8.1_

  - [ ]* 5.4 Write property test for URL service — Property 3 (duplicate URL idempotence)
    - `// Feature: url-shortener, Property 3: Duplicate URL idempotence`
    - Use `rapid` to generate a valid URL and a repeat count N in [1, 10]
    - Call `Shorten` N times on the same URL; assert all returned codes are identical
    - Uses `InMemoryDatastore`
    - _Requirements: 1.2, 8.2_

  - [ ]* 5.5 Write property test for URL service — Property 4 (redirect idempotence)
    - `// Feature: url-shortener, Property 4: Redirect idempotence`
    - Pre-populate `InMemoryDatastore` with a mapping; call `Resolve` multiple times
    - Assert every call returns the same original URL
    - _Requirements: 8.3_

  - [ ]* 5.6 Write property test for URL service — Property 5 (short-code uniqueness invariant)
    - `// Feature: url-shortener, Property 5: Short-code uniqueness invariant`
    - Use `rapid` to generate a slice of distinct valid URLs
    - Shorten each URL; collect all returned codes; assert no two codes are equal
    - Uses `InMemoryDatastore`
    - _Requirements: 6.3_

  - [ ]* 5.7 Write property test for URL service — Property 7 (alias conflict detection)
    - `// Feature: url-shortener, Property 7: Alias conflict detection`
    - Insert an existing mapping into `InMemoryDatastore`
    - Generate a different valid URL and use the existing code as alias
    - Assert `ShortenWithAlias` returns `*ConflictError`
    - Assert the original mapping is unchanged after the failed attempt
    - _Requirements: 2.2_

- [x] 6. Checkpoint — unit and property tests for core components
  - Ensure all tests pass, ask the user if questions arise.

- [x] 7. Implement MongoDB datastore
  - [x] 7.1 Create `internal/store/mongo.go`
    - Implement `MongoDatastore` struct holding a `*mongo.Collection`
    - Implement `FindByURL`, `FindByCode` using `collection.FindOne` with appropriate filters
    - Implement `Insert` using `collection.InsertOne`; detect MongoDB duplicate-key error (`mongo.IsDuplicateKeyError`) and wrap it in `*StorageError`
    - Implement `IsCodeAvailable` using `collection.CountDocuments`
    - Export `NewMongoDatastore(collection *mongo.Collection) Datastore` constructor
    - _Requirements: 5.1, 5.2, 5.3_

  - [x] 7.2 Create `internal/store/indexes.go`
    - Implement `EnsureIndexes(ctx context.Context, collection *mongo.Collection) error`
    - Create unique index on `short_code` and unique index on `original_url` in the `mappings` collection
    - _Requirements: 5.3_

- [x] 8. Implement HTTP route handlers
  - [x] 8.1 Create `internal/api/handlers.go`
    - Define `Handlers` struct holding a `service.URLService`, a `validator.Validator`, and base URL string
    - Implement `ShortenHandler` (`POST /shorten`):
      - Decode JSON body into `ShortenRequest`; return 400 if `url` field missing or empty
      - Call `validator.ValidateURL`; on `*ValidationError` return 422
      - If `alias` provided, call `validator.ValidateAlias`; on `*ValidationError` return 422; then call `service.ShortenWithAlias`
      - Otherwise call `service.Shorten`
      - On `*ConflictError` return 409; on unexpected error return 500 (log via `log/slog`)
      - On success return 201 with `ShortenResponse` JSON
    - Implement `RedirectHandler` (`GET /{code}`):
      - Extract `code` path parameter via `chi.URLParam`
      - Call `service.Resolve`; on `*NotFoundError` return 404 JSON; on unexpected error return 500
      - On success return 301 with `Location` header set to original URL
    - All JSON error responses use `ErrorResponse` struct and `Content-Type: application/json`
    - _Requirements: 1.1, 2.1, 2.2, 3.1, 3.2, 4.4, 7.1, 7.2, 7.3_

  - [x] 8.2 Create `internal/api/routes.go`
    - Register `POST /shorten` and `GET /{code}` on a `chi.Router`
    - Export `NewRouter(h *Handlers) http.Handler`
    - _Requirements: 1.1, 3.1_

  - [ ]* 8.3 Write unit tests for HTTP handlers (`internal/api/handlers_test.go`)
    - 201 response on successful shorten (mock service returns valid result)
    - 409 on alias conflict (mock service returns `*ConflictError`)
    - 422 on bad URL (validator rejects URL)
    - 422 on bad alias (validator rejects alias)
    - 400 on missing URL field
    - 301 on successful redirect with correct `Location` header
    - 404 on unknown short code (mock service returns `*NotFoundError`)
    - 500 on unexpected internal error (mock service returns generic error)
    - `Content-Type: application/json` set on all error responses
    - _Requirements: 1.1, 2.2, 3.1, 3.2, 4.1, 4.2, 4.3, 4.4, 7.1, 7.2, 7.3_

  - [ ]* 8.4 Write property test for handlers — Property 1 (complete, end-to-end)
    - `// Feature: url-shortener, Property 1: Short-code character-set and length invariant`
    - Use `rapid` to generate arbitrary valid URLs (with and without alias)
    - Submit each via `httptest.NewRecorder` through the full handler stack (wired with `InMemoryDatastore`)
    - Assert every `short_code` in the 201 response body matches `^[A-Za-z0-9_-]{6,12}$`
    - _Requirements: 1.4, 2.3_

- [x] 9. Wire the application
  - [x] 9.1 Create `cmd/server/main.go`
    - Read configuration from environment variables: `MONGO_URI`, `MONGO_DB`, `MONGO_COLLECTION`, `BASE_URL`, `PORT` (defaults: `mappings`, `http://localhost:8080`, `8080`)
    - Connect to MongoDB using `mongo.Connect`; call `EnsureIndexes` on startup
    - Instantiate dependencies in order: `InMemoryDatastore` (dev) or `MongoDatastore` (prod), `codegen.New(10)`, `service.New(store, gen)`, `validator.New()`, `api.Handlers{…}`, `api.NewRouter(h)`
    - Start `http.ListenAndServe` on the configured port; log startup info and fatal errors via `log/slog`
    - _Requirements: 5.1_

- [x] 10. Final checkpoint — full test suite
  - Ensure all tests pass (`go test ./...`), ask the user if questions arise.

## Notes

- Tasks marked with `*` are optional and can be skipped for a faster MVP
- Property tests use `pgregory.net/rapid` and `InMemoryDatastore` — no external dependencies needed
- Each property test includes the comment tag `// Feature: url-shortener, Property N: <text>` for traceability
- All seven correctness properties from the design are covered: Properties 1–7
- MongoDB datastore (task 7) requires a running MongoDB instance for manual integration testing; automated tests use `InMemoryDatastore`
- `go test ./...` from the module root runs all unit and property tests
