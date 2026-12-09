package tasks_test

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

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
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Fatalf("upgraded database schema version = %d, want 4 (error: %v)", version, err)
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

func TestSQLiteUpgradesV3AndPersistsBlankDoubleClickPreference(t *testing.T) {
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
		t.Fatal("v3 upgrade did not retain existing data with blank double-click enabled by default")
	}
	for _, disabled := range []bool{true, false} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.DisableBlankDoubleClick = disabled
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		want.Settings.DisableBlankDoubleClick = disabled
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("reopening changed other task data or did not retain disableBlankDoubleClick=%t", disabled)
		}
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
	var version, added, settingsColumns int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN ('subtasks', 'subtask_completion')`).Scan(&added); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('settings') WHERE name IN ('schedule_days', 'disable_blank_double_click')`).Scan(&settingsColumns); err != nil {
		t.Fatal(err)
	}
	if version != 1 || added != 0 || settingsColumns != 0 {
		t.Fatalf("failed upgrade left schema at version %d with %d new tables and %d new settings columns", version, added, settingsColumns)
	}
}
