-- +goose Up
CREATE TABLE buyer_ai_settings (
    cookie_id VARCHAR(255) NOT NULL,
    buyer_id VARCHAR(255) NOT NULL,
    ai_override VARCHAR(16) NOT NULL DEFAULT 'inherit',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (cookie_id, buyer_id),
    CONSTRAINT chk_buyer_ai_settings_override CHECK (ai_override IN ('inherit', 'enabled', 'disabled')),
    CONSTRAINT fk_buyer_ai_settings_cookie FOREIGN KEY (cookie_id) REFERENCES cookies(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE buyer_ai_settings;
