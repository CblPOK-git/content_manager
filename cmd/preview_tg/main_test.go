package main

import (
	"context"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/render"
)

func ptr(n int64) *int64 { return &n }

func TestPickComments(t *testing.T) {
	all := []content.Comment{{ID: 1}, {ID: 2}, {ID: 3, Thread: ptr(1), ReplyTo: ptr(1)}}
	if cs, err := pickComments(all, 0); err != nil || len(cs) != 3 || cs[1].ID != 3 {
		t.Errorf("all = %v, %v; want 1, 3, 2", cs, err)
	}
	if cs, err := pickComments(all, 2); err != nil || len(cs) != 1 || cs[0].ID != 2 {
		t.Errorf("one = %v, %v; want 2", cs, err)
	}
	if _, err := pickComments(all, 9); err == nil {
		t.Error("no such comment: want error")
	}
}

type fakeTelegram struct{ replyTo []int }

func (f *fakeTelegram) Send(ctx context.Context, m render.Message) ([]int, error) {
	f.replyTo = append(f.replyTo, m.ReplyTo)
	return []int{100 + len(f.replyTo)}, nil
}

func (f *fakeTelegram) WaitDiscussionCopy(ctx context.Context, channelMsgID int) (int, error) {
	return 900, nil
}

// The store is enough for the commenter to go through a whole post.
func TestMemoryStore(t *testing.T) {
	tg := &fakeTelegram{}
	r := render.NewRenderer(&content.Export{Root: t.TempDir()}, time.UTC)
	c := publisher.NewCommenter(newMemoryStore(), tg, tg, publisher.CommenterConfig{PostsChatID: -1, CommentsChatID: -2, Render: r})

	cs := []content.Comment{{ID: 1, Text: "a"}, {ID: 2, Text: "b", Thread: ptr(1), ReplyTo: ptr(1)}}
	n, err := c.FinishPost(context.Background(), cs, 7, 42)
	if err != nil || n != 2 {
		t.Fatalf("FinishPost = %d, %v; want 2, nil", n, err)
	}
	if len(tg.replyTo) != 2 || tg.replyTo[0] != 900 || tg.replyTo[1] != 101 {
		t.Errorf("reply targets = %v, want the copy, then the first comment", tg.replyTo)
	}
}
