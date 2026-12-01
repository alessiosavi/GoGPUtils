package retry

import (
	"context"
	"errors"
	"time"
)

var errNilContext = errors.New("retry: nil context")

// Sleep waits for d or for ctx to finish. A finished context takes precedence
// over an elapsed timer or a nonpositive d. Sleep returns ctx.Err() when the
// context finishes and nil when the wait completes. A nil ctx is an error.
func Sleep(ctx context.Context, d time.Duration) error {
	if ctx == nil {
		return errNilContext
	}
	if err := ctx.Err(); err != nil || d <= 0 {
		return err
	}

	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	// Select can choose the timer when both channels are ready.
	return ctx.Err()
}
