ALTER TABLE subtasks ADD COLUMN deadline TEXT NOT NULL DEFAULT '';
ALTER TABLE subtasks ADD COLUMN deadline_clock TEXT NOT NULL DEFAULT '';
ALTER TABLE subtasks ADD COLUMN reminder TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN subtask_id TEXT NOT NULL DEFAULT '';

CREATE TABLE subtask_reminder_receipts (
    task_id TEXT NOT NULL,
    subtask_id TEXT NOT NULL,
    day TEXT NOT NULL,
    due_unix INTEGER NOT NULL,
    lead_minutes INTEGER NOT NULL,
    acknowledged INTEGER NOT NULL DEFAULT 0 CHECK (acknowledged IN (0, 1)),
    pushed INTEGER NOT NULL DEFAULT 0 CHECK (pushed IN (0, 1)),
    PRIMARY KEY (task_id, subtask_id, day),
    FOREIGN KEY (task_id, subtask_id) REFERENCES subtasks(task_id, id) ON DELETE CASCADE
) STRICT;

PRAGMA user_version = 31;
