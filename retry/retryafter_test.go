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
	const rfc850 = "Monday, 02-Jan-06 15:04:05 GMT"
	long := strings.Repeat("9", 400)
	cutoff := now.AddDate(50, 0, 0)
	seconds := func(d time.Duration) string { return strconv.FormatInt(int64(d/time.Second), 10) }
	tests := []struct {
		name  string
		value string
		want  time.Duration
		ok    bool
	}{
		{"zero", "0", 0, true},
		{"space and tab", " \t0005\t ", 5 * time.Second, true},
		{"leading zero decimal", "010", 10 * time.Second, true},
		{"leading zero with eight", "08", 8 * time.Second, true},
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
		{"RFC 850 past century", "Monday, 01-Jan-68 00:00:00 GMT", 0, true},
		{"RFC 850 exactly fifty years ahead", cutoff.Format(rfc850), limit, true},
		{"RFC 850 over fifty years ahead", cutoff.Add(time.Second).AddDate(-100, 0, 0).Format(rfc850), 0, true},
		{"RFC 850 weekday from wrong century", cutoff.Add(time.Second).Format(rfc850), 0, false},
		{"RFC 850 non-GMT zone", "Sunday, 06-Nov-94 08:49:37 PST", 0, false},
		{"fractional HTTP date", "Sun, 06 Nov 1994 08:49:37.5 GMT", 0, false},
		{"incorrect weekday", "Mon, 06 Nov 1994 08:49:37 GMT", 0, false},
		{"zero-padded asctime day", "Sun Nov 06 08:49:37 1994", 2 * time.Second, true},
		{"zero-padded asctime wrong weekday", "Mon Nov 06 08:49:37 1994", 0, false},
		{"zero-padded asctime doubled space", "Sun Nov  06 08:49:37 1994", 0, false},
		{"zero-padded asctime lowercase", "sun nov 06 08:49:37 1994", 0, false},
		{"zero-padded asctime fraction", "Sun Nov 06 08:49:37.5 1994", 0, false},
		{"leap second", "Sat, 31 Dec 2016 23:59:60 GMT", 0, false},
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

func TestParseRetryAfterClock(t *testing.T) {
	tests := []struct {
		name  string
		value string
		now   time.Time
		want  time.Duration
	}{
		{
			name:  "RFC 850 cutoff uses UTC",
			value: "Friday, 01-Jan-44 00:00:00 GMT",
			now:   time.Date(1993, time.December, 31, 16, 0, 0, 0, time.FixedZone("UTC-08", -8*60*60)),
			want:  retry.MaxRetryAfter,
		},
		{
			name:  "HTTP date preserves subsecond precision",
			value: "Sun, 06 Nov 1994 08:49:37 GMT",
			now:   time.Date(1994, time.November, 6, 8, 49, 35, 750_000_000, time.UTC),
			want:  1250 * time.Millisecond,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := retry.ParseRetryAfter(tt.value, tt.now)
			if got != tt.want || !ok {
				t.Errorf("ParseRetryAfter(%q, %v) = (%v, %t), want (%v, true)", tt.value, tt.now, got, ok, tt.want)
			}
		})
	}
}

func TestParseRetryAfterLongInvalidValueAllocations(t *testing.T) {
	value := strings.Repeat("9", 1<<20) + "x"
	now := time.Time{}
	allocations := testing.AllocsPerRun(10, func() {
		if got, ok := retry.ParseRetryAfter(value, now); got != 0 || ok {
			t.Fatalf("ParseRetryAfter with invalid suffix = (%v, %t), want (0, false)", got, ok)
		}
	})
	if allocations != 0 {
		t.Errorf("ParseRetryAfter with invalid suffix allocated %v times per run, want zero", allocations)
	}
}
