# Requirements Document

## Introduction

A URL Shortener & Link Analytics service that accepts long URLs and returns compact, URL-safe short codes. The service exposes two primary HTTP endpoints: one to shorten a URL and one to redirect a short code back to the original URL. It persists all mappings in a datastore, supports custom aliases, validates inputs, and handles duplicate URLs with deliberate, documented behaviour. Short-code generation must be collision-free across repeated calls.

## Glossary

- **System**: The URL Shortener service as a whole.
- **API**: The HTTP interface exposed by the System.
- **Short_Code**: A URL-safe alphanumeric string (e.g. `aB3xYz`) that uniquely identifies a mapping.
- **Alias**: A user-supplied Short_Code provided at shorten time instead of a generated one.
- **Original_URL**: The full URL submitted by a client for shortening.
- **Mapping**: The persistent association between a Short_Code and an Original_URL.
- **Datastore**: The persistence layer that stores Mappings.
- **Validator**: The component responsible for checking URL syntax and structure.
- **Code_Generator**: The component responsible for producing collision-free Short_Codes.
- **Redirect_Response**: An HTTP 301 Moved Permanently response containing the Original_URL in the `Location` header.

---

## Requirements

### Requirement 1: Shorten a URL

**User Story:** As a client, I want to submit a long URL and receive a short code, so that I can share a compact link that redirects to the original.

#### Acceptance Criteria

1. WHEN a `POST /shorten` request is received with a valid Original_URL, THE API SHALL return an HTTP 201 response containing the generated Short_Code and the full shortened URL.
2. WHEN a `POST /shorten` request is received with a valid Original_URL that has already been shortened, THE API SHALL return the existing Short_Code for that Original_URL without creating a duplicate Mapping.
3. WHEN a `POST /shorten` request is received and no Alias is provided, THE Code_Generator SHALL produce a Short_Code that is unique across all existing Mappings.
4. THE Short_Code SHALL consist only of URL-safe characters from the set `[A-Za-z0-9_-]` and SHALL be between 6 and 12 characters in length.
5. THE Code_Generator SHALL use a strategy that prevents collisions across repeated calls (e.g. sufficient entropy, uniqueness check before persistence, or deterministic hashing with conflict resolution).

---

### Requirement 2: Custom Alias Support

**User Story:** As a client, I want to supply a custom short code when shortening a URL, so that the resulting link is human-readable and memorable.

#### Acceptance Criteria

1. WHEN a `POST /shorten` request is received with an Alias, THE API SHALL use the Alias as the Short_Code for the new Mapping, provided no existing Mapping uses that Alias.
2. WHEN a `POST /shorten` request is received with an Alias that is already in use by an existing Mapping, THE API SHALL return an HTTP 409 Conflict response with a descriptive error message.
3. THE Alias SHALL comply with the same character-set and length constraints defined in Requirement 1, Acceptance Criterion 4; IF the Alias violates those constraints, THEN THE API SHALL return an HTTP 422 Unprocessable Entity response with a descriptive error message.

---

### Requirement 3: Redirect to Original URL

**User Story:** As an end user, I want to visit a short link and be sent to the original URL, so that I reach the intended destination without knowing the long URL.

#### Acceptance Criteria

1. WHEN a `GET /{code}` request is received and a Mapping exists for that Short_Code, THE API SHALL return a Redirect_Response (HTTP 301) with the `Location` header set to the Original_URL.
2. WHEN a `GET /{code}` request is received and no Mapping exists for that Short_Code, THE API SHALL return an HTTP 404 Not Found response with a descriptive error message.

---

### Requirement 4: URL Validation

**User Story:** As a client, I want invalid URLs to be rejected before a short code is created, so that the service only stores reachable and well-formed links.

#### Acceptance Criteria

1. WHEN a `POST /shorten` request is received, THE Validator SHALL check that the Original_URL is syntactically well-formed according to RFC 3986.
2. WHEN a `POST /shorten` request is received with a URL that uses a scheme other than `http` or `https`, THE Validator SHALL reject the request, and THE API SHALL return an HTTP 422 Unprocessable Entity response with a descriptive error message.
3. WHEN a `POST /shorten` request is received with a URL that has no host component, THE Validator SHALL reject the request, and THE API SHALL return an HTTP 422 Unprocessable Entity response with a descriptive error message.
4. IF the request body is missing the URL field or the field is empty, THEN THE API SHALL return an HTTP 400 Bad Request response with a descriptive error message.

---

### Requirement 5: Persistence

**User Story:** As a system operator, I want all Mappings stored durably in a Datastore, so that short links remain resolvable across service restarts.

#### Acceptance Criteria

1. THE Datastore SHALL persist every Mapping created via `POST /shorten` so that it survives a service restart.
2. WHEN a Mapping is written to the Datastore, THE System SHALL be able to retrieve it by Short_Code in subsequent `GET /{code}` requests.
3. THE Datastore SHALL enforce uniqueness of Short_Code values at the storage level to prevent duplicate Mappings.

---

### Requirement 6: Short-Code Generation Correctness

**User Story:** As a developer, I want the short-code generation strategy to be demonstrably collision-free, so that no two Original_URLs ever share the same Short_Code.

#### Acceptance Criteria

1. THE Code_Generator SHALL produce Short_Codes with sufficient randomness or uniqueness guarantees such that the probability of an undetected collision is negligible (e.g. at least 36 bits of entropy for codes up to 10^6 Mappings).
2. WHEN the Code_Generator produces a candidate Short_Code that already exists in the Datastore, THE System SHALL retry with a new candidate until a unique Short_Code is found.
3. FOR ALL pairs of Short_Codes stored in the Datastore, the Short_Codes SHALL be distinct (uniqueness invariant).
4. FOR ALL Mappings stored in the Datastore, a `GET /{code}` request using the Short_Code returned by `POST /shorten` SHALL redirect to the same Original_URL that was submitted (round-trip property).

---

### Requirement 7: API Error Responses

**User Story:** As a client, I want all error responses to include a machine-readable and human-readable message, so that I can handle failures programmatically and diagnose problems quickly.

#### Acceptance Criteria

1. WHEN THE API returns any 4xx or 5xx response, THE API SHALL include a JSON body with at minimum an `error` field containing a descriptive string.
2. THE API SHALL return `Content-Type: application/json` for all JSON responses including error responses.
3. IF an unexpected internal error occurs, THEN THE API SHALL return an HTTP 500 Internal Server Error response and SHALL log the error details internally without exposing stack traces to the client.

---

### Requirement 8: Round-Trip Correctness (Parser/Serializer Analogue)

**User Story:** As a developer, I want to verify that shortening a URL and then following the short link always returns the original URL, so that the core contract of the service is provably correct.

#### Acceptance Criteria

1. FOR ALL valid Original_URLs submitted to `POST /shorten`, the Short_Code returned in the response SHALL be resolvable via `GET /{code}` to the same Original_URL (shorten → redirect round-trip).
2. WHEN the same Original_URL is submitted to `POST /shorten` more than once, THE API SHALL return the same Short_Code on every call (idempotent duplicate behaviour).
3. FOR ALL Short_Codes stored in the Datastore, applying `GET /{code}` SHALL be idempotent — repeated redirects SHALL always resolve to the same Original_URL.
