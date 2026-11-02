-- name: InsertSentMessage :exec
INSERT INTO sent_messages (chat_id, message_id, body) VALUES ($1, $2, $3);
