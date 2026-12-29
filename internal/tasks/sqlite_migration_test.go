package tasks_test

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

//go:embed schema.sql
var sqliteV1 string

//go:embed schema_subtasks.sql
var sqliteV2Migration string

func seedSQLiteV1(t *testing.T, path string) tasks.State {
	t.Helper()
	execSQL(t, path, sqliteV1+`
		INSERT INTO categories (id, position, name) VALUES ('z', 0, '工作'), ('a', 1, '生活');
		INSERT INTO custom_colors (id, position, name, rgb) VALUES ('custom-color-a', 0, '沙色', 1234567);
		INSERT INTO tasks VALUES
			('weekly', 0, '整理', '仅用于本机测试', 'z', '2026-12-07', '10:30', 'custom-color-a', 'week', 1, 9, '2026-12-31', 1, 15, 'pending'),
			('single', 1, '采购', '', 'a', '', '', 'blue', '', 0, 0, '', 0, 0, 'done');
		INSERT INTO occurrence_status VALUES ('weekly', '2026-12-07', 'active');
		INSERT INTO reminder_receipts VALUES ('weekly', '2026-12-07', 1796639400, 15, 1, 1);
		INSERT INTO settings VALUES (1, 4, 'edit', 'edit', 'toggle-done', 0,
			'https://oapi.dingtalk.com/robot/send?access_token=fixture-only', 'fixture-only', '提醒');
	`)
	var want tasks.State
	if err := json.Unmarshal([]byte(legacyFixture), &want); err != nil {
		t.Fatal(err)
	}
	want.Settings.RightClick = tasks.EditTask
	want.Settings.ScheduleDays = 7
	return want
}

func TestSQLiteUpgradesV1AndRetainsExistingTaskData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	legacy := filepath.Join(dir, tasks.LegacyName)
	writeFixture(t, legacy, "do not reimport")

	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("SQLite upgrade did not preserve existing tasks, recurrence, reminders, settings, categories, and colors")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	assertBytes(t, legacy, "do not reimport")

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 33 {
		t.Fatalf("upgraded database schema version = %d, want 33 (error: %v)", version, err)
	}
}

func TestSQLiteUpgradesV2AndPersistsScheduleDaysWithoutChangingTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+`
		INSERT INTO subtasks (task_id, id, position, title) VALUES ('weekly', 'prepare', 0, '准备材料');
		INSERT INTO subtask_completion (task_id, subtask_id, day) VALUES ('weekly', 'prepare', '2026-12-07');
	`)
	want.Tasks[0].Subtasks = []tasks.Subtask{{
		ID: "prepare", Title: "准备材料", Statuses: map[tasks.Day]tasks.Status{"2026-12-07": tasks.Done},
	}}

	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v2 upgrade did not retain settings, task state or subtask progress with the default of seven days")
	}
	setDays := func(n int) error {
		return store.Update(func(s *tasks.State) error { s.Settings.ScheduleDays = n; return nil })
	}
	if err := setDays(10); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []int{0, 32} {
		if err := setDays(invalid); err == nil {
			t.Fatalf("accepted unsupported day count %d", invalid)
		}
	}
	want.Settings.ScheduleDays = 10
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("changing the day count changed other settings or tasks")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not retain ten days and existing task data")
	}
}

//go:embed schema_schedule.sql
var sqliteV3Migration string

func TestSQLiteUpgradesV3AndPersistsBlankAreaActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+`
		UPDATE settings SET schedule_days = 12;
		INSERT INTO subtasks (task_id, id, position, title) VALUES ('weekly', 'prepare', 0, '准备材料');
		INSERT INTO subtask_completion (task_id, subtask_id, day) VALUES ('weekly', 'prepare', '2026-12-07');
	`)
	want.Settings.ScheduleDays = 12
	want.Tasks[0].Subtasks = []tasks.Subtask{{
		ID: "prepare", Title: "准备材料", Statuses: map[tasks.Day]tasks.Status{"2026-12-07": tasks.Done},
	}}

	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v3 upgrade did not retain existing data with blank-area creation enabled by default")
	}
	for _, actions := range [][2]tasks.Action{
		{tasks.ClearSelection, tasks.NoAction},
		{tasks.BlankNewTask, tasks.ClearSelection},
	} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.BlankClick, s.Settings.BlankDoubleClick = actions[0], actions[1]
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		want.Settings.BlankClick, want.Settings.BlankDoubleClick = actions[0], actions[1]
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("reopening changed other task data or did not retain blank actions %+v", actions)
		}
	}
}

