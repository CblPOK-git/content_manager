package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/cblpok-git/content_manager/internal/storage/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Statuses of posts and comments, the same as in the CHECK of the tables.
const (
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"  // Telegram refused it: surely not in the chat
	StatusUnknown = "unknown" // interrupted: in the chat or not, a human checks
)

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

// ErrAlreadyTaken means the post or comment already has a row in this chat:
// it is sent, being sent, or it may be in the chat already.
var ErrAlreadyTaken = errors.New("already taken")

func (s *Storage) StartPost(ctx context.Context, postID, chatID int64) error {
	err := s.q.StartPost(ctx, db.StartPostParams{
		SourcePostID: postID,
		ChatID:       chatID,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("start post %d in chat %d: %w", postID, chatID, ErrAlreadyTaken)
		}
		return fmt.Errorf("start post: %w", err)
	}
	return nil
}

func (s *Storage) MarkSent(ctx context.Context, postID, chatID int64, messageID int) error {
	n, err := s.q.MessageSent(ctx, db.MessageSentParams{
		MessageID:    pgtype.Int8{Int64: int64(messageID), Valid: true},
		SourcePostID: postID,
		ChatID:       chatID,
	})

	if err != nil {
		return fmt.Errorf("mark sent post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark sent post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (s *Storage) MarkFailed(ctx context.Context, postID, chatID int64, reason error) error {
	n, err := s.q.MessageFailed(ctx, db.MessageFailedParams{
		Error:        pgtype.Text{String: reason.Error(), Valid: true},
		SourcePostID: postID,
		ChatID:       chatID,
	})

	if err != nil {
		return fmt.Errorf("mark failed post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark failed post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (s *Storage) TakenPostIDs(ctx context.Context, chatID int64) (map[int64]bool, error) {
	touched, err := s.q.TouchedPostIDs(ctx, chatID)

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
func (s *Storage) MarkInterrupted(ctx context.Context, chatID int64) (int64, error) {
	n, err := s.q.InterruptedWhileSending(ctx, chatID)
	if err != nil {
		return 0, fmt.Errorf("mark interrupted sending: %w", err)
	}

	return n, nil
}

// SetDiscussionCopy stores the id of the post's automatic copy in the
// discussion group: comments are replies to it.
func (s *Storage) SetDiscussionCopy(ctx context.Context, postID, chatID int64, messageID int) error {
	n, err := s.q.SetDiscussionCopy(ctx, db.SetDiscussionCopyParams{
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
func (s *Storage) DiscussionCopy(ctx context.Context, postID, chatID int64) (messageID int, ok bool, err error) {
	id, err := s.q.DiscussionCopy(ctx, db.DiscussionCopyParams{
		SourcePostID: postID,
		ChatID:       chatID,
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
// since a failed comment is surely not in the group. ErrAlreadyTaken when the
// comment is sent, being sent or unknown.
func (s *Storage) StartComment(ctx context.Context, commentID, postID, chatID int64) error {
	n, err := s.q.StartComment(ctx, db.StartCommentParams{
		SourceCommentID: commentID,
		SourcePostID:    postID,
		ChatID:          chatID,
	})
	if err != nil {
		return fmt.Errorf("start comment: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("start comment %d in chat %d: %w", commentID, chatID, ErrAlreadyTaken)
	}
	return nil
}

func (s *Storage) MarkCommentSent(ctx context.Context, commentID, chatID int64, messageID int) error {
	n, err := s.q.CommentSent(ctx, db.CommentSentParams{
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

func (s *Storage) MarkCommentFailed(ctx context.Context, commentID, chatID int64, reason error) error {
	n, err := s.q.CommentFailed(ctx, db.CommentFailedParams{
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
func (s *Storage) MarkCommentsInterrupted(ctx context.Context, chatID int64) (int64, error) {
	n, err := s.q.CommentsInterrupted(ctx, chatID)
	if err != nil {
		return 0, fmt.Errorf("mark interrupted comments: %w", err)
	}
	return n, nil
}

// CommentState is what became of a comment in a chat. MessageID is set only
// for a sent one.
type CommentState struct {
	Status    string
	MessageID int
}

// CommentsOfPost returns the state of every comment of the post that has a
// row in the chat, by comment id.
func (s *Storage) CommentsOfPost(ctx context.Context, postID, chatID int64) (map[int64]CommentState, error) {
	rows, err := s.q.CommentsOfPost(ctx, db.CommentsOfPostParams{
		SourcePostID: postID,
		ChatID:       chatID,
	})
	if err != nil {
		return nil, fmt.Errorf("comments of post: %w", err)
	}

	res := make(map[int64]CommentState, len(rows))
	for _, r := range rows {
		res[r.SourceCommentID] = CommentState{Status: r.Status, MessageID: int(r.MessageID.Int64)}
	}
	return res, nil
}

func (s *Storage) UnfinishedPost(ctx context.Context, chatID int64) (postID int64, messageID int, ok bool, err error) {
	row, err := s.q.UnfinishedPost(ctx, chatID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, false, nil
		}
		return 0, 0, false, fmt.Errorf("unfinished post: %w", err)
	}

	return row.SourcePostID, int(row.MessageID.Int64), true, nil
}

func (s *Storage) SetCommentsFinished(ctx context.Context, postID, chatID int64) error {
	n, err := s.q.SetCommentsFinished(ctx, db.SetCommentsFinishedParams{SourcePostID: postID, ChatID: chatID})
	if err != nil {
		return fmt.Errorf("set comments finished: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("set comments finished: no sent post %d in chat %d", postID, chatID)
	}
	return nil
}
