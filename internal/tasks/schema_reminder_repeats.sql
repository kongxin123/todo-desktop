ALTER TABLE settings ADD COLUMN overdue_reminder TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN advance_reminder TEXT NOT NULL DEFAULT '';

ALTER TABLE tasks ADD COLUMN overdue_reminder TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN advance_reminder TEXT NOT NULL DEFAULT '';

CREATE TABLE advance_receipts (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    lead_minutes INTEGER NOT NULL,
    trigger_unix INTEGER NOT NULL,
    acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (acknowledged IN (0, 1)),
    pushed INTEGER NOT NULL DEFAULT 0 CHECK (pushed IN (0, 1)),
    PRIMARY KEY (task_id, day, lead_minutes)
) STRICT;

CREATE TABLE overdue_receipts (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    slot_unix INTEGER NOT NULL,
    acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (acknowledged IN (0, 1)),
    pushed INTEGER NOT NULL DEFAULT 0 CHECK (pushed IN (0, 1)),
    ack_slot INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, slot_unix)
) STRICT;

CREATE TABLE notifications (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    kind TEXT NOT NULL,
    task_id TEXT NOT NULL,
    task_title TEXT NOT NULL,
    body TEXT NOT NULL,
    at_unix INTEGER NOT NULL,
    day TEXT NOT NULL DEFAULT '',
    slot INTEGER NOT NULL DEFAULT 0,
    desktop INTEGER NOT NULL DEFAULT 0 CHECK (desktop IN (0, 1)),
    pushed INTEGER NOT NULL DEFAULT 0 CHECK (pushed IN (0, 1)),
    read INTEGER NOT NULL DEFAULT 0 CHECK (read IN (0, 1)),
    pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1))
) STRICT;

PRAGMA user_version = 25;
