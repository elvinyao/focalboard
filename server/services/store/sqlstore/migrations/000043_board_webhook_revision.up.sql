{{if .plugin}}
SELECT 1;
{{else}}
{{ addColumnIfNeeded "board_webhooks" "revision" "bigint" "NOT NULL DEFAULT 1" }}
{{end}}
