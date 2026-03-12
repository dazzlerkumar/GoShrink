# GoShrink — Implementation Guide

> A phase-by-phase developer guide to building the GoShrink URL shortener in Go.
> Each phase builds on the previous. Follow them in order.

---

## Phase 0 — Project Initialization

### Step 1: Initialize the Go Module

```bash
mkdir goshrink && cd goshrink
go mod init github.com/<your-username>/goshrink
```

### Step 2: Create the Directory Skeleton

```bash
mkdir -p cmd/goshrink-server \
  internal/{api,service,store/{postgres,redis},config} \
  pkg/{base62,snowflake} \
  migrations \
  deployments
```

### Step 3: Install Core Dependencies

```bash
go get github.com/go-chi/chi/v5          # HTTP router
go get github.com/jmoiron/sqlx           # SQL toolkit
go get github.com/lib/pq                 # PostgreSQL driver
go get github.com/redis/go-redis/v9      # Redis client
go get go.uber.org/zap                   # Structured logging
```

> **Note on viper**: We initially included Viper but shifted to a zero-dependency
> approach using the standard library (Phase 1) to keep the project slim.

> **📝 Note — Go Modules (`go.mod`)**
>
> `go mod init` creates a `go.mod` file — the manifest of your module. Every
> package you `go get` is recorded here with its exact version, making builds
> 100% reproducible. The `internal/` directory is a Go convention that makes
> packages **private** — they cannot be imported by any external module,
> enforcing strict encapsulation of your business logic.

---

## Phase 1 — Configuration Layer (`internal/config`)

### Step 1: Define the Config Struct & Loader

**`internal/config/config.go`**

```go
package config

import (
    "bufio"
    "fmt"
    "os"
    "strings"
)

type Config struct {
    ServerPort  string
    DatabaseURL string
    RedisAddr   string
    MachineID   int64
}

func Load() (*Config, error) {
    if err := loadEnvFile(".env"); err != nil && !os.IsNotExist(err) {
        return nil, fmt.Errorf("loading .env: %w", err)
    }

    cfg := &Config{
        ServerPort:  getEnv("SERVER_PORT", "8080"),
        DatabaseURL: getEnv("DATABASE_URL", ""),
        RedisAddr:   getEnv("REDIS_ADDR", "localhost:6379"),
    }

    if cfg.DatabaseURL == "" {
        return nil, fmt.Errorf("DATABASE_URL is required")
    }

    var machineID int64
    if id := os.Getenv("MACHINE_ID"); id != "" {
        fmt.Sscan(id, &machineID)
    }
    cfg.MachineID = machineID

    return cfg, nil
}

func getEnv(key, fallback string) string {
    if v := os.Getenv(key); v != "" {
        return v
    }
    return fallback
}

func loadEnvFile(path string) error {
    f, err := os.Open(path)
    if err != nil {
        return err
    }
    defer f.Close()

    scanner := bufio.NewScanner(f)
    for scanner.Scan() {
        line := strings.TrimSpace(scanner.Text())
        if line == "" || strings.HasPrefix(line, "#") {
            continue
        }
        key, value, ok := strings.Cut(line, "=")
        if !ok {
            continue
        }
        key = strings.TrimSpace(key)
        value = strings.Trim(strings.TrimSpace(value), `"'`)
        if err := os.Setenv(key, value); err != nil {
            return err
        }
    }
    return scanner.Err()
}
```

### Step 2: Create the `.env` File

```dotenv
SERVER_PORT=8080
DATABASE_URL=postgres://user:pass@localhost:5432/goshrink?sslmode=disable
REDIS_ADDR=localhost:6379
MACHINE_ID=1
```

> **📝 Note — Zero-Dependency Configuration**
>
> Instead of using external libraries like Viper, we use a custom `.env` parser
> built with `bufio.Scanner` and `strings.Cut`. This keeps our dependency graph
> clean and makes the application faster to build and deploy. We use `os.Getenv`
> for retrieving values and `fmt.Sscan` for basic type conversion (like string
> to `int64`).

---

## Phase 2 — Unique ID Generation (`pkg/snowflake`)

### Step 1: Implement the Snowflake ID Generator

**`pkg/snowflake/snowflake.go`**

```go
package snowflake

import (
    "sync"
    "time"
)

