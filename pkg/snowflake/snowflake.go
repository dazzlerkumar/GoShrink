package snowflake

import (
	"sync"
	"time"
)

const (
	epoch        = int64(1700000000000)
	machineBits  = 10
	sequenceBits = 12
	maxMachineID = -1 ^ (-1 << machineBits)  // 1023
	maxSequence  = -1 ^ (-1 << sequenceBits) // 4095
)

// Generator handles unique ID creation in a thread-safe manner.
type Generator struct {
	mu            sync.Mutex
	machineID     int64
	sequence      int64
	lastTimestamp int64
}

// New creates a new ID generator for a specific machine.
func New(machineID int64) *Generator {
	return &Generator{machineID: machineID & maxMachineID}
}

// NextID generates a 64-bit unique integer.
// It uses a mutex to ensure safety across multiple goroutines.
func (g *Generator) NextID() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli() - epoch

	// If current time is same as last request, increment sequence
	if now == g.lastTimestamp {
		g.sequence = (g.sequence + 1) & maxSequence
		// If sequence overflows, wait for next millisecond
		if g.sequence == 0 {
			for now <= g.lastTimestamp {
				now = time.Now().UnixMilli() - epoch
			}
		}
	} else {
		// New millisecond, reset sequence
		g.sequence = 0
	}

	g.lastTimestamp = now

	// Pack bits: [Timestamp (41)] [MachineID (10)] [Sequence (12)]
	return (now << (machineBits + sequenceBits)) |
		(g.machineID << sequenceBits) |
		g.sequence
}