//go:embed schema_blank_double_click.sql
var sqliteV4Migration string

func TestSQLiteUpgradesV4AndPersistsThemeWithoutChangingExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+`
		UPDATE settings SET schedule_days = 12, disable_blank_double_click = 1;
		INSERT INTO subtasks (task_id, id, position, title) VALUES ('weekly', 'prepare', 0, '准备材料');
		INSERT INTO subtask_completion (task_id, subtask_id, day) VALUES ('weekly', 'prepare', '2026-12-07');
	`)
	want.Settings.ScheduleDays = 12
	want.Settings.BlankClick, want.Settings.BlankDoubleClick = tasks.NoAction, tasks.NoAction
	want.Tasks[0].Subtasks = []tasks.Subtask{{
		ID: "prepare", Title: "准备材料", Statuses: map[tasks.Day]tasks.Status{"2026-12-07": tasks.Done},
	}}

	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v4 upgrade did not keep blank-area creation disabled or changed existing data")
	}
	for _, dark := range []bool{true, false} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.DarkMode = dark
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		want.Settings.DarkMode = dark
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("reopening changed other data or did not retain darkMode=%t", dark)
		}
	}
}

//go:embed schema_theme.sql
var sqliteV5Migration string

func TestSQLiteUpgradesV5AndPersistsFixedReminderTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+`
		UPDATE settings SET dark_mode = 1;
	`)
	want.Settings.DarkMode = true
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v5 upgrade changed existing relative reminders, receipts, theme or tasks")
	}
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "固定时间提醒", Start: "2026-12-09", ColorID: tasks.DefaultColorID,
			Repeat:   tasks.Repeat{Unit: tasks.Daily, Every: 1},
			Reminder: tasks.ReminderOptions{Enabled: true, Clock: "16:30"}})
	}); err != nil {
		t.Fatal(err)
	}
	added := store.Snapshot().Tasks[2]
	want.Tasks = append(want.Tasks, added)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening changed existing data or lost the independently scheduled reminder")
	}
}

//go:embed schema_reminder_clock.sql
var sqliteV6Migration string

func TestSQLiteUpgradesV6AndPersistsReminderDelivery(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+sqliteV6Migration)
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v6 upgrade changed existing tasks, reminders, receipts or settings")
	}
	if err := store.Update(func(s *tasks.State) error {
		draft := s.Tasks[0]
		draft.Reminder.Delivery = tasks.ReminderDingTalk
		return s.PutTask(draft)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	want.Tasks[0].Reminder.Delivery = tasks.ReminderDingTalk
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not preserve the selected delivery and existing data")
	}
}

//go:embed schema_reminder_delivery.sql
var sqliteV7Migration string

func TestSQLiteUpgradesV7AndPersistsFontSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+sqliteV6Migration+sqliteV7Migration+`
		UPDATE settings SET dark_mode = 1;
		UPDATE tasks SET reminder_delivery = 'dingtalk' WHERE id = 'weekly';
	`)
	want.Settings.DarkMode = true
	want.Tasks[0].Reminder.Delivery = tasks.ReminderDingTalk
	store := openDB(t, path, "")
	got := store.Snapshot()
	if got.Settings.EffectiveFontSize() != 14 || got.Settings.FontStyle != tasks.FontSystem {
		t.Fatal("existing databases should retain the original font appearance")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("font migration changed existing data")
	}
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.FontSize = 18
		s.Settings.FontStyle = tasks.FontYaHeiBold
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	want.Settings.FontSize = 18
	want.Settings.FontStyle = tasks.FontYaHeiBold
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not preserve the chosen font size and style with existing data")
	}
}

//go:embed schema_font_preferences.sql
var sqliteV8Migration string

