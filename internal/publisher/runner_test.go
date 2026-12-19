package publisher

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/storage"
)

// fakeRunStore looks for the unfinished post in the rows of the other fakes.
type fakeRunStore struct {
	posts    *fakeStore
	comments *fakeCommentStore
}

func (s *fakeRunStore) MarkInterrupted(ctx context.Context, chatID int64) (int64, error) {
	var n int64
	for _, r := range s.posts.rows {
		if chatID == testChannel && r.status == "sending" {
			r.status = "unknown"
			n++
		}
	}
	return n, nil
}

func (s *fakeRunStore) MarkCommentsInterrupted(ctx context.Context, chatID int64) (int64, error) {
	var n int64
	for id, st := range s.comments.comments {
		if chatID == testGroup && st.Status == "sending" {
			s.comments.comments[id] = storage.CommentState{Status: "unknown"}
			n++
		}
	}
	return n, nil
}

func (s *fakeRunStore) UnfinishedPost(ctx context.Context, chatID int64) (int64, int, bool, error) {
	r := s.posts.rows[testPost]
	if chatID != testChannel || r == nil || r.status != "sent" || s.comments.finished {
		return 0, 0, false, nil
	}
	return testPost, r.messageID, true, nil
}

// postSender gives every post the id testPostMsg, the one fakeWaiter knows.
type postSender struct {
	sent int
	err  error
}

func (s *postSender) Send(ctx context.Context, m render.Message) (int, error) {
	s.sent++
	return testPostMsg, s.err
}

func TestRunOnce(t *testing.T) {
	boom := errors.New("boom")
	gone, from := int64(1), int64(5)
	posts := []content.Post{{ID: testPost}, {ID: testPost + 1}}
	// answers a deleted comment, which is restored: two messages
	comments := map[int64][]content.Comment{
		testPost: {{ID: 2, From: &from, Text: "answer", ReplyTo: &gone, ReplyToUser: &from}},
	}
	oldPost := func() *fakeStore {
		s := newFakeStore()
		s.rows[testPost] = &fakeRow{status: "sent", messageID: testPostMsg}
		return s
	}

	tests := []struct {
		name         string
		posts        []content.Post
		store        *fakeStore
		before       map[int64]storage.CommentState
		postErr      error
		commentErr   error
		wantErr      bool
		wantPosts    int
		wantComments int
		wantFinished bool
	}{
		{name: "fresh post", posts: posts, store: newFakeStore(), wantPosts: 1, wantComments: 2, wantFinished: true},
		{name: "unfinished post goes before the next one", posts: posts, store: oldPost(), wantComments: 2, wantFinished: true},
		{name: "rest of the comments", posts: posts, store: oldPost(),
			before:       map[int64]storage.CommentState{1: {Status: "sent", MessageID: 901}},
			wantComments: 1, wantFinished: true},
		{name: "nothing to publish", store: newFakeStore()},
		{name: "post not sent", posts: posts, store: newFakeStore(), postErr: boom, wantErr: true, wantPosts: 1},
		{name: "comment not sent", posts: posts, store: newFakeStore(), commentErr: boom, wantErr: true, wantPosts: 1, wantComments: 1},
		{name: "interrupted comment", posts: posts, store: oldPost(),
			before:  map[int64]storage.CommentState{1: {Status: "sending"}},
			wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := newStore(0)
			if tt.before != nil {
				cs.comments = tt.before
			}
			ps, commentSender := &postSender{err: tt.postErr}, &fakeSender{err: tt.commentErr}
			r := NewRunner(
				&fakeRunStore{posts: tt.store, comments: cs},
				NewPoster(tt.store, ps, testChannel, t.TempDir(), time.UTC),
				newTestCommenter(t, cs, &fakeWaiter{}, commentSender),
				slog.New(slog.DiscardHandler),
			)

			err := r.RunOnce(context.Background(), tt.posts, comments)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want error: %v", err, tt.wantErr)
			}
			if ps.sent != tt.wantPosts || len(commentSender.sent) != tt.wantComments {
				t.Errorf("sent %d posts and %d comments, want %d and %d", ps.sent, len(commentSender.sent), tt.wantPosts, tt.wantComments)
			}
			if cs.finished != tt.wantFinished {
				t.Errorf("finished = %v, want %v", cs.finished, tt.wantFinished)
			}
			for id, st := range cs.comments {
				if tt.name == "interrupted comment" && st.Status != "unknown" {
					t.Errorf("comment %d is %s, want unknown", id, st.Status)
				}
			}
		})
	}
}
