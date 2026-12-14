ALTER TABLE settings ADD COLUMN theme_mode TEXT NOT NULL DEFAULT '' CHECK (theme_mode IN ('', 'system'));
ALTER TABLE settings ADD COLUMN system_light TEXT NOT NULL DEFAULT '{}'
    CHECK (json_valid(system_light) AND json_type(system_light) = 'object');
ALTER TABLE settings ADD COLUMN system_dark TEXT NOT NULL DEFAULT '{}'
    CHECK (json_valid(system_dark) AND json_type(system_dark) = 'object');

PRAGMA user_version = 24;
