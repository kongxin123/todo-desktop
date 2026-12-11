ALTER TABLE settings ADD COLUMN theme_preset TEXT NOT NULL DEFAULT '';

PRAGMA user_version = 23;
