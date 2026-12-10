ALTER TABLE settings ADD COLUMN blank_click TEXT NOT NULL DEFAULT 'new-task' CHECK (blank_click IN ('new-task', 'clear-selection', 'none'));
ALTER TABLE settings ADD COLUMN blank_double_click TEXT NOT NULL DEFAULT 'new-task' CHECK (blank_double_click IN ('new-task', 'clear-selection', 'none'));
UPDATE settings SET blank_click = 'none', blank_double_click = 'none' WHERE disable_blank_double_click = 1;
PRAGMA user_version = 10;
