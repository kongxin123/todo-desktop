ALTER TABLE tasks ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1));
-- task_sort chooses the order of rows inside a checklist column: 0 keeps the
-- original order, 1 is manual, 2 by name and 3 by status. Pinned tasks always
-- come first regardless of this value.
ALTER TABLE settings ADD COLUMN task_sort INTEGER NOT NULL DEFAULT 0
    CHECK (task_sort IN (0, 1, 2, 3));
PRAGMA user_version = 30;
