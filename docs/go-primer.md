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
