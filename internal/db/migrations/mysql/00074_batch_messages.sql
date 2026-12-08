-- +goose Up
CREATE TABLE batch_messages (
 account_id VARCHAR(255) NOT NULL PRIMARY KEY,
 user_id BIGINT NOT NULL,
 revision BIGINT NOT NULL,
 document LONGTEXT NOT NULL,
 CONSTRAINT fk_batch_messages_account FOREIGN KEY (account_id) REFERENCES cookies(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- +goose Down
DROP TABLE batch_messages;
