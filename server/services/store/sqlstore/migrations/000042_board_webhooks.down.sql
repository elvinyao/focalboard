{{if .plugin}}
SELECT 1;
{{else}}
DROP TABLE IF EXISTS {{.prefix}}board_webhooks;
{{end}}
