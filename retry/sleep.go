package retry

import (
	"context"
	"errors"
	"time"
)

// ErrNilContext is returned by [Sleep] when ctx is nil.
var ErrNilContext = errors.New("retry: nil context")

// Sleep waits for d or for ctx to finish. A finished context takes precedence
// over an elapsed timer or a nonpositive d. Sleep returns ctx.Err() when the
// context finishes, nil when the wait completes, and [ErrNilContext] when
// ctx is nil.
func Sleep(ctx context.Context, d time.Duration) error {
	if ctx == nil {
		return ErrNilContext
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
