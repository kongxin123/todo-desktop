package tasks_test

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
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
	// The v17 migration gives old rows the explicit "built-in accent" value;
	// the JSON fixture simply has no accent.
	want.Settings.Accent = tasks.DefaultAccent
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
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 19 {
		t.Fatalf("upgraded database schema version = %d, want 19 (error: %v)", version, err)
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
		ID: "prepare", Title: "准备材料", Completed: map[tasks.Day]struct{}{"2026-12-07": {}},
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
		ID: "prepare", Title: "准备材料", Completed: map[tasks.Day]struct{}{"2026-12-07": {}},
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
		ID: "prepare", Title: "准备材料", Completed: map[tasks.Day]struct{}{"2026-12-07": {}},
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
	if version != 19 || receiptTables != 1 || taskColumns != 3 {
		t.Fatalf("v8 upgrade schema version = %d (want 19), receipt tables = %d, deadline columns = %d", version, receiptTables, taskColumns)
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

//go:embed schema_auto_check_updates.sql
var sqliteV17Migration string

//go:embed schema_accent.sql
var sqliteV18Migration string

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

func TestSQLiteUpgradesV16AndPersistsThemeAccent(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration)
	store := openDB(t, path, "") // Applies v15-v17, including the accent column.
	got := store.Snapshot()
	if got.Settings.Accent != tasks.DefaultAccent || got.Settings.EffectiveAccent() != 0 {
		t.Fatalf("existing databases should keep the built-in accent, got %d", got.Settings.Accent)
	}
	// The migration writes the explicit "built-in accent" sentinel; the JSON
	// fixture has no accent at all.
	want.Settings.Accent = tasks.DefaultAccent
	if !reflect.DeepEqual(got, want) {
		t.Fatal("accent migration changed existing data")
	}
	for _, invalid := range []int{tasks.DefaultAccent - 1, 0x1000000} {
		if err := store.Update(func(s *tasks.State) error { s.Settings.Accent = invalid; return nil }); err == nil {
			t.Fatalf("accepted an out-of-range accent %d", invalid)
		}
	}
	if !reflect.DeepEqual(store.Snapshot(), want) {
		t.Fatal("an invalid accent changed saved settings")
	}
	// Black is a real accent, not the "keep the default" sentinel.
	for _, accent := range []int{0, 0x16805a} {
		want.Settings.Accent = accent
		if err := store.Update(func(s *tasks.State) error { s.Settings.Accent = accent; return nil }); err != nil {
			t.Fatal(err)
		}
		if got := store.Snapshot().Settings.EffectiveAccent(); got != uint32(accent) {
			t.Fatalf("accent %d resolved to %d", accent, got)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("reopening did not retain accent %d with existing data", accent)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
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

func TestSQLiteUpgradesV18AndPersistsLunarDateFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	want := seedSQLiteV1(t, path)
	// A v18 database has everything except the lunar flags on tasks.
	execSQL(t, path, sqliteV2Migration+sqliteV3Migration+sqliteV4Migration+sqliteV5Migration+
		sqliteV6Migration+sqliteV7Migration+sqliteV8Migration+sqliteV9Migration+sqliteV10Migration+
		sqliteV11Migration+sqliteV12Migration+sqliteV13Migration+sqliteV14Migration+
		sqliteV15Migration+sqliteV16Migration+sqliteV17Migration+sqliteV18Migration)
	store := openDB(t, path, "") // Applies the v19 lunar flags.
	got := store.Snapshot()
	if len(got.Tasks) != 2 || got.Tasks[0].LunarStart || got.Tasks[0].LunarDeadline {
		t.Fatal("existing tasks should start with the solar date spelling")
	}
	// The fixtures above gained their settings through the same migrations.
	got.Settings = want.Settings
	if !reflect.DeepEqual(got.Tasks, want.Tasks) {
		t.Fatal("the lunar migration changed existing tasks")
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
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got.Tasks, want.Tasks) {
		t.Fatal("reopening did not retain the lunar date flags")
	}
}
