# GoShrink
### High-concurrency URL shortening, powered by Go.

GoShrink is a cloud-native, high-concurrency URL shortener built with Go. It’s designed to handle massive redirection traffic with sub-millisecond latency, leveraging Go’s efficient memory management and lightweight goroutines.

### Tech Stack
- Language: Go (Golang) 1.2x

- Database: PostgreSQL (with Drizzle ORM or pgx for raw performance)

- Caching: Redis (Optional: for ultra-fast lookups)

- API: RESTful design with JSON responses

### Architecture
Following the "atoms of a project" philosophy, GoShrink is built on a clean, modular architecture:

- Transport Layer: Standard net/http (or Gin/Fiber) for high-throughput request handling.

- Service Layer: Business logic for hash generation (Base62 encoding) and collision handling.

- Persistence Layer: Optimized SQL queries to ensure indices are hit every time.

### Future Roadmap
- [ ] Frontend Dashboard: A React/Next.js interface for managing links.

- [ ] Rate Limiting: Protect the API from abuse using a sliding window algorithm.

- [ ] Expiration Dates: Automatic cleanup of old links to save storage.
