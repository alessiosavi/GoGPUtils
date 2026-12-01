package retry_test

import (
	"math"
	"testing"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func TestBackoffDelay(t *testing.T) {
	tests := []struct {
		name    string
		base    time.Duration
		max     time.Duration
		attempt int
		want    time.Duration
	}{
		{"minimum attempt", 3, 10, math.MinInt, 3},
		{"zero attempt", 3, 10, 0, 3},
		{"first attempt", 3, 10, 1, 3},
		{"second attempt", 3, 10, 2, 6},
		{"exact cap", 3, 6, 2, 6},
		{"rounded cap", 3, 11, 3, 11},
		{"cap below base", 3, 2, 1, 2},
		{"uncapped attempt 63", 1, 0, 63, 1 << 62},
		{"uncapped attempt 64", 1, 0, 64, math.MaxInt64},
		{"uncapped large base", 1<<62 + 1, 0, 2, math.MaxInt64},
		{"maximum duration exactly", math.MaxInt64, 0, 1, math.MaxInt64},
		{"maximum attempt with cap", 3, 11, math.MaxInt, 11},
		{"maximum attempt without cap", 3, 0, math.MaxInt, math.MaxInt64},
		{"negative max", 3, -1, 2, 6},
		{"zero base", 0, 10, math.MaxInt, 0},
		{"negative base", -1, 10, math.MaxInt, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backoff := retry.Backoff{Base: tt.base, Max: tt.max}
			if got := backoff.Delay(tt.attempt); got != tt.want {
				t.Errorf("Delay(%d) = %v, want %v", tt.attempt, got, tt.want)
			}
		})
	}
}

func TestBackoffJitter(t *testing.T) {
	const capDelay = 10 * time.Second
	tests := []struct {
		name  string
		value int64
		want  time.Duration
	}{
		{"negative", math.MinInt64, 0},
		{"zero", 0, 0},
		{"within range", int64(time.Second), time.Second},
		{"equal to delay", int64(capDelay), capDelay},
		{"above delay", math.MaxInt64, capDelay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			backoff := retry.Backoff{Base: 6 * time.Second, Max: capDelay, Rand: func(n int64) int64 {
				calls++
				if n != int64(capDelay) {
					t.Errorf("Rand(%d), want Rand(%d)", n, capDelay)
				}
				return tt.value
			}}
			if got := backoff.Delay(2); got != tt.want {
				t.Errorf("Delay(2) = %v, want %v", got, tt.want)
			}
			if calls != 1 {
				t.Errorf("Rand called %d times, want 1", calls)
			}
		})
	}
	t.Run("zero delay", func(t *testing.T) {
		backoff := retry.Backoff{Rand: func(n int64) int64 {
			t.Errorf("Rand(%d) called with zero delay", n)
			return 0
		}}
		if got := backoff.Delay(1); got != 0 {
			t.Errorf("Delay(1) = %v, want 0", got)
		}
	})
}
