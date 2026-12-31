package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
)

func TestRetryDelay(t *testing.T) {
	// errors as go-telegram/bot builds them, wrapped the way our client wraps them
	wrap := func(err error) error {
		return fmt.Errorf("send tg msg: %w", fmt.Errorf("send rich message: %w", err))
	}
	tooMany := &bot.TooManyRequestsError{Message: "too many requests, Too Many Requests: retry after 30", RetryAfter: 30}
	badRequest := func(desc string) error { return fmt.Errorf("%w, %s", bot.ErrorBadRequest, desc) }

	tests := []struct {
		name      string
		err       error
		wantDelay time.Duration
		wantRetry bool
	}{
		{"429 waits retry_after", wrap(tooMany), 30 * time.Second, true},
		{"429 unwrapped", tooMany, 30 * time.Second, true},
		// a bad request was rejected, nothing was posted: a repeat is safe,
		// whether it helps (IMAGE_PROCESS_FAILED) or not (too long)
		{"transient bad request", wrap(badRequest("Bad Request: IMAGE_PROCESS_FAILED")), 5 * time.Second, true},
		{"permanent bad request", wrap(badRequest("Bad Request: message is too long")), 5 * time.Second, true},

		// a repeat is pointless
		{"forbidden", wrap(fmt.Errorf("%w, %s", bot.ErrorForbidden, "Forbidden: bot is not a member")), 0, false},
		// the text alone is not enough: it must be a bad request from Telegram
		{"bad request text in some other error", errors.New("Bad Request: IMAGE_PROCESS_FAILED"), 0, false},

		// the message may have been posted: never repeat blindly
		{"timeout", wrap(fmt.Errorf("error do request for method sendRichMessage, %w", context.DeadlineExceeded)), 0, false},
		{"server error", wrap(errors.New("error response from telegram for method sendRichMessage, 502 Bad Gateway")), 0, false},

		{"no error", nil, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			delay, retry := retryDelay(tt.err)
			if retry != tt.wantRetry || delay != tt.wantDelay {
				t.Errorf("retryDelay = %v, %v; want %v, %v", delay, retry, tt.wantDelay, tt.wantRetry)
			}
		})
	}
}

// scriptedSender returns the errors from its script one call at a time;
// a nil error means success with message ids 77 and 78.
type scriptedSender struct {
	script []error
	calls  int
}

func (s *scriptedSender) Send(ctx context.Context, m render.Message) ([]int, error) {
	err := s.script[s.calls]
	s.calls++
	if err != nil {
		return nil, err
	}
	return []int{77, 78}, nil
}

