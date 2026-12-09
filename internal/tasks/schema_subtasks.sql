CREATE TABLE subtasks (
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    position INTEGER NOT NULL,
    title TEXT NOT NULL,
    PRIMARY KEY (task_id, id)
) STRICT;

CREATE TABLE subtask_completion (
    task_id TEXT NOT NULL,
    subtask_id TEXT NOT NULL,
    day TEXT NOT NULL,
    PRIMARY KEY (task_id, subtask_id, day),
    FOREIGN KEY (task_id, subtask_id) REFERENCES subtasks(task_id, id) ON DELETE CASCADE
) STRICT;

PRAGMA user_version = 2;
