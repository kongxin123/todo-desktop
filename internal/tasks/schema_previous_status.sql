ALTER TABLE tasks ADD COLUMN previous_status TEXT NOT NULL DEFAULT ''
    CHECK (previous_status IN ('', 'pending', 'active', 'canceled'));
ALTER TABLE occurrence_status ADD COLUMN previous_status TEXT NOT NULL DEFAULT ''
    CHECK (previous_status IN ('', 'pending', 'active', 'canceled'));
PRAGMA user_version = 26;
