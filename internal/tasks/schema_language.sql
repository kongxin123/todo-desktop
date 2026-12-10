ALTER TABLE settings ADD COLUMN language TEXT NOT NULL DEFAULT '';
PRAGMA user_version = 16;
