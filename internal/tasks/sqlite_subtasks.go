package tasks

import (
	"database/sql"

	"todo-desktop/internal/i18n"
)

func readSubtasks(tx *sql.Tx, parents map[string]*Task) error {
	type key struct{ task, item string }
	positions := make(map[key]int)
	if err := eachRow(tx, `SELECT task_id, id, title FROM subtasks ORDER BY task_id, position, id`, func(r *sql.Rows) error {
		var taskID string
		var item Subtask
		if err := r.Scan(&taskID, &item.ID, &item.Title); err != nil {
			return err
		}
		t := parents[taskID]
		if t == nil {
			return i18n.Error("storage.subtaskMissingParent")
		}
		positions[key{taskID, item.ID}] = len(t.Subtasks)
		t.Subtasks = append(t.Subtasks, item)
		return nil
	}); err != nil {
		return err
	}
	return eachRow(tx, `SELECT task_id, subtask_id, day, status FROM subtask_status`, func(r *sql.Rows) error {
		var k key
		var day Day
		var status Status
		if err := r.Scan(&k.task, &k.item, &day, &status); err != nil {
			return err
		}
		i, ok := positions[k]
		if !ok {
			return i18n.Error("storage.completionMissingSubtask")
		}
		parents[k.task].Subtasks[i].setStatus(day, status)
		return nil
	})
}

func syncSubtasks(exec func(string, ...any) error, taskID string, before, after []Subtask) error {
	return syncOrdered(before, after, func(item Subtask) string { return item.ID },
		func(id string) error { return exec(`DELETE FROM subtasks WHERE task_id = ? AND id = ?`, taskID, id) },
		func(pos int, old, item Subtask) error {
			if err := exec(`INSERT INTO subtasks (task_id, id, position, title) VALUES (?, ?, ?, ?)
				ON CONFLICT(task_id, id) DO UPDATE SET position = excluded.position, title = excluded.title`, taskID, item.ID, pos, item.Title); err != nil {
				return err
			}
			return syncDays(old.Statuses, item.Statuses,
				func(day Day) error {
					return exec(`DELETE FROM subtask_status WHERE task_id = ? AND subtask_id = ? AND day = ?`, taskID, item.ID, day)
				},
				func(day Day, status Status) error {
					return exec(`INSERT INTO subtask_status (task_id, subtask_id, day, status) VALUES (?, ?, ?, ?)
						ON CONFLICT(task_id, subtask_id, day) DO UPDATE SET status = excluded.status`, taskID, item.ID, day, status)
				})
		})
}
