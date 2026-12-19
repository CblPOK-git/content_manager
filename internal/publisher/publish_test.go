package publisher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/storage"
	"github.com/go-telegram/bot"
)

// testRoot is the small export used by the content tests: posts 1-5, post 5 is an ad.
const testRoot = "../content/testdata/export"

// fakeStore keeps tg_posts rows of one chat in memory and follows the same
// rules as storage.Storage: a post can be started once, marked only while sending.
type fakeStore struct {
	rows     map[int64]*fakeRow
	takenErr error // returned by TakenPostIDs when set
}

type fakeRow struct {
	status    string
	messageID int
	reason    string
}

func newFakeStore(taken ...int64) *fakeStore {
	s := &fakeStore{rows: map[int64]*fakeRow{}}
	for _, id := range taken {
		s.rows[id] = &fakeRow{status: "sent"}
	}
	return s
}

func (s *fakeStore) TakenPostIDs(ctx context.Context, chatID int64) (map[int64]bool, error) {
	if s.takenErr != nil {
		return nil, s.takenErr
	}
	taken := map[int64]bool{}
	for id := range s.rows {
		taken[id] = true
	}
	return taken, nil
}

func (s *fakeStore) StartPost(ctx context.Context, postID, chatID int64) error {
	if _, ok := s.rows[postID]; ok {
		return storage.ErrAlreadyTaken
	}
	s.rows[postID] = &fakeRow{status: "sending"}
	return nil
}

func (s *fakeStore) MarkSent(ctx context.Context, postID, chatID int64, messageID int) error {
	r, ok := s.rows[postID]
	if !ok || r.status != "sending" {
		return errors.New("no post in sending state")
	}
	r.status, r.messageID = "sent", messageID
	return nil
}

func (s *fakeStore) MarkFailed(ctx context.Context, postID, chatID int64, reason error) error {
	r, ok := s.rows[postID]
	if !ok || r.status != "sending" {
		return errors.New("no post in sending state")
	}
	r.status, r.reason = "failed", reason.Error()
	return nil
}

// fakeSender records what it was asked to send.
type fakeSender struct {
	sent []render.Message
	err  error // returned by Send when set
}

func (s *fakeSender) Send(ctx context.Context, m render.Message) (int, error) {
	s.sent = append(s.sent, m)
	if s.err != nil {
		return 0, s.err
	}
	return 100 + len(s.sent), nil // message ids 101, 102, ...
}

func newTestPublisher(t *testing.T, store Store, sender Sender) *Poster {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	return NewPoster(store, sender, -1001, testRoot, loc)
}

func testPosts(t *testing.T) []content.Post {
	t.Helper()
	posts, err := content.LoadPosts(testRoot)
	if err != nil {
		t.Fatal(err)
	}
	return posts
}

func TestPublishNextSends(t *testing.T) {
	store, sender := newFakeStore(), &fakeSender{}
	pub := newTestPublisher(t, store, sender)

	id, ok, err := pub.PublishNext(context.Background(), testPosts(t))
	if err != nil || !ok || id != 1 {
		t.Fatalf("PublishNext = %d, %v, %v; want 1, true, nil", id, ok, err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sender.sent))
	}
	r := store.rows[1]
	if r == nil || r.status != "sent" || r.messageID != 101 {
		t.Errorf("row of post 1 = %+v, want sent with message id 101", r)
	}
	if len(store.rows) != 1 {
		t.Errorf("store has rows for %d posts, want only post 1", len(store.rows))
	}
}

func TestPublishNextSkipsTaken(t *testing.T) {
	store, sender := newFakeStore(1, 2), &fakeSender{}
	pub := newTestPublisher(t, store, sender)

	id, ok, err := pub.PublishNext(context.Background(), testPosts(t))
	if err != nil || !ok || id != 3 {
		t.Fatalf("PublishNext = %d, %v, %v; want 3, true, nil", id, ok, err)
	}
	if r := store.rows[3]; r == nil || r.status != "sent" {
		t.Errorf("row of post 3 = %+v, want sent", r)
	}
}