const (
    epoch         = int64(1700000000000) // Custom epoch (ms)
    machineBits   = 10
    sequenceBits  = 12
    maxMachineID  = -1 ^ (-1 << machineBits)  // 1023
    maxSequence   = -1 ^ (-1 << sequenceBits) // 4095
)

type Generator struct {
    mu          sync.Mutex
    machineID   int64
    sequence    int64
    lastTimestamp int64
}

func New(machineID int64) *Generator {
    return &Generator{machineID: machineID & maxMachineID}
}

func (g *Generator) NextID() int64 {
    g.mu.Lock()
    defer g.mu.Unlock()

    now := time.Now().UnixMilli() - epoch

    if now == g.lastTimestamp {
        g.sequence = (g.sequence + 1) & maxSequence
        if g.sequence == 0 {
            for now <= g.lastTimestamp {
                now = time.Now().UnixMilli() - epoch
            }
        }
    } else {
        g.sequence = 0
    }

    g.lastTimestamp = now

    return (now << (machineBits + sequenceBits)) |
        (g.machineID << sequenceBits) |
        g.sequence
}
```

> **📝 Note — `sync.Mutex` and Goroutine Safety**
>
> A `sync.Mutex` (mutual exclusion lock) ensures only **one goroutine** can
> execute the critical section at a time. Without it, two concurrent HTTP
> requests could read the same `lastTimestamp` and `sequence` values, producing
> **duplicate IDs** — a critical correctness failure. `defer g.mu.Unlock()` is
> idiomatic Go: it guarantees the lock is released even if the function panics.
>
> The bitwise operations (`<<`, `|`, `^`) pack three pieces of data — a
> timestamp, a machine ID, and a sequence number — into a single `int64`. This
> produces **time-ordered, globally unique** IDs without any database round-trip.

---

## Phase 3 — Base62 Encoding (`pkg/base62`)

### Step 1: Implement Encode and Decode

**`pkg/base62/base62.go`**

```go
package base62

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func Encode(n int64) string {
    if n == 0 {
        return string(alphabet[0])
    }

    result := []byte{}
    for n > 0 {
        result = append([]byte{alphabet[n%62]}, result...)
        n /= 62
    }
    return string(result)
}

func Decode(s string) int64 {
    var n int64
    for _, c := range s {
        n = n*62 + int64(indexOf(c))
    }
    return n
}

func indexOf(c rune) int {
    for i, r := range alphabet {
        if r == c {
            return i
        }
    }
    return -1
}
```

> **📝 Note — Why Base62 and Not MD5/SHA?**
>
> Hashing (MD5, SHA) is **non-reversible** and inherently risks **collisions**
> — two different long URLs producing the same hash. Base62 encoding a unique
> Snowflake ID is **collision-free by design** because the input integer is
> already globally unique. `62^6` = ~56 billion possible codes from just 6
> characters, giving enormous headroom. The `[]byte` slice with `append(...,
> result...)` is a prepend trick — Go slices grow at the end, so we
> pre-pend each character to build the string in the correct order.

---

## Phase 4 — Database Schema & Migrations (`migrations/`)

### Step 1: Write the Initial Migration

**`migrations/001_create_url_mappings.sql`**

```sql
CREATE TABLE url_mappings (
    id          BIGINT NOT NULL,
    short_code  VARCHAR(10) NOT NULL,
    long_url    TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ,
    click_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (short_code, created_at)
) PARTITION BY RANGE (created_at);

-- Create initial partition for current year
CREATE TABLE url_mappings_2025
    PARTITION OF url_mappings
    FOR VALUES FROM ('2025-01-01') TO ('2026-01-01');

CREATE INDEX idx_short_code ON url_mappings (short_code);
```

### Step 2: Run Migrations

Add a `migrate` target to your `Makefile`:

```makefile
migrate:
	psql $(DATABASE_URL) -f migrations/001_create_url_mappings.sql
```

> **📝 Note — Partitioned Tables in PostgreSQL**
>
> `PARTITION BY RANGE (created_at)` splits a logical table into physical
> sub-tables by time range. When you query by `short_code`, Postgres uses
> **partition pruning** to scan only the relevant partition's index — not a
> 1-billion-row monolithic index. This keeps query times consistent (O(log n)
> on a small index) as data scales infinitely. This is the key database
> strategy that separates senior-level architecture from beginner design.

---

## Phase 5 — Data Store Layer (`internal/store`)

### Step 1: Define the Repository Interface

**`internal/store/store.go`**

```go
package store

