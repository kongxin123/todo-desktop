ALTER TABLE settings ADD COLUMN timeline_adaptive INTEGER NOT NULL DEFAULT 0
    CHECK (timeline_adaptive IN (0, 1));
PRAGMA user_version = 33;
