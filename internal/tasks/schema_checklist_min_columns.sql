ALTER TABLE settings ADD COLUMN checklist_min_columns INTEGER NOT NULL DEFAULT 0
    CHECK (checklist_min_columns = 0 OR checklist_min_columns BETWEEN 1 AND 6);
PRAGMA user_version = 15;