func TestSQLiteUpgradesV8AndPersistsDeadlines(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration)
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v9 upgrade changed existing tasks, reminders or settings")
	}
	zone := time.FixedZone("UTC+8", 8*60*60)
	if err := store.Update(func(s *tasks.State) error {
		if err := s.PutTask(tasks.Task{Title: "提交方案", Deadline: "2026-12-12", DeadlineClock: "18:00", ColorID: tasks.DefaultColorID,
			Reminder: tasks.ReminderOptions{Enabled: true, Anchor: tasks.ReminderAnchorDeadline, LeadMinutes: 4320}}); err != nil {
			return err
		}
		item := s.DeadlineAlerts(time.Date(2026, 12, 12, 18, 0, 0, 0, zone))[0]
		return s.RecordReminder(item.Key, true, false, zone)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path, "")
	got := reopened.Snapshot()
	task := got.Tasks[len(got.Tasks)-1]
	if task.Deadline != "2026-12-12" || task.DeadlineClock != "18:00" ||
		task.Reminder.Anchor != tasks.ReminderAnchorDeadline || task.Reminder.LeadMinutes != 4320 {
		t.Fatalf("reopened deadline task = %+v", task)
	}
	if task.DeadlineReceipt == nil || !task.DeadlineReceipt.StrongAck {
		t.Fatal("reopening lost the deadline acknowledgement")
	}
	if due := got.DeadlineAlerts(time.Date(2026, 12, 12, 18, 1, 0, 0, zone)); len(due) != 0 {
		t.Fatal("the acknowledged deadline alert reappeared after reopening")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, receiptTables, taskColumns int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'deadline_receipts'`).Scan(&receiptTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('tasks') WHERE name IN ('deadline', 'deadline_clock', 'reminder_anchor')`).Scan(&taskColumns); err != nil {
		t.Fatal(err)
	}
	if version != 33 || receiptTables != 1 || taskColumns != 3 {
		t.Fatalf("v8 upgrade schema version = %d (want 33), receipt tables = %d, deadline columns = %d", version, receiptTables, taskColumns)
	}
}

//go:embed schema_deadline.sql
var sqliteV9Migration string

//go:embed schema_blank_actions.sql
var sqliteV10Migration string

//go:embed schema_calendar_marks.sql
var sqliteV11Migration string

//go:embed schema_column_widths.sql
var sqliteV12Migration string

//go:embed schema_calendar_holiday_sync.sql
var sqliteV13Migration string

//go:embed schema_calendar_holiday_years.sql
var sqliteV14Migration string

//go:embed schema_checklist_min_columns.sql
var sqliteV15Migration string

//go:embed schema_language.sql
var sqliteV16Migration string

func TestSQLiteUpgradesV16AndRemembersUpdatePreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+sqliteV16Migration+
		`UPDATE settings SET language = 'en';`)
	want.Settings.Language = "en"
	store := openDB(t, path, "")
	if !reflect.DeepEqual(store.Snapshot(), want) {
		t.Fatal("v16 migration must keep existing data and leave automatic checks disabled")
	}
	for _, enabled := range []bool{true, false} {
		if err := store.Update(func(s *tasks.State) error { s.Settings.AutoCheckUpdates = enabled; return nil }); err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		want.Settings.AutoCheckUpdates = enabled
		if !reflect.DeepEqual(store.Snapshot(), want) {
			t.Fatalf("reopening did not retain auto-check = %t with existing data", enabled)
		}
	}
}

func TestSQLiteUpgradesV14AndRemembersMinimumColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+`UPDATE settings SET calendar_holiday_sync = 1;`)
	want.Settings.CalendarHolidaySync = true
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("minimum column migration changed existing data")
	}
	if n := got.Settings.EffectiveChecklistMinColumns(); n != tasks.DefaultChecklistMinColumns {
		t.Fatalf("existing databases should keep the default minimum of %d columns, got %d", tasks.DefaultChecklistMinColumns, n)
	}
	for _, n := range []int{-1, tasks.MaxChecklistMinColumns + 1} {
		if err := store.Update(func(s *tasks.State) error { s.Settings.ChecklistMinColumns = n; return nil }); err == nil {
			t.Fatalf("accepted a minimum column count of %d", n)
		}
	}
	if !reflect.DeepEqual(store.Snapshot(), want) {
		t.Fatal("an invalid minimum column count changed saved settings")
	}
	want.Settings.ChecklistMinColumns = 5
	if err := store.Update(func(s *tasks.State) error { s.Settings.ChecklistMinColumns = 5; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not retain the minimum column count with existing data")
	}
}

//go:embed schema_auto_check_updates.sql
var sqliteV17Migration string

//go:embed schema_accent.sql
var sqliteV18Migration string

//go:embed schema_calendar_wheel.sql
var sqliteV19Migration string

