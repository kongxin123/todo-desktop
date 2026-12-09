package tasks

import (
	"database/sql"
	"fmt"
	"reflect"
)

const taskColumns = `id, position, title, notes, category_id, start_day, clock, color_id,
repeat_unit, repeat_every, repeat_weekdays, repeat_until, reminder_enabled, reminder_lead, status`

func readSnapshot(tx *sql.Tx) (State, int64, error) {
	s := DefaultState()
	var revision int64
	cfg := &s.Settings
	err := tx.QueryRow(`SELECT revision, single_click, right_click, double_click, robot_enabled, webhook, secret,
		keyword, schedule_days, disable_blank_double_click FROM settings WHERE id = 1`).Scan(
		&revision, &cfg.SingleClick, &cfg.RightClick, &cfg.DoubleClick, &cfg.Robot.Enabled, &cfg.Robot.Webhook,
		&cfg.Robot.Secret, &cfg.Robot.Keyword, &cfg.ScheduleDays, &cfg.DisableBlankDoubleClick)
	if err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT id, name FROM categories ORDER BY position, id`, func(r *sql.Rows) error {
		var item Category
		err := r.Scan(&item.ID, &item.Name)
		s.Categories = append(s.Categories, item)
		return err
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT id, name, rgb FROM custom_colors ORDER BY position, id`, func(r *sql.Rows) error {
		var item Color
		err := r.Scan(&item.ID, &item.Label, &item.RGB)
		s.CustomColors = append(s.CustomColors, item)
		return err
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT id, title, notes, COALESCE(category_id, ''), start_day, clock, color_id,
		repeat_unit, repeat_every, repeat_weekdays, repeat_until, reminder_enabled, reminder_lead, status
		FROM tasks ORDER BY position, id`, func(r *sql.Rows) error {
		var t Task
		err := r.Scan(&t.ID, &t.Title, &t.Notes, &t.CategoryID, &t.Start, &t.Clock, &t.ColorID, &t.Repeat.Unit,
			&t.Repeat.Every, &t.Repeat.Weekdays, &t.Repeat.Until, &t.Reminder.Enabled, &t.Reminder.LeadMinutes, &t.Status)
		s.Tasks = append(s.Tasks, t)
		return err
	}); err != nil {
		return State{}, 0, err
	}
	byID := make(map[string]*Task, len(s.Tasks))
	for i := range s.Tasks {
		byID[s.Tasks[i].ID] = &s.Tasks[i]
	}
	if err = eachRow(tx, `SELECT task_id, day, status FROM occurrence_status`, func(r *sql.Rows) error {
		var id string
		var day Day
		var status Status
		if err := r.Scan(&id, &day, &status); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return fmt.Errorf("有状态记录缺少对应的任务")
		}
		if t.History == nil {
			t.History = make(map[Day]Status)
		}
		t.History[day] = status
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT task_id, day, due_unix, lead_minutes, acknowledged, pushed FROM reminder_receipts`, func(r *sql.Rows) error {
		var id string
		var day Day
		var x ReminderReceipt
		if err := r.Scan(&id, &day, &x.DueUnix, &x.LeadMinutes, &x.Acknowledged, &x.Pushed); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return fmt.Errorf("有提醒记录缺少对应的任务")
		}
		if t.Receipts == nil {
			t.Receipts = make(map[Day]ReminderReceipt)
		}
		t.Receipts[day] = x
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = readSubtasks(tx, byID); err != nil {
		return State{}, 0, err
	}
	return s, revision, nil
}

func eachRow(tx *sql.Tx, query string, visit func(*sql.Rows) error) error {
	rows, err := tx.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func writeSnapshot(tx *sql.Tx, before, after State, revision int64) error {
	exec := func(query string, args ...any) error {
		_, err := tx.Exec(query, args...)
		return err
	}
	if err := syncOrdered(before.Categories, after.Categories, func(c Category) string { return c.ID },
		func(id string) error { return exec(`DELETE FROM categories WHERE id = ?`, id) },
		func(pos int, _, c Category) error {
			return exec(`INSERT INTO categories (id, position, name) VALUES (?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET position = excluded.position, name = excluded.name`, c.ID, pos, c.Name)
		}); err != nil {
		return err
	}
	if err := syncOrdered(before.CustomColors, after.CustomColors, func(c Color) string { return c.ID },
		func(id string) error { return exec(`DELETE FROM custom_colors WHERE id = ?`, id) },
		func(pos int, _, c Color) error {
			return exec(`INSERT INTO custom_colors (id, position, name, rgb) VALUES (?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET position = excluded.position, name = excluded.name, rgb = excluded.rgb`, c.ID, pos, c.Label, c.RGB)
		}); err != nil {
		return err
	}
	if err := syncOrdered(before.Tasks, after.Tasks, func(t Task) string { return t.ID },
		func(id string) error { return exec(`DELETE FROM tasks WHERE id = ?`, id) },
		func(pos int, old, t Task) error {
			if err := exec(`INSERT INTO tasks (`+taskColumns+`) VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET position = excluded.position, title = excluded.title, notes = excluded.notes,
				category_id = excluded.category_id, start_day = excluded.start_day, clock = excluded.clock, color_id = excluded.color_id,
				repeat_unit = excluded.repeat_unit, repeat_every = excluded.repeat_every, repeat_weekdays = excluded.repeat_weekdays,
				repeat_until = excluded.repeat_until, reminder_enabled = excluded.reminder_enabled, reminder_lead = excluded.reminder_lead,
				status = excluded.status`, t.ID, pos, t.Title, t.Notes, t.CategoryID, t.Start, t.Clock, t.ColorID, t.Repeat.Unit,
				t.Repeat.Every, t.Repeat.Weekdays, t.Repeat.Until, t.Reminder.Enabled, t.Reminder.LeadMinutes, t.Status); err != nil {
				return err
			}
			if err := syncDays(old.History, t.History,
				func(d Day) error { return exec(`DELETE FROM occurrence_status WHERE task_id = ? AND day = ?`, t.ID, d) },
				func(d Day, status Status) error {
					return exec(`INSERT INTO occurrence_status (task_id, day, status) VALUES (?, ?, ?)
						ON CONFLICT(task_id, day) DO UPDATE SET status = excluded.status`, t.ID, d, status)
				}); err != nil {
				return err
			}
			if err := syncDays(old.Receipts, t.Receipts,
				func(d Day) error { return exec(`DELETE FROM reminder_receipts WHERE task_id = ? AND day = ?`, t.ID, d) },
				func(d Day, x ReminderReceipt) error {
					return exec(`INSERT INTO reminder_receipts (task_id, day, due_unix, lead_minutes, acknowledged, pushed) VALUES (?, ?, ?, ?, ?, ?)
						ON CONFLICT(task_id, day) DO UPDATE SET due_unix = excluded.due_unix, lead_minutes = excluded.lead_minutes,
						acknowledged = excluded.acknowledged, pushed = excluded.pushed`, t.ID, d, x.DueUnix, x.LeadMinutes, x.Acknowledged, x.Pushed)
				}); err != nil {
				return err
			}
			return syncSubtasks(exec, t.ID, old.Subtasks, t.Subtasks)
		}); err != nil {
		return err
	}
	cfg := after.Settings
	return exec(`INSERT INTO settings (id, revision, single_click, right_click, double_click, robot_enabled, webhook, secret,
		keyword, schedule_days, disable_blank_double_click) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET revision = excluded.revision, single_click = excluded.single_click,
		right_click = excluded.right_click, double_click = excluded.double_click, robot_enabled = excluded.robot_enabled,
		webhook = excluded.webhook, secret = excluded.secret, keyword = excluded.keyword, schedule_days = excluded.schedule_days,
		disable_blank_double_click = excluded.disable_blank_double_click`,
		revision, cfg.SingleClick, cfg.RightClick, cfg.DoubleClick, cfg.Robot.Enabled, cfg.Robot.Webhook,
		cfg.Robot.Secret, cfg.Robot.Keyword, cfg.ScheduleDays, cfg.DisableBlankDoubleClick)
}

// Persist only changed records, while retaining user-defined order on disk.
func syncOrdered[T any](before, after []T, key func(T) string, remove func(string) error, write func(int, T, T) error) error {
	positions := make(map[string]int, len(before))
	for i, row := range before {
		positions[key(row)] = i
	}
	for i, row := range after {
		id := key(row)
		var old T
		pos, exists := positions[id]
		if exists {
			delete(positions, id)
			old = before[pos]
		}
		if !exists || pos != i || !reflect.DeepEqual(old, row) {
			if err := write(i, old, row); err != nil {
				return err
			}
		}
	}
	for id := range positions {
		if err := remove(id); err != nil {
			return err
		}
	}
	return nil
}

func syncDays[T comparable](before, after map[Day]T, remove func(Day) error, write func(Day, T) error) error {
	for day := range before {
		if _, exists := after[day]; !exists {
			if err := remove(day); err != nil {
				return err
			}
		}
	}
	for day, item := range after {
		if old, exists := before[day]; !exists || old != item {
			if err := write(day, item); err != nil {
				return err
			}
		}
	}
	return nil
}
