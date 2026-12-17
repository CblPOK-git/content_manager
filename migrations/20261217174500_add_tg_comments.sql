-- +goose Up
CREATE TABLE tg_comments (
    source_comment_id bigint NOT NULL,       -- VK comment id from the manifest
    source_post_id bigint NOT NULL, -- VK post id from the manifest
    chat_id        bigint NOT NULL, -- tg discussion group id
    status         text NOT NULL CHECK (status IN ('sending', 'sent', 'failed', 'unknown')),
    message_id     bigint, -- tg msg id
    error          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    sent_at        timestamptz,
    PRIMARY KEY (source_comment_id, chat_id),
    CHECK (status <> 'sent' OR message_id IS NOT NULL)

);

ALTER TABLE tg_posts ADD COLUMN discussion_msg_id bigint;
ALTER TABLE tg_posts DROP CONSTRAINT tg_posts_status_check;
ALTER TABLE tg_posts ADD CONSTRAINT tg_posts_status_check
    CHECK (status IN ('sending', 'sent', 'failed', 'unknown'));
UPDATE tg_posts SET status = 'unknown'
WHERE status = 'failed' AND error LIKE 'interrupted while sending%';

-- +goose Down
DROP TABLE tg_comments;
ALTER TABLE tg_posts DROP COLUMN discussion_msg_id;
ALTER TABLE tg_posts DROP CONSTRAINT tg_posts_status_check;
UPDATE tg_posts SET status = 'failed'
WHERE status = 'unknown';
ALTER TABLE tg_posts ADD CONSTRAINT tg_posts_status_check
    CHECK (status IN ('sending', 'sent', 'failed'));
