ALTER TABLE settings ADD COLUMN calendar_wheel INTEGER NOT NULL DEFAULT 1 CHECK (calendar_wheel IN (0, 1));
PRAGMA user_version = 19;
