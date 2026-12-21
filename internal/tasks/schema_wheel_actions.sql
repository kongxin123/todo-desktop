ALTER TABLE settings ADD COLUMN wheel_click TEXT NOT NULL DEFAULT 'none'
    CHECK (wheel_click IN ('none', 'view', 'edit', 'finish', 'toggle-done', 'start'));
ALTER TABLE settings ADD COLUMN wheel_double_click TEXT NOT NULL DEFAULT 'none'
    CHECK (wheel_double_click IN ('none', 'view', 'edit', 'finish', 'toggle-done', 'start'));
PRAGMA user_version = 28;
