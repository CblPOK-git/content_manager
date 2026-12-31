package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/storage/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Storage keeps in Postgres what is sent and how the posts are labelled.
type Storage struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func New(ctx context.Context, databaseURL string) (*Storage, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pgxpool: %w", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping pgxpool: %w", err)
	}

	return &Storage{pool: pool, q: db.New(pool)}, nil
}

func (s *Storage) Close() {
	s.pool.Close()
}

// Wall keeps what is sent of one VK wall. Another wall may be published to the
// same chat by another program: their rows do not mix.
type Wall struct {
	q             *db.Queries
	sourceGroupID int64
}

// Wall gives access to the rows of the wall, sourceGroupID as in content.Export.
func (s *Storage) Wall(sourceGroupID int64) *Wall {
	return &Wall{q: s.q, sourceGroupID: sourceGroupID}
}

// StartPost takes a post to send, publisher.ErrAlreadyTaken when it has a row.
func (w *Wall) StartPost(ctx context.Context, postID, chatID int64) error {
	err := w.q.StartPost(ctx, db.StartPostParams{
		SourceGroupID: w.sourceGroupID,
		SourcePostID:  postID,
		ChatID:        chatID,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("start post %d in chat %d: %w", postID, chatID, publisher.ErrAlreadyTaken)
		}
		return fmt.Errorf("start post: %w", err)
	}
	return nil
}

