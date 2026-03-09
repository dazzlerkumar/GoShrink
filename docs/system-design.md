# Scalable URL Shortener (Go + Next.js)

## 1. Executive Summary
To build a URL shortener that scales to billions of rows and millions of users, we must optimize for a **100:1 Read-to-Write ratio**. The system must prioritize **Low Latency (<10ms)** and **High Availability**. We will use **Go** for its superior concurrency (Goroutines) and memory efficiency.

---

## 2. Requirements & Constraints

### Functional Requirements
- **Shortening:** Convert a Long URL into a unique 6-8 character Base62 string.
- **Redirection:** Redirect users from the short code to the original destination (HTTP 302).
- **Custom Aliases:** Allow users to define their own strings (e.g., `bit.ly/my-cool-link`).
- **Analytics:** Track clicks, timestamps, and requester metadata.

### Non-Functional Requirements
- **Scalability:** Handle 10,000 writes/sec and 100,000 reads/sec.
- **Persistence:** Links should exist permanently unless an expiry is set.
- **Performance:** Redirection must be near-instant (Cache-First).

---

## 3. High-Level Architecture
The system uses a **Distributed ID Generation** strategy to avoid collisions and database locks.



### The Request Flow:
1. **Write Path:** Client -> Go API -> Generate Unique ID -> Base62 Encode -> Save to Postgres -> Invalidate/Update Redis.
2. **Read Path:** Client -> Go API -> Check Redis (Cache Hit?) -> If Miss, Check Postgres -> Populate Redis -> HTTP 302 Redirect.

---

## 4. The "Senior" vs. "Naive" Approach

| Feature | Naive (Junior) | Senior (Architect) |
| :--- | :--- | :--- |
| **ID Generation** | Random 6-char string (Collisions!) | Distributed ID (Snowflake) + Base62 |
| **Database** | Single SQL Table | Partitioned Postgres (by `created_at`) |
| **Caching** | None (Hits DB every time) | Redis Cache-Aside (LRU Policy) |
| **Redirection** | HTTP 301 (Permanent) | HTTP 302 (Found) for Analytics |
| **Security** | No limits | Rate Limiting + Bloom Filters |

---

## 5. Technical Implementation Details

### A. ID Generation (Base62 Encoding)
Instead of hashing, we convert a **64-bit Integer** (Snowflake ID) to Base62.
- **Alphabet:** `abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789` (62 characters).
- **Benefit:** 6 chars in Base62 can represent ~56 Billion unique IDs ($62^6$).

### B. Database Schema (PostgreSQL)
We use **Range Partitioning** to ensure indexes remain small even with 1B+ rows.

```sql
CREATE TABLE url_mappings (
    id          BIGINT NOT NULL,      -- Snowflake ID
    short_code  VARCHAR(10) NOT NULL, -- The Base62 string
    long_url    TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at  TIMESTAMPTZ,
    PRIMARY KEY (short_code, created_at)
) PARTITION BY RANGE (created_at);
```

## Advanced Scaling Strategies (Senior Interview Prep)
- **Bloom Filters:** Place a Bloom Filter in front of the database to instantly reject requests for short codes that "definitely do not exist," preventing Cache Penetration attacks.
- **Database Sharding:** When one Postgres instance is full, shard the data by hash(short_code) across multiple database nodes.
- **Read Replicas:** Use a Master-Slave setup. All writes go to the Master; all redirection reads come from multiple Read Replicas.
- **Rate Limiting:** Use a Token Bucket algorithm in Go to prevent API abuse.