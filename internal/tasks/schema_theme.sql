ALTER TABLE settings ADD COLUMN dark_mode INTEGER NOT NULL DEFAULT 0 CHECK (dark_mode IN (0, 1));
PRAGMA user_version = 5;