func seedSQLiteV18(t *testing.T, path string) tasks.State {
	t.Helper()
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+sqliteV16Migration+
		sqliteV17Migration+sqliteV18Migration)
	return want
}

func TestSQLiteUpgradesV19WithoutLosingAccentOrOtherData(t *testing.T) {
	for _, tc := range []struct {
		name   string
		accent int
	}{
		{"built-in accent", -1},
		{"legacy zero uses built-in", 0},
		{"saved accent", 0x16805a},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tasks.DatabaseName)
			want := seedSQLiteV18(t, path)
			execSQL(t, path, sqliteV19Migration+`UPDATE settings SET dark_mode = 1, calendar_wheel = 0, accent = `+strconv.Itoa(tc.accent))
			want.Settings.DarkMode, want.Settings.CalendarWheel = true, false
			store := openDB(t, path, "")
			got := store.Snapshot()
			if tc.accent > 0 {
				selected, ok := got.Settings.SelectedTheme()
				wantColors := theme.Colors{Background: 0x101216, Panel: 0x191c23, Text: 0xedf0f6, Accent: 0x16805a}
				if !ok || selected.Name == "" || selected.Colors != wantColors || got.Settings.EffectiveTheme(theme.BuiltInPresets()).Palette().AccentFill != 0x16805a {
					t.Fatalf("migration did not select a theme with the previously visible colors: %+v", selected)
				}
				want.Settings.ThemeID, want.Settings.CustomThemes = selected.ID, []tasks.Theme{selected}
			} else if got.Settings.EffectiveTheme(theme.BuiltInPresets()) != theme.BuiltIn(true) {
				t.Fatal("default accent should keep the built-in dark theme")
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("theme library migration changed existing data")
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if got = openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
				t.Fatal("reopening changed or duplicated the migrated theme")
			}
		})
	}
}

func TestSQLiteUpgradesV18AndRemembersCalendarWheel(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV18(t, path)
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !got.Settings.CalendarWheel {
		t.Fatal("existing databases should keep the calendar wheel enabled")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("wheel migration changed existing data")
	}
	want.Settings.CalendarWheel = false
	if err := store.Update(func(s *tasks.State) error { s.Settings.CalendarWheel = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not retain the disabled calendar wheel with existing data")
	}
}

func TestSQLiteUpgradesV13AndRemembersHolidayYears(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+`UPDATE settings SET calendar_holiday_sync = 1;`)
	want.Settings.CalendarHolidaySync = true
	store := openDB(t, path, "")
	got := store.Snapshot()
	if !reflect.DeepEqual(got, want) {
		t.Fatal("cache range migration changed existing data")
	}
	if got, want := got.Settings.CalendarHolidayYears.Resolve(2029), (tasks.HolidayYears{From: 2029, To: 2030}); got != want {
		t.Fatalf("upgraded settings should follow the current year: got %+v, want %+v", got, want)
	}
	setYears := func(years tasks.HolidayYears) error {
		return store.Update(func(s *tasks.State) error { s.Settings.CalendarHolidayYears = years; return nil })
	}
	if err := setYears(tasks.HolidayYears{From: 2028, To: 2027}); err == nil {
		t.Fatal("accepted a reversed range")
	}
	if !reflect.DeepEqual(store.Snapshot(), want) {
		t.Fatal("invalid range changed saved settings")
	}
	want.Settings.CalendarHolidayYears = tasks.HolidayYears{From: 2020, To: 2028}
	if err := setYears(want.Settings.CalendarHolidayYears); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopened database did not retain the new range with existing data")
	}
}

