package publisher

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/storage"
	"github.com/go-telegram/bot"
)

const (
	testChannel = int64(-1001)
	testGroup   = int64(-1002)
	testPost    = int64(7)
	testPostMsg = 42  // the post in the channel
	testCopy    = 900 // its copy in the group
)

// fakeCommentStore keeps one sent post and its comments. Like the database, it
// finds the post only by the channel id and the comments only by the group id.
type fakeCommentStore struct {
	copyID      int // 0: not caught yet
	finished    bool
	comments    map[int64]storage.CommentState
	markSentErr error
	setCopyErr  error
}

func (s *fakeCommentStore) isPost(postID, chatID int64) bool {
	return postID == testPost && chatID == testChannel
}

func (s *fakeCommentStore) DiscussionCopy(ctx context.Context, postID, chatID int64) (int, bool, error) {
	if !s.isPost(postID, chatID) {
		return 0, false, nil
	}
	return s.copyID, s.copyID != 0, nil
}

func (s *fakeCommentStore) SetDiscussionCopy(ctx context.Context, postID, chatID int64, messageID int) error {
	if s.setCopyErr != nil {
		return s.setCopyErr
	}
	if !s.isPost(postID, chatID) {
		return errors.New("no sent post in this chat")
	}
	s.copyID = messageID
	return nil
}

func (s *fakeCommentStore) SetCommentsFinished(ctx context.Context, postID, chatID int64) error {
	if !s.isPost(postID, chatID) {
		return errors.New("no sent post in this chat")
	}
	s.finished = true
	return nil
}

func (s *fakeCommentStore) CommentsOfPost(ctx context.Context, postID, chatID int64) (map[int64]storage.CommentState, error) {
	if postID != testPost || chatID != testGroup {
		return nil, nil
	}
	return maps.Clone(s.comments), nil
}

func (s *fakeCommentStore) StartComment(ctx context.Context, commentID, postID, chatID int64) error {
	if postID != testPost || chatID != testGroup {
		return errors.New("wrong post or chat")
	}
	if st, ok := s.comments[commentID]; ok && st.Status != "failed" {
		return storage.ErrAlreadyTaken
	}
	s.comments[commentID] = storage.CommentState{Status: "sending"}
	return nil
}

func (s *fakeCommentStore) mark(commentID, chatID int64, st storage.CommentState) error {
	if chatID != testGroup || s.comments[commentID].Status != "sending" {
		return errors.New("no comment in sending state")
	}
	s.comments[commentID] = st
	return nil
}

func (s *fakeCommentStore) MarkCommentSent(ctx context.Context, commentID, chatID int64, messageID int) error {
	if s.markSentErr != nil {
		return s.markSentErr
	}
	return s.mark(commentID, chatID, storage.CommentState{Status: "sent", MessageID: messageID})
}

func (s *fakeCommentStore) MarkCommentFailed(ctx context.Context, commentID, chatID int64, reason error) error {
	return s.mark(commentID, chatID, storage.CommentState{Status: "failed"})
}

// fakeWaiter knows the copy of one channel post.
type fakeWaiter struct {
	asked []int
	err   error
}

func (w *fakeWaiter) WaitDiscussionCopy(ctx context.Context, channelMsgID int) (int, error) {
	w.asked = append(w.asked, channelMsgID)
	if w.err != nil {
		return 0, w.err
	}
	if channelMsgID != testPostMsg {
		return 0, errors.New("no copy of this post")
	}
	return testCopy, nil
}

// errRefused is what the client returns when Telegram rejects a message.
var errRefused = fmt.Errorf("send text: %w, message is too long", bot.ErrorBadRequest)

// failingSender returns failErr for the message number failAt, counting from 1.
type failingSender struct {
	fakeSender
	failAt  int
	failErr error
}

func (s *failingSender) Send(ctx context.Context, m render.Message) (int, error) {
	id, err := s.fakeSender.Send(ctx, m)
	if len(s.sent) == s.failAt {
		return 0, s.failErr
	}
	return id, err
}

func newStore(copyID int) *fakeCommentStore {
	return &fakeCommentStore{copyID: copyID, comments: map[int64]storage.CommentState{}}
}

func newTestCommenter(t *testing.T, s CommentStore, w CopyWaiter, sender Sender) *Commenter {
	t.Helper()
	return NewCommenter(s, w, sender, CommenterConfig{
		PostsChatID:    testChannel,
		CommentsChatID: testGroup,
		Root:           t.TempDir(),
		Loc:            time.UTC,
	})
}

