{{if .plugin}}
SELECT 1;
{{else if .sqlite}}
-- The bundled SQLite predates DROP COLUMN.
CREATE TABLE {{.prefix}}board_webhooks_v42 (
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
INSERT INTO {{.prefix}}board_webhooks_v42
    SELECT board_id, id, name, endpoint, payload_format, events, signing_secret, enabled
    FROM {{.prefix}}board_webhooks;
DROP TABLE {{.prefix}}board_webhooks;
ALTER TABLE {{.prefix}}board_webhooks_v42 RENAME TO {{.prefix}}board_webhooks;
{{else}}
{{ dropColumnIfNeeded "board_webhooks" "revision" }}
{{end}}
