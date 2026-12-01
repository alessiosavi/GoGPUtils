package retry_test

import (
	"strings"
	"testing"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func FuzzParseRetryAfter(f *testing.F) {
	long := strings.Repeat("9", 400)
	for _, value := range []string{
		"", " \t0", "5", "10000000000", long, long + "x", "+5", "1.5",
		"Sun, 06 Nov 1994 08:49:37 GMT", "Sunday, 06-Nov-94 08:49:37 GMT",
		"Sun Nov  6 08:49:37 1994",
	} {
		f.Add(value)
	}
	now := time.Date(1994, time.November, 6, 8, 49, 35, 0, time.UTC)
	f.Fuzz(func(t *testing.T, value string) {
		delay, ok := retry.ParseRetryAfter(value, now)
		if delay < 0 || delay > retry.MaxRetryAfter || (!ok && delay != 0) {
			t.Errorf("ParseRetryAfter(%q) = (%v, %t), outside the allowed result range", value, delay, ok)
		}
	})
}
