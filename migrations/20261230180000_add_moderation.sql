-- +goose Up
-- A post without a row is not labelled yet. Labels are listed in a config file,
-- so there is no CHECK on them.
CREATE TABLE post_labels (
    source_group_id bigint NOT NULL, -- VK source group of the post
    source_post_id  bigint NOT NULL, -- VK post id from the manifest
    label           text NOT NULL,   -- key of the label
    decided_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source_group_id, source_post_id)
);

-- +goose Down
DROP TABLE post_labels;
