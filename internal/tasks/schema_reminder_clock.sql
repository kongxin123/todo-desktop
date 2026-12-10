ALTER TABLE tasks ADD COLUMN reminder_clock TEXT NOT NULL DEFAULT '';
PRAGMA user_version = 6;
