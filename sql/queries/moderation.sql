-- name: AddLabel :execrows
INSERT INTO post_labels (source_group_id, source_post_id, label)
VALUES ($1, $2, $3)
ON CONFLICT (source_group_id, source_post_id) DO NOTHING;

-- name: ChangeLabel :execrows
UPDATE post_labels
SET label = sqlc.arg(new_label), decided_at = now()
WHERE source_group_id = sqlc.arg(source_group_id) AND source_post_id = sqlc.arg(source_post_id) AND label = sqlc.arg(old_label);

-- name: PostLabel :one
SELECT label, decided_at FROM post_labels WHERE source_group_id = $1 AND source_post_id = $2;