// testComments: 1 is a top comment, 2 answers it, 3 answers 2, 4 is another top one.
func testComments() []content.Comment {
	one, two, from := int64(1), int64(2), int64(5)
	return []content.Comment{
		{ID: 1, From: &from, Text: "first"},
		{ID: 2, From: &from, Text: "second", ReplyTo: &one, Thread: &one},
		{ID: 3, From: &from, Text: "third", ReplyTo: &two, Thread: &one},
		{ID: 4, From: &from, Text: "fourth"},
	}
}

func replies(ms []render.Message) []int {
	var res []int
	for _, m := range ms {
		res = append(res, m.ReplyTo)
	}
	return res
}

func TestCommentsToPublish(t *testing.T) {
	cs := testComments()
	toSend, sent, err := CommentsToPublish(cs, map[int64]storage.CommentState{
		1: {Status: "sent", MessageID: 11},
		3: {Status: "failed"},
	})
	if err != nil {
		t.Fatalf("CommentsToPublish: %v", err)
	}
	var got []int64
	for _, c := range toSend {
		got = append(got, c.ID)
	}
	if want := []int64{2, 3, 4}; !slices.Equal(got, want) {
		t.Errorf("to send %v, want %v", got, want)
	}
	if want := map[int64]int{1: 11}; !maps.Equal(sent, want) {
		t.Errorf("sent = %v, want %v", sent, want)
	}

	_, sent, err = CommentsToPublish(nil, nil)
	if err != nil || sent == nil {
		t.Errorf("no comments: sent = %v, err = %v; want a map to write to, nil", sent, err)
	}

	for _, status := range []string{"unknown", "sending"} {
		_, _, err := CommentsToPublish(cs, map[int64]storage.CommentState{3: {Status: status}})
		var blocking *BlockingCommentError
		if !errors.As(err, &blocking) || blocking.CommentID != 3 || blocking.Status != status {
			t.Errorf("%s: err = %v, want BlockingCommentError for comment 3", status, err)
		}
	}
}

func TestPublishComments(t *testing.T) {
	s, sender := newStore(testCopy), &fakeSender{}
	n, err := newTestCommenter(t, s, &fakeWaiter{}, sender).PublishComments(context.Background(), testComments(), testPost)
	if err != nil || n != 4 {
		t.Fatalf("PublishComments = %d, %v; want 4, nil", n, err)
	}
	if got, want := replies(sender.sent), []int{testCopy, 101, 102, testCopy}; !slices.Equal(got, want) {
		t.Errorf("reply targets %v, want %v", got, want)
	}
	for id := int64(1); id <= 4; id++ {
		if want := (storage.CommentState{Status: "sent", MessageID: 100 + int(id)}); s.comments[id] != want {
			t.Errorf("comment %d = %+v, want %+v", id, s.comments[id], want)
		}
	}
}

func TestPublishCommentsSendsNothing(t *testing.T) {
	missing := append(testComments(), content.Comment{
		ID: 5, Dir: "comments/5", Attachments: []content.Attachment{{Type: "photo", File: "nope.jpg"}},
	})
	tests := []struct {
		name  string
		store *fakeCommentStore
		cs    []content.Comment
	}{
		{"no copy", newStore(0), testComments()},
		{"last comment does not render", newStore(testCopy), missing},
		{"unknown comment", &fakeCommentStore{copyID: testCopy, comments: map[int64]storage.CommentState{4: {Status: "unknown"}}}, testComments()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before, sender := maps.Clone(tt.store.comments), &fakeSender{}
			_, err := newTestCommenter(t, tt.store, &fakeWaiter{}, sender).PublishComments(context.Background(), tt.cs, testPost)
			if err == nil {
				t.Error("want error")
			}
			if len(sender.sent) != 0 || !maps.Equal(tt.store.comments, before) {
				t.Errorf("sent %d messages, comments %v; want nothing touched", len(sender.sent), tt.store.comments)
			}
		})
	}
}

// A refused comment stops the post; the next run goes on, and replies still find
// the comments of the first run.
func TestPublishCommentsResume(t *testing.T) {
	s, ctx := newStore(testCopy), context.Background()

	first := &failingSender{failAt: 3, failErr: errRefused}
	if _, err := newTestCommenter(t, s, &fakeWaiter{}, first).PublishComments(ctx, testComments(), testPost); err == nil {
		t.Fatal("first run: want error")
	}
	if len(first.sent) != 3 || s.comments[3].Status != "failed" || s.comments[4].Status != "" {
		t.Fatalf("after the failure: %d sends, comments %v; want a stop at comment 3", len(first.sent), s.comments)
	}

	second := &fakeSender{}
	n, err := newTestCommenter(t, s, &fakeWaiter{}, second).PublishComments(ctx, testComments(), testPost)
	if err != nil || n != 2 {
		t.Fatalf("second run = %d, %v; want 2, nil", n, err)
	}
	if got, want := replies(second.sent), []int{102, testCopy}; !slices.Equal(got, want) {
		t.Errorf("second run reply targets %v, want %v", got, want)
	}
}

