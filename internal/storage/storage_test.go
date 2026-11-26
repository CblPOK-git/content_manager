package storage

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"reflect"
	"testing"
)

// newTestStorage connects to the database from DATABASE_URL (the dev one from
// compose, with migrations applied); without it the test is skipped.
// It also returns a chat id of the test's own: real channel ids are negative,
// so a random positive one never meets real data. Its rows are deleted after
// the test.
func newTestStorage(t *testing.T) (*Storage, int64) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()
	s, err := New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	chatID := rand.Int64N(1<<40) + 1

	t.Cleanup(func() {
		if _, err := s.pool.Exec(ctx, "DELETE FROM tg_posts WHERE chat_id = $1", chatID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		s.Close()
	})
	return s, chatID
}

// row reads the stored state of a post.
type row struct {
	status    string
	messageID *int64
	errText   *string
	sent      bool // sent_at is set
}

func readRow(t *testing.T, s *Storage, postID, chatID int64) row {
	t.Helper()
	var r row
	err := s.pool.QueryRow(context.Background(),
		"SELECT status, message_id, error, sent_at IS NOT NULL FROM tg_posts WHERE source_post_id = $1 AND chat_id = $2",
		postID, chatID).Scan(&r.status, &r.messageID, &r.errText, &r.sent)
	if err != nil {
		t.Fatalf("read row %d/%d: %v", postID, chatID, err)
	}
	return r
}

func TestStartPost(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	r := readRow(t, s, 1, chat)
	if r.status != "sending" || r.messageID != nil || r.errText != nil || r.sent {
		t.Errorf("row = %+v, want sending without message id, error, sent_at", r)
	}

	// the same post in the same chat: taken already
	err := s.StartPost(ctx, 1, chat)
	if !errors.Is(err, ErrAlreadyTaken) {
		t.Errorf("second StartPost: err = %v, want ErrAlreadyTaken", err)
	}

	// the same post in another chat is a separate publication
	if err := s.StartPost(ctx, 1, chat+1); err != nil {
		t.Errorf("StartPost in another chat: %v", err)
	}
	t.Cleanup(func() {
		s.pool.Exec(ctx, "DELETE FROM tg_posts WHERE chat_id = $1", chat+1)
	})
}

func TestMarkSent(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	if err := s.MarkSent(ctx, 1, chat, 42); err != nil {
		t.Fatalf("MarkSent: %v", err)
	}
	r := readRow(t, s, 1, chat)
	if r.status != "sent" || r.messageID == nil || *r.messageID != 42 || !r.sent {
		t.Errorf("row = %+v, want sent with message id 42 and sent_at", r)
	}

	// only a post in sending state can be marked
	if err := s.MarkSent(ctx, 1, chat, 43); err == nil {
		t.Error("MarkSent of a sent post: want error")
	}
	if err := s.MarkSent(ctx, 2, chat, 44); err == nil {
		t.Error("MarkSent of a post never started: want error")
	}
}

func TestMarkFailed(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	if err := s.MarkFailed(ctx, 1, chat, errors.New("bad request: IMAGE_PROCESS_FAILED")); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	r := readRow(t, s, 1, chat)
	if r.status != "failed" || r.errText == nil || *r.errText != "bad request: IMAGE_PROCESS_FAILED" || r.messageID != nil || r.sent {
		t.Errorf("row = %+v, want failed with the error text", r)
	}

	// only a post in sending state can be marked
	if err := s.MarkFailed(ctx, 1, chat, errors.New("again")); err == nil {
		t.Error("MarkFailed of a failed post: want error")
	}
	if err := s.MarkFailed(ctx, 2, chat, errors.New("x")); err == nil {
		t.Error("MarkFailed of a post never started: want error")
	}
}

func TestTakenPostIDs(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	got, err := s.TakenPostIDs(ctx, chat)
	if err != nil {
		t.Fatalf("TakenPostIDs: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("empty chat: got %v, want none", got)
	}

	// any state counts as taken: sending, sent, failed
	for _, id := range []int64{10, 20, 30} {
		if err := s.StartPost(ctx, id, chat); err != nil {
			t.Fatalf("StartPost %d: %v", id, err)
		}
	}
	if err := s.MarkSent(ctx, 20, chat, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFailed(ctx, 30, chat, errors.New("x")); err != nil {
		t.Fatal(err)
	}

	got, err = s.TakenPostIDs(ctx, chat)
	if err != nil {
		t.Fatalf("TakenPostIDs: %v", err)
	}
	want := map[int64]bool{10: true, 20: true, 30: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// other chats do not count
	other, err := s.TakenPostIDs(ctx, chat+1)
	if err != nil {
		t.Fatalf("TakenPostIDs other chat: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("other chat: got %v, want none", other)
	}
}

func TestFailInterrupted(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	// 1 is stuck in sending, 2 is sent, 3 is failed with its own reason
	for _, id := range []int64{1, 2, 3} {
		if err := s.StartPost(ctx, id, chat); err != nil {
			t.Fatalf("StartPost %d: %v", id, err)
		}
	}
	if err := s.MarkSent(ctx, 2, chat, 42); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFailed(ctx, 3, chat, errors.New("own reason")); err != nil {
		t.Fatal(err)
	}
	// a stuck post in another chat is not ours to touch
	if err := s.StartPost(ctx, 1, chat+1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.pool.Exec(ctx, "DELETE FROM tg_posts WHERE chat_id = $1", chat+1)
	})

	n, err := s.FailInterrupted(ctx, chat)
	if err != nil {
		t.Fatalf("FailInterrupted: %v", err)
	}
	if n != 1 {
		t.Errorf("n = %d, want 1", n)
	}

	if r := readRow(t, s, 1, chat); r.status != "failed" || r.errText == nil || r.messageID != nil || r.sent {
		t.Errorf("stuck post = %+v, want failed with a reason", r)
	}
	if r := readRow(t, s, 2, chat); r.status != "sent" || r.messageID == nil || *r.messageID != 42 {
		t.Errorf("sent post = %+v, want untouched", r)
	}
	if r := readRow(t, s, 3, chat); r.status != "failed" || r.errText == nil || *r.errText != "own reason" {
		t.Errorf("failed post = %+v, want its own reason kept", r)
	}
	if r := readRow(t, s, 1, chat+1); r.status != "sending" {
		t.Errorf("other chat = %+v, want still sending", r)
	}

	// nothing stuck any more: a second run changes nothing
	n, err = s.FailInterrupted(ctx, chat)
	if err != nil || n != 0 {
		t.Errorf("second run = %d, %v; want 0, nil", n, err)
	}
}