import "context"

type URLRecord struct {
    ID        int64
    ShortCode string
    LongURL   string
    ExpiresAt *int64
}

type URLStore interface {
    Save(ctx context.Context, record URLRecord) error
    FindByShortCode(ctx context.Context, code string) (*URLRecord, error)
    IncrementClickCount(ctx context.Context, code string) error
}

type CacheStore interface {
    Get(ctx context.Context, key string) (string, error)
    Set(ctx context.Context, key, value string, ttlSeconds int) error
    Delete(ctx context.Context, key string) error
}
```

### Step 2: Implement PostgreSQL Store

**`internal/store/postgres/url_store.go`**

```go
package postgres

import (
    "context"
    "database/sql"

    "github.com/<you>/goshrink/internal/store"
    "github.com/jmoiron/sqlx"
)

type URLStore struct {
    db *sqlx.DB
}

func NewURLStore(db *sqlx.DB) *URLStore {
    return &URLStore{db: db}
}

func (s *URLStore) Save(ctx context.Context, r store.URLRecord) error {
    const query = `
        INSERT INTO url_mappings (id, short_code, long_url, expires_at)
        VALUES ($1, $2, $3, $4)`
    _, err := s.db.ExecContext(ctx, query, r.ID, r.ShortCode, r.LongURL, r.ExpiresAt)
    return err
}

func (s *URLStore) FindByShortCode(ctx context.Context, code string) (*store.URLRecord, error) {
    const query = `
        SELECT id, short_code, long_url, expires_at
        FROM url_mappings
        WHERE short_code = $1
        LIMIT 1`

    var r store.URLRecord
    err := s.db.GetContext(ctx, &r, query, code)
    if err == sql.ErrNoRows {
        return nil, nil
    }
    return &r, err
}

func (s *URLStore) IncrementClickCount(ctx context.Context, code string) error {
    const query = `UPDATE url_mappings SET click_count = click_count + 1 WHERE short_code = $1`
    _, err := s.db.ExecContext(ctx, query, code)
    return err
}
```

### Step 3: Implement Redis Cache Store

**`internal/store/redis/cache_store.go`**

```go
package redis

import (
    "context"
    "time"

    "github.com/redis/go-redis/v9"
)

type CacheStore struct {
    client *redis.Client
}

func NewCacheStore(addr string) *CacheStore {
    rdb := redis.NewClient(&redis.Options{Addr: addr})
    return &CacheStore{client: rdb}
}

func (c *CacheStore) Get(ctx context.Context, key string) (string, error) {
    return c.client.Get(ctx, key).Result()
}

func (c *CacheStore) Set(ctx context.Context, key, value string, ttlSeconds int) error {
    return c.client.Set(ctx, key, value, time.Duration(ttlSeconds)*time.Second).Err()
}

func (c *CacheStore) Delete(ctx context.Context, key string) error {
    return c.client.Del(ctx, key).Result()
}
```

> **📝 Note — Interface-Driven Design (Dependency Inversion)**
>
> The `URLStore` and `CacheStore` are **interfaces**, not concrete types. The
> service layer only knows about these interfaces — it has zero coupling to
> `sqlx`, `redis`, or any third-party package. This is Go's implementation of
> the **Dependency Inversion Principle**: high-level modules (service) do not
> depend on low-level modules (postgres). The consequence: you can write unit
> tests by creating a simple in-memory mock that implements the same interface,
> with no database running.

---

## Phase 6 — Business Logic (`internal/service`)

**`internal/service/url_service.go`**

```go
package service

import (
    "context"
    "fmt"
    "time"

    "github.com/<you>/goshrink/internal/store"
    "github.com/<you>/goshrink/pkg/base62"
    "github.com/<you>/goshrink/pkg/snowflake"
)

const cacheTTL = 3600 // 1 hour

type URLService struct {
    urlStore   store.URLStore
    cacheStore store.CacheStore
    idGen      *snowflake.Generator
}

func NewURLService(us store.URLStore, cs store.CacheStore, idGen *snowflake.Generator) *URLService {
    return &URLService{urlStore: us, cacheStore: cs, idGen: idGen}
}

