ALTER TABLE tasks ADD COLUMN deadline TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN deadline_clock TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN reminder_anchor TEXT NOT NULL DEFAULT '' CHECK (reminder_anchor IN ('', 'deadline'));

CREATE TABLE deadline_receipts (
    task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
    anchor_unix INTEGER NOT NULL,
    reminder_trigger_unix INTEGER NOT NULL DEFAULT 0,
    reminder_acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (reminder_acknowledged IN (0, 1)),
    reminder_pushed INTEGER NOT NULL DEFAULT 0 CHECK (reminder_pushed IN (0, 1)),
    strong_acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (strong_acknowledged IN (0, 1))
) STRICT;

PRAGMA user_version = 9;
