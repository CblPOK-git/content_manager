-- +goose Up
ALTER TABLE tg_posts ADD COLUMN comments_finished boolean NOT NULL DEFAULT false;
UPDATE tg_posts SET comments_finished = true WHERE status = 'sent';

-- +goose Down
ALTER TABLE tg_posts DROP COLUMN comments_finished;