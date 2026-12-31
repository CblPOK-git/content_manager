package publisher

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// postTimeout limits sending one post with its retries: 50 MB alone may take
// half a minute. Comments have no
// common limit: a post may have hundreds, with a pause after each.
const postTimeout = 3 * time.Minute

// RunStore is what a run asks about the runs before it.
type RunStore interface {
	MarkInterrupted(ctx context.Context, chatID int64) (int64, error)
	MarkCommentsInterrupted(ctx context.Context, chatID int64) (int64, error)
	UnfinishedPost(ctx context.Context, chatID int64) (postID int64, firstMessageID int, ok bool, err error)
}

// Runner does the work of one run of the bot.
type Runner struct {
	store     RunStore
	poster    *Poster
	commenter *Commenter
	log       *slog.Logger
}

func NewRunner(s RunStore, p *Poster, c *Commenter, log *slog.Logger) *Runner {
	return &Runner{store: s, poster: p, commenter: c, log: log}
}

// RunOnce finishes the post left by an interrupted run or, if there is none,
// publishes the next one with its comments. comments are by post id, as
// content.Export has them. Only one run per wall and channel may work at a
// time: another one would take its sending rows for interrupted.
func (r *Runner) RunOnce(ctx context.Context, posts []content.Post, comments map[int64][]content.Comment) error {
	if err := r.markInterrupted(ctx); err != nil {
		return err
	}

	postID, postMsgID, ok, err := r.store.UnfinishedPost(ctx, r.poster.chatID)
	if err != nil {
		return err
	}
	if ok {
		r.log.Info("finishing the post of an earlier run", "post_id", postID)
	} else {
		published, err := r.publishNext(ctx, posts)
		if err != nil || !published {
			return err
		}
		// read it back: a fresh post is finished the same way as an old one
		postID, postMsgID, ok, err = r.store.UnfinishedPost(ctx, r.poster.chatID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("a post is published but not found as unfinished")
		}
	}

	cs := content.ThreadOrder(content.RestoreDeleted(comments[postID]))
	n, err := r.commenter.FinishPost(ctx, cs, postID, postMsgID)
	if err != nil {
		return fmt.Errorf("%d comments sent, then: %w", n, err)
	}
	r.log.Info("comments published", "post_id", postID, "comments_amount", n)
	return nil
}

// publishNext reports whether there was a post to publish.
func (r *Runner) publishNext(ctx context.Context, posts []content.Post) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, postTimeout)
	defer cancel()

	id, ok, err := r.poster.PublishNext(ctx, posts)
	if err != nil {
		return false, fmt.Errorf("publish post %d: %w", id, err)
	}
	if !ok {
		r.log.Info("nothing to publish")
		return false, nil
	}
	r.log.Info("post published", "post_id", id)
	return true, nil
}

// markInterrupted turns what an earlier run left in sending into unknown.
func (r *Runner) markInterrupted(ctx context.Context) error {
	n, err := r.store.MarkInterrupted(ctx, r.poster.chatID)
	if err != nil {
		return err
	}
	if n != 0 {
		r.log.Warn("posts interrupted while sending, check the channel", "count", n)
	}
	n, err = r.store.MarkCommentsInterrupted(ctx, r.commenter.cfg.CommentsChatID)
	if err != nil {
		return err
	}
	if n != 0 {
		r.log.Warn("comments interrupted while sending, check the group", "count", n)
	}
	return nil
}