func TestSQLiteRollsBackSchemaUpgradeOnInvalidV1Data(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV1(t, path)
	execSQL(t, path, `UPDATE tasks SET status = 'invalid' WHERE id = 'single'`)
	if s, err := tasks.Open(path, ""); err == nil {
		s.Close()
		t.Fatal("upgrade accepted invalid existing data")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, added, settingsColumns, taskColumns int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN ('subtasks', 'subtask_completion')`).Scan(&added); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('settings') WHERE name IN ('schedule_days', 'disable_blank_double_click', 'dark_mode', 'font_size', 'font_style')`).Scan(&settingsColumns); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('tasks') WHERE name IN ('reminder_clock', 'reminder_delivery', 'deadline', 'deadline_clock', 'reminder_anchor')`).Scan(&taskColumns); err != nil {
		t.Fatal(err)
	}
	if version != 1 || added != 0 || settingsColumns != 0 || taskColumns != 0 {
		t.Fatalf("failed upgrade left schema at version %d with %d new tables, %d settings columns and %d task columns", version, added, settingsColumns, taskColumns)
	}
}

//go:embed schema_custom_themes.sql
var sqliteV20Migration string

func TestSQLiteUpgradesV20AndPersistsLunarDateFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV18(t, path)
	execSQL(t, path, sqliteV19Migration+sqliteV20Migration+`
		INSERT INTO custom_themes (id, position, name, background, panel, text_color, accent) VALUES
			('night', 1, 'Night', 0x101216, 0x191c23, 0xedf0f6, 0xfada5e),
			('day', 0, 'Day', 0xf1f4f8, 0xffffff, 0x202632, 0x16805a);
		UPDATE settings SET calendar_wheel = 0, theme_id = 'night';
		UPDATE tasks SET deadline = '2026-12-23' WHERE id = 'single';
	`)
	want.Settings.CalendarWheel, want.Settings.ThemeID = false, "night"
	want.Settings.CustomThemes = []tasks.Theme{
		{ID: "day", Name: "Day", Colors: theme.Colors{Background: 0xf1f4f8, Panel: 0xffffff, Text: 0x202632, Accent: 0x16805a}},
		{ID: "night", Name: "Night", Colors: theme.Colors{Background: 0x101216, Panel: 0x191c23, Text: 0xedf0f6, Accent: 0xfada5e}},
	}
	want.Tasks[1].Deadline = "2026-12-23"
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("lunar migration did not preserve settings, themes and tasks with their original dates")
	}
	if err := store.Update(func(s *tasks.State) error {
		s.Tasks[0].LunarStart, s.Tasks[1].LunarDeadline = true, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want.Tasks[0].LunarStart, want.Tasks[1].LunarDeadline = true, true
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not preserve the lunar choices alongside the existing data")
	}
}

func TestSQLiteUpgradesV23AndDefaultsToTheManualTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+sqliteV16Migration+
		sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+`
		UPDATE settings SET dark_mode = 1;
	`)
	want.Settings.DarkMode = true
	store := openDB(t, path, "")
	got := store.Snapshot()
	if got.Settings.EffectiveThemeMode() != tasks.ThemeModeManual {
		t.Fatal("an existing database did not keep choosing its theme manually")
	}
	if got.Settings.SystemLight != (tasks.ThemeChoice{}) || got.Settings.SystemDark != (tasks.ThemeChoice{}) {
		t.Fatalf("the new system theme choices were not empty: %+v", got.Settings)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("the theme mode migration changed existing data")
	}
	// Following Windows saves through the same upgrade and survives reopening.
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.UseThemeMode(tasks.ThemeModeSystem)
		s.Settings.SetSystemTheme(false, tasks.ThemeChoice{Preset: "sage"})
		s.Settings.SetSystemTheme(true, tasks.ThemeChoice{Preset: "graphite"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	want.Settings.UseThemeMode(tasks.ThemeModeSystem)
	want.Settings.SetSystemTheme(false, tasks.ThemeChoice{Preset: "sage"})
	want.Settings.SetSystemTheme(true, tasks.ThemeChoice{Preset: "graphite"})
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopening did not retain the system theme choices")
	}
}

//go:embed schema_lunar_dates.sql
var sqliteV21Migration string

//go:embed schema_theme_colors.sql
var sqliteV22Migration string

//go:embed schema_theme_presets.sql
var sqliteV23Migration string

//go:embed schema_theme_mode.sql
var sqliteV24Migration string

//go:embed schema_reminder_repeats.sql
var sqliteV25Migration string

//go:embed schema_subtask_schedule.sql
var sqliteV31Migration string

func TestSQLiteUpgradesV28AndMigratesSubtaskCompletionToStatuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+`
		INSERT INTO subtasks (task_id, id, position, title) VALUES ('weekly', 'prepare', 0, '准备材料');
		INSERT INTO subtask_completion (task_id, subtask_id, day) VALUES ('weekly', 'prepare', '2026-12-07');
	`)
	want.Tasks[0].Subtasks = []tasks.Subtask{{
		ID: "prepare", Title: "准备材料", Statuses: map[tasks.Day]tasks.Status{"2026-12-07": tasks.Done},
	}}
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("v29 upgrade did not migrate checked subtasks to Done statuses: %+v", got.Tasks[0].Subtasks)
	}
	ref := tasks.Ref{TaskID: "weekly", Day: "2026-12-07"}
	if err := store.Update(func(s *tasks.State) error { return s.SetSubtaskStatus(ref, "prepare", tasks.Active) }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); got.Tasks[0].Subtasks[0].Statuses["2026-12-07"] != tasks.Active {
		t.Fatalf("reopened subtask status = %+v, want active", got.Tasks[0].Subtasks[0].Statuses)
	}
}

//go:embed schema_subtask_timing.sql
var sqliteV32Migration string

func seedSQLiteV32(t *testing.T, path string) tasks.State {
	t.Helper()
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+
		sqliteV26Migration+sqliteV27Migration+sqliteV28Migration+sqliteV29Migration+sqliteV30Migration+
		sqliteV31Migration+sqliteV32Migration+`
		UPDATE settings SET language = 'en', task_sort = 2;
		UPDATE tasks SET start_day = '2026-12-10', deadline = '2026-12-15' WHERE id = 'single';
		INSERT INTO subtasks (task_id, id, position, title, start_day, clock, deadline, deadline_clock)
			VALUES ('single', 'timed', 0, '已有子任务', '2026-12-11', '10:00', '2026-12-14', '18:00');
		INSERT INTO subtask_status (task_id, subtask_id, day, status) VALUES ('single', 'timed', '', 'active');
	`)
	want.Settings.Language, want.Settings.TaskSort = "en", tasks.TaskSortTitle
	want.Tasks[1].Start, want.Tasks[1].Deadline = "2026-12-10", "2026-12-15"
	want.Tasks[1].Subtasks = []tasks.Subtask{{ID: "timed", Title: "已有子任务", Start: "2026-12-11", Clock: "10:00",
		Deadline: "2026-12-14", DeadlineClock: "18:00", Statuses: map[tasks.Day]tasks.Status{"": tasks.Active}}}
	return want
}

func TestSQLiteOpensV33Database(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+
		sqliteV26Migration+sqliteV27Migration+sqliteV28Migration+sqliteV29Migration+sqliteV30Migration+
		sqliteV31Migration+sqliteV32Migration+`
		ALTER TABLE settings ADD COLUMN timeline_adaptive INTEGER NOT NULL DEFAULT 0 CHECK (timeline_adaptive IN (0, 1));
		PRAGMA user_version = 33;
		UPDATE settings SET timeline_adaptive = 1 WHERE id = 1;
	`)

	store, err := tasks.Open(path, "")
	if err != nil {
		t.Fatalf("could not open database upgraded to schema version 33: %v", err)
	}
	if !store.Snapshot().Settings.TimelineAdaptive {
		t.Fatal("opening the database lost its adaptive timeline setting")
	}
	if err := store.Update(func(s *tasks.State) error { s.Settings.ScheduleDays = 14; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = tasks.Open(path, "")
	if err != nil {
		t.Fatalf("could not reopen database upgraded to schema version 33: %v", err)
	}
	defer store.Close()
	if got := store.Snapshot(); !got.Settings.TimelineAdaptive || got.Settings.ScheduleDays != 14 {
		t.Fatal("saving an unrelated setting did not preserve the database contents")
	}
}

func TestSQLiteMigratesV32TimelineAdaptiveDefaultsOffAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV32(t, path)
	store := openDB(t, path, "")
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("v32 upgrade enabled adaptive display or changed existing tasks, subtask schedules, statuses or settings")
	}
	if err := store.Update(func(s *tasks.State) error {
		s.Settings.TimelineAdaptive = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want.Settings.TimelineAdaptive = true
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("restart after v32 upgrade lost adaptive display or changed existing data")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, defaultOff int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('settings')
		WHERE name = 'timeline_adaptive' AND type = 'INTEGER' AND "notnull" = 1 AND dflt_value = '0'`).Scan(&defaultOff); err != nil {
		t.Fatal(err)
	}
	if version != 33 || defaultOff != 1 {
		t.Fatalf("adaptive display schema version = %d, default-off column count = %d; want 33 and 1", version, defaultOff)
	}
	for _, value := range []any{-1, 2, nil} {
		if _, err := db.Exec("UPDATE settings SET timeline_adaptive = ? WHERE id = 1", value); err == nil {
			t.Fatalf("SQLite accepted invalid adaptive-display value %v", value)
		}
	}
}

