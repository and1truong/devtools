-- Schema v1 (docs/plan/02-architecture.md section 3.2).

-- Durable user data: no migration may clear these tables.

CREATE TABLE projects (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    name_key   TEXT    NOT NULL UNIQUE, -- lower(name)
    created_at INTEGER NOT NULL
);

CREATE TABLE project_aliases (
    alias_key  TEXT    NOT NULL PRIMARY KEY, -- lower(alias)
    alias      TEXT    NOT NULL,
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE
);

CREATE TABLE session_meta (
    id         TEXT    NOT NULL PRIMARY KEY,
    name       TEXT    NOT NULL DEFAULT '',
    project_id INTEGER REFERENCES projects (id) ON DELETE SET NULL,
    updated_at INTEGER
);

CREATE TABLE session_tags (
    session_id TEXT NOT NULL,
    tag        TEXT NOT NULL,
    PRIMARY KEY (session_id, tag)
);

CREATE TABLE insights (
    session_id    TEXT    NOT NULL,
    kind          TEXT    NOT NULL,
    content       TEXT    NOT NULL,
    model         TEXT    NOT NULL,
    src_size      INTEGER NOT NULL,
    src_mod       INTEGER NOT NULL, -- ms
    created_at    INTEGER NOT NULL, -- s
    suggest_json  TEXT,
    suggest_state TEXT    NOT NULL DEFAULT 'pending',
    PRIMARY KEY (session_id, kind)
);

CREATE TABLE artifacts (
    id              TEXT    NOT NULL PRIMARY KEY,
    title           TEXT    NOT NULL,
    description     TEXT    NOT NULL DEFAULT '',
    kind            TEXT    NOT NULL,
    entry           TEXT    NOT NULL,
    source          TEXT    NOT NULL DEFAULT '',
    origin_name     TEXT    NOT NULL DEFAULT '',
    size            INTEGER NOT NULL DEFAULT 0,
    files           INTEGER NOT NULL DEFAULT 0,
    md_preview_json TEXT,
    created_at      INTEGER NOT NULL,
    updated_at      INTEGER NOT NULL,
    deleted_at      INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE artifact_tags (
    artifact_id TEXT NOT NULL REFERENCES artifacts (id) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    PRIMARY KEY (artifact_id, tag)
);

-- Cache: rebuildable, a migration may drop it.

CREATE TABLE summary_cache (
    rel_path       TEXT    NOT NULL PRIMARY KEY,
    size           INTEGER NOT NULL,
    mtime_ns       INTEGER NOT NULL,
    parser_version INTEGER NOT NULL,
    json           TEXT    NOT NULL
);