func (s *URLService) Shorten(ctx context.Context, longURL string) (string, error) {
    id := s.idGen.NextID()
    shortCode := base62.Encode(id)

    record := store.URLRecord{
        ID:        id,
        ShortCode: shortCode,
        LongURL:   longURL,
    }

    if err := s.urlStore.Save(ctx, record); err != nil {
        return "", fmt.Errorf("saving url: %w", err)
    }

    // Populate cache immediately on write (write-through)
    _ = s.cacheStore.Set(ctx, shortCode, longURL, cacheTTL)

    return shortCode, nil
}

func (s *URLService) Resolve(ctx context.Context, shortCode string) (string, error) {
    // 1. Check cache first
    longURL, err := s.cacheStore.Get(ctx, shortCode)
    if err == nil {
        go s.trackClick(shortCode) // non-blocking analytics
        return longURL, nil
    }

    // 2. Cache miss — hit the database
    record, err := s.urlStore.FindByShortCode(ctx, shortCode)
    if err != nil {
        return "", fmt.Errorf("finding short code: %w", err)
    }
    if record == nil {
        return "", fmt.Errorf("short code not found")
    }

    // 3. Check expiry
    if record.ExpiresAt != nil && time.Now().Unix() > *record.ExpiresAt {
        return "", fmt.Errorf("link has expired")
    }

    // 4. Populate cache for next request
    _ = s.cacheStore.Set(ctx, shortCode, record.LongURL, cacheTTL)

    go s.trackClick(shortCode) // non-blocking analytics
    return record.LongURL, nil
}

func (s *URLService) trackClick(shortCode string) {
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    _ = s.urlStore.IncrementClickCount(ctx, shortCode)
}
```

> **📝 Note — Goroutines for Non-Blocking Analytics**
>
> `go s.trackClick(shortCode)` launches `trackClick` as a **goroutine** — an
> independently scheduled, lightweight thread managed by the Go runtime (not
> the OS). This means the HTTP response (the 302 redirect) is sent to the user
> **immediately**, without waiting for the database `UPDATE` to complete.
> This is how GoShrink achieves sub-10ms redirect latency even while tracking
> every click. Note: the goroutine uses its own `context.WithTimeout` because
> the parent HTTP request context will be cancelled once the response is sent.
>
> `fmt.Errorf("...: %w", err)` uses **error wrapping** (`%w` verb). This
> preserves the original error in the chain, allowing callers to use
> `errors.Is()` or `errors.As()` for precise error inspection without losing
> the root cause.

---

## Phase 7 — HTTP Transport Layer (`internal/api`)

### Step 1: Define Route Handlers

**`internal/api/handler.go`**

```go
package api

import (
    "encoding/json"
    "net/http"

    "github.com/<you>/goshrink/internal/service"
)

type Handler struct {
    svc *service.URLService
}

func NewHandler(svc *service.URLService) *Handler {
    return &Handler{svc: svc}
}

type shortenRequest struct {
    LongURL string `json:"long_url"`
}

type shortenResponse struct {
    ShortCode string `json:"short_code"`
    ShortURL  string `json:"short_url"`
}

func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
    var req shortenRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.LongURL == "" {
        http.Error(w, "invalid request body", http.StatusBadRequest)
        return
    }

    shortCode, err := h.svc.Shorten(r.Context(), req.LongURL)
    if err != nil {
        http.Error(w, "internal server error", http.StatusInternalServerError)
        return
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(shortenResponse{
        ShortCode: shortCode,
        ShortURL:  "https://gshrink.io/" + shortCode,
    })
}

func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
    // chi URL parameter extraction
    shortCode := r.PathValue("code")

    longURL, err := h.svc.Resolve(r.Context(), shortCode)
    if err != nil {
        http.Error(w, "not found", http.StatusNotFound)
        return
    }

    http.Redirect(w, r, longURL, http.StatusFound) // 302
}
```

### Step 2: Set Up the Router

**`internal/api/router.go`**

```go
package api

import (
    "net/http"

    "github.com/go-chi/chi/v5"
    "github.com/go-chi/chi/v5/middleware"
)

