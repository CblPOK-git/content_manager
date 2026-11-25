-- +goose Up
DROP TABLE sent_messages;

-- +goose Down
CREATE TABLE sent_messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    chat_id bigint NOT NULL,
    message_id bigint NOT NULL,
    body text NOT NULL,
    sent_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (chat_id, message_id)
);
