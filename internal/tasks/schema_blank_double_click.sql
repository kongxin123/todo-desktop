ALTER TABLE settings ADD COLUMN disable_blank_double_click INTEGER NOT NULL DEFAULT 0 CHECK (disable_blank_double_click IN (0, 1));
PRAGMA user_version = 4;
