ALTER TABLE settings ADD COLUMN schedule_days INTEGER NOT NULL DEFAULT 7 CHECK (schedule_days BETWEEN 1 AND 31);
PRAGMA user_version = 3;
