# Go Primer for GoShrink

This document provides a concise overview of Go (Golang) basics and explains the architectural patterns used in this project.

## 1. Go Language Basics

### Packages & Imports
Every Go file starts with a `package` declaration. Packages are Go's way of organizing code.
*   `package main`: Tells the compiler it's an executable program.
*   `import`: Used to bring in code from other packages.

### Variables & Types
Go is statically typed but often uses type inference.
*   `var x int = 10` (Explicit)
*   `y := 20` (Short declaration - infers `int`)
*   `const Pi = 3.14` (Constants)

### Functions
Functions are first-class citizens.
```go
func Add(a int, b int) int {
    return a + b
}
```

### Multiple Return Values & Error Handling
Go functions often return a value and an error. Errors are just values, not exceptions.
```go
val, err := DoSomething()
if err != nil {
    // Handle error (Go idiomatic way)
    return err
}
```

### Pointers
Pointers store the memory address of a value. Use `&` to get an address and `*` to "dereference" it.
*   Go uses pointers primarily for efficiency (avoiding copies) or to modify a value inside a function.

### Structs
The primary way to define complex data types.
```go
type User struct {
    ID   int
    Name string
}
```

---

## 2. GoShrink Project Structure

We follow the [Standard Go Project Layout](https://github.com/golang-standards/project-layout).

*   `cmd/`: Entry points for our applications. Each subdirectory here is a separate binary (e.g., `cmd/goshrink-server/main.go`).
*   `internal/`: **Private** application code. Code inside here cannot be imported by other projects. This is where the core logic lives.
    *   `api/`: HTTP transport layer (handlers, routing).
    *   `service/`: Business logic.
    *   `store/`: Data persistence (Postgres, Redis).
    *   `config/`: Application configuration logic.
*   `pkg/`: **Public** utility code. Reusable libraries that *could* be imported by other projects (e.g., `pkg/base62`).
*   `docs/`: Design documents, architectures, and guides (like this one).

---

## 3. The Config Pattern (`config.go`)

In `internal/config/config.go`, we implement a "Standard Library Only" pattern for configuration.

### How it Works:
1.  **Strict Typing**: We define a `Config` struct. This acts as the source of truth for all settings.
2.  **Explicit Loading**: The `Load()` function is called once at startup in `main.go`.
3.  **Environment Priority**:
    *   It first tries to load variables from a `.env` file (if it exists) using `os.Setenv`.
    *   It then populates the `Config` struct using `os.Getenv` or fallback values.
4.  **No Magic**: By avoiding large libraries like Viper, we reduce compile time, binary size, and dependency "bloat".

### Why this structure?
*   **Separation of Concerns**: `main.go` only wires things up. The actual logic for *how* config is loaded stays in `internal/config`.
*   **Encapsulation**: Using `internal/` ensures our configuration internals don't leak out to other parts of the system or external users.

---

## 4. Custom Snowflake ID (`pkg/snowflake`)
Instead of a database sequence or UUID, we use a custom Snowflake generator. This produces **64-bit unique integers** that are time-ordered.

#### How it Works (Bit Packing)
We pack three different pieces of information into a single 64-bit integer using bitwise operations:
1.  **Timestamp (41 bits)**: Time in milliseconds since a custom epoch (Nov 2023). This gives us ~69 years of IDs.
2.  **Machine ID (10 bits)**: Unique ID for the server/node. Allows up to 1024 separate nodes to generate IDs simultaneously without collision.
3.  **Sequence (12 bits)**: A counter that increments if multiple IDs are requested in the same millisecond. Allows 4096 IDs per millisecond per machine.

#### The Code (pkg/snowflake/snowflake.go)
```go
func (g *Generator) NextID() int64 {
    g.mu.Lock()         // 1. Thread Safety (Atomic access)
    defer g.mu.Unlock()

    now := time.Now().UnixMilli() - epoch

    if now == g.lastTimestamp {
        g.sequence = (g.sequence + 1) & maxSequence // 2. Increment Sequence
        if g.sequence == 0 {
            for now <= g.lastTimestamp {            // 3. Wait for Next Millisecond
                now = time.Now().UnixMilli() - epoch
            }
        }
    } else {
        g.sequence = 0                             // 4. Reset Sequence
    }

    g.lastTimestamp = now

    // 5. Bitwise Packing
    return (now << (machineBits + sequenceBits)) |
           (g.machineID << sequenceBits) |
           g.sequence
}
```

#### Key Concepts Used:
*   **`sync.Mutex`**: In Go, the `mu.Lock()` and `mu.Unlock()` pattern ensures that only *one* goroutine can execute this code at a time. This is critical to prevent two requests from getting the same ID.
*   **Bit Shifting (`<<`)**: We move the timestamp 22 bits to the left, and the machine ID 12 bits to the left, then use the OR operator (`|`) to combine them with the sequence.
*   **Zero Round-Trips**: Because IDs are generated in-memory, we save a database round-trip for every new link created.

---

## 5. Base62 Encoding (`pkg/base62`)

We convert the numeric **Snowflake ID** into a human-readable short string using Base62.

### Why Base62?
*   **Readability**: Uses `a-z`, `A-Z`, and `0-9`. No special characters like `+` or `/` (Base64), making it URL-safe.
*   **Density**: A 64-bit integer becomes a ~10 character string.
*   **Alphabet**: `abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789`

### Implementation Detail
In `pkg/base62/base62.go`, we implement raw conversion logic.

*   `Encode(n int64)`: Repeatedly divides the number by 62 and uses the remainder as an index into the alphabet.
*   `Decode(s string)`: Reverses the process to get back the original Snowflake ID.

---

## 6. Database Schema & Partitioning (`migrations/`)

We use PostgreSQL with **declarative partitioning** to handle billions of URLs efficiently.

### Schema Highlights (`001_create_url_mappings.sql`)
*   **ID**: The 64-bit Snowflake ID.
*   **Short Code**: The indexed Base62 string (our lookup key).
*   **Partitioning**: We use `PARTITION BY RANGE (created_at)`.

### Why Partitioning?
As the `url_mappings` table grows, the index on `short_code` would become too large to fit in memory, slowing down redirections. 

Partitioning splits the table into physical "mini-tables" (e.g., by year or month). When we query, PostgreSQL only scans the relevant partition, keeping our index lookups extremely fast (<10ms) regardless of total data size.

The "Bucket" (`url_mappings_2026`) is the actual **physical table** where the data lives. The main `url_mappings` table becomes a **"Virtual Table"** (or a Router).

### Benefits of the "Bucket" strategy:

| Benefit | How it works |
|---|---|
| **Instant Deletes** | If you want to delete all links from 2020, you don't run a slow DELETE query. You simply DROP the 2020 bucket. It takes milliseconds and uses zero CPU. |
| **Localized Crashes** | If the index for the 2025 bucket gets corrupted, your 2026 data remains perfectly safe and fast. |
| **Tiered Storage** | You can put the "2026 Bucket" on a super-fast SSD and move the "2023 Bucket" to a cheaper, slower hard drive to save company money. |

### How they work together (The Flow)
When your Go code runs `SELECT * FROM url_mappings WHERE short_code = 'abc' AND created_at = '2026-03-13'`, here is what happens:

1. The Partition Handler looks at the `created_at` date.
2. It says, *"Okay, this belongs in the 2026 bucket."*
3. It ignores the 2023, 2024, and 2025 buckets entirely.
4. It performs a very fast search on a tiny index inside the 2026 bucket.

### Indexing
```sql
CREATE INDEX idx_short_code ON url_mappings (short_code);
```
This creates an index on the `short_code` column of the `url_mappings` table. This index is used to quickly find a URL mapping by its short code. 
B-tree indexes are used to quickly find rows in a table based on the values in one or more columns. They are implemented as a tree of nodes, where each node contains a sorted list of values and pointers to child nodes. 