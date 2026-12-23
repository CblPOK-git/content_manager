// Package sleep has a pause that can be interrupted.
package sleep

import (
	"context"
	"time"
)

// Ctx waits for d. When ctx is done first, it returns at once with its error.
func Ctx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop() // frees the timer when we leave early
	select {
	case <-ctx.Done():
		return ctx.Err() // context.Canceled or context.DeadlineExceeded
	case <-t.C:
		return nil // waited the full time
	}
}
