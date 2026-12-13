{{if .plugin}}
SELECT 1;
{{else}}
CREATE TABLE IF NOT EXISTS {{.prefix}}external_identities (
    provider VARCHAR(16) NOT NULL,
    identity_hash CHAR(64) NOT NULL,
    user_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (provider, identity_hash),
    UNIQUE (provider, user_id)
);
{{end}}
