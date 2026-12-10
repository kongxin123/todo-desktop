ALTER TABLE settings ADD COLUMN auto_check_updates INTEGER NOT NULL DEFAULT 0 CHECK (auto_check_updates IN (0, 1));
PRAGMA user_version = 17;