func NewRouter(h *Handler) http.Handler {
    r := chi.NewRouter()

    r.Use(middleware.Logger)
    r.Use(middleware.Recoverer)
    r.Use(middleware.RealIP)

    r.Post("/api/shorten", h.Shorten)
    r.Get("/{code}", h.Redirect)

    return r
}
```

> **📝 Note — `http.Handler` Interface and Middleware**
>
> In Go's `net/http` package, `http.Handler` is an interface with a single
> method: `ServeHTTP(w ResponseWriter, r *Request)`. Chi's middleware pattern
> wraps handlers using the **decorator pattern** — each `r.Use(...)` call
> wraps the entire router in another `http.Handler`, adding cross-cutting
> concerns (logging, panic recovery) **without touching business logic**.
> `middleware.Recoverer` catches any `panic()` in a handler and converts it
> into a 500 response, preventing the entire server from crashing due to one
> bad request.
>
> `http.StatusFound` (302) is used instead of 301 (Permanent Redirect)
> because 301 is cached by browsers forever — if the long URL changes, users
> would never see the update. 302 forces the browser to ask GoShrink every
> time, enabling analytics tracking and URL updates.

---

## Phase 8 — Application Entry Point (`cmd/goshrink-server`)

**`cmd/goshrink-server/main.go`**

```go
package main

import (
    "log"
    "net/http"

    "github.com/<you>/goshrink/internal/api"
    "github.com/<you>/goshrink/internal/config"
    "github.com/<you>/goshrink/internal/service"
    pgstore "github.com/<you>/goshrink/internal/store/postgres"
    rdstore "github.com/<you>/goshrink/internal/store/redis"
    "github.com/<you>/goshrink/pkg/snowflake"

    "github.com/jmoiron/sqlx"
    _ "github.com/lib/pq"
)

func main() {
    cfg, err := config.Load()
    if err != nil {
        log.Fatalf("loading config: %v", err)
    }

    db, err := sqlx.Connect("postgres", cfg.DatabaseURL)
    if err != nil {
        log.Fatalf("connecting to postgres: %v", err)
    }
    defer db.Close()

    urlStore := pgstore.NewURLStore(db)
    cacheStore := rdstore.NewCacheStore(cfg.RedisAddr)
    idGen := snowflake.New(cfg.MachineID)

    svc := service.NewURLService(urlStore, cacheStore, idGen)
    handler := api.NewHandler(svc)
    router := api.NewRouter(handler)

    log.Printf("GoShrink listening on :%s", cfg.ServerPort)
    if err := http.ListenAndServe(":"+cfg.ServerPort, router); err != nil {
        log.Fatalf("server error: %v", err)
    }
}
```

> **📝 Note — The `main` Package and Dependency Wiring**
>
> `cmd/goshrink-server/main.go` is the **composition root** — the only place
> in the codebase where concrete types are instantiated and wired together.
> Every other layer (service, store, api) only ever receives **interfaces** or
> structs it explicitly needs, knowing nothing about the others.
>
> `_ "github.com/lib/pq"` is a **blank import**. The `_` discards the package
> identifier, but the package's `init()` function still runs, which registers
> the PostgreSQL driver with `database/sql`'s global driver registry. This is
> a Go convention for side-effect-only imports.
>
> `log.Fatalf` logs the message and calls `os.Exit(1)`. It is only appropriate
> in `main()` — never in library code, where you should return errors instead.

---

## Phase 9 — Middleware: Rate Limiting (`internal/api/middleware.go`)

**`internal/api/middleware.go`**

```go
package api

import (
    "net/http"
    "sync"
    "time"
)

type tokenBucket struct {
    mu       sync.Mutex
    tokens   float64
    maxToken float64
    refillAt float64 // tokens per second
    lastSeen time.Time
}

func (b *tokenBucket) allow() bool {
    b.mu.Lock()
    defer b.mu.Unlock()

    now := time.Now()
    elapsed := now.Sub(b.lastSeen).Seconds()
    b.tokens = min(b.maxToken, b.tokens+elapsed*b.refillAt)
    b.lastSeen = now

    if b.tokens >= 1 {
        b.tokens--
        return true
    }
    return false
}

type rateLimiter struct {
    mu      sync.Mutex
    buckets map[string]*tokenBucket
}

func newRateLimiter() *rateLimiter {
    return &rateLimiter{buckets: make(map[string]*tokenBucket)}
}

func (rl *rateLimiter) getBucket(ip string) *tokenBucket {
    rl.mu.Lock()
    defer rl.mu.Unlock()

    if b, ok := rl.buckets[ip]; ok {
        return b
    }
    b := &tokenBucket{tokens: 10, maxToken: 10, refillAt: 2, lastSeen: time.Now()}
    rl.buckets[ip] = b
    return b
}

