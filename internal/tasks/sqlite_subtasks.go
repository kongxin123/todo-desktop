package tasks

import (
	"database/sql"
	"encoding/json"

	"todo-desktop/internal/i18n"
)

func readSubtasks(tx *sql.Tx, parents map[string]*Task) error {
	type key struct{ task, item string }
	positions := make(map[key]int)
	if err := eachRow(tx, `SELECT task_id, id, title, start_day, clock, deadline, deadline_clock, reminder FROM subtasks ORDER BY task_id, position, id`, func(r *sql.Rows) error {
		var taskID string
		var reminder string
		var item Subtask
		if err := r.Scan(&taskID, &item.ID, &item.Title, &item.Start, &item.Clock, &item.Deadline, &item.DeadlineClock, &reminder); err != nil {
			return err
		}
		if reminder != "" {
			if err := json.Unmarshal([]byte(reminder), &item.Reminder); err != nil {
				return err
			}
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
	if err := eachRow(tx, `SELECT task_id, subtask_id, day, due_unix, lead_minutes, acknowledged, pushed
		FROM subtask_reminder_receipts`, func(r *sql.Rows) error {
		var k key
		var day Day
		var receipt ReminderReceipt
		if err := r.Scan(&k.task, &k.item, &day, &receipt.DueUnix, &receipt.LeadMinutes, &receipt.Acknowledged, &receipt.Pushed); err != nil {
			return err
		}
		i, ok := positions[k]
		if !ok {
			return i18n.Error("storage.completionMissingSubtask")
		}
		item := &parents[k.task].Subtasks[i]
		if item.Receipts == nil {
			item.Receipts = make(map[Day]ReminderReceipt)
		}
		item.Receipts[day] = receipt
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
			reminder := ""
			if item.Reminder.Enabled || item.Reminder.Clock != "" || item.Reminder.LeadMinutes != 0 ||
				item.Reminder.Anchor != "" || item.Reminder.Delivery != "" {
				data, err := json.Marshal(item.Reminder)
				if err != nil {
					return err
				}
				reminder = string(data)
			}
			if err := exec(`INSERT INTO subtasks (task_id, id, position, title, start_day, clock, deadline, deadline_clock, reminder) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(task_id, id) DO UPDATE SET position = excluded.position, title = excluded.title,
				start_day = excluded.start_day, clock = excluded.clock, deadline = excluded.deadline,
					deadline_clock = excluded.deadline_clock, reminder = excluded.reminder`,
				taskID, item.ID, pos, item.Title, item.Start, item.Clock, item.Deadline, item.DeadlineClock, reminder); err != nil {
				return err
			}
			if err := syncDays(old.Statuses, item.Statuses,
				func(day Day) error {
					return exec(`DELETE FROM subtask_status WHERE task_id = ? AND subtask_id = ? AND day = ?`, taskID, item.ID, day)
				},
				func(day Day, status Status) error {
					return exec(`INSERT INTO subtask_status (task_id, subtask_id, day, status) VALUES (?, ?, ?, ?)
						ON CONFLICT(task_id, subtask_id, day) DO UPDATE SET status = excluded.status`, taskID, item.ID, day, status)
				}); err != nil {
				return err
			}
			return syncDays(old.Receipts, item.Receipts,
				func(day Day) error {
					return exec(`DELETE FROM subtask_reminder_receipts WHERE task_id = ? AND subtask_id = ? AND day = ?`, taskID, item.ID, day)
				},
				func(day Day, receipt ReminderReceipt) error {
					return exec(`INSERT INTO subtask_reminder_receipts (task_id, subtask_id, day, due_unix, lead_minutes, acknowledged, pushed)
						VALUES (?, ?, ?, ?, ?, ?, ?)
						ON CONFLICT(task_id, subtask_id, day) DO UPDATE SET due_unix = excluded.due_unix, lead_minutes = excluded.lead_minutes,
						acknowledged = excluded.acknowledged, pushed = excluded.pushed`,
						taskID, item.ID, day, receipt.DueUnix, receipt.LeadMinutes, receipt.Acknowledged, receipt.Pushed)
				})
		})
}