// MarkSent stores the ids of all messages of the post: an album has several.
func (w *Wall) MarkSent(ctx context.Context, postID, chatID int64, messageIDs []int) error {
	ids := make([]int64, len(messageIDs))
	for i, id := range messageIDs {
		ids[i] = int64(id)
	}
	n, err := w.q.MessageSent(ctx, db.MessageSentParams{
		SourceGroupID: w.sourceGroupID,
		MessageIds:    ids,
		SourcePostID:  postID,
		ChatID:        chatID,
	})

	if err != nil {
		return fmt.Errorf("mark sent post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark sent post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (w *Wall) MarkFailed(ctx context.Context, postID, chatID int64, reason error) error {
	n, err := w.q.MessageFailed(ctx, db.MessageFailedParams{
		SourceGroupID: w.sourceGroupID,
		Error:         pgtype.Text{String: reason.Error(), Valid: true},
		SourcePostID:  postID,
		ChatID:        chatID,
	})

	if err != nil {
		return fmt.Errorf("mark failed post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark failed post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (w *Wall) TakenPostIDs(ctx context.Context, chatID int64) (map[int64]bool, error) {
	touched, err := w.q.TouchedPostIDs(ctx, db.TouchedPostIDsParams{SourceGroupID: w.sourceGroupID, ChatID: chatID})

	if err != nil {
		return nil, fmt.Errorf("touched post IDs: %w", err)
	}

	res := make(map[int64]bool, len(touched))

	for _, t := range touched {
		res[t] = true
	}

	return res, nil
}

// MarkInterrupted marks the posts left in sending state, by a crash or a kill,
// as unknown: they may be in the channel or not, a human has to check.
func (w *Wall) MarkInterrupted(ctx context.Context, chatID int64) (int64, error) {
	n, err := w.q.InterruptedWhileSending(ctx, db.InterruptedWhileSendingParams{SourceGroupID: w.sourceGroupID, ChatID: chatID})
	if err != nil {
		return 0, fmt.Errorf("mark interrupted sending: %w", err)
	}

	return n, nil
}

// SetDiscussionCopy stores the id of the post's automatic copy in the
// discussion group: comments are replies to it.
func (w *Wall) SetDiscussionCopy(ctx context.Context, postID, chatID int64, messageID int) error {
	n, err := w.q.SetDiscussionCopy(ctx, db.SetDiscussionCopyParams{
		SourceGroupID:   w.sourceGroupID,
		DiscussionMsgID: pgtype.Int8{Int64: int64(messageID), Valid: true},
		SourcePostID:    postID,
		ChatID:          chatID,
	})
	if err != nil {
		return fmt.Errorf("set discussion copy: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("set discussion copy of post %d in chat %d: no sent post", postID, chatID)
	}
	return nil
}

// DiscussionCopy returns the id of the post's copy in the discussion group.
// ok is false when the post is not sent or its copy is not caught yet.
func (w *Wall) DiscussionCopy(ctx context.Context, postID, chatID int64) (messageID int, ok bool, err error) {
	id, err := w.q.DiscussionCopy(ctx, db.DiscussionCopyParams{
		SourceGroupID: w.sourceGroupID,
		SourcePostID:  postID,
		ChatID:        chatID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("discussion copy: %w", err)
	}
	return int(id.Int64), id.Valid, nil
}

// StartComment takes a comment to send: a new one, or one that failed before,
// since a failed comment is surely not in the group.
// publisher.ErrAlreadyTaken when the comment is sent, being sent or unknown.
func (w *Wall) StartComment(ctx context.Context, commentID, postID, chatID int64) error {
	n, err := w.q.StartComment(ctx, db.StartCommentParams{
		SourceGroupID:   w.sourceGroupID,
		SourceCommentID: commentID,
		SourcePostID:    postID,
		ChatID:          chatID,
	})
	if err != nil {
		return fmt.Errorf("start comment: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("start comment %d in chat %d: %w", commentID, chatID, publisher.ErrAlreadyTaken)
	}
	return nil
}

func (w *Wall) MarkCommentSent(ctx context.Context, commentID, chatID int64, messageID int) error {
	n, err := w.q.CommentSent(ctx, db.CommentSentParams{
		SourceGroupID:   w.sourceGroupID,
		MessageID:       pgtype.Int8{Int64: int64(messageID), Valid: true},
		SourceCommentID: commentID,
		ChatID:          chatID,
	})
	if err != nil {
		return fmt.Errorf("mark sent comment: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark sent comment %d in chat %d: no comment in sending state", commentID, chatID)
	}
	return nil
}

func (w *Wall) MarkCommentFailed(ctx context.Context, commentID, chatID int64, reason error) error {
	n, err := w.q.CommentFailed(ctx, db.CommentFailedParams{
		SourceGroupID:   w.sourceGroupID,
		Error:           pgtype.Text{String: reason.Error(), Valid: true},
		SourceCommentID: commentID,
		ChatID:          chatID,
	})
	if err != nil {
		return fmt.Errorf("mark failed comment: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark failed comment %d in chat %d: no comment in sending state", commentID, chatID)
	}
	return nil
}

// MarkCommentsInterrupted is MarkInterrupted for comments.
func (w *Wall) MarkCommentsInterrupted(ctx context.Context, chatID int64) (int64, error) {
	n, err := w.q.CommentsInterrupted(ctx, db.CommentsInterruptedParams{SourceGroupID: w.sourceGroupID, ChatID: chatID})
	if err != nil {
		return 0, fmt.Errorf("mark interrupted comments: %w", err)
	}
	return n, nil
}

// CommentsOfPost returns the state of every comment of the post that has a
// row in the chat, by comment id.
func (w *Wall) CommentsOfPost(ctx context.Context, postID, chatID int64) (map[int64]publisher.CommentState, error) {
	rows, err := w.q.CommentsOfPost(ctx, db.CommentsOfPostParams{
		SourceGroupID: w.sourceGroupID,
		SourcePostID:  postID,
		ChatID:        chatID,
	})
	if err != nil {
		return nil, fmt.Errorf("comments of post: %w", err)
	}

	res := make(map[int64]publisher.CommentState, len(rows))
	for _, r := range rows {
		res[r.SourceCommentID] = publisher.CommentState{Status: r.Status, MessageID: int(r.MessageID.Int64)}
	}
	return res, nil
}

// UnfinishedPost returns the oldest sent post whose comments are not all sent
// yet, and its first message: that is the one the comments hang on.
func (w *Wall) UnfinishedPost(ctx context.Context, chatID int64) (postID int64, firstMessageID int, ok bool, err error) {
	row, err := w.q.UnfinishedPost(ctx, db.UnfinishedPostParams{SourceGroupID: w.sourceGroupID, ChatID: chatID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, false, nil
		}
		return 0, 0, false, fmt.Errorf("unfinished post: %w", err)
	}

	return row.SourcePostID, int(row.FirstMessageID), true, nil
}

func (w *Wall) SetCommentsFinished(ctx context.Context, postID, chatID int64) error {
	n, err := w.q.SetCommentsFinished(ctx, db.SetCommentsFinishedParams{SourceGroupID: w.sourceGroupID, SourcePostID: postID, ChatID: chatID})
	if err != nil {
		return fmt.Errorf("set comments finished: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("set comments finished: no sent post %d in chat %d", postID, chatID)
	}
	return nil
}
