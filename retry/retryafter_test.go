package retry_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(1994, time.November, 6, 8, 49, 35, 0, time.UTC)
	const limit = 365 * 24 * time.Hour
	long := strings.Repeat("9", 400)
	seconds := func(d time.Duration) string { return strconv.FormatInt(int64(d/time.Second), 10) }
	tests := []struct {
		name  string
		value string
		want  time.Duration
		ok    bool
	}{
		{"zero", "0", 0, true},
		{"space and tab", " \t0005\t ", 5 * time.Second, true},
		{"long leading zeros", strings.Repeat("0", 400) + "7", 7 * time.Second, true},
		{"minus one second from limit", seconds(limit - time.Second), limit - time.Second, true},
		{"limit", seconds(limit), limit, true},
		{"plus one second from limit", seconds(limit + time.Second), limit, true},
		{"duration overflow", "10000000000", limit, true},
		{"400 digits", long, limit, true},
		{"400 digits with invalid suffix", long + "x", 0, false},
		{"empty", "", 0, false},
		{"only space and tab", " \t ", 0, false},
		{"negative", "-1", 0, false},
		{"positive sign", "+5", 0, false},
		{"decimal", "1.5", 0, false},
		{"duration string", "1h", 0, false},
		{"newline", "5\n", 0, false},
		{"non-ASCII whitespace", "\u00a05", 0, false},
		{"non-ASCII digits", "５", 0, false},
		{"HTTP date", " \tSun, 06 Nov 1994 08:49:37 GMT\t", 2 * time.Second, true},
		{"RFC 850 date", "Sunday, 06-Nov-94 08:49:37 GMT", 2 * time.Second, true},
		{"asctime date", "Sun Nov  6 08:49:37 1994", 2 * time.Second, true},
		{"past date", now.Add(-time.Second).Format(http.TimeFormat), 0, true},
		{"current date", now.Format(http.TimeFormat), 0, true},
		{"date past limit", now.Add(limit + time.Second).Format(http.TimeFormat), limit, true},
		{"date subtraction overflow", "Fri, 31 Dec 9999 23:59:59 GMT", limit, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := retry.ParseRetryAfter(tt.value, now)
			if got != tt.want || ok != tt.ok {
				t.Errorf("ParseRetryAfter(%q) = (%v, %t), want (%v, %t)", tt.value, got, ok, tt.want, tt.ok)
			}
		})
	}
}
