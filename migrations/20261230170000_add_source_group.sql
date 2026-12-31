-- +goose Up
-- VK post ids repeat from wall to wall, so whose wall it is becomes a part of the
-- key: then posts of several walls may share a channel. Rows made before this
-- get source_group_id 0; set the real one by hand, it is "source_group_id" in manifest.json.
ALTER TABLE tg_posts ADD COLUMN source_group_id bigint NOT NULL DEFAULT 0;
ALTER TABLE tg_posts ALTER COLUMN source_group_id DROP DEFAULT;
ALTER TABLE tg_posts DROP CONSTRAINT tg_posts_pkey;
ALTER TABLE tg_posts ADD PRIMARY KEY (source_group_id, source_post_id, chat_id);

ALTER TABLE tg_comments ADD COLUMN source_group_id bigint NOT NULL DEFAULT 0;
ALTER TABLE tg_comments ALTER COLUMN source_group_id DROP DEFAULT;
ALTER TABLE tg_comments DROP CONSTRAINT tg_comments_pkey;
ALTER TABLE tg_comments ADD PRIMARY KEY (source_group_id, source_comment_id, chat_id);

-- +goose Down
ALTER TABLE tg_comments DROP CONSTRAINT tg_comments_pkey;
ALTER TABLE tg_comments DROP COLUMN source_group_id;
ALTER TABLE tg_comments ADD PRIMARY KEY (source_comment_id, chat_id);
ALTER TABLE tg_posts DROP CONSTRAINT tg_posts_pkey;
ALTER TABLE tg_posts DROP COLUMN source_group_id;
ALTER TABLE tg_posts ADD PRIMARY KEY (source_post_id, chat_id);
