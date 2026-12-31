-- +goose Up
-- An album is several messages, and all of them are needed to copy it. Albums
-- sent before this keep only the id of their first message.
ALTER TABLE tg_posts ADD COLUMN message_ids bigint[] NOT NULL DEFAULT '{}';
UPDATE tg_posts SET message_ids = ARRAY[message_id] WHERE message_id IS NOT NULL;
ALTER TABLE tg_posts DROP COLUMN message_id; -- its CHECK goes with it
ALTER TABLE tg_posts ADD CHECK (status <> 'sent' OR cardinality(message_ids) > 0);

-- +goose Down
ALTER TABLE tg_posts ADD COLUMN message_id bigint;
UPDATE tg_posts SET message_id = message_ids[1];
ALTER TABLE tg_posts DROP COLUMN message_ids;
ALTER TABLE tg_posts ADD CHECK (status <> 'sent' OR message_id IS NOT NULL);
