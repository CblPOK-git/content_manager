package publisher

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/storage"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

type CommentStore interface {
	DiscussionCopy(ctx context.Context, postID, chatID int64) (messageID int, ok bool, err error)
	StartComment(ctx context.Context, commentID, postID, chatID int64) error
	MarkCommentSent(ctx context.Context, commentID, chatID int64, messageID int) error
	MarkCommentFailed(ctx context.Context, commentID, chatID int64, reason error) error
	CommentsOfPost(ctx context.Context, postID, chatID int64) (map[int64]storage.CommentState, error)
	SetDiscussionCopy(ctx context.Context, postID, chatID int64, messageID int) error
	SetCommentsFinished(ctx context.Context, postID, chatID int64) error
}

type CopyWaiter interface {
	WaitDiscussionCopy(ctx context.Context, channelMsgID int) (int, error)
}

// Commenter publishes the comments of a sent post to the discussion group,
// replying to the post's copy there.
type Commenter struct {
	store  CommentStore
	wait   CopyWaiter
	sender Sender // commenter bot
	cfg    CommenterConfig
}

// CommenterConfig is named fields and not parameters: two chat ids in a row
// are easy to swap.
type CommenterConfig struct {
	PostsChatID    int64 // the channel, where the post is
	CommentsChatID int64 // the discussion group, where the comments go
	Root           string
	Groups         map[int64]content.Group
	Loc            *time.Location
	Pause          time.Duration // between comments
}

func NewCommenter(s CommentStore, w CopyWaiter, sender Sender, cfg CommenterConfig) *Commenter {
	return &Commenter{store: s, wait: w, sender: sender, cfg: cfg}
}

// BlockingCommentError means a comment was left in a state where nobody knows
// whether it reached the chat (unknown, or sending after a crash). Publishing
// more comments of the post could duplicate it or put replies in the wrong
// place, so a human has to check the chat first.
type BlockingCommentError struct {
	Status    string
	CommentID int64
}

func (e *BlockingCommentError) Error() string {
	return fmt.Sprintf("comment %d is in status %q: check the group and fix its row by hand", e.CommentID, e.Status)
}

// CommentsToPublish decides what to do with the comments of a post, given what
// became of them in the chat before.
func CommentsToPublish(cs []content.Comment, states map[int64]storage.CommentState) (toSend []content.Comment, sent map[int64]int, err error) {
	sent = make(map[int64]int)
	for _, c := range cs {
		switch states[c.ID].Status {
		case storage.StatusSent:
			sent[c.ID] = states[c.ID].MessageID
		case "", storage.StatusFailed: // no row yet, or surely not in the chat
			toSend = append(toSend, c)
		default:
			return nil, nil, &BlockingCommentError{CommentID: c.ID, Status: states[c.ID].Status}
		}
	}
	return toSend, sent, nil
}

// PublishComments sends the comments of a post that are not in the chat yet,
// each as a reply to its parent, else to the top of its thread, else to the
// post's copy in the discussion group. cs must already be prepared for
// sending: content.RestoreDeleted, then content.ThreadOrder.
//
// Comments sent by an earlier run are skipped, failed ones are sent again.
// Everything is rendered before the first send, so a broken comment stops the
// post before anything reaches the chat. The first failed send stops the rest;
// the next run goes on from there. It returns how many comments were sent now.
func (cm *Commenter) PublishComments(ctx context.Context, cs []content.Comment, postID int64) (commentsAmount int, err error) {
	copyID, ok, err := cm.store.DiscussionCopy(ctx, postID, cm.cfg.PostsChatID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("no discussion copy of post %d", postID)
	}

	commentStates, err := cm.store.CommentsOfPost(ctx, postID, cm.cfg.CommentsChatID)
	if err != nil {
		return 0, err
	}

	toSend, sent, err := CommentsToPublish(cs, commentStates)
	if err != nil {
		return 0, fmt.Errorf("choose comments: %w", err)
	}

	msgs, err := render.PrepareComments(cm.cfg.Root, toSend, cm.cfg.Groups, cm.cfg.Loc)
	if err != nil {
		return 0, fmt.Errorf("render comments: %w", err)
	}

	for i, c := range toSend {
		err = cm.store.StartComment(ctx, c.ID, postID, cm.cfg.CommentsChatID)
		if err != nil {
			return commentsAmount, err
		}

		msg := msgs[i]
		msg.ReplyTo = ReplyTarget(c, sent, copyID)

		replyMsgID, err := cm.sender.Send(ctx, msg)
		if err != nil {
			// Without a clear refusal the comment may be in the chat: it stays
			// in sending, and the next run marks it unknown for a human to check.
			if telegram.Refused(err) {
				markErr := cm.store.MarkCommentFailed(ctx, c.ID, cm.cfg.CommentsChatID, err)
				if markErr != nil {
					err = errors.Join(err, markErr)
				}
			}
			return commentsAmount, fmt.Errorf("send comment %d: %w", c.ID, err)
		}
		err = cm.store.MarkCommentSent(ctx, c.ID, cm.cfg.CommentsChatID, replyMsgID)
		if err != nil {
			return commentsAmount, fmt.Errorf("comment %d is sent as message %d: %w", c.ID, replyMsgID, err)
		}

		sent[c.ID] = replyMsgID
		commentsAmount++

		if i < len(toSend)-1 {
			err = telegram.SleepCtx(ctx, cm.cfg.Pause)
			if err != nil {
				return commentsAmount, fmt.Errorf("sleep between comments: %w", err)
			}
		}
	}
	return commentsAmount, nil
}

// ReplyTarget picks the Telegram message a comment answers: the comment it
// replies to, else the top of its thread, else the post itself.
func ReplyTarget(c content.Comment, sent map[int64]int, postCopy int) int {
	if c.ReplyTo != nil {
		if id, ok := sent[*c.ReplyTo]; ok {
			return id
		}
	}
	if c.Thread != nil {
		if id, ok := sent[*c.Thread]; ok {
			return id
		}
	}
	return postCopy
}

// FinishPost brings a sent post to its end: catches its copy in the discussion
// group if that is not done yet, sends the missing comments and marks the post
// finished. It serves both a fresh post and one left by an interrupted run.
func (cm *Commenter) FinishPost(ctx context.Context, cs []content.Comment, postID int64, postMsgID int) (int, error) {
	discussionCopyID, exists, err := cm.store.DiscussionCopy(ctx, postID, cm.cfg.PostsChatID)
	if err != nil {
		return 0, fmt.Errorf("finish post %d: %w", postID, err)
	}
	if !exists {
		discussionCopyID, err = cm.wait.WaitDiscussionCopy(ctx, postMsgID)
		if err != nil {
			return 0, fmt.Errorf("finish post %d: %w", postID, err)
		}
		err = cm.store.SetDiscussionCopy(ctx, postID, cm.cfg.PostsChatID, discussionCopyID)
		if err != nil {
			return 0, fmt.Errorf("finish post %d: %w", postID, err)
		}
	}

	amount, err := cm.PublishComments(ctx, cs, postID)
	if err != nil {
		return amount, fmt.Errorf("finish post %d: %w", postID, err)
	}
	err = cm.store.SetCommentsFinished(ctx, postID, cm.cfg.PostsChatID)
	if err != nil {
		return amount, fmt.Errorf("finish post %d: %w", postID, err)
	}

	return amount, nil
}
