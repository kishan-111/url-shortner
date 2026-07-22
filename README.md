# URL Shortener

A Go HTTP service that shortens URLs and redirects short codes back to the original URLs.

## Stack

- **Language**: Go 1.22
- **HTTP Router**: [chi](https://github.com/go-chi/chi)
- **Datastore**: MongoDB (`go.mongodb.org/mongo-driver`)
- **Tests**: Go standard `testing` package + [`pgregory.net/rapid`](https://github.com/pgregory-tech/rapid) for property-based tests

## Prerequisites

- Go 1.22+
- MongoDB 6+ (local install or Docker)
- Docker (optional, for running MongoDB in a container)

## Getting Started

### 1. Clone the repository

```bash
git clone https://github.com/yourorg/url-shortener.git
cd url-shortener
```

### 2. Install dependencies

```bash
go mod download
```

### 3. Start MongoDB

**Option A — Docker (recommended, no local install needed)**
```bash
docker run -d \
  --name mongo \
  -p 27017:27017 \
  mongo:7
```

**Option B — Local MongoDB**

Make sure `mongod` is running on port `27017`. If it isn't, start it:
```bash
mongod --dbpath /usr/local/var/mongodb --logpath /usr/local/var/log/mongodb/mongo.log --fork
```

**Option C — MongoDB Atlas (cloud)**

Set the `MONGO_URI` environment variable to your Atlas connection string (see below).

### 4. Run the server

```bash
go run ./cmd/server
```

You should see output like:
```
time=... level=INFO msg="starting url-shortener" port=8080 base_url=http://localhost:8080
```

The server is now listening on **http://localhost:8080**.

### 5. Verify it's working

```bash
curl -s -X POST http://localhost:8080/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com"}' | jq
```

Expected response:
```json
{
  "short_code": "aB3xYz7",
  "short_url": "http://localhost:8080/aB3xYz7"
}
```

### 6. Run the tests

```bash
go test ./...
```

All tests use an in-memory datastore — no running MongoDB instance required.

---

### Environment Variables

| Variable           | Default                        | Description                        |
|--------------------|--------------------------------|------------------------------------|
| `PORT`             | `8080`                         | HTTP listen port                   |
| `MONGO_URI`        | `mongodb://localhost:27017`    | MongoDB connection URI             |
| `MONGO_DB`         | `urlshortener`                 | MongoDB database name              |
| `MONGO_COLLECTION` | `mappings`                     | MongoDB collection name            |
| `BASE_URL`         | `http://localhost:8080`        | Base URL used to build short links |

To override any variable, set it before running the server:
```bash
PORT=9090 BASE_URL=https://sho.rt MONGO_URI=mongodb://user:pass@host:27017 go run ./cmd/server
```

## API

### `POST /shorten`

Shorten a URL, optionally supplying a custom alias.

**Request**
```json
{ "url": "https://example.com/very/long/path", "alias": "my-link" }
```

**Response 201**
```json
{ "short_code": "my-link", "short_url": "http://localhost:8080/my-link" }
```

**Error codes**
| Status | Reason |
|--------|--------|
| 400    | Missing or empty `url` field |
| 409    | Alias already in use |
| 422    | Invalid URL or alias format |
| 500    | Unexpected internal error |

### `GET /{code}`

Redirect to the original URL (HTTP 301). Returns 404 JSON if the code is unknown.

## Project Structure

```
cmd/server/       — entry point (main.go)
internal/
  apierrors/      — typed error types (ValidationError, ConflictError, NotFoundError, StorageError)
  api/            — HTTP handlers and chi router
  codegen/        — collision-free short code generator (crypto/rand, base62)
  service/        — URL service business logic (Shorten, ShortenWithAlias, Resolve)
  store/          — Datastore interface, InMemoryDatastore, MongoDatastore, EnsureIndexes
  validator/      — URL and alias validation
```

## Design Decisions

**Duplicate URL handling**: idempotent — the same URL always returns the same short code. Enforced by a `UNIQUE` index on `original_url` in MongoDB and the same constraint in `InMemoryDatastore`.

**Short-code generation**: 6 random bytes from `crypto/rand`, base62-encoded to 7 characters (~42 bits of entropy). Retry-on-collision up to 10 times. At 10^6 mappings the collision probability per attempt is ~3×10^-7, making retry exhaustion practically impossible.

**Custom aliases**: validated against `[A-Za-z0-9_-]{6,12}`. A 409 is returned if the alias is taken by a different URL.
