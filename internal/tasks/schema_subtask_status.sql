CREATE TABLE subtask_status (
    task_id TEXT NOT NULL,
    subtask_id TEXT NOT NULL,
    day TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'active', 'done', 'canceled')),
    PRIMARY KEY (task_id, subtask_id, day),
    FOREIGN KEY (task_id, subtask_id) REFERENCES subtasks(task_id, id) ON DELETE CASCADE
) STRICT;
INSERT INTO subtask_status (task_id, subtask_id, day, status)
    SELECT task_id, subtask_id, day, 'done' FROM subtask_completion;
DROP TABLE subtask_completion;
PRAGMA user_version = 29;
