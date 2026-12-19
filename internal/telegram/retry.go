package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
)

// retryDelay tells whether a send error is worth another attempt and how long
// to wait before it. Only errors that guarantee nothing was posted are retried.
func retryDelay(err error) (time.Duration, bool) {
	var tooMany *bot.TooManyRequestsError
	if errors.As(err, &tooMany) {
		return time.Duration(tooMany.RetryAfter) * time.Second, true
	}
	if errors.Is(err, bot.ErrorBadRequest) {
		return 5 * time.Second, true
	}
	return 0, false
}

// Refused reports whether Telegram surely rejected the request, so the message
// is not in the chat. Any other error (a timeout, a broken connection) leaves
// that unknown.
func Refused(err error) bool {
	for _, target := range []error{
		bot.ErrorForbidden,
		bot.ErrorBadRequest,
		bot.ErrorUnauthorized,
		bot.ErrorNotFound,
		bot.ErrorConflict,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	var tooMany *bot.TooManyRequestsError
	var migrate *bot.MigrateError
	return errors.As(err, &tooMany) || errors.As(err, &migrate)
}

type sender interface {
	Send(ctx context.Context, m render.Message) (int, error)
}

type Retrying struct {
	next     sender
	attempts int
	log      *slog.Logger
	sleep    func(ctx context.Context, d time.Duration) error // replaced in tests
}

// sleepCtx waits for d, or less when ctx is done first.
func SleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop() // frees the timer when we leave early
	select {
	case <-ctx.Done():
		return ctx.Err() // context.Canceled or context.DeadlineExceeded
	case <-t.C:
		return nil // waited the full time
	}
}

func NewRetrying(next sender, attempts int, log *slog.Logger) *Retrying {
	return &Retrying{
		next:     next,
		attempts: attempts,
		log:      log,
		sleep:    SleepCtx,
	}
}

func (r *Retrying) Send(ctx context.Context, m render.Message) (int, error) {
	for attempt := 1; ; attempt++ {
		msgID, err := r.next.Send(ctx, m)
		if err == nil {
			return msgID, nil
		}

		delay, delayNeeded := retryDelay(err)
		if !delayNeeded {
			return 0, err
		}

		if attempt >= r.attempts {
			return 0, fmt.Errorf("after %d attempts: %w", attempt, err)
		}
		if dl, hasDL := ctx.Deadline(); hasDL && time.Until(dl) < delay {
			return 0, err
		}
		r.log.Warn("send failed, retrying", "attempt", attempt, "delay", delay, "err", err)
		serr := r.sleep(ctx, delay)
		if serr != nil {
			return 0, errors.Join(err, serr)
		}
	}
}
