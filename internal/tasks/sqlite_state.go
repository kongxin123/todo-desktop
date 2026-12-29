package tasks

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"reflect"
	"time"

	"todo-desktop/internal/i18n"
)

const taskColumns = `id, position, title, notes, category_id, start_day, clock, deadline, deadline_clock, color_id,
repeat_unit, repeat_every, repeat_weekdays, repeat_until, reminder_enabled, reminder_anchor, reminder_lead, reminder_clock, reminder_delivery, status,
previous_status, lunar_start, lunar_deadline, overdue_reminder, advance_reminder, completed_unix, pinned`

// reminderOptionsJSON reads and writes the per-task or default reminder
// policy as a JSON object. An empty column means "not configured", which the
// nil pointer preserves so the task follows Settings and Settings follows the
// built-in default.
type reminderOptionsJSON[T any] struct{ value **T }

func (o reminderOptionsJSON[T]) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*o.value = nil
		return nil
	case string:
		return o.decode(v)
	case []byte:
		return o.decode(string(v))
	default:
		return i18n.Error("storage.reminderOptions")
	}
}

func (o reminderOptionsJSON[T]) decode(s string) error {
	if s == "" {
		*o.value = nil
		return nil
	}
	item := new(T)
	if err := json.Unmarshal([]byte(s), item); err != nil {
		return err
	}
	*o.value = item
	return nil
}

func (o reminderOptionsJSON[T]) Value() (driver.Value, error) {
	v := *o.value
	if v == nil {
		return "", nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// themeChoiceJSON reads and writes one ThemeChoice column as a JSON object.
// An empty column reads as the zero choice, which means the built-in classic.
type themeChoiceJSON struct{ choice *ThemeChoice }

func (t themeChoiceJSON) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*t.choice = ThemeChoice{}
		return nil
	case string:
		if v == "" {
			*t.choice = ThemeChoice{}
			return nil
		}
		return json.Unmarshal([]byte(v), t.choice)
	case []byte:
		if len(v) == 0 {
			*t.choice = ThemeChoice{}
			return nil
		}
		return json.Unmarshal(v, t.choice)
	default:
		return i18n.Error("storage.themeChoice")
	}
}

