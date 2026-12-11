-- Schema v3: what the app makes for itself and keeps, for now the secret from
-- which the hosts of artifacts are made (docs/plan/04-security.md R12).
-- Durable: no migration may clear this table.

CREATE TABLE app_settings (
    name  TEXT NOT NULL PRIMARY KEY,
    value BLOB NOT NULL
);
