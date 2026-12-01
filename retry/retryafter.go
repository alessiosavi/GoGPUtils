package retry

import (
	"net/http"
	"strings"
	"time"
)

// MaxRetryAfter is the largest delay returned by ParseRetryAfter. A result at
// this limit means the server asked for at least this long.
const MaxRetryAfter = 365 * 24 * time.Hour

// ParseRetryAfter parses an HTTP Retry-After value as decimal seconds or an
// HTTP date relative to now. It trims surrounding ASCII spaces and tabs.
// Past dates yield zero, delays above MaxRetryAfter saturate, and invalid
// values return (0, false). The caller applies its own wait budget.
func ParseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.Trim(v, " \t")
	if v == "" {
		return 0, false
	}

	const limit = int64(MaxRetryAfter / time.Second)
	var seconds int64
	for i := range len(v) {
		digit := v[i]
		if digit < '0' || digit > '9' {
			date, err := http.ParseTime(v)
			if err != nil {
				return 0, false
			}
			return min(max(date.Sub(now), 0), MaxRetryAfter), true
		}
		// Bound the accumulator before reading the next digit. Every byte
		// still needs to be checked, even after the value saturates.
		seconds = min(seconds*10+int64(digit-'0'), limit)
	}
	return time.Duration(seconds) * time.Second, true
}
