ALTER TABLE tasks ADD COLUMN completed_unix INTEGER NOT NULL DEFAULT 0;
ALTER TABLE occurrence_status ADD COLUMN completed_unix INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN completed_cleanup_minutes INTEGER NOT NULL DEFAULT 0;
CREATE TABLE cleaned_occurrences (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    PRIMARY KEY (task_id, day)
) STRICT;
PRAGMA user_version = 27;
