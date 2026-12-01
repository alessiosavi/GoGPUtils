package retry_test

import (
	"context"
	"testing"
	"time"

	"github.com/alessiosavi/GoGPUtils/internal/benchkit"
	"github.com/alessiosavi/GoGPUtils/retry"
)

func BenchmarkParseRetryAfter(b *testing.B) {
	now := time.Date(1994, time.November, 6, 8, 49, 35, 0, time.UTC)
	b.Run("case=seconds", func(b *testing.B) {
		benchmarkParseRetryAfter(b, "120", now)
	})
	b.Run("case=date", func(b *testing.B) {
		benchmarkParseRetryAfter(b, "Sun, 06 Nov 1994 08:49:37 GMT", now)
	})
	b.Run("case=long-digits", func(b *testing.B) {
		benchkit.Run(b, benchkit.Sizes, func(b *testing.B, n int) {
			value := benchkit.Strings(1, n, "123456789")[0]
			benchmarkParseRetryAfter(b, value, now)
		})
	})
}

func benchmarkParseRetryAfter(b *testing.B, value string, now time.Time) {
	b.Helper()
	b.SetBytes(int64(len(value)))
	b.ReportAllocs()
	for b.Loop() {
		retry.ParseRetryAfter(value, now)
	}
}

func BenchmarkSleep(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if err := retry.Sleep(ctx, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBackoff_Delay(b *testing.B) {
	backoff := retry.Backoff{Base: 100 * time.Millisecond, Max: 10 * time.Second}
	b.ReportAllocs()
	for b.Loop() {
		backoff.Delay(5)
	}
}
