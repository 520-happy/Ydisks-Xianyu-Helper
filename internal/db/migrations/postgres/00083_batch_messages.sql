-- +goose Up
CREATE TABLE batch_messages (
    id TEXT PRIMARY KEY,
    cookie_id TEXT NOT NULL REFERENCES cookies(id) ON DELETE CASCADE,
    mode TEXT NOT NULL CHECK (mode IN ('item', 'manual', 'receipt')),
    item_id TEXT NOT NULL DEFAULT '',
    receipt_filter TEXT NOT NULL DEFAULT '' CHECK (receipt_filter IN ('', 'received', 'not_received')),
    message TEXT NOT NULL DEFAULT '',
    delay_seconds INTEGER NOT NULL DEFAULT 5,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'completed_with_failures', 'failed', 'cancelled', 'interrupted')),
    total_count INTEGER NOT NULL DEFAULT 0,
    sent_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    skipped_count INTEGER NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    started_at BIGINT NOT NULL DEFAULT 0,
    finished_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX idx_batch_messages_account ON batch_messages(cookie_id, created_at DESC);

CREATE TABLE batch_message_recipients (
    batch_id TEXT NOT NULL REFERENCES batch_messages(id) ON DELETE CASCADE,
    buyer_id TEXT NOT NULL,
    chat_id TEXT NOT NULL DEFAULT '',
    buyer_name TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'skipped', 'cancelled', 'uncertain')),
    error_message TEXT NOT NULL DEFAULT '',
    sent_at BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    PRIMARY KEY (batch_id, buyer_id)
);
CREATE INDEX idx_batch_message_recipients_batch ON batch_message_recipients(batch_id);

-- +goose Down
DROP TABLE IF EXISTS batch_message_recipients;
DROP TABLE IF EXISTS batch_messages;
