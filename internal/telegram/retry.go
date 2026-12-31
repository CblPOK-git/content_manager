package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/sleep"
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

// refused reports whether Telegram surely rejected the request, so the message
// is not in the chat. Any other error (a timeout, a broken connection) leaves
// that unknown.
func refused(err error) bool {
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
	Send(ctx context.Context, m render.Message) ([]int, error)
}

type Retrying struct {
	next     sender
	attempts int
	log      *slog.Logger
	sleep    func(ctx context.Context, d time.Duration) error // replaced in tests
}

func NewRetrying(next sender, attempts int, log *slog.Logger) *Retrying {
	return &Retrying{
		next:     next,
		attempts: attempts,
		log:      log,
		sleep:    sleep.Ctx,
	}
}

func (r *Retrying) Send(ctx context.Context, m render.Message) ([]int, error) {
	for attempt := 1; ; attempt++ {
		msgIDs, err := r.next.Send(ctx, m)
		if err == nil {
			return msgIDs, nil
		}

		delay, delayNeeded := retryDelay(err)
		if !delayNeeded {
			return nil, err
		}

		if attempt >= r.attempts {
			return nil, fmt.Errorf("after %d attempts: %w", attempt, err)
		}
		if dl, hasDL := ctx.Deadline(); hasDL && time.Until(dl) < delay {
			return nil, err
		}
		r.log.Warn("send failed, retrying", "attempt", attempt, "delay", delay, "err", err)
		serr := r.sleep(ctx, delay)
		if serr != nil {
			return nil, errors.Join(err, serr)
		}
	}
}
