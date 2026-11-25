-- +goose Up
CREATE TABLE tg_posts (
    source_post_id bigint NOT NULL,       -- VK post id from the manifest
    chat_id        bigint NOT NULL,
    status         text NOT NULL CHECK (status IN ('sending', 'sent', 'failed')),
    message_id     bigint,
    error          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    sent_at        timestamptz,
    PRIMARY KEY (source_post_id, chat_id),
    CHECK (status <> 'sent' OR message_id IS NOT NULL)

);

-- +goose Down
DROP TABLE tg_posts;
