-- +goose Up
CREATE TABLE buyer_ai_settings (
    cookie_id TEXT NOT NULL,
    buyer_id TEXT NOT NULL,
    ai_override TEXT NOT NULL DEFAULT 'inherit' CHECK (ai_override IN ('inherit', 'enabled', 'disabled')),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (cookie_id, buyer_id),
    FOREIGN KEY (cookie_id) REFERENCES cookies(id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE buyer_ai_settings;