func RateLimit(next http.Handler) http.Handler {
    rl := newRateLimiter()
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if !rl.getBucket(r.RemoteAddr).allow() {
            http.Error(w, "too many requests", http.StatusTooManyRequests)
            return
        }
        next.ServeHTTP(w, r)
    })
}
```

> **📝 Note — Token Bucket Algorithm**
>
> The Token Bucket algorithm models each client (by IP) as a bucket that fills
> with tokens at a constant rate (`refillAt`). Each request consumes one token.
> When the bucket is empty, requests are rejected with `429 Too Many Requests`.
> This allows **short bursts** (up to `maxToken`) while enforcing a **sustained
> average rate** — far more user-friendly than a rigid fixed-window counter.
>
> Each `tokenBucket` has its own `sync.Mutex` so that concurrent requests from
> the same IP are serialized correctly, while requests from **different IPs**
> proceed in parallel — maximizing throughput without sacrificing correctness.

---

## Phase 10 — Dockerization (`deployments/`)

**`deployments/Dockerfile`**

```dockerfile
# Stage 1: Build
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /goshrink ./cmd/goshrink-server

# Stage 2: Runtime
FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /root/
COPY --from=builder /goshrink .
EXPOSE 8080
CMD ["./goshrink"]
```

**`deployments/docker-compose.yml`**

```yaml
services:
  app:
    build:
      context: ..
      dockerfile: deployments/Dockerfile
    ports:
      - "8080:8080"
    env_file: .env
    depends_on:
      - postgres
      - redis

  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: goshrink
      POSTGRES_USER: user
      POSTGRES_PASSWORD: pass
    volumes:
      - pg_data:/var/lib/postgresql/data

  redis:
    image: redis:7-alpine

volumes:
  pg_data:
```

> **📝 Note — Multi-Stage Docker Build**
>
> The two-stage build is a critical Go best practice. Stage 1 (`builder`) uses
> the full Go toolchain image (~600 MB) to compile the binary. Stage 2 uses a
> minimal `alpine` base (~5 MB) and only copies the compiled binary. The final
> image is typically **under 15 MB** — no Go runtime is needed because Go
> compiles to a **statically linked native binary**.
>
> `CGO_ENABLED=0` disables C interop, producing a completely self-contained
> binary with no shared library dependencies. `GOOS=linux` cross-compiles for
> Linux even if you develop on macOS.

---

## Implementation Checklist

| Phase | Component | Status |
|:---:|:---|:---:|
| 0 | Project Init & Dependencies | `[ ]` |
| 1 | Config Layer (`internal/config`) | `[ ]` |
| 2 | Snowflake ID Generator (`pkg/snowflake`) | `[ ]` |
| 3 | Base62 Encoder (`pkg/base62`) | `[ ]` |
| 4 | DB Schema & Migrations | `[ ]` |
| 5 | Store Interfaces + Postgres/Redis Impls | `[ ]` |
| 6 | URL Service (Business Logic) | `[ ]` |
| 7 | HTTP Handlers & Router | `[ ]` |
| 8 | Application Entry Point (`main.go`) | `[ ]` |
| 9 | Rate Limiting Middleware | `[ ]` |
| 10 | Docker & Compose | `[ ]` |

---

## Key Libraries Reference

| Library | Import Path | Purpose |
|:---|:---|:---|
| `chi` | `github.com/go-chi/chi/v5` | Lightweight HTTP router |
| `sqlx` | `github.com/jmoiron/sqlx` | SQL with struct scanning |
| `pq` | `github.com/lib/pq` | PostgreSQL driver |
| `go-redis` | `github.com/redis/go-redis/v9` | Redis client |
| `zap` | `go.uber.org/zap` | Structured, high-perf logging |

---

## Key Go Concepts Used

| Concept | Where Used |
|:---|:---|
| `interface` | Store layer, dependency inversion |
| `goroutine` | Non-blocking analytics (`go trackClick`) |
| `sync.Mutex` | Snowflake ID generator, rate limiter |
| `context.Context` | Propagates deadlines through every layer |
| `fmt.Errorf("%w")` | Error wrapping / chain inspection |
| Struct tags | Config mapping via `mapstructure` |
| Blank import (`_`) | PostgreSQL driver registration |
| Multi-stage Docker | Minimal production image |
| Bitwise ops | Snowflake ID bit packing |