// newTestRetrying records the pauses instead of waiting.
func newTestRetrying(next sender, attempts int) (*Retrying, *[]time.Duration) {
	r := NewRetrying(next, attempts, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var slept []time.Duration
	r.sleep = func(ctx context.Context, d time.Duration) error {
		slept = append(slept, d)
		return ctx.Err()
	}
	return r, &slept
}

var (
	errBadRequest = fmt.Errorf("%w, Bad Request: IMAGE_PROCESS_FAILED", bot.ErrorBadRequest)
	errTooMany    = &bot.TooManyRequestsError{Message: "too many requests", RetryAfter: 30}
	errTimeout    = fmt.Errorf("error do request: %w", context.DeadlineExceeded)
)

func TestRetryingFirstTry(t *testing.T) {
	next := &scriptedSender{script: []error{nil}}
	r, slept := newTestRetrying(next, 3)

	ids, err := r.Send(context.Background(), render.Message{})
	if err != nil || !slices.Equal(ids, []int{77, 78}) {
		t.Fatalf("Send = %v, %v; want [77 78], nil", ids, err)
	}
	if next.calls != 1 || len(*slept) != 0 {
		t.Errorf("calls %d, pauses %v; want 1 call, no pauses", next.calls, *slept)
	}
}

func TestRetryingSucceedsLater(t *testing.T) {
	next := &scriptedSender{script: []error{errTooMany, errBadRequest, nil}}
	r, slept := newTestRetrying(next, 3)

	ids, err := r.Send(context.Background(), render.Message{})
	if err != nil || !slices.Equal(ids, []int{77, 78}) {
		t.Fatalf("Send = %v, %v; want [77 78], nil", ids, err)
	}
	want := []time.Duration{30 * time.Second, 5 * time.Second}
	if !slices.Equal(*slept, want) {
		t.Errorf("pauses = %v, want %v", *slept, want)
	}
}

func TestRetryingGivesUp(t *testing.T) {
	next := &scriptedSender{script: []error{errBadRequest, errBadRequest, errBadRequest, nil}}
	r, slept := newTestRetrying(next, 3)

	_, err := r.Send(context.Background(), render.Message{})
	if !errors.Is(err, bot.ErrorBadRequest) {
		t.Fatalf("err = %v, want the last send error", err)
	}
	if !strings.Contains(err.Error(), "3 attempts") {
		t.Errorf("err = %v, want it to tell the number of attempts", err)
	}
	// no pause after the last attempt: nothing follows it
	if next.calls != 3 || len(*slept) != 2 {
		t.Errorf("calls %d, pauses %v; want 3 calls, 2 pauses", next.calls, *slept)
	}
}

func TestRetryingNotRetryable(t *testing.T) {
	next := &scriptedSender{script: []error{errTimeout, nil}}
	r, slept := newTestRetrying(next, 3)

	_, err := r.Send(context.Background(), render.Message{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the send error", err)
	}
	if next.calls != 1 || len(*slept) != 0 {
		t.Errorf("calls %d, pauses %v; want 1 call, no pauses: the post may be out already", next.calls, *slept)
	}
}

// Waiting longer than the context allows is pointless: give up at once.
func TestRetryingPauseBeyondDeadline(t *testing.T) {
	next := &scriptedSender{script: []error{errTooMany, nil}}
	r, slept := newTestRetrying(next, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := r.Send(ctx, render.Message{})
	if !errors.As(err, new(*bot.TooManyRequestsError)) {
		t.Fatalf("err = %v, want the 429", err)
	}
	if next.calls != 1 || len(*slept) != 0 {
		t.Errorf("calls %d, pauses %v; want 1 call, no pauses", next.calls, *slept)
	}
}

// Cancelling (Ctrl+C) during a pause stops the retries.
func TestRetryingCancelledPause(t *testing.T) {
	next := &scriptedSender{script: []error{errBadRequest, nil}}
	r, _ := newTestRetrying(next, 3)
	ctx, cancel := context.WithCancel(context.Background())
	r.sleep = func(ctx context.Context, d time.Duration) error {
		cancel() // the signal arrives while we wait
		return ctx.Err()
	}

	_, err := r.Send(ctx, render.Message{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if next.calls != 1 {
		t.Errorf("calls %d, want 1", next.calls)
	}
}

// Callers outside the package cannot set sleep, so the constructor must.
func TestNewRetryingSleeps(t *testing.T) {
	r := NewRetrying(&scriptedSender{}, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if r.sleep == nil {
		t.Fatal("sleep is nil: the first retry would panic")
	}
}

func TestRefused(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"bad request", fmt.Errorf("%w, message is too long", bot.ErrorBadRequest), true},
		{"forbidden", fmt.Errorf("%w, bot was kicked", bot.ErrorForbidden), true},
		{"unauthorized", bot.ErrorUnauthorized, true},
		{"not found", bot.ErrorNotFound, true},
		{"conflict", bot.ErrorConflict, true},
		{"too many requests", &bot.TooManyRequestsError{RetryAfter: 5}, true},
		{"group migrated", &bot.MigrateError{MigrateToChatID: 1}, true},
		{"timeout", context.DeadlineExceeded, false},
		{"interrupted", context.Canceled, false},
		{"broken connection", io.ErrUnexpectedEOF, false},
		{"server error", errors.New("error response from telegram for method sendMessage, 502 Bad Gateway"), false},
		// Retrying gave up while waiting to repeat a refused message
		{"refused, then interrupted", errors.Join(&bot.TooManyRequestsError{RetryAfter: 5}, context.Canceled), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.err
			if err != nil {
				err = fmt.Errorf("send message: %w", err) // as our client wraps it
			}
			if got := refused(err); got != tt.want {
				t.Errorf("refused(%v) = %v, want %v", err, got, tt.want)
			}
		})
	}
}

// The publisher knows a refusal only by its own error.
func TestSendRefused(t *testing.T) {
	tests := []struct {
		name string
		code int
		body string
		want bool
	}{
		{"bad request", 400, `{"ok":false,"error_code":400,"description":"Bad Request: message is too long"}`, true},
		{"server error", 502, `<html>Bad Gateway</html>`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
				io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			b, err := bot.New("test-token", bot.WithSkipGetMe(), bot.WithServerURL(srv.URL))
			if err != nil {
				t.Fatal(err)
			}
			c := &Client{bot: b, chatID: -100}

			_, err = c.Send(context.Background(), render.Message{Kind: render.KindText, Text: "x"})
			if err == nil || errors.Is(err, publisher.ErrRefused) != tt.want {
				t.Fatalf("err = %v, want refused: %v", err, tt.want)
			}
			// the retries still see what Telegram said
			if tt.want && !errors.Is(err, bot.ErrorBadRequest) {
				t.Errorf("err = %v, want the error of the library in it too", err)
			}
		})
	}
}