// No answer from Telegram: the comment may be in the chat, so it must not be
// marked failed, or the next run would send it twice.
func TestPublishCommentsNoAnswer(t *testing.T) {
	s, ctx := newStore(testCopy), context.Background()

	first := &failingSender{failAt: 2, failErr: context.DeadlineExceeded}
	_, err := newTestCommenter(t, s, &fakeWaiter{}, first).PublishComments(ctx, testComments(), testPost)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first run: err = %v, want the send error", err)
	}
	if len(first.sent) != 2 || s.comments[2].Status != "sending" {
		t.Fatalf("after the failure: %d sends, comment 2 %+v; want 2 sends, still sending", len(first.sent), s.comments[2])
	}

	second := &fakeSender{}
	_, err = newTestCommenter(t, s, &fakeWaiter{}, second).PublishComments(ctx, testComments(), testPost)
	var blocking *BlockingCommentError
	if !errors.As(err, &blocking) || blocking.CommentID != 2 || len(second.sent) != 0 {
		t.Errorf("second run: err = %v after %d sends, want a block on comment 2 and no sends", err, len(second.sent))
	}
}

func TestPublishCommentsMarkSentError(t *testing.T) {
	s, sender := newStore(testCopy), &fakeSender{}
	s.markSentErr = errors.New("db is down")
	_, err := newTestCommenter(t, s, &fakeWaiter{}, sender).PublishComments(context.Background(), testComments(), testPost)
	if !errors.Is(err, s.markSentErr) || len(sender.sent) != 1 {
		t.Errorf("err = %v after %d sends, want the store error after 1", err, len(sender.sent))
	}
}

func TestFinishPost(t *testing.T) {
	tests := []struct {
		name   string
		copyID int
		cs     []content.Comment
		asked  []int
	}{
		{"fresh post", 0, testComments(), []int{testPostMsg}},
		{"copy is known", testCopy, testComments(), nil},
		{"no comments", 0, nil, []int{testPostMsg}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, w := newStore(tt.copyID), &fakeWaiter{}
			n, err := newTestCommenter(t, s, w, &fakeSender{}).FinishPost(context.Background(), tt.cs, testPost, testPostMsg)
			if !slices.Equal(w.asked, tt.asked) {
				t.Errorf("waited for copies of messages %v, want %v", w.asked, tt.asked)
			}
			if err != nil || n != len(tt.cs) {
				t.Fatalf("FinishPost = %d, %v; want %d, nil", n, err, len(tt.cs))
			}
			if s.copyID != testCopy || !s.finished {
				t.Errorf("copy = %d, finished = %v; want %d, true", s.copyID, s.finished, testCopy)
			}
		})
	}
}

func TestFinishPostErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("copy not caught", func(t *testing.T) {
		s := newStore(0)
		_, err := newTestCommenter(t, s, &fakeWaiter{err: boom}, &fakeSender{}).FinishPost(context.Background(), testComments(), testPost, testPostMsg)
		if !errors.Is(err, boom) || s.finished {
			t.Errorf("err = %v, finished = %v; want boom, false", err, s.finished)
		}
	})
	t.Run("copy not stored", func(t *testing.T) {
		s := newStore(0)
		s.setCopyErr = boom
		_, err := newTestCommenter(t, s, &fakeWaiter{}, &fakeSender{}).FinishPost(context.Background(), testComments(), testPost, testPostMsg)
		if !errors.Is(err, boom) || s.finished {
			t.Errorf("err = %v, finished = %v; want boom, false", err, s.finished)
		}
	})
	t.Run("comment refused", func(t *testing.T) {
		s := newStore(testCopy)
		_, err := newTestCommenter(t, s, &fakeWaiter{}, &fakeSender{err: boom}).FinishPost(context.Background(), testComments(), testPost, testPostMsg)
		if err == nil || !strings.Contains(err.Error(), "boom") || s.finished {
			t.Errorf("err = %v, finished = %v; want boom, false", err, s.finished)
		}
	})
}
