ALTER TABLE settings ADD COLUMN calendar_lunar INTEGER NOT NULL DEFAULT 1 CHECK (calendar_lunar IN (0, 1));
ALTER TABLE settings ADD COLUMN calendar_festival INTEGER NOT NULL DEFAULT 0 CHECK (calendar_festival IN (0, 1));
ALTER TABLE settings ADD COLUMN calendar_workday INTEGER NOT NULL DEFAULT 1 CHECK (calendar_workday IN (0, 1));
PRAGMA user_version = 11;
