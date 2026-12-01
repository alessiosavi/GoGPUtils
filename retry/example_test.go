package retry_test

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func ExampleParseRetryAfter() {
	// Simulate a read that is throttled once and then succeeds.
	read := func(attempt int) (int, http.Header) {
		if attempt == 1 {
			return http.StatusTooManyRequests, http.Header{"Retry-After": {"0"}}
		}
		return http.StatusOK, nil
	}
	ctx := context.Background()
	const maxAttempts = 2
	const waitBudget = 2 * time.Second
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		status, header := read(attempt)
		if status != http.StatusTooManyRequests || attempt == maxAttempts {
			fmt.Println(status)
			return
		}
		delay, ok := retry.ParseRetryAfter(header.Get("Retry-After"), time.Now())
		if !ok || delay > waitBudget {
			fmt.Println("give up")
			return
		}
		fmt.Println("retry in", delay)
		if err := retry.Sleep(ctx, delay); err != nil {
			fmt.Println(err)
			return
		}
	}
	// Output:
	// retry in 0s
	// 200
}
