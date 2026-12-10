-- Zero for both years follows the current and following year.
ALTER TABLE settings ADD COLUMN calendar_holiday_from INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN calendar_holiday_to INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version = 14;
