package tasks_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

// Includes a preset and a custom color, a series with a recorded occurrence,
// and the old settings shape without a right-click choice. No real credentials.
const legacyFixture = `{
  "version":1,
  "categories":[{"id":"z","name":"工作"},{"id":"a","name":"生活"}],
  "customColors":[{"id":"custom-color-a","name":"沙色","rgb":1234567}],
  "tasks":[
    {"id":"weekly","title":"整理","notes":"仅用于本机测试","categoryId":"z",
     "start":"2026-12-07","time":"10:30","color":"custom-color-a","status":"pending",
     "repeat":{"unit":"week","every":1,"weekdays":9,"until":"2026-12-31"},
     "reminder":{"enabled":true,"leadMinutes":15},"occurrenceStatus":{"2026-12-07":"active"},
     "reminderReceipts":{"2026-12-07":{"dueUnix":1796639400,"leadMinutes":15,"acknowledged":true,"pushed":true}}},
    {"id":"single","title":"采购","categoryId":"a","color":"blue","status":"done","repeat":{},"reminder":{}}
  ],
  "settings":{"singleClick":"edit","doubleClick":"toggle-done","dingtalk":{
    "enabled":false,"webhook":"https://oapi.dingtalk.com/robot/send?access_token=fixture-only","secret":"fixture-only","keyword":"提醒"}}
}`

func TestSQLiteMigratesLegacyAndPrefersDatabaseOnRestart(t *testing.T) {
	// These characters exposed path/URI ambiguity in SQLite drivers before.
	dir := filepath.Join(t.TempDir(), "便携数据 #100%")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dir, tasks.LegacyName)
	other := filepath.Join(t.TempDir(), tasks.LegacyName)
	writeFixture(t, legacy, legacyFixture)
	writeFixture(t, other, "not valid JSON; the local legacy file must win")
	path := filepath.Join(dir, tasks.DatabaseName)
	store := openDB(t, path, other)

	var want tasks.State
	if err := json.Unmarshal([]byte(legacyFixture), &want); err != nil {
		t.Fatal(err)
	}
	want.Settings.RightClick = tasks.EditTask
	want.Settings.ScheduleDays = 7
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("legacy import did not preserve tasks, status history, receipts, category order, colors and settings")
	}
	if err := store.Update(func(s *tasks.State) error {
		if err := s.DeleteCategory("z"); err != nil {
			return err
		}
		return s.SetStatus(tasks.Ref{TaskID: "weekly", Day: "2026-12-07"}, tasks.Done)
	}); err != nil {
		t.Fatal(err)
	}
	want.Categories = want.Categories[1:]
	want.Tasks[0].CategoryID = ""
	want.Tasks[0].History["2026-12-07"] = tasks.Done
	want.Tasks[0].PreviousHistory = map[tasks.Day]tasks.Status{"2026-12-07": tasks.Active}
	completedAt := store.Snapshot().Tasks[0].CompletedHistory["2026-12-07"]
	if completedAt <= 0 {
		t.Fatalf("completing an occurrence did not record its completion time: %v", store.Snapshot().Tasks[0].CompletedHistory)
	}
	want.Tasks[0].CompletedHistory = map[tasks.Day]int64{"2026-12-07": completedAt}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	assertBytes(t, legacy, legacyFixture)
	if data, err := os.ReadFile(path); err != nil || !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
		t.Fatalf("not a SQLite database at the requested path: %v", err)
	}
	store = openDB(t, path, other)
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("reopened database lost settings, task/history changes or reimported the old file")
	}
	if err := store.Update(func(s *tasks.State) error { return s.DeleteTask("weekly") }); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	want.Tasks = want.Tasks[1:]
	if got := openDB(t, path, other).Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("deleting a task did not clean up its saved history and receipts")
	}
}

func TestMoveTaskPreservesSeriesAndOccurrenceRecords(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, tasks.LegacyName), legacyFixture)
	path := filepath.Join(dir, tasks.DatabaseName)
	store := openDB(t, path, "")
	ref := tasks.Ref{TaskID: "weekly", Day: "2026-12-07"}
	updateTaskState(t, store, func(s *tasks.State) error {
		row, _ := s.Occurrence(ref, time.Time{})
		row.Task.Subtasks = []tasks.Subtask{{ID: "collect", Title: "收集资料"}}
		if err := s.PutTask(row.Task); err != nil {
			return err
		}
		return s.SetSubtaskDone(ref, "collect", true)
	})
	want := store.Snapshot()
	if err := store.Update(func(s *tasks.State) error { return s.MoveTask(ref.TaskID, "missing") }); err == nil {
		t.Fatal("moving to a nonexistent category should fail")
	}
	if !reflect.DeepEqual(store.Snapshot(), want) {
		t.Fatal("an invalid move changed the task")
	}
	updateTaskState(t, store, func(s *tasks.State) error { return s.MoveTask(ref.TaskID, "a") })
	want.Tasks[0].CategoryID = "a"
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if saved := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(saved, want) {
		t.Fatal("moving a series did not persist exactly the category change")
	}
}

