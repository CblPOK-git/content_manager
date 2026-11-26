-- name: StartPost :exec
INSERT INTO tg_posts (source_post_id, chat_id, status) VALUES ($1, $2, 'sending');

-- name: MessageSent :execrows
UPDATE tg_posts
SET status = 'sent', message_id = sqlc.arg(message_id), sent_at = now()
WHERE source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: MessageFailed :execrows
UPDATE tg_posts
SET status = 'failed', error = sqlc.arg(error)
WHERE source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: InterruptedWhileSending :execrows
UPDATE tg_posts
SET status = 'failed', error = 'interrupted while sending; check the channel by hand'
WHERE chat_id = sqlc.arg(chat_id) AND status = 'sending';


-- name: TouchedPostIDs :many
SELECT source_post_id FROM tg_posts WHERE chat_id = sqlc.arg(chat_id);

