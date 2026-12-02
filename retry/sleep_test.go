package retry_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alessiosavi/GoGPUtils/retry"
)

func TestSleep(t *testing.T) {
	t.Run("fired", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const delay = 2 * time.Second
			start := time.Now()
			if err := retry.Sleep(t.Context(), delay); err != nil {
				t.Fatalf("Sleep() = %v, want nil", err)
			}
			if elapsed := time.Since(start); elapsed != delay {
				t.Errorf("Sleep() waited %v, want %v", elapsed, delay)
			}
		})
	})
	t.Run("cancelled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			cause := errors.New("caller stopped")
			timer := time.AfterFunc(time.Second, func() { cancel(cause) })
			defer timer.Stop()

			start := time.Now()
			if err := retry.Sleep(ctx, 2*time.Second); !errors.Is(err, context.Canceled) {
				t.Fatalf("Sleep() = %v, want %v", err, context.Canceled)
			}
			if elapsed := time.Since(start); elapsed != time.Second {
				t.Errorf("Sleep() waited %v, want %v", elapsed, time.Second)
			}
		})
	})
	t.Run("deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			start := time.Now()
			if err := retry.Sleep(ctx, 2*time.Second); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Sleep() = %v, want %v", err, context.DeadlineExceeded)
			}
			if elapsed := time.Since(start); elapsed != time.Second {
				t.Errorf("Sleep() waited %v, want %v", elapsed, time.Second)
			}
		})
	})
}

func TestSleepAlreadyDoneAndNonPositive(t *testing.T) {
	tests := []struct {
		name     string
		delay    time.Duration
		canceled bool
		want     error
	}{
		{"active with zero", 0, false, nil},
		{"active with negative", -time.Second, false, nil},
		{"cancelled with zero", 0, true, context.Canceled},
		{"cancelled with negative", -time.Second, true, context.Canceled},
		{"cancelled with positive", time.Second, true, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tt.canceled {
					cancel()
				}
				start := time.Now()
				if err := retry.Sleep(ctx, tt.delay); !errors.Is(err, tt.want) {
					t.Errorf("Sleep() = %v, want %v", err, tt.want)
				}
				if elapsed := time.Since(start); elapsed != 0 {
					t.Errorf("Sleep() waited %v, want 0", elapsed)
				}
			})
		})
	}
}

func TestSleepPrefersCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = time.Second
		// A select may choose either ready case. Repeat to exercise both choices.
		for range 64 {
			ctx, cancel := context.WithCancel(t.Context())
			gated := contextWithDoneHook{ctx, func() {
				// Make a timer already created by Sleep ready before exposing Done.
				synctest.Sleep(delay)
				cancel()
			}}
			err := retry.Sleep(gated, delay)
			cancel()
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Sleep() = %v with cancellation and timer ready, want %v", err, context.Canceled)
			}
		}
	})
}

type contextWithDoneHook struct {
	context.Context
	beforeDone func()
}

func (c contextWithDoneHook) Done() <-chan struct{} {
	c.beforeDone()
	return c.Context.Done()
}

func TestSleepNilContext(t *testing.T) {
	var nilCtx context.Context
	for _, delay := range []time.Duration{0, time.Second} {
		err := retry.Sleep(nilCtx, delay)
		if !errors.Is(err, retry.ErrNilContext) {
			t.Errorf("Sleep(nil, %v) = %v, want ErrNilContext", delay, err)
		} else if err.Error() != "retry: nil context" {
			t.Errorf("Sleep(nil, %v) error text = %q, want %q", delay, err.Error(), "retry: nil context")
		}
	}
}
