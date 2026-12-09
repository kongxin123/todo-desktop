PRAGMA application_id = 0x54434c44;
PRAGMA user_version = 1;

CREATE TABLE categories (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    name TEXT NOT NULL
) STRICT;

CREATE TABLE custom_colors (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    name TEXT NOT NULL,
    rgb INTEGER NOT NULL CHECK (rgb BETWEEN 0 AND 16777215)
) STRICT;

CREATE TABLE tasks (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    title TEXT NOT NULL,
    notes TEXT NOT NULL,
    category_id TEXT REFERENCES categories(id) DEFERRABLE INITIALLY DEFERRED,
    start_day TEXT NOT NULL,
    clock TEXT NOT NULL,
    color_id TEXT NOT NULL,
    repeat_unit TEXT NOT NULL,
    repeat_every INTEGER NOT NULL,
    repeat_weekdays INTEGER NOT NULL,
    repeat_until TEXT NOT NULL,
    reminder_enabled INTEGER NOT NULL CHECK (reminder_enabled IN (0, 1)),
    reminder_lead INTEGER NOT NULL,
    status TEXT NOT NULL
) STRICT;

CREATE TABLE occurrence_status (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    status TEXT NOT NULL,
    PRIMARY KEY (task_id, day)
) STRICT;

CREATE TABLE reminder_receipts (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    due_unix INTEGER NOT NULL,
    lead_minutes INTEGER NOT NULL,
    acknowledged INTEGER NOT NULL CHECK (acknowledged IN (0, 1)),
    pushed INTEGER NOT NULL CHECK (pushed IN (0, 1)),
    PRIMARY KEY (task_id, day)
) STRICT;

CREATE TABLE settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    revision INTEGER NOT NULL,
    single_click TEXT NOT NULL,
    right_click TEXT NOT NULL,
    double_click TEXT NOT NULL,
    robot_enabled INTEGER NOT NULL CHECK (robot_enabled IN (0, 1)),
    webhook TEXT NOT NULL,
    secret TEXT NOT NULL,
    keyword TEXT NOT NULL
) STRICT;
