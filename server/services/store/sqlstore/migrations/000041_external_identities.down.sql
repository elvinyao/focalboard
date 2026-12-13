{{if .plugin}}
SELECT 1;
{{else}}
DROP TABLE IF EXISTS {{.prefix}}external_identities;
{{end}}
