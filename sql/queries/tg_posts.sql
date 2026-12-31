-- name: StartPost :exec
INSERT INTO tg_posts (source_group_id, source_post_id, chat_id, status) VALUES ($1, $2, $3, 'sending');

-- name: MessageSent :execrows
UPDATE tg_posts
SET status = 'sent', message_ids = sqlc.arg(message_ids), sent_at = now()
WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: MessageFailed :execrows
UPDATE tg_posts
SET status = 'failed', error = sqlc.arg(error)
WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';

-- name: InterruptedWhileSending :execrows
UPDATE tg_posts
SET status = 'unknown', error = 'interrupted while sending; check the channel by hand'
WHERE source_group_id = sqlc.arg(source_group_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sending';


-- name: TouchedPostIDs :many
SELECT source_post_id FROM tg_posts WHERE source_group_id = sqlc.arg(source_group_id) AND chat_id = sqlc.arg(chat_id);

-- name: SetDiscussionCopy :execrows
UPDATE tg_posts
SET discussion_msg_id = sqlc.arg(discussion_msg_id) WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sent';

-- name: DiscussionCopy :one
SELECT discussion_msg_id FROM tg_posts WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id);

-- name: SetCommentsFinished :execrows
UPDATE tg_posts
SET comments_finished = true WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sent';

-- name: UnfinishedPost :one
SELECT source_post_id, message_ids[1]::bigint AS first_message_id FROM tg_posts
WHERE source_group_id = sqlc.arg(source_group_id) AND chat_id = sqlc.arg(chat_id) AND status = 'sent' AND NOT comments_finished
ORDER BY sent_at
LIMIT 1;