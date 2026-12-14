package tasks

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"reflect"

	"todo-desktop/internal/i18n"
)

const taskColumns = `id, position, title, notes, category_id, start_day, clock, deadline, deadline_clock, color_id,
repeat_unit, repeat_every, repeat_weekdays, repeat_until, reminder_enabled, reminder_anchor, reminder_lead, reminder_clock, reminder_delivery, status,
lunar_start, lunar_deadline`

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
	cfg := &s.Settings
	err := tx.QueryRow(`SELECT revision, single_click, right_click, double_click, blank_click, blank_double_click,
		robot_enabled, webhook, secret, keyword, schedule_days, dark_mode, font_size, font_style,
		calendar_lunar, calendar_festival, calendar_workday, calendar_holiday_sync, calendar_holiday_from, calendar_holiday_to,
		checklist_min_columns, language, auto_check_updates, calendar_wheel, COALESCE(theme_id, ''), theme_preset,
		theme_mode, system_light, system_dark
		FROM settings WHERE id = 1`).Scan(
		&revision, &cfg.SingleClick, &cfg.RightClick, &cfg.DoubleClick, &cfg.BlankClick, &cfg.BlankDoubleClick,
		&cfg.Robot.Enabled, &cfg.Robot.Webhook, &cfg.Robot.Secret, &cfg.Robot.Keyword, &cfg.ScheduleDays, &cfg.DarkMode,
		&cfg.FontSize, &cfg.FontStyle, &cfg.CalendarLunar, &cfg.CalendarFestival, &cfg.CalendarWorkday, &cfg.CalendarHolidaySync,
		&cfg.CalendarHolidayYears.From, &cfg.CalendarHolidayYears.To, &cfg.ChecklistMinColumns, &cfg.Language,
		&cfg.AutoCheckUpdates, &cfg.CalendarWheel, &cfg.ThemeID, &cfg.ThemePreset, &cfg.ThemeMode,
		&themeChoiceJSON{&cfg.SystemLight}, &themeChoiceJSON{&cfg.SystemDark})
	if err != nil {
		return State{}, 0, err
	}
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
		lunar_start, lunar_deadline
		FROM tasks ORDER BY position, id`, func(r *sql.Rows) error {
		var t Task
		err := r.Scan(&t.ID, &t.Title, &t.Notes, &t.CategoryID, &t.Start, &t.Clock, &t.Deadline, &t.DeadlineClock, &t.ColorID, &t.Repeat.Unit,
			&t.Repeat.Every, &t.Repeat.Weekdays, &t.Repeat.Until, &t.Reminder.Enabled, &t.Reminder.Anchor, &t.Reminder.LeadMinutes,
			&t.Reminder.Clock, &t.Reminder.Delivery, &t.Status, &t.LunarStart, &t.LunarDeadline)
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
			return i18n.Error("storage.statusMissingTask")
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
			if err := exec(`INSERT INTO tasks (`+taskColumns+`) VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET position = excluded.position, title = excluded.title, notes = excluded.notes,
				category_id = excluded.category_id, start_day = excluded.start_day, clock = excluded.clock,
				deadline = excluded.deadline, deadline_clock = excluded.deadline_clock, color_id = excluded.color_id,
				repeat_unit = excluded.repeat_unit, repeat_every = excluded.repeat_every, repeat_weekdays = excluded.repeat_weekdays,
				repeat_until = excluded.repeat_until, reminder_enabled = excluded.reminder_enabled, reminder_anchor = excluded.reminder_anchor,
				reminder_lead = excluded.reminder_lead, reminder_clock = excluded.reminder_clock,
				reminder_delivery = excluded.reminder_delivery, status = excluded.status,
				lunar_start = excluded.lunar_start, lunar_deadline = excluded.lunar_deadline`,
				t.ID, pos, t.Title, t.Notes, t.CategoryID, t.Start, t.Clock, t.Deadline, t.DeadlineClock, t.ColorID, t.Repeat.Unit,
				t.Repeat.Every, t.Repeat.Weekdays, t.Repeat.Until, t.Reminder.Enabled, t.Reminder.Anchor, t.Reminder.LeadMinutes,
				t.Reminder.Clock, t.Reminder.Delivery, t.Status, t.LunarStart, t.LunarDeadline); err != nil {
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
			if err := writeDeadlineReceipt(exec, t.ID, old.DeadlineReceipt, t.DeadlineReceipt); err != nil {
				return err
			}
			return syncSubtasks(exec, t.ID, old.Subtasks, t.Subtasks)
		}); err != nil {
		return err
	}
	if err := syncColumnWidths(exec, before.Settings.ColumnWidths, after.Settings.ColumnWidths); err != nil {
		return err
	}
	cfg := after.Settings
	return exec(`INSERT INTO settings (id, revision, single_click, right_click, double_click, blank_click, blank_double_click,
		robot_enabled, webhook, secret, keyword, schedule_days, dark_mode, font_size, font_style,
		calendar_lunar, calendar_festival, calendar_workday, calendar_holiday_sync, calendar_holiday_from, calendar_holiday_to,
		checklist_min_columns, language, auto_check_updates, calendar_wheel, theme_id, theme_preset,
		theme_mode, system_light, system_dark)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET revision = excluded.revision, single_click = excluded.single_click,
		right_click = excluded.right_click, double_click = excluded.double_click, blank_click = excluded.blank_click,
		blank_double_click = excluded.blank_double_click, robot_enabled = excluded.robot_enabled,
		webhook = excluded.webhook, secret = excluded.secret, keyword = excluded.keyword, schedule_days = excluded.schedule_days,
		dark_mode = excluded.dark_mode, font_size = excluded.font_size, font_style = excluded.font_style,
		calendar_lunar = excluded.calendar_lunar, calendar_festival = excluded.calendar_festival,
		calendar_workday = excluded.calendar_workday, calendar_holiday_sync = excluded.calendar_holiday_sync,
		calendar_holiday_from = excluded.calendar_holiday_from, calendar_holiday_to = excluded.calendar_holiday_to,
		checklist_min_columns = excluded.checklist_min_columns, language = excluded.language,
		auto_check_updates = excluded.auto_check_updates, calendar_wheel = excluded.calendar_wheel,
		theme_id = excluded.theme_id, theme_preset = excluded.theme_preset,
		theme_mode = excluded.theme_mode, system_light = excluded.system_light, system_dark = excluded.system_dark`,
		revision, cfg.SingleClick, cfg.RightClick, cfg.DoubleClick, cfg.BlankClick, cfg.BlankDoubleClick, cfg.Robot.Enabled,
		cfg.Robot.Webhook, cfg.Robot.Secret, cfg.Robot.Keyword, cfg.ScheduleDays, cfg.DarkMode, cfg.FontSize, cfg.FontStyle,
		cfg.CalendarLunar, cfg.CalendarFestival, cfg.CalendarWorkday, cfg.CalendarHolidaySync,
		cfg.CalendarHolidayYears.From, cfg.CalendarHolidayYears.To, cfg.ChecklistMinColumns, cfg.Language,
		cfg.AutoCheckUpdates, cfg.CalendarWheel, cfg.ThemeID, cfg.ThemePreset,
		string(cfg.ThemeMode), themeChoiceJSON{&cfg.SystemLight}, themeChoiceJSON{&cfg.SystemDark})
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
