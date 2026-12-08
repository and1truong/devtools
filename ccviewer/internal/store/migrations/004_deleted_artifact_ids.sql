-- Schema v4: the ids of the artifacts deleted for good, which are never given
-- again. The host of an artifact is made of its id, and the webview keeps what
-- was stored under that host (docs/plan/04-security.md R12).
-- Durable: no migration may clear this table.

CREATE TABLE deleted_artifact_ids (
    id TEXT NOT NULL PRIMARY KEY
);

-- Part of the statement that removes the record, so neither happens alone.
-- A migration that rebuilds artifacts must make the trigger again.
CREATE TRIGGER artifacts_keep_deleted_id AFTER DELETE ON artifacts
BEGIN
    INSERT OR IGNORE INTO deleted_artifact_ids (id) VALUES (OLD.id);
END;