func (t themeChoiceJSON) Value() (driver.Value, error) {
	data, err := json.Marshal(*t.choice)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func readSnapshot(tx *sql.Tx) (State, int64, error) {
	s := DefaultState()
	var revision int64
	var taskSort int
	cfg := &s.Settings
	err := tx.QueryRow(`SELECT revision, single_click, right_click, double_click, wheel_click, wheel_double_click,
		blank_click, blank_double_click,
		robot_enabled, webhook, secret, keyword, schedule_days, dark_mode, font_size, font_style,
		calendar_lunar, calendar_festival, calendar_workday, calendar_holiday_sync, calendar_holiday_from, calendar_holiday_to,
		checklist_min_columns, language, auto_check_updates, calendar_wheel, COALESCE(theme_id, ''), theme_preset,
		theme_mode, system_light, system_dark, overdue_reminder, advance_reminder, completed_cleanup_minutes, task_sort,
		timeline_adaptive FROM settings WHERE id = 1`).Scan(
		&revision, &cfg.SingleClick, &cfg.RightClick, &cfg.DoubleClick, &cfg.WheelClick, &cfg.WheelDoubleClick,
		&cfg.BlankClick, &cfg.BlankDoubleClick,
		&cfg.Robot.Enabled, &cfg.Robot.Webhook, &cfg.Robot.Secret, &cfg.Robot.Keyword, &cfg.ScheduleDays, &cfg.DarkMode,
		&cfg.FontSize, &cfg.FontStyle, &cfg.CalendarLunar, &cfg.CalendarFestival, &cfg.CalendarWorkday, &cfg.CalendarHolidaySync,
		&cfg.CalendarHolidayYears.From, &cfg.CalendarHolidayYears.To, &cfg.ChecklistMinColumns, &cfg.Language,
		&cfg.AutoCheckUpdates, &cfg.CalendarWheel, &cfg.ThemeID, &cfg.ThemePreset, &cfg.ThemeMode,
		&themeChoiceJSON{&cfg.SystemLight}, &themeChoiceJSON{&cfg.SystemDark},
		&reminderOptionsJSON[OverdueOptions]{&cfg.OverdueReminder}, &reminderOptionsJSON[AdvanceOptions]{&cfg.AdvanceReminder},
		&cfg.CompletedCleanupMinutes, &taskSort, &cfg.TimelineAdaptive)
	if err != nil {
		return State{}, 0, err
	}
	cfg.TaskSort = taskSortFromCode(taskSort)
	if err = eachRow(tx, `SELECT id, name, background, panel, text_color, accent, overrides FROM custom_themes ORDER BY position, id`, func(r *sql.Rows) error {
		var item Theme
		var overrides []byte
		if err := r.Scan(&item.ID, &item.Name, &item.Colors.Background, &item.Colors.Panel, &item.Colors.Text, &item.Colors.Accent, &overrides); err != nil {
			return err
		}
		if err := json.Unmarshal(overrides, &item.Colors.Overrides); err != nil {
			return err
		}
		cfg.CustomThemes = append(cfg.CustomThemes, item)
		return nil
	}); err != nil {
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
	if err = eachRow(tx, `SELECT id, title, notes, COALESCE(category_id, ''), start_day, clock, deadline, deadline_clock, color_id,
		repeat_unit, repeat_every, repeat_weekdays, repeat_until, reminder_enabled, reminder_anchor, reminder_lead, reminder_clock, reminder_delivery, status,
		previous_status, lunar_start, lunar_deadline, overdue_reminder, advance_reminder, completed_unix, pinned
		FROM tasks ORDER BY position, id`, func(r *sql.Rows) error {
		var t Task
		err := r.Scan(&t.ID, &t.Title, &t.Notes, &t.CategoryID, &t.Start, &t.Clock, &t.Deadline, &t.DeadlineClock, &t.ColorID, &t.Repeat.Unit,
			&t.Repeat.Every, &t.Repeat.Weekdays, &t.Repeat.Until, &t.Reminder.Enabled, &t.Reminder.Anchor, &t.Reminder.LeadMinutes,
			&t.Reminder.Clock, &t.Reminder.Delivery, &t.Status, &t.PreviousStatus, &t.LunarStart, &t.LunarDeadline,
			&reminderOptionsJSON[OverdueOptions]{&t.OverdueReminder}, &reminderOptionsJSON[AdvanceOptions]{&t.AdvanceReminder},
			&t.CompletedAt, &t.Pinned)
		s.Tasks = append(s.Tasks, t)
		return err
	}); err != nil {
		return State{}, 0, err
	}
	byID := make(map[string]*Task, len(s.Tasks))
	for i := range s.Tasks {
		byID[s.Tasks[i].ID] = &s.Tasks[i]
	}
	if err = eachRow(tx, `SELECT task_id, day, status, previous_status, completed_unix FROM occurrence_status`, func(r *sql.Rows) error {
		var id string
		var day Day
		var status, previous Status
		var completed int64
		if err := r.Scan(&id, &day, &status, &previous, &completed); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return i18n.Error("storage.statusMissingTask")
		}
		if t.History == nil {
			t.History = make(map[Day]Status)
		}
		t.History[day] = status
		if completed != 0 {
			if t.CompletedHistory == nil {
				t.CompletedHistory = make(map[Day]int64)
			}
			t.CompletedHistory[day] = completed
		}
		if previous != "" {
			if t.PreviousHistory == nil {
				t.PreviousHistory = make(map[Day]Status)
			}
			t.PreviousHistory[day] = previous
		}
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT task_id, day FROM cleaned_occurrences`, func(r *sql.Rows) error {
		var id string
		var day Day
		if err := r.Scan(&id, &day); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return i18n.Error("storage.statusMissingTask")
		}
		if t.Cleaned == nil {
			t.Cleaned = make(map[Day]struct{})
		}
		t.Cleaned[day] = struct{}{}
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
			return i18n.Error("storage.reminderMissingTask")
		}
		if t.Receipts == nil {
			t.Receipts = make(map[Day]ReminderReceipt)
		}
		t.Receipts[day] = x
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT task_id, anchor_unix, reminder_trigger_unix, reminder_acknowledged,
		reminder_pushed, strong_acknowledged FROM deadline_receipts`, func(r *sql.Rows) error {
		var id string
		var x DeadlineReceipt
		if err := r.Scan(&id, &x.AnchorUnix, &x.ReminderTriggerUnix, &x.ReminderAck, &x.ReminderPushed, &x.StrongAck); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return i18n.Error("storage.deadlineReminderMissingTask")
		}
		t.DeadlineReceipt = &x
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = readSubtasks(tx, byID); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT task_id, day, lead_minutes, trigger_unix, acknowledged, pushed FROM advance_receipts`, func(r *sql.Rows) error {
		var id string
		var day Day
		var lead int
		var x AdvanceReceipt
		if err := r.Scan(&id, &day, &lead, &x.TriggerUnix, &x.Acknowledged, &x.Pushed); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return i18n.Error("storage.reminderMissingTask")
		}
		if t.AdvanceReceipts == nil {
			t.AdvanceReceipts = make(AdvanceReceipts)
		}
		steps := t.AdvanceReceipts[day]
		if steps == nil {
			steps = make(map[int]*AdvanceReceipt)
			t.AdvanceReceipts[day] = steps
		}
		receipt := x
		steps[lead] = &receipt
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT task_id, slot_unix, acknowledged, pushed, ack_slot FROM overdue_receipts`, func(r *sql.Rows) error {
		var id string
		var slot int64
		var x AdvanceReceipt
		if err := r.Scan(&id, &slot, &x.Acknowledged, &x.Pushed, &x.AckSlot); err != nil {
			return err
		}
		t := byID[id]
		if t == nil {
			return i18n.Error("storage.reminderMissingTask")
		}
		if t.OverdueReceipts == nil {
			t.OverdueReceipts = make(map[int64]AdvanceReceipt)
		}
		t.OverdueReceipts[slot] = x
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT id, kind, task_id, subtask_id, task_title, body, at_unix, day, slot, desktop, pushed, read, pinned
		FROM notifications ORDER BY position, id`, func(r *sql.Rows) error {
		var n Notification
		var at int64
		if err := r.Scan(&n.ID, &n.Kind, &n.TaskID, &n.SubtaskID, &n.TaskTitle, &n.Body, &at, &n.Day, &n.Slot,
			&n.Desktop, &n.Pushed, &n.Read, &n.Pinned); err != nil {
			return err
		}
		n.At = time.Unix(at, 0)
		s.Notifications = append(s.Notifications, n)
		return nil
	}); err != nil {
		return State{}, 0, err
	}
	if err = eachRow(tx, `SELECT category_id, width FROM column_widths`, func(r *sql.Rows) error {
		var id string
		var width int
		if err := r.Scan(&id, &width); err != nil {
			return err
		}
		if s.Settings.ColumnWidths == nil {
			s.Settings.ColumnWidths = make(map[string]int)
		}
		s.Settings.ColumnWidths[id] = width
		return nil
	}); err != nil {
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

func upgradeThemeLibrary(tx *sql.Tx) error {
	var cfg Settings
	var accent int
	if err := tx.QueryRow(`SELECT dark_mode, accent FROM settings WHERE id = 1`).Scan(&cfg.DarkMode, &accent); err != nil {
		return err
	}
	if err := cfg.importThemeAccent(accent); err != nil {
		return err
	}
	if _, err := tx.Exec(schemaCustomThemes); err != nil {
		return err
	}
	if t, ok := cfg.SelectedTheme(); ok {
		// This migration runs before the optional paints column exists.
		_, err := tx.Exec(`INSERT INTO custom_themes (id, position, name, background, panel, text_color, accent)
			VALUES (?, 0, ?, ?, ?, ?, ?)`, t.ID, t.Name, t.Colors.Background, t.Colors.Panel, t.Colors.Text, t.Colors.Accent)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE settings SET theme_id = ? WHERE id = 1`, t.ID)
		return err
	}
	return nil
}

func writeTheme(tx *sql.Tx, position int, t Theme) error {
	overrides, err := json.Marshal(t.Colors.Overrides)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO custom_themes (id, position, name, background, panel, text_color, accent, overrides)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET position = excluded.position,
		name = excluded.name, background = excluded.background, panel = excluded.panel,
		text_color = excluded.text_color, accent = excluded.accent, overrides = excluded.overrides`, t.ID, position, t.Name,
		t.Colors.Background, t.Colors.Panel, t.Colors.Text, t.Colors.Accent, string(overrides))
	return err
}

func writeSnapshot(tx *sql.Tx, before, after State, revision int64) error {
	exec := func(query string, args ...any) error {
		_, err := tx.Exec(query, args...)
		return err
	}
	if err := syncOrdered(before.Settings.CustomThemes, after.Settings.CustomThemes, func(t Theme) string { return t.ID },
		func(id string) error { return exec(`DELETE FROM custom_themes WHERE id = ?`, id) },
		func(pos int, _, t Theme) error { return writeTheme(tx, pos, t) }); err != nil {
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
			if err := exec(`INSERT INTO tasks (`+taskColumns+`) VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET position = excluded.position, title = excluded.title, notes = excluded.notes,
				category_id = excluded.category_id, start_day = excluded.start_day, clock = excluded.clock,
				deadline = excluded.deadline, deadline_clock = excluded.deadline_clock, color_id = excluded.color_id,
				repeat_unit = excluded.repeat_unit, repeat_every = excluded.repeat_every, repeat_weekdays = excluded.repeat_weekdays,
				repeat_until = excluded.repeat_until, reminder_enabled = excluded.reminder_enabled, reminder_anchor = excluded.reminder_anchor,
				reminder_lead = excluded.reminder_lead, reminder_clock = excluded.reminder_clock,
				reminder_delivery = excluded.reminder_delivery, status = excluded.status, previous_status = excluded.previous_status,
				lunar_start = excluded.lunar_start, lunar_deadline = excluded.lunar_deadline,
				overdue_reminder = excluded.overdue_reminder, advance_reminder = excluded.advance_reminder,
				completed_unix = excluded.completed_unix, pinned = excluded.pinned`,
				t.ID, pos, t.Title, t.Notes, t.CategoryID, t.Start, t.Clock, t.Deadline, t.DeadlineClock, t.ColorID, t.Repeat.Unit,
				t.Repeat.Every, t.Repeat.Weekdays, t.Repeat.Until, t.Reminder.Enabled, t.Reminder.Anchor, t.Reminder.LeadMinutes,
				t.Reminder.Clock, t.Reminder.Delivery, t.Status, t.PreviousStatus, t.LunarStart, t.LunarDeadline,
				reminderOptionsJSON[OverdueOptions]{&t.OverdueReminder},
				reminderOptionsJSON[AdvanceOptions]{&t.AdvanceReminder}, t.CompletedAt, t.Pinned); err != nil {
				return err
			}
			for day := range old.History {
				if _, exists := t.History[day]; !exists {
					if err := exec(`DELETE FROM occurrence_status WHERE task_id = ? AND day = ?`, t.ID, day); err != nil {
						return err
					}
				}
			}
			for day, status := range t.History {
				previous, completed := t.previousStatusOn(day), t.CompletedHistory[day]
				if oldStatus, exists := old.History[day]; exists && oldStatus == status && old.previousStatusOn(day) == previous && old.CompletedHistory[day] == completed {
					continue
				}
				if err := exec(`INSERT INTO occurrence_status (task_id, day, status, previous_status, completed_unix) VALUES (?, ?, ?, ?, ?)
					ON CONFLICT(task_id, day) DO UPDATE SET status = excluded.status, previous_status = excluded.previous_status,
					completed_unix = excluded.completed_unix`,
					t.ID, day, status, previous, completed); err != nil {
					return err
				}
			}
			for day := range old.Cleaned {
				if _, exists := t.Cleaned[day]; !exists {
					if err := exec(`DELETE FROM cleaned_occurrences WHERE task_id = ? AND day = ?`, t.ID, day); err != nil {
						return err
					}
				}
			}
			for day := range t.Cleaned {
				if _, exists := old.Cleaned[day]; exists {
					continue
				}
				if err := exec(`INSERT INTO cleaned_occurrences (task_id, day) VALUES (?, ?)
					ON CONFLICT(task_id, day) DO NOTHING`, t.ID, day); err != nil {
					return err
				}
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
			if err := writeDeadlineReceipt(exec, t.ID, old.DeadlineReceipt, t.DeadlineReceipt); err != nil {
				return err
			}
			if err := writeAdvanceReceipts(exec, t.ID, old.AdvanceReceipts, t.AdvanceReceipts); err != nil {
				return err
			}
			if err := writeOverdueReceipts(exec, t.ID, old.OverdueReceipts, t.OverdueReceipts); err != nil {
				return err
			}
			return syncSubtasks(exec, t.ID, old.Subtasks, t.Subtasks)
		}); err != nil {
		return err
	}
	if err := writeNotifications(exec, before.Notifications, after.Notifications); err != nil {
		return err
	}
	if err := syncColumnWidths(exec, before.Settings.ColumnWidths, after.Settings.ColumnWidths); err != nil {
		return err
	}
	cfg := after.Settings
	return exec(`INSERT INTO settings (id, revision, single_click, right_click, double_click, wheel_click, wheel_double_click,
		blank_click, blank_double_click,
		robot_enabled, webhook, secret, keyword, schedule_days, dark_mode, font_size, font_style,
		calendar_lunar, calendar_festival, calendar_workday, calendar_holiday_sync, calendar_holiday_from, calendar_holiday_to,
		checklist_min_columns, language, auto_check_updates, calendar_wheel, theme_id, theme_preset,
		theme_mode, system_light, system_dark, overdue_reminder, advance_reminder, completed_cleanup_minutes, task_sort,
		timeline_adaptive)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET revision = excluded.revision, single_click = excluded.single_click,
		right_click = excluded.right_click, double_click = excluded.double_click,
		wheel_click = excluded.wheel_click, wheel_double_click = excluded.wheel_double_click,
		blank_click = excluded.blank_click,
		blank_double_click = excluded.blank_double_click, robot_enabled = excluded.robot_enabled,
		webhook = excluded.webhook, secret = excluded.secret, keyword = excluded.keyword, schedule_days = excluded.schedule_days,
		dark_mode = excluded.dark_mode, font_size = excluded.font_size, font_style = excluded.font_style,
		calendar_lunar = excluded.calendar_lunar, calendar_festival = excluded.calendar_festival,
		calendar_workday = excluded.calendar_workday, calendar_holiday_sync = excluded.calendar_holiday_sync,
		calendar_holiday_from = excluded.calendar_holiday_from, calendar_holiday_to = excluded.calendar_holiday_to,
		checklist_min_columns = excluded.checklist_min_columns, language = excluded.language,
		auto_check_updates = excluded.auto_check_updates, calendar_wheel = excluded.calendar_wheel,
		theme_id = excluded.theme_id, theme_preset = excluded.theme_preset,
		theme_mode = excluded.theme_mode, system_light = excluded.system_light, system_dark = excluded.system_dark,
		overdue_reminder = excluded.overdue_reminder, advance_reminder = excluded.advance_reminder,
		completed_cleanup_minutes = excluded.completed_cleanup_minutes, task_sort = excluded.task_sort,
		timeline_adaptive = excluded.timeline_adaptive`,
		revision, cfg.SingleClick, cfg.RightClick, cfg.DoubleClick, cfg.WheelClick, cfg.WheelDoubleClick,
		cfg.BlankClick, cfg.BlankDoubleClick, cfg.Robot.Enabled,
		cfg.Robot.Webhook, cfg.Robot.Secret, cfg.Robot.Keyword, cfg.ScheduleDays, cfg.DarkMode, cfg.FontSize, cfg.FontStyle,
		cfg.CalendarLunar, cfg.CalendarFestival, cfg.CalendarWorkday, cfg.CalendarHolidaySync,
		cfg.CalendarHolidayYears.From, cfg.CalendarHolidayYears.To, cfg.ChecklistMinColumns, cfg.Language,
		cfg.AutoCheckUpdates, cfg.CalendarWheel, cfg.ThemeID, cfg.ThemePreset,
		string(cfg.ThemeMode), themeChoiceJSON{&cfg.SystemLight}, themeChoiceJSON{&cfg.SystemDark},
		reminderOptionsJSON[OverdueOptions]{&cfg.OverdueReminder},
		reminderOptionsJSON[AdvanceOptions]{&cfg.AdvanceReminder}, cfg.CompletedCleanupMinutes, cfg.TaskSort.code(),
		cfg.TimelineAdaptive)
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

// syncColumnWidths persists only the widths that changed or disappeared. The
// categories themselves are written separately and must exist first.
func syncColumnWidths(exec func(string, ...any) error, before, after map[string]int) error {
	for id := range before {
		if _, exists := after[id]; !exists {
			if err := exec(`DELETE FROM column_widths WHERE category_id = ?`, id); err != nil {
				return err
			}
		}
	}
	for id, width := range after {
		if old, exists := before[id]; exists && old == width {
			continue
		}
		if err := exec(`INSERT INTO column_widths (category_id, width) VALUES (?, ?)
			ON CONFLICT(category_id) DO UPDATE SET width = excluded.width`, id, width); err != nil {
			return err
		}
	}
	return nil
}

func writeDeadlineReceipt(exec func(string, ...any) error, taskID string, before, after *DeadlineReceipt) error {
	if after == nil {
		if before != nil {
			return exec(`DELETE FROM deadline_receipts WHERE task_id = ?`, taskID)
		}
		return nil
	}
	if before != nil && *before == *after {
		return nil
	}
	return exec(`INSERT INTO deadline_receipts (task_id, anchor_unix, reminder_trigger_unix, reminder_acknowledged,
		reminder_pushed, strong_acknowledged) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(task_id) DO UPDATE SET anchor_unix = excluded.anchor_unix,
		reminder_trigger_unix = excluded.reminder_trigger_unix, reminder_acknowledged = excluded.reminder_acknowledged,
		reminder_pushed = excluded.reminder_pushed, strong_acknowledged = excluded.strong_acknowledged`,
		taskID, after.AnchorUnix, after.ReminderTriggerUnix, after.ReminderAck, after.ReminderPushed, after.StrongAck)
}

// writeAdvanceReceipts persists one task's preparation receipts. Each
// occurrence day holds one row per lead, so a missing row also cleans up a lead
// the user removed from the task.
func writeAdvanceReceipts(exec func(string, ...any) error, taskID string, before, after AdvanceReceipts) error {
	for day, steps := range before {
		for lead := range steps {
			found := false
			if current, ok := after[day]; ok {
				_, found = current[lead]
			}
			if !found {
				if err := exec(`DELETE FROM advance_receipts WHERE task_id = ? AND day = ? AND lead_minutes = ?`, taskID, day, lead); err != nil {
					return err
				}
			}
		}
	}
	for day, steps := range after {
		for lead, x := range steps {
			if x == nil {
				continue
			}
			old, exists := before[day][lead]
			if exists && old != nil && *old == *x {
				continue
			}
			if err := exec(`INSERT INTO advance_receipts (task_id, day, lead_minutes, trigger_unix, acknowledged, pushed)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT(task_id, day, lead_minutes) DO UPDATE SET trigger_unix = excluded.trigger_unix,
				acknowledged = excluded.acknowledged, pushed = excluded.pushed`,
				taskID, day, lead, x.TriggerUnix, x.Acknowledged, x.Pushed); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeOverdueReceipts persists the repeat slots already handled for one task.
func writeOverdueReceipts(exec func(string, ...any) error, taskID string, before, after map[int64]AdvanceReceipt) error {
	for slot := range before {
		if _, exists := after[slot]; !exists {
			if err := exec(`DELETE FROM overdue_receipts WHERE task_id = ? AND slot_unix = ?`, taskID, slot); err != nil {
				return err
			}
		}
	}
	for slot, x := range after {
		if old, exists := before[slot]; exists && old == x {
			continue
		}
		if err := exec(`INSERT INTO overdue_receipts (task_id, slot_unix, acknowledged, pushed, ack_slot)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(task_id, slot_unix) DO UPDATE SET acknowledged = excluded.acknowledged,
			pushed = excluded.pushed, ack_slot = excluded.ack_slot`,
			taskID, slot, x.Acknowledged, x.Pushed, x.AckSlot); err != nil {
			return err
		}
	}
	return nil
}

// writeNotifications persists the bounded history. Entries are appended and
// trimmed rather than replaced wholesale, so clearing only removes the rows the
// user cleared.
func writeNotifications(exec func(string, ...any) error, before, after []Notification) error {
	kept := make(map[string]Notification, len(after))
	for _, n := range after {
		kept[n.ID] = n
	}
	for _, n := range before {
		if _, exists := kept[n.ID]; !exists {
			if err := exec(`DELETE FROM notifications WHERE id = ?`, n.ID); err != nil {
				return err
			}
		}
	}
	for pos, n := range after {
		if old, exists := findNotification(before, n.ID); exists && old == n {
			continue
		}
		if err := exec(`INSERT INTO notifications (id, position, kind, task_id, subtask_id, task_title, body, at_unix, day, slot, desktop, pushed, read, pinned)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET position = excluded.position, kind = excluded.kind,
			task_id = excluded.task_id, subtask_id = excluded.subtask_id, task_title = excluded.task_title, body = excluded.body,
			at_unix = excluded.at_unix, day = excluded.day, slot = excluded.slot,
			desktop = excluded.desktop, pushed = excluded.pushed,
			read = excluded.read, pinned = excluded.pinned`,
			n.ID, pos, n.Kind, n.TaskID, n.SubtaskID, n.TaskTitle, n.Body, n.At.Unix(), n.Day, n.Slot,
			n.Desktop, n.Pushed, n.Read, n.Pinned); err != nil {
			return err
		}
	}
	return nil
}

func findNotification(list []Notification, id string) (Notification, bool) {
	for _, n := range list {
		if n.ID == id {
			return n, true
		}
	}
	return Notification{}, false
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
