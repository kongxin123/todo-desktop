ALTER TABLE settings ADD COLUMN calendar_holiday_sync INTEGER NOT NULL DEFAULT 0 CHECK (calendar_holiday_sync IN (0, 1));
PRAGMA user_version = 13;
