-- +goose Up
CREATE TABLE batch_messages (
    id VARCHAR(64) PRIMARY KEY,
    cookie_id VARCHAR(255) NOT NULL,
    mode VARCHAR(16) NOT NULL,
    item_id VARCHAR(255) NOT NULL DEFAULT '',
    receipt_filter VARCHAR(16) NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    delay_seconds INT NOT NULL DEFAULT 5,
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    total_count INT NOT NULL DEFAULT 0,
    sent_count INT NOT NULL DEFAULT 0,
    failed_count INT NOT NULL DEFAULT 0,
    skipped_count INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    started_at BIGINT NOT NULL DEFAULT 0,
    finished_at BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT chk_batch_messages_mode CHECK (mode IN ('item', 'manual', 'receipt')),
    CONSTRAINT chk_batch_messages_receipt CHECK (receipt_filter IN ('', 'received', 'not_received')),
    CONSTRAINT chk_batch_messages_status CHECK (status IN ('pending', 'running', 'completed', 'completed_with_failures', 'failed', 'cancelled', 'interrupted')),
    CONSTRAINT fk_batch_messages_cookie FOREIGN KEY (cookie_id) REFERENCES cookies(id) ON DELETE CASCADE,
    INDEX idx_batch_messages_account (cookie_id, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE batch_message_recipients (
    batch_id VARCHAR(64) NOT NULL,
    buyer_id VARCHAR(255) NOT NULL,
    chat_id VARCHAR(255) NOT NULL DEFAULT '',
    buyer_name VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL DEFAULT 'pending',
    error_message TEXT NOT NULL DEFAULT '',
    sent_at BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    PRIMARY KEY (batch_id, buyer_id),
    CONSTRAINT chk_batch_message_recipients_status CHECK (status IN ('pending', 'sent', 'failed', 'skipped', 'cancelled', 'uncertain')),
    CONSTRAINT fk_batch_message_recipients_batch FOREIGN KEY (batch_id) REFERENCES batch_messages(id) ON DELETE CASCADE,
    INDEX idx_batch_message_recipients_batch (batch_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE IF EXISTS batch_message_recipients;
DROP TABLE IF EXISTS batch_messages;
