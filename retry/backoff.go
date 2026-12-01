package retry

import (
	"math"
	"time"
)

// Backoff defines an exponential delay with an optional cap and jitter.
type Backoff struct {
	Base time.Duration // First delay. Nonpositive values yield zero.
	Max  time.Duration // Delay cap. Nonpositive values use math.MaxInt64.
	// Rand selects a delay in nanoseconds using the capped delay as n.
	// Set it to math/rand/v2.Int64N for full jitter, or leave it nil for no jitter.
	Rand func(n int64) int64
}

// Delay returns the capped exponential delay for a one-based attempt number.
// Attempts below one use the first delay. If Rand is set and the delay is
// positive, the result of Rand is clamped between zero and that delay.
func (b Backoff) Delay(attempt int) time.Duration {
	if b.Base <= 0 {
		return 0
	}

	limit := b.Max
	if limit <= 0 {
		limit = math.MaxInt64
	}
	shift := max(attempt, 1) - 1
	delay := limit
	// Compare against the shifted cap before multiplying by 2^shift.
	if b.Base <= limit>>shift {
		delay = b.Base << shift
	}
	if b.Rand != nil {
		delay = min(max(time.Duration(b.Rand(int64(delay))), 0), delay)
	}
	return delay
}
