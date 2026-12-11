ALTER TABLE custom_themes ADD COLUMN overrides TEXT NOT NULL DEFAULT '{}'
    CHECK (json_valid(overrides) AND json_type(overrides) = 'object');
PRAGMA user_version = 22;
