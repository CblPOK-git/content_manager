package storage

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/cblpok-git/content_manager/internal/publisher"
)

// testWall is a wall with a way to look into the database.
type testWall struct {
	*Wall
	*Storage
}

// testSourceGroupID is no real wall: those of groups are negative, of people positive
// but in no export.
const testSourceGroupID = 1

// newTestStorage connects to the database from DATABASE_URL (the dev one from
// compose, with migrations applied); without it the test is skipped.
// It also returns a chat id of the test's own: real channel ids are negative,
// so a random positive one never meets real data. Its rows are deleted after
// the test.
func newTestStorage(t *testing.T) (testWall, int64) {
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
		for _, table := range []string{"tg_posts", "tg_comments"} {
			if _, err := s.pool.Exec(ctx, "DELETE FROM "+table+" WHERE chat_id = $1", chatID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
		s.Close()
	})
	return testWall{s.Wall(testSourceGroupID), s}, chatID
}

// row is the stored state of a post or a comment.
type row struct {
	status     string
	messageIDs []int64
	errText    *string
	sent       bool // sent_at is set
}

func readRow(t *testing.T, s testWall, postID, chatID int64) row {
	t.Helper()
	var r row
	err := s.pool.QueryRow(context.Background(),
		"SELECT status, message_ids, error, sent_at IS NOT NULL FROM tg_posts WHERE source_post_id = $1 AND chat_id = $2",
		postID, chatID).Scan(&r.status, &r.messageIDs, &r.errText, &r.sent)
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
	if r.status != "sending" || len(r.messageIDs) != 0 || r.errText != nil || r.sent {
		t.Errorf("row = %+v, want sending without message id, error, sent_at", r)
	}

	// the same post in the same chat: taken already
	err := s.StartPost(ctx, 1, chat)
	if !errors.Is(err, publisher.ErrAlreadyTaken) {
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
	if err := s.MarkSent(ctx, 1, chat, []int{42, 43}); err != nil {
		t.Fatalf("MarkSent: %v", err)
	}
	r := readRow(t, s, 1, chat)
	if r.status != "sent" || !slices.Equal(r.messageIDs, []int64{42, 43}) || !r.sent {
		t.Errorf("row = %+v, want sent with message ids 42 and 43 and sent_at", r)
	}

	// only a post in sending state can be marked
	if err := s.MarkSent(ctx, 1, chat, []int{50}); err == nil {
		t.Error("MarkSent of a sent post: want error")
	}
	if err := s.MarkSent(ctx, 2, chat, []int{44}); err == nil {
		t.Error("MarkSent of a post never started: want error")
	}

	// a sent post without messages is a mistake
	if err := s.StartPost(ctx, 3, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	if err := s.MarkSent(ctx, 3, chat, nil); err == nil {
		t.Error("MarkSent without message ids: want error")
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
	if r.status != "failed" || r.errText == nil || *r.errText != "bad request: IMAGE_PROCESS_FAILED" || len(r.messageIDs) != 0 || r.sent {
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
	if err := s.MarkSent(ctx, 20, chat, []int{1}); err != nil {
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

func TestMarkInterrupted(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	// 1 is stuck in sending, 2 is sent, 3 is failed with its own reason
	for _, id := range []int64{1, 2, 3} {
		if err := s.StartPost(ctx, id, chat); err != nil {
			t.Fatalf("StartPost %d: %v", id, err)
		}
	}
	if err := s.MarkSent(ctx, 2, chat, []int{42}); err != nil {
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

	n, err := s.MarkInterrupted(ctx, chat)
	if err != nil {
		t.Fatalf("MarkInterrupted: %v", err)
	}
	if n != 1 {
		t.Errorf("n = %d, want 1", n)
	}

	// it may be in the channel or not: unknown, not failed
	if r := readRow(t, s, 1, chat); r.status != "unknown" || r.errText == nil || len(r.messageIDs) != 0 || r.sent {
		t.Errorf("stuck post = %+v, want unknown with a reason", r)
	}
	if r := readRow(t, s, 2, chat); r.status != "sent" || !slices.Equal(r.messageIDs, []int64{42}) {
		t.Errorf("sent post = %+v, want untouched", r)
	}
	if r := readRow(t, s, 3, chat); r.status != "failed" || r.errText == nil || *r.errText != "own reason" {
		t.Errorf("failed post = %+v, want its own reason kept", r)
	}
	if r := readRow(t, s, 1, chat+1); r.status != "sending" {
		t.Errorf("other chat = %+v, want still sending", r)
	}

	// nothing stuck any more: a second run changes nothing
	n, err = s.MarkInterrupted(ctx, chat)
	if err != nil || n != 0 {
		t.Errorf("second run = %d, %v; want 0, nil", n, err)
	}
}

func TestDiscussionCopy(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	// no copy before the post is sent, and none can be set
	if _, ok, err := s.DiscussionCopy(ctx, 1, chat); err != nil || ok {
		t.Errorf("post never started: ok = %v, err = %v; want false, nil", ok, err)
	}
	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	if err := s.SetDiscussionCopy(ctx, 1, chat, 900); err == nil {
		t.Error("SetDiscussionCopy of a post in sending state: want error")
	}

	if err := s.MarkSent(ctx, 1, chat, []int{42}); err != nil {
		t.Fatalf("MarkSent: %v", err)
	}
	// sent, but the copy is not caught yet
	if _, ok, err := s.DiscussionCopy(ctx, 1, chat); err != nil || ok {
		t.Errorf("copy not caught: ok = %v, err = %v; want false, nil", ok, err)
	}

	if err := s.SetDiscussionCopy(ctx, 1, chat, 900); err != nil {
		t.Fatalf("SetDiscussionCopy: %v", err)
	}
	id, ok, err := s.DiscussionCopy(ctx, 1, chat)
	if err != nil || !ok || id != 900 {
		t.Errorf("DiscussionCopy = %d, %v, %v; want 900, true, nil", id, ok, err)
	}
	if r := readRow(t, s, 1, chat); r.status != "sent" || !slices.Equal(r.messageIDs, []int64{42}) {
		t.Errorf("row = %+v, want still sent with message id 42", r)
	}
}

// readComment reads the stored state of a comment.
func readComment(t *testing.T, s testWall, commentID, chatID int64) row {
	t.Helper()
	var r row
	err := s.pool.QueryRow(context.Background(),
		"SELECT status, array_remove(ARRAY[message_id], NULL), error, sent_at IS NOT NULL FROM tg_comments WHERE source_comment_id = $1 AND chat_id = $2",
		commentID, chatID).Scan(&r.status, &r.messageIDs, &r.errText, &r.sent)
	if err != nil {
		t.Fatalf("read comment %d/%d: %v", commentID, chatID, err)
	}
	return r
}

func TestStartComment(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	if err := s.StartComment(ctx, 11, 1, chat); err != nil {
		t.Fatalf("StartComment: %v", err)
	}
	r := readComment(t, s, 11, chat)
	if r.status != "sending" || len(r.messageIDs) != 0 || r.errText != nil || r.sent {
		t.Errorf("row = %+v, want sending without message id, error, sent_at", r)
	}

	// being sent right now: taken
	if err := s.StartComment(ctx, 11, 1, chat); !errors.Is(err, publisher.ErrAlreadyTaken) {
		t.Errorf("StartComment while sending: err = %v, want ErrAlreadyTaken", err)
	}
}

// A comment Telegram refused can be tried again; a sent one or one that may be
// in the group already cannot.
func TestStartCommentAgain(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	// 11 failed, 12 sent, 13 interrupted
	for _, id := range []int64{11, 12, 13} {
		if err := s.StartComment(ctx, id, 1, chat); err != nil {
			t.Fatalf("StartComment %d: %v", id, err)
		}
	}
	if err := s.MarkCommentFailed(ctx, 11, chat, errors.New("bad request")); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkCommentSent(ctx, 12, chat, 42); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkCommentsInterrupted(ctx, chat); err != nil {
		t.Fatal(err)
	}

	if err := s.StartComment(ctx, 11, 1, chat); err != nil {
		t.Errorf("StartComment after failed: %v", err)
	}
	if r := readComment(t, s, 11, chat); r.status != "sending" || r.errText != nil {
		t.Errorf("retried comment = %+v, want sending with the old error cleared", r)
	}
	for _, id := range []int64{12, 13} {
		if err := s.StartComment(ctx, id, 1, chat); !errors.Is(err, publisher.ErrAlreadyTaken) {
			t.Errorf("StartComment %d: err = %v, want ErrAlreadyTaken", id, err)
		}
	}
}

func TestMarkComment(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	for _, id := range []int64{11, 12} {
		if err := s.StartComment(ctx, id, 1, chat); err != nil {
			t.Fatalf("StartComment %d: %v", id, err)
		}
	}
	if err := s.MarkCommentSent(ctx, 11, chat, 42); err != nil {
		t.Fatalf("MarkCommentSent: %v", err)
	}
	if r := readComment(t, s, 11, chat); r.status != "sent" || !slices.Equal(r.messageIDs, []int64{42}) || !r.sent {
		t.Errorf("sent comment = %+v, want sent with message id 42 and sent_at", r)
	}
	if err := s.MarkCommentFailed(ctx, 12, chat, errors.New("bad request")); err != nil {
		t.Fatalf("MarkCommentFailed: %v", err)
	}
	if r := readComment(t, s, 12, chat); r.status != "failed" || r.errText == nil || *r.errText != "bad request" || len(r.messageIDs) != 0 {
		t.Errorf("failed comment = %+v, want failed with the error text", r)
	}

	// only a comment in sending state can be marked
	if err := s.MarkCommentSent(ctx, 11, chat, 43); err == nil {
		t.Error("MarkCommentSent of a sent comment: want error")
	}
	if err := s.MarkCommentFailed(ctx, 11, chat, errors.New("x")); err == nil {
		t.Error("MarkCommentFailed of a sent comment: want error")
	}
	if err := s.MarkCommentSent(ctx, 99, chat, 44); err == nil {
		t.Error("MarkCommentSent of a comment never started: want error")
	}
}

func TestMarkCommentsInterrupted(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	// 11 is stuck in sending, 12 is sent
	for _, id := range []int64{11, 12} {
		if err := s.StartComment(ctx, id, 1, chat); err != nil {
			t.Fatalf("StartComment %d: %v", id, err)
		}
	}
	if err := s.MarkCommentSent(ctx, 12, chat, 42); err != nil {
		t.Fatal(err)
	}

	n, err := s.MarkCommentsInterrupted(ctx, chat)
	if err != nil || n != 1 {
		t.Fatalf("MarkCommentsInterrupted = %d, %v; want 1, nil", n, err)
	}
	if r := readComment(t, s, 11, chat); r.status != "unknown" || r.errText == nil {
		t.Errorf("stuck comment = %+v, want unknown with a reason", r)
	}
	if r := readComment(t, s, 12, chat); r.status != "sent" {
		t.Errorf("sent comment = %+v, want untouched", r)
	}
	// posts are a table of their own
	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkCommentsInterrupted(ctx, chat); err != nil {
		t.Fatal(err)
	}
	if r := readRow(t, s, 1, chat); r.status != "sending" {
		t.Errorf("post = %+v, want still sending", r)
	}
}

func TestCommentsOfPost(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	got, err := s.CommentsOfPost(ctx, 1, chat)
	if err != nil || len(got) != 0 {
		t.Fatalf("no comments yet: got %v, %v; want none", got, err)
	}

	// under post 1: 11 sent, 12 failed, 13 sending; 21 is under post 2
	for _, c := range []struct{ id, post int64 }{{11, 1}, {12, 1}, {13, 1}, {21, 2}} {
		if err := s.StartComment(ctx, c.id, c.post, chat); err != nil {
			t.Fatalf("StartComment %d: %v", c.id, err)
		}
	}
	if err := s.MarkCommentSent(ctx, 11, chat, 42); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkCommentFailed(ctx, 12, chat, errors.New("x")); err != nil {
		t.Fatal(err)
	}

	got, err = s.CommentsOfPost(ctx, 1, chat)
	if err != nil {
		t.Fatalf("CommentsOfPost: %v", err)
	}
	want := map[int64]publisher.CommentState{
		11: {Status: "sent", MessageID: 42},
		12: {Status: "failed"},
		13: {Status: "sending"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	// the same post in another chat is a separate publication
	other, err := s.CommentsOfPost(ctx, 1, chat+1)
	if err != nil || len(other) != 0 {
		t.Errorf("other chat: got %v, %v; want none", other, err)
	}
}

// sendPost puts a post into the sent state.
func sendPost(t *testing.T, s testWall, postID, chatID int64, messageIDs ...int) {
	t.Helper()
	ctx := context.Background()
	if err := s.StartPost(ctx, postID, chatID); err != nil {
		t.Fatalf("StartPost %d: %v", postID, err)
	}
	if err := s.MarkSent(ctx, postID, chatID, messageIDs); err != nil {
		t.Fatalf("MarkSent %d: %v", postID, err)
	}
}

func TestUnfinishedPost(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	check := func(when string, wantID int64, wantMsg int, wantOK bool) {
		t.Helper()
		id, msg, ok, err := s.UnfinishedPost(ctx, chat)
		if err != nil {
			t.Fatalf("%s: UnfinishedPost: %v", when, err)
		}
		if id != wantID || msg != wantMsg || ok != wantOK {
			t.Errorf("%s: UnfinishedPost = %d, %d, %v; want %d, %d, %v", when, id, msg, ok, wantID, wantMsg, wantOK)
		}
	}
	finish := func(postID int64) {
		t.Helper()
		if err := s.SetCommentsFinished(ctx, postID, chat); err != nil {
			t.Fatalf("SetCommentsFinished %d: %v", postID, err)
		}
	}

	check("no posts", 0, 0, false)

	// posts that are not in the channel have nothing to finish
	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	check("sending", 0, 0, false)
	if err := s.MarkFailed(ctx, 1, chat, errors.New("refused")); err != nil {
		t.Fatalf("MarkFailed: %v", err)
	}
	check("failed", 0, 0, false)

	// the one sent first goes first, whatever the ids
	sendPost(t, s, 30, chat, 101, 102, 103) // an album: its first message counts
	sendPost(t, s, 20, chat, 104)
	check("two unfinished", 30, 101, true)
	finish(30)
	check("first finished", 20, 104, true)
	finish(20)
	check("all finished", 0, 0, false)
}

func TestSetCommentsFinished(t *testing.T) {
	s, chat := newTestStorage(t)
	ctx := context.Background()

	if err := s.SetCommentsFinished(ctx, 1, chat); err == nil {
		t.Error("post never started: want error")
	}
	if err := s.StartPost(ctx, 1, chat); err != nil {
		t.Fatalf("StartPost: %v", err)
	}
	if err := s.SetCommentsFinished(ctx, 1, chat); err == nil {
		t.Error("post in sending state: want error")
	}
	if err := s.MarkSent(ctx, 1, chat, []int{42}); err != nil {
		t.Fatalf("MarkSent: %v", err)
	}
	for range 2 { // the second time changes nothing and is not an error
		if err := s.SetCommentsFinished(ctx, 1, chat); err != nil {
			t.Errorf("SetCommentsFinished: %v", err)
		}
	}
	if r := readRow(t, s, 1, chat); r.status != "sent" || !slices.Equal(r.messageIDs, []int64{42}) {
		t.Errorf("row = %+v, want still sent with message id 42", r)
	}
}

// Two walls in one chat: the ids repeat, the rows are separate.
func TestWallsShareChat(t *testing.T) {
	s, chat := newTestStorage(t)
	other := s.Storage.Wall(testSourceGroupID + 1)
	ctx := context.Background()

	for name, w := range map[string]*Wall{"one": s.Wall, "other": other} {
		if err := w.StartPost(ctx, 1, chat); err != nil {
			t.Fatalf("%s wall: StartPost: %v", name, err)
		}
		if err := w.StartComment(ctx, 11, 1, chat); err != nil {
			t.Fatalf("%s wall: StartComment: %v", name, err)
		}
	}
	if err := s.MarkSent(ctx, 1, chat, []int{42}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := other.UnfinishedPost(ctx, chat); ok || err != nil {
		t.Errorf("the other wall sees an unfinished post: %v, %v", ok, err)
	}
	// what one wall is sending now is not interrupted for the other
	if n, err := s.MarkInterrupted(ctx, chat); n != 0 || err != nil {
		t.Errorf("MarkInterrupted = %d, %v, want 0", n, err)
	}
	if n, err := s.MarkCommentsInterrupted(ctx, chat); n != 1 || err != nil {
		t.Errorf("MarkCommentsInterrupted = %d, %v, want only its own 1", n, err)
	}
	if err := other.MarkSent(ctx, 1, chat, []int{43}); err != nil {
		t.Errorf("the other wall cannot finish its post: %v", err)
	}
}