func TestMoveCategoryPersistsOrderWithoutChangingTasks(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, tasks.LegacyName), legacyFixture)
	path := filepath.Join(dir, tasks.DatabaseName)
	store := openDB(t, path, "")
	updateTaskState(t, store, func(s *tasks.State) error { return s.PutCategory("", "空清单") })
	want := store.Snapshot()
	for _, move := range []struct {
		id       string
		position int
	}{{"", 0}, {"missing", 0}, {"z", -1}, {"a", 3}} {
		if err := store.Update(func(s *tasks.State) error { return s.MoveCategory(move.id, move.position) }); err == nil {
			t.Fatalf("invalid category move was accepted: %+v", move)
		}
	}
	if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatal("an invalid move changed the saved state")
	}
	first, second, empty := want.Categories[0], want.Categories[1], want.Categories[2]
	updateTaskState(t, store, func(s *tasks.State) error { return s.MoveCategory(first.ID, 2) })
	updateTaskState(t, store, func(s *tasks.State) error { return s.MoveCategory(empty.ID, 0) })
	want.Categories = []tasks.Category{empty, second, first}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if saved := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(saved, want) {
		t.Fatal("reordering did not persist exactly the new category order")
	}
}

func TestSQLiteOnlyImportsTheProvidedFallback(t *testing.T) {
	old := filepath.Join(t.TempDir(), tasks.LegacyName)
	writeFixture(t, old, legacyFixture)
	path := filepath.Join(t.TempDir(), "data", tasks.DatabaseName)
	if got := openDB(t, path, old).Snapshot(); len(got.Tasks) != 2 {
		t.Fatal("former default storage was not imported")
	}
	isolatedPath := filepath.Join(t.TempDir(), tasks.DatabaseName)
	if got := openDB(t, isolatedPath, "").Snapshot(); !reflect.DeepEqual(got, tasks.DefaultState()) {
		t.Fatal("an unrelated data directory did not open with empty defaults")
	}
	assertBytes(t, old, legacyFixture)
}

func TestSQLiteRejectsInvalidExistingDataWithoutReplacingIt(t *testing.T) {
	t.Run("invalid local JSON", func(t *testing.T) {
		dir := t.TempDir()
		legacy, path := filepath.Join(dir, tasks.LegacyName), filepath.Join(dir, tasks.DatabaseName)
		writeFixture(t, legacy, "{\"version\":1,")
		validFallback := filepath.Join(t.TempDir(), tasks.LegacyName)
		writeFixture(t, validFallback, legacyFixture)
		if s, err := tasks.Open(path, validFallback); err == nil {
			s.Close()
			t.Fatal("invalid local JSON was ignored in favor of another directory")
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a failed import should not initialize a database, got %v", err)
		}
		assertBytes(t, legacy, "{\"version\":1,")
	})
	t.Run("corrupt database", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, tasks.DatabaseName)
		writeFixture(t, path, "not a database")
		writeFixture(t, filepath.Join(dir, tasks.LegacyName), legacyFixture)
		if s, err := tasks.Open(path, ""); err == nil {
			s.Close()
			t.Fatal("invalid existing database was accepted")
		}
		assertBytes(t, path, "not a database")
	})
	t.Run("unrecognized schema", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), tasks.DatabaseName)
		execSQL(t, path, `CREATE TABLE other_project (something TEXT)`)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := tasks.Open(path, ""); err == nil {
			s.Close()
			t.Fatal("unrelated SQLite database was accepted")
		}
		assertBytes(t, path, string(before))
	})
}

func TestSQLiteUpdateDoesNotPublishPartialStateOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, tasks.LegacyName), legacyFixture)
	path := filepath.Join(dir, tasks.DatabaseName)
	store := openDB(t, path, "")
	original := store.Snapshot()
	// Fail a real INSERT after a category was already modified in the same transaction.
	execSQL(t, path, `CREATE TRIGGER simulate_write_failure BEFORE INSERT ON tasks
		WHEN NEW.title = 'rejected' BEGIN SELECT RAISE(ABORT, 'test write failure'); END;`)
	err := store.Update(func(s *tasks.State) error {
		s.Categories[0].Name = "should roll back"
		s.Tasks[0].Title = "rejected"
		return nil
	})
	if err == nil || !reflect.DeepEqual(store.Snapshot(), original) {
		t.Fatalf("failed write published data in memory, error = %v", err)
	}
	if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, original) {
		t.Fatal("failed write left partial data in SQLite")
	}
}

func TestSQLiteRejectsWritesFromStaleSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	first, second := openDB(t, path, ""), openDB(t, path, "")
	if err := second.Update(func(s *tasks.State) error { return s.PutCategory("", "saved") }); err != nil {
		t.Fatal(err)
	}
	if err := first.Update(func(s *tasks.State) error { return s.PutCategory("", "stale") }); err == nil {
		t.Fatal("an older snapshot was allowed to write to a newer database")
	}
	if got := openDB(t, path, "").Snapshot().Categories; len(got) != 1 || got[0].Name != "saved" {
		t.Fatalf("stale write changed another instance's category: %+v", got)
	}
}

func TestTimelineAdaptiveDefaultsOffAndJSONRoundTrips(t *testing.T) {
	if (tasks.Settings{}).TimelineAdaptive || tasks.DefaultState().Settings.TimelineAdaptive {
		t.Fatal("adaptive timeline display must be off by default")
	}
	for _, tc := range []struct {
		name string
		json string
		want bool
	}{
		{"legacy settings", `{}`, false},
		{"disabled", `{"timelineAdaptive":false}`, false},
		{"enabled", `{"timelineAdaptive":true}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var settings tasks.Settings
			if err := json.Unmarshal([]byte(tc.json), &settings); err != nil {
				t.Fatal(err)
			}
			if settings.TimelineAdaptive != tc.want {
				t.Fatalf("decoded timelineAdaptive = %t, want %t", settings.TimelineAdaptive, tc.want)
			}
			encoded, err := json.Marshal(settings)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			var field bool
			if raw, ok := fields["timelineAdaptive"]; !ok {
				t.Fatal("JSON export omitted timelineAdaptive")
			} else if err := json.Unmarshal(raw, &field); err != nil || field != tc.want {
				t.Fatalf("exported timelineAdaptive = %s, want %t (error %v)", raw, tc.want, err)
			}
			var decoded tasks.Settings
			if err := json.Unmarshal(encoded, &decoded); err != nil || !reflect.DeepEqual(decoded, settings) {
				t.Fatalf("settings JSON round trip changed data (error %v)", err)
			}
		})
	}
}

func TestSQLiteTimelineAdaptiveNewDatabaseAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), tasks.DatabaseName)
	store := openDB(t, path, "")
	if store.Snapshot().Settings.TimelineAdaptive {
		t.Fatal("new database enabled adaptive timeline display")
	}
	if err := store.Update(func(s *tasks.State) error {
		return s.PutTask(tasks.Task{Title: "主任务", Start: "2026-12-10", Deadline: "2026-12-15", ColorID: tasks.DefaultColorID,
			Subtasks: []tasks.Subtask{{ID: "child", Title: "子任务", Start: "2026-12-11", Deadline: "2026-12-14"}}})
	}); err != nil {
		t.Fatal(err)
	}
	want := store.Snapshot()
	for _, enabled := range []bool{true, false, true} {
		if err := store.Update(func(s *tasks.State) error {
			s.Settings.TimelineAdaptive = enabled
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		want.Settings.TimelineAdaptive = enabled
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("enabling adaptive display = %t changed other settings or task schedules", enabled)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openDB(t, path, "")
		if got := store.Snapshot(); !reflect.DeepEqual(got, want) {
			t.Fatalf("restart lost adaptive display = %t or changed stored task data", enabled)
		}
	}
}

func TestSQLiteTimelineAdaptiveLegacyJSONImport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		present bool
		enabled bool
	}{
		{"legacy", false, false},
		{"disabled", true, false},
		{"enabled", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fixture map[string]any
			if err := json.Unmarshal([]byte(legacyFixture), &fixture); err != nil {
				t.Fatal(err)
			}
			if tc.present {
				fixture["settings"].(map[string]any)["timelineAdaptive"] = tc.enabled
			}
			data, err := json.Marshal(fixture)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			legacy := filepath.Join(dir, tasks.LegacyName)
			writeFixture(t, legacy, string(data))
			path := filepath.Join(dir, tasks.DatabaseName)
			store := openDB(t, path, "")
			want := store.Snapshot()
			if want.Settings.TimelineAdaptive != tc.enabled || len(want.Tasks) != 2 {
				t.Fatalf("legacy JSON import lost adaptive display or task data: %+v", want)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if got := openDB(t, path, "").Snapshot(); !reflect.DeepEqual(got, want) {
				t.Fatal("restart changed the imported settings or tasks")
			}
			assertBytes(t, legacy, string(data))
		})
	}
}

func openDB(t *testing.T, path, legacy string) *tasks.Store {
	t.Helper()
	s, err := tasks.Open(path, legacy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func writeFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertBytes(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("original file was changed: %s", filepath.Base(path))
	}
}

func execSQL(t *testing.T, path, stmt string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(stmt); err != nil {
		t.Fatal(err)
	}
}
