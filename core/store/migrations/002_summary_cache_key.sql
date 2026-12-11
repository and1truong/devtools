-- Schema v2: the key of the summary cache also covers the sub-agent files and
-- the price table (docs/plan/03-gap-decisions.md G4). The cache is rebuildable,
-- so it is dropped rather than converted.

DROP TABLE summary_cache;

CREATE TABLE summary_cache (
    rel_path      TEXT    NOT NULL PRIMARY KEY,
    size          INTEGER NOT NULL,
    mtime_ns      INTEGER NOT NULL,
    sub_fp        TEXT    NOT NULL,
    cache_version TEXT    NOT NULL,
    json          TEXT    NOT NULL
);