func TestPublishNextExhausted(t *testing.T) {
	// post 5 is an ad: with 1-4 taken there is nothing left
	store, sender := newFakeStore(1, 2, 3, 4), &fakeSender{}
	pub := newTestPublisher(t, store, sender)

	id, ok, err := pub.PublishNext(context.Background(), testPosts(t))
	if err != nil || ok {
		t.Fatalf("PublishNext = %d, %v, %v; want ok false, no error", id, ok, err)
	}
	if len(sender.sent) != 0 {
		t.Errorf("sent %d messages, want none", len(sender.sent))
	}
	if _, ok := store.rows[5]; ok {
		t.Error("the ad post was started")
	}
}

func TestPublishNextTakenError(t *testing.T) {
	store, sender := newFakeStore(), &fakeSender{}
	store.takenErr = errors.New("db is down")
	pub := newTestPublisher(t, store, sender)

	_, ok, err := pub.PublishNext(context.Background(), testPosts(t))
	if err == nil || !strings.Contains(err.Error(), "db is down") {
		t.Fatalf("err = %v, want the store error", err)
	}
	if ok {
		t.Error("ok = true on error")
	}
	if len(sender.sent) != 0 || len(store.rows) != 0 {
		t.Errorf("nothing must happen: sent %d, rows %d", len(sender.sent), len(store.rows))
	}
}

// A store error must not look like "the archive is exhausted", even when
// there is nothing to publish anyway.
func TestPublishNextTakenErrorOnlyAds(t *testing.T) {
	store, sender := newFakeStore(), &fakeSender{}
	store.takenErr = errors.New("db is down")
	pub := newTestPublisher(t, store, sender)

	_, _, err := pub.PublishNext(context.Background(), []content.Post{{ID: 1, IsAd: true}})
	if err == nil || !strings.Contains(err.Error(), "db is down") {
		t.Fatalf("err = %v, want the store error", err)
	}
}

func TestPublishNextSendError(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{err: fmt.Errorf("%w, IMAGE_PROCESS_FAILED", bot.ErrorBadRequest)}
	pub := newTestPublisher(t, store, sender)

	_, _, err := pub.PublishNext(context.Background(), testPosts(t))
	if err == nil {
		t.Fatal("want error")
	}
	r := store.rows[1]
	if r == nil || r.status != "failed" || !strings.Contains(r.reason, "IMAGE_PROCESS_FAILED") {
		t.Errorf("row of post 1 = %+v, want failed with the send error", r)
	}
}

// No answer from Telegram: the post may be in the channel, so it is not failed.
func TestPublishNextNoAnswer(t *testing.T) {
	store := newFakeStore()
	pub := newTestPublisher(t, store, &fakeSender{err: context.DeadlineExceeded})

	_, _, err := pub.PublishNext(context.Background(), testPosts(t))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the send error", err)
	}
	if r := store.rows[1]; r == nil || r.status != "sending" {
		t.Errorf("row of post 1 = %+v, want still sending", r)
	}
}

func TestPublishNextMissingFiles(t *testing.T) {
	posts := []content.Post{{
		ID:          7,
		Dir:         "posts/000001",
		Attachments: []content.Attachment{{Type: "photo", File: "no_such_photo.jpg"}},
	}}
	store, sender := newFakeStore(), &fakeSender{}
	pub := newTestPublisher(t, store, sender)

	_, _, err := pub.PublishNext(context.Background(), posts)
	if err == nil {
		t.Fatal("want error")
	}
	if len(sender.sent) != 0 {
		t.Errorf("sent %d messages, want none", len(sender.sent))
	}
	r := store.rows[7]
	if r == nil || r.status != "failed" || !strings.Contains(r.reason, "no_such_photo.jpg") {
		t.Errorf("row of post 7 = %+v, want failed naming the missing file", r)
	}
}

// A failed post does not block the queue: the next call takes the next post.
func TestPublishNextAfterFailure(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{err: errors.New("boom")}
	pub := newTestPublisher(t, store, sender)
	posts := testPosts(t)

	pub.PublishNext(context.Background(), posts) // post 1 fails
	sender.err = nil

	id, ok, err := pub.PublishNext(context.Background(), posts)
	if err != nil || !ok || id != 2 {
		t.Fatalf("PublishNext = %d, %v, %v; want 2, true, nil", id, ok, err)
	}
}