func TestSQLiteRollsBackTimelineAdaptiveMigrationOnInvalidV32Data(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV32(t, path)
	execSQL(t, path, `UPDATE tasks SET status = 'invalid' WHERE id = 'single'`)
	if store, err := tasks.Open(path, ""); err == nil {
		store.Close()
		t.Fatal("adaptive timeline migration accepted invalid existing task data")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, added int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('settings') WHERE name = 'timeline_adaptive'`).Scan(&added); err != nil {
		t.Fatal(err)
	}
	if version != 32 || added != 0 {
		t.Fatalf("failed migration left schema version %d and %d adaptive-display columns; want 32 and 0", version, added)
	}
}

func TestSQLiteMigratesV31DatabaseToV33WithSubtaskTimingColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+sqliteV15Migration+
		sqliteV16Migration+sqliteV17Migration+sqliteV18Migration+sqliteV19Migration+sqliteV20Migration+
		sqliteV21Migration+sqliteV22Migration+sqliteV23Migration+sqliteV24Migration+sqliteV25Migration+
		sqliteV26Migration+sqliteV27Migration+sqliteV28Migration+sqliteV29Migration+sqliteV30Migration+
		sqliteV31Migration+`
		UPDATE tasks SET start_day = '2026-12-10' WHERE id = 'single';
		INSERT INTO subtasks (task_id, id, position, title, deadline, deadline_clock, reminder)
			VALUES ('single', 'old', 0, '旧子任务', '2026-12-12', '18:00', '{"enabled":true,"clock":"09:00"}');
		INSERT INTO subtask_status (task_id, subtask_id, day, status) VALUES ('single', 'old', '', 'active');
		INSERT INTO subtask_reminder_receipts (task_id, subtask_id, day, due_unix, lead_minutes, acknowledged, pushed)
			VALUES ('single', 'old', '', 1797046800, 0, 1, 1);
	`)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	var beforeVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&beforeVersion); err != nil {
		t.Fatal(err)
	}
	if beforeVersion != 31 {
		t.Fatalf("fixture database version = %d, want 31", beforeVersion)
	}
	// The v31 schema has no subtask start columns yet.
	var oldColumns int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('subtasks') WHERE name IN ('start_day', 'clock')`).Scan(&oldColumns); err != nil {
		t.Fatal(err)
	}
	if oldColumns != 0 {
		t.Fatalf("v31 fixture already has %d timing columns", oldColumns)
	}
	db.Close()

	store := openDB(t, path, "")
	got := store.Snapshot()
	task := got.Tasks[1]
	if task.ID != "single" || len(task.Subtasks) != 1 {
		t.Fatalf("v33 upgrade lost subtasks: %+v", task.Subtasks)
	}
	item := task.Subtasks[0]
	if item.ID != "old" || item.Title != "旧子任务" || item.Deadline != "2026-12-12" || item.DeadlineClock != "18:00" ||
		item.Reminder.Clock != "09:00" || !item.Reminder.Enabled || item.Start != "" || item.Clock != "" {
		t.Fatalf("v33 upgrade changed existing subtask data: %+v", item)
	}
	if item.Statuses[""] != tasks.Active {
		t.Fatalf("v33 upgrade lost subtask status: %+v", item.Statuses)
	}
	if receipt, ok := item.Receipts[""]; !ok || receipt.DueUnix != 1797046800 || !receipt.Acknowledged || !receipt.Pushed {
		t.Fatalf("v33 upgrade lost subtask receipt: %+v", item.Receipts)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, timingColumns, defaultsOK int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('subtasks') WHERE name IN ('start_day', 'clock')`).Scan(&timingColumns); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('subtasks')
		WHERE (name = 'start_day' OR name = 'clock') AND "notnull" = 1 AND dflt_value = ''''''`).Scan(&defaultsOK); err != nil {
		t.Fatal(err)
	}
	if version != 33 || timingColumns != 2 || defaultsOK != 2 {
		t.Fatalf("v31-to-v33 upgrade schema version = %d (want 33), timing columns = %d (want 2), default-empty columns = %d (want 2)", version, timingColumns, defaultsOK)
	}
}
