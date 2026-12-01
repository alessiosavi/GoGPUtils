package retry_test

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func TestRetryAfterRateLimitJourney(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		readyAt := time.Now().Add(2 * time.Second)
		read := func() (int, http.Header) {
			if time.Now().Before(readyAt) {
				return http.StatusTooManyRequests, http.Header{"Retry-After": {"2"}}
			}
			return http.StatusOK, nil
		}

		status, header := read()
		if status != http.StatusTooManyRequests {
			t.Fatalf("initial request status = %d, want %d", status, http.StatusTooManyRequests)
		}
		delay, ok := retry.ParseRetryAfter(header.Get("Retry-After"), time.Now())
		if !ok {
			t.Fatal("could not parse Retry-After from the throttled response")
		}
		if err := retry.Sleep(t.Context(), delay); err != nil {
			t.Fatalf("Sleep() = %v, want nil", err)
		}
		if status, _ := read(); status != http.StatusOK {
			t.Errorf("retry status = %d, want %d", status, http.StatusOK)
		}
	})
}
