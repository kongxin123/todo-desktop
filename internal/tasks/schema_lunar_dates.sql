ALTER TABLE tasks ADD COLUMN lunar_start INTEGER NOT NULL DEFAULT 0 CHECK (lunar_start IN (0, 1));
ALTER TABLE tasks ADD COLUMN lunar_deadline INTEGER NOT NULL DEFAULT 0 CHECK (lunar_deadline IN (0, 1));
PRAGMA user_version = 19;
