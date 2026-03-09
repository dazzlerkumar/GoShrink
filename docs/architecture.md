# Architecture Design

## 1. Overview
**GoShrink** is a high-performance, distributed URL shortener built with Go. It is designed to handle a **100:1 Read-to-Write ratio**, ensuring sub-10ms redirection latency using a Cache-Aside pattern.

---

## 2. System Design & Data Flow



### The Request Lifecycle:
1. **Entry:** A request hits the `internal/api` handlers.
2. **Logic:** The handler calls the `internal/service`, which manages the business rules (e.g., checking if a custom alias is allowed).
3. **Encoding:** The service uses `pkg/base62` to convert a unique integer ID into a short string.
4. **Storage:** The service interacts with `internal/store` to persist data in **PostgreSQL** and cache it in **Redis**.
5. **Response:** For a redirect, the API issues an **HTTP 302 (Found)** to ensure analytics can be tracked on every click.

---

## 3. Directory Structure

```text
goshrink/
├── cmd/                         # Application entry points
│   └── goshrink-server/
│       └── main.go              # Initializes dependencies and starts the HTTP server
├── internal/                    # Private application code (Heart of GoShrink)
│   ├── api/                     # HTTP transport layer
│   │   ├── handler.go           # Route handlers (Shorten, Redirect)
│   │   ├── middleware.go        # Auth, Logging, Rate Limiting
│   │   └── router.go            # URL routing logic
│   ├── service/                 # Domain / Business Logic
│   │   └── url_service.go       # Core logic: Shortening, validation, analytics
│   ├── store/                   # Data Persistence Layer
│   │   ├── postgres/            # PostgreSQL implementations (GORM/pgx)
│   │   └── redis/               # Redis caching logic
│   └── config/                  # Environment and system configuration
├── pkg/                         # Public, reusable utility packages
│   ├── base62/                  # Base62 encoding/decoding library
│   └── snowflake/               # Unique ID generation (Time-ordered)
├── migrations/                  # SQL migration files for database schema
├── deployments/                 # Dockerfiles and orchestration configs
├── Makefile                     # Build and development automation
└── go.mod                       # Go module manifest

Gemini said
This is a comprehensive ARCHITECTURE.md file designed for your repository. It follows the Standard Go Project Layout, which is the gold standard for scalable, maintainable Go applications. It clearly separates the "What" (Business Logic) from the "How" (Implementation Details).

Markdown
# GoShrink Architecture Documentation

## 1. Overview
**GoShrink** is a high-performance, distributed URL shortener built with Go. It is designed to handle a **100:1 Read-to-Write ratio**, ensuring sub-10ms redirection latency using a Cache-Aside pattern.

---

## 2. System Design & Data Flow



### The Request Lifecycle:
1. **Entry:** A request hits the `internal/api` handlers.
2. **Logic:** The handler calls the `internal/service`, which manages the business rules (e.g., checking if a custom alias is allowed).
3. **Encoding:** The service uses `pkg/base62` to convert a unique integer ID into a short string.
4. **Storage:** The service interacts with `internal/store` to persist data in **PostgreSQL** and cache it in **Redis**.
5. **Response:** For a redirect, the API issues an **HTTP 302 (Found)** to ensure analytics can be tracked on every click.

---

## 3. Directory Structure

```text
goshrink/
├── cmd/                         # Application entry points
│   └── goshrink-server/
│       └── main.go              # Initializes dependencies and starts the HTTP server
├── internal/                    # Private application code (Heart of GoShrink)
│   ├── api/                     # HTTP transport layer
│   │   ├── handler.go           # Route handlers (Shorten, Redirect)
│   │   ├── middleware.go        # Auth, Logging, Rate Limiting
│   │   └── router.go            # URL routing logic
│   ├── service/                 # Domain / Business Logic
│   │   └── url_service.go       # Core logic: Shortening, validation, analytics
│   ├── store/                   # Data Persistence Layer
│   │   ├── postgres/            # PostgreSQL implementations (GORM/pgx)
│   │   └── redis/               # Redis caching logic
│   └── config/                  # Environment and system configuration
├── pkg/                         # Public, reusable utility packages
│   ├── base62/                  # Base62 encoding/decoding library
│   └── snowflake/               # Unique ID generation (Time-ordered)
├── migrations/                  # SQL migration files for database schema
├── deployments/                 # Dockerfiles and orchestration configs
├── Makefile                     # Build and development automation
└── go.mod                       # Go module manifest
```
---

## 4. Architectural Principles

### A. Dependency Inversion
The internal/service does not depend on a specific database. Instead, it depends on a Store Interface. This allows us to swap PostgreSQL for DynamoDB or mock the database during testing without changing a single line of business logic.

### B. Scalability Tactics
- **Cache-Aside:** We check Redis before hitting PostgreSQL. This protects the database from "hot" links that go viral.
- **Database Partitioning:** Postgres tables are partitioned by created_at to keep indexes small and performant even at 1B+ rows.
- **Statelessness:** The API nodes are completely stateless, allowing for seamless horizontal scaling behind a Load Balancer.

### C. Concurrency
GoShrink utilizes Goroutines for non-blocking tasks, such as updating click analytics or sending logs to a monitoring service, ensuring the user's redirect isn't delayed by background processing.

--- 

## 5. Technology Stack
- **Language:** Go 1.26+
- **Database:** PostgreSQL (Primary Storage)
- **ORM:** GORM
- **Cache:** Redis (Latency Optimization)
- **ID Generation:** Snowflake-style IDs (Ordered, 64-bit)
- **Deployment:** Docker / Fly.io / AWS