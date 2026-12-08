-- +goose Up
CREATE TABLE batch_messages (
 account_id TEXT PRIMARY KEY REFERENCES cookies(id) ON DELETE CASCADE,
 user_id BIGINT NOT NULL,
 revision BIGINT NOT NULL,
 document TEXT NOT NULL
);
-- +goose Down
DROP TABLE batch_messages;
