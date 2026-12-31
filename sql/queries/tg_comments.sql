-- name: StartComment :execrows
INSERT INTO tg_comments (source_group_id, source_comment_id, source_post_id, chat_id, status)
VALUES (sqlc.arg(source_group_id), sqlc.arg(source_comment_id), sqlc.arg(source_post_id), sqlc.arg(chat_id), 'sending')
ON CONFLICT (source_group_id, source_comment_id, chat_id) DO UPDATE
SET status = 'sending', error = NULL
WHERE tg_comments.status = 'failed';

-- name: CommentSent :execrows
UPDATE tg_comments
SET status = 'sent', message_id = sqlc.arg(message_id), sent_at = now()
WHERE source_group_id = sqlc.arg(source_group_id) AND source_comment_id = sqlc.arg(source_comment_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: CommentFailed :execrows
UPDATE tg_comments
SET status = 'failed', error = sqlc.arg(error)
WHERE source_group_id = sqlc.arg(source_group_id) AND source_comment_id = sqlc.arg(source_comment_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: CommentsInterrupted :execrows
UPDATE tg_comments
SET status = 'unknown', error = 'interrupted while sending; check the channel by hand'
WHERE source_group_id = sqlc.arg(source_group_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: CommentsOfPost :many
SELECT source_comment_id, status, message_id FROM tg_comments WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id);
