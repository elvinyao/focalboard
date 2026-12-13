{{if .plugin}}
SELECT 1;
{{else}}
CREATE TABLE IF NOT EXISTS {{.prefix}}board_webhooks (
    board_id VARCHAR(36) NOT NULL,
    id VARCHAR(36) NOT NULL,
    name VARCHAR(100) NOT NULL,
    endpoint TEXT NOT NULL,
    payload_format VARCHAR(16) NOT NULL,
    events VARCHAR(128) NOT NULL,
    signing_secret TEXT NOT NULL,
    enabled BOOLEAN NOT NULL,
    PRIMARY KEY (board_id, id)
);
{{end}}
