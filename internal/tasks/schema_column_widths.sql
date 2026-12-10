CREATE TABLE column_widths (
    category_id TEXT NOT NULL,
    width INTEGER NOT NULL CHECK (width BETWEEN 120 AND 720),
    PRIMARY KEY (category_id)
) STRICT;
PRAGMA user_version = 12;
