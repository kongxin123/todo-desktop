package tasks

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"todo-desktop/internal/i18n"
)

const (
	DatabaseName  = "tasks.sqlite3"
	LegacyName    = "data.json"
	applicationID = 0x54434c44
	schemaVersion = 33
)

//go:embed schema_timeline_adaptive.sql
var schemaTimelineAdaptive string

//go:embed schema_task_sort.sql
var schemaTaskSort string

//go:embed schema_cleanup.sql
var schemaCleanup string

//go:embed schema_wheel_actions.sql
var schemaWheelActions string

//go:embed schema_subtask_status.sql
var schemaSubtaskStatus string

//go:embed schema_subtask_schedule.sql
var schemaSubtaskSchedule string

//go:embed schema_subtask_timing.sql
var schemaSubtaskTiming string

//go:embed schema_previous_status.sql
var schemaPreviousStatus string

//go:embed schema_theme_mode.sql
var schemaThemeMode string

//go:embed schema_theme_presets.sql
var schemaThemePresets string

//go:embed schema_theme_colors.sql
var schemaThemeColors string

//go:embed schema_lunar_dates.sql
var schemaLunarDates string

//go:embed schema_custom_themes.sql
var schemaCustomThemes string

//go:embed schema_calendar_wheel.sql
var schemaCalendarWheel string

//go:embed schema_accent.sql
var schemaAccent string

//go:embed schema_auto_check_updates.sql
var schemaAutoCheckUpdates string

//go:embed schema_language.sql
var schemaLanguage string

//go:embed schema_checklist_min_columns.sql
var schemaChecklistMinColumns string

//go:embed schema_calendar_holiday_years.sql
var schemaCalendarHolidayYears string

//go:embed schema_calendar_holiday_sync.sql
var schemaCalendarHolidaySync string

//go:embed schema.sql
var schemaV1 string

//go:embed schema_subtasks.sql
var schemaSubtasks string

//go:embed schema_schedule.sql
var schemaSchedule string

//go:embed schema_blank_double_click.sql
var schemaBlankDoubleClick string

//go:embed schema_theme.sql
var schemaTheme string

//go:embed schema_reminder_clock.sql
var schemaReminderClock string

//go:embed schema_reminder_delivery.sql
var schemaReminderDelivery string

//go:embed schema_font_preferences.sql
var schemaFontPreferences string

//go:embed schema_deadline.sql
var schemaDeadline string

//go:embed schema_blank_actions.sql
var schemaBlankActions string

//go:embed schema_calendar_marks.sql
var schemaCalendarMarks string

//go:embed schema_column_widths.sql
var schemaColumnWidths string

//go:embed schema_reminder_repeats.sql
var schemaReminderRepeats string

// Store is owned by the desktop UI thread. The in-memory snapshot is published
// only after the SQLite transaction commits.
type Store struct {
	db       *sql.DB
	state    State
	revision int64
}

// Open initializes an empty database from the old JSON next to it, or from
// fallbackJSON (the former default location). It never changes a JSON file.
func Open(path, fallbackJSON string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	store, err := openSQLite(abs, fallbackJSON)
	if err != nil {
		return nil, i18n.Wrap("storage.open", err)
	}
	return store, nil
}

func openSQLite(path, fallbackJSON string) (*Store, error) {
	initial := func() (State, error) {
		return importJSON(filepath.Join(filepath.Dir(path), LegacyName), fallbackJSON)
	}
	var seed *State
	if info, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || err == nil && info.Size() == 0 {
		// Read and validate first, so a bad legacy file does not even create a
		// new database. Recheck the schema inside the transaction below.
		state, err := initial()
		if err != nil {
			return nil, err
		}
		seed = &state
	} else if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	// Use an escaped file URI so spaces, non-ASCII and '#' in a portable
	// program path are interpreted as part of the filename, not URI syntax.
	name := filepath.ToSlash(path)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	query := url.Values{"_pragma": {"busy_timeout(1500)", "foreign_keys(ON)", "trusted_schema(OFF)"}, "_txlock": {"immediate"}}
	dsn := (&url.URL{Scheme: "file", Path: name, RawQuery: query.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s, err := openSnapshot(db, seed, initial)
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func openSnapshot(db *sql.DB, seed *State, initial func() (State, error)) (*Store, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id, version int
	if err = tx.QueryRow("PRAGMA application_id").Scan(&id); err != nil {
		return nil, err
	}
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	s := &Store{db: db}
	switch {
	case id == applicationID && version >= 1 && version <= schemaVersion:
		// Schema changes commit only after the upgraded snapshot validates.
		if version < 2 {
			if _, err = tx.Exec(schemaSubtasks); err != nil {
				return nil, i18n.Wrap("storage.migrate.subtasks", err)
			}
		}
		if version < 3 {
			if _, err = tx.Exec(schemaSchedule); err != nil {
				return nil, i18n.Wrap("storage.migrate.schedule", err)
			}
		}
		if version < 4 {
			if _, err = tx.Exec(schemaBlankDoubleClick); err != nil {
				return nil, i18n.Wrap("storage.migrate.listMouse", err)
			}
		}
		if version < 5 {
			if _, err = tx.Exec(schemaTheme); err != nil {
				return nil, i18n.Wrap("storage.migrate.appearance", err)
			}
		}
		if version < 6 {
			if _, err = tx.Exec(schemaReminderClock); err != nil {
				return nil, i18n.Wrap("storage.migrate.reminderTime", err)
			}
		}
		if version < 7 {
			if _, err = tx.Exec(schemaReminderDelivery); err != nil {
				return nil, i18n.Wrap("storage.migrate.reminderDelivery", err)
			}
		}
		if version < 8 {
			if _, err = tx.Exec(schemaFontPreferences); err != nil {
				return nil, i18n.Wrap("storage.migrate.font", err)
			}
		}
		if version < 9 {
			if _, err = tx.Exec(schemaDeadline); err != nil {
				return nil, i18n.Wrap("storage.migrate.deadline", err)
			}
		}
		if version < 10 {
			if _, err = tx.Exec(schemaBlankActions); err != nil {
				return nil, i18n.Wrap("storage.migrate.blankMouse", err)
			}
		}
		if version < 11 {
			if _, err = tx.Exec(schemaCalendarMarks); err != nil {
				return nil, i18n.Wrap("storage.migrate.calendar", err)
			}
		}
		if version < 12 {
			if _, err = tx.Exec(schemaColumnWidths); err != nil {
				return nil, i18n.Wrap("storage.migrate.columnWidth", err)
			}
		}
		if version < 13 {
			if _, err = tx.Exec(schemaCalendarHolidaySync); err != nil {
				return nil, i18n.Wrap("storage.migrate.holidaySync", err)
			}
		}
		if version < 14 {
			if _, err = tx.Exec(schemaCalendarHolidayYears); err != nil {
				return nil, i18n.Wrap("storage.migrate.holidayYears", err)
			}
		}
		if version < 15 {
			if _, err = tx.Exec(schemaChecklistMinColumns); err != nil {
				return nil, i18n.Wrap("storage.migrate.checklistMinColumns", err)
			}
		}
		if version < 16 {
			if _, err = tx.Exec(schemaLanguage); err != nil {
				return nil, i18n.Wrap("storage.migrate.language", err)
			}
		}
		if version < 17 {
			if _, err = tx.Exec(schemaAutoCheckUpdates); err != nil {
				return nil, i18n.Wrap("storage.migrate.updateCheck", err)
			}
		}
		if version < 18 {
			if _, err = tx.Exec(schemaAccent); err != nil {
				return nil, i18n.Wrap("storage.migrate.accent", err)
			}
		}
		if version < 19 {
			if _, err = tx.Exec(schemaCalendarWheel); err != nil {
				return nil, i18n.Wrap("storage.migrate.calendarWheel", err)
			}
		}
		if version < 20 {
			if err = upgradeThemeLibrary(tx); err != nil {
				return nil, i18n.Wrap("storage.migrate.themes", err)
			}
		}
		if version < 21 {
			if _, err = tx.Exec(schemaLunarDates); err != nil {
				return nil, i18n.Wrap("storage.migrate.lunarDates", err)
			}
		}
		if version < 22 {
			if _, err = tx.Exec(schemaThemeColors); err != nil {
				return nil, i18n.Wrap("storage.migrate.themeColors", err)
			}
		}
		if version < 23 {
			if _, err = tx.Exec(schemaThemePresets); err != nil {
				return nil, i18n.Wrap("storage.migrate.themes", err)
			}
		}
		if version < 24 {
			if _, err = tx.Exec(schemaThemeMode); err != nil {
				return nil, i18n.Wrap("storage.migrate.themeMode", err)
			}
		}
		if version < 25 {
			if _, err = tx.Exec(schemaReminderRepeats); err != nil {
				return nil, i18n.Wrap("storage.migrate.reminderRepeats", err)
			}
		}
		if version < 26 {
			if _, err = tx.Exec(schemaPreviousStatus); err != nil {
				return nil, i18n.Wrap("storage.migrate.previousStatus", err)
			}
		}
		if version < 27 {
			if _, err = tx.Exec(schemaCleanup); err != nil {
				return nil, i18n.Wrap("storage.migrate.cleanup", err)
			}
		}
		if version < 28 {
			if _, err = tx.Exec(schemaWheelActions); err != nil {
				return nil, i18n.Wrap("storage.migrate.wheelMouse", err)
			}
		}
		if version < 29 {
			if _, err = tx.Exec(schemaSubtaskStatus); err != nil {
				return nil, i18n.Wrap("storage.migrate.subtaskStatus", err)
			}
		}
		if version < 30 {
			if _, err = tx.Exec(schemaTaskSort); err != nil {
				return nil, i18n.Wrap("storage.migrate.taskSort", err)
			}
		}
		if version < 31 {
			if _, err = tx.Exec(schemaSubtaskSchedule); err != nil {
				return nil, i18n.Wrap("storage.migrate.subtaskSchedule", err)
			}
		}
		if version < 32 {
			if _, err = tx.Exec(schemaSubtaskTiming); err != nil {
				return nil, i18n.Wrap("storage.migrate.subtaskTiming", err)
			}
		}
		if version < 33 {
			if _, err = tx.Exec(schemaTimelineAdaptive); err != nil {
				return nil, i18n.Wrap("storage.migrate.timelineAdaptive", err)
			}
		}
		s.state, s.revision, err = readSnapshot(tx)
		if err != nil {
			return nil, err
		}
		if err = s.state.validate(); err != nil {
			return nil, i18n.Wrap("storage.invalidSnapshot", err)
		}
	case id == 0 && version == 0:
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM sqlite_schema").Scan(&count); err != nil {
			return nil, err
		}
		if count != 0 {
			return nil, i18n.Error("storage.notTaskDatabase")
		}
		if seed == nil {
			state, err := initial()
			if err != nil {
				return nil, err
			}
			seed = &state
		}
		s.state = *seed
		schema := strings.Join([]string{schemaV1, schemaSubtasks, schemaSchedule, schemaBlankDoubleClick,
			schemaTheme, schemaReminderClock, schemaReminderDelivery, schemaFontPreferences, schemaDeadline,
			schemaBlankActions, schemaCalendarMarks, schemaColumnWidths, schemaCalendarHolidaySync, schemaCalendarHolidayYears,
			schemaChecklistMinColumns, schemaLanguage, schemaAutoCheckUpdates, schemaAccent, schemaCalendarWheel,
			schemaCustomThemes, schemaLunarDates, schemaThemeColors, schemaThemePresets, schemaThemeMode,
			schemaReminderRepeats, schemaPreviousStatus, schemaCleanup, schemaWheelActions}, "\n")
		if _, err = tx.Exec(schema); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(schemaSubtaskStatus); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(schemaTaskSort); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(schemaSubtaskSchedule); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(schemaSubtaskTiming); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(schemaTimelineAdaptive); err != nil {
			return nil, err
		}
		if err = writeSnapshot(tx, State{}, s.state, 0); err != nil {
			return nil, err
		}
	default:
		return nil, i18n.Error("storage.unsupportedDatabase")
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s, nil
}

func importJSON(paths ...string) (State, error) {
	for _, path := range paths {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return State{}, i18n.Wrap("storage.legacy.read", err)
		}
		// Older JSON may not include the right-click or schedule display settings.
		state := State{Settings: Settings{RightClick: EditTask, BlankClick: BlankNewTask,
			BlankDoubleClick: BlankNewTask, WheelClick: NoAction, WheelDoubleClick: NoAction,
			ScheduleDays:  DefaultScheduleDays,
			CalendarLunar: true, CalendarWorkday: true, CalendarWheel: true}}
		// The same defaults apply when the JSON has no settings object at all,
		// which skips Settings.UnmarshalJSON.
		if json.Unmarshal(data, &state) != nil {
			return State{}, i18n.Error("storage.legacy.invalidJSON", path)
		}
		if err = state.validate(); err != nil {
			return State{}, i18n.Wrap("storage.legacy.invalidData", err)
		}
		return state, nil
	}
	return DefaultState(), nil
}

func (s *Store) Close() error    { return s.db.Close() }
func (s *Store) Snapshot() State { return s.state.clone() }

func (s *Store) Update(change func(*State) error) error {
	next := s.state.clone()
	if err := change(&next); err != nil {
		return err
	}
	for _, task := range next.Tasks {
		var previous *Task
		if i := s.state.taskIndex(task.ID); i >= 0 {
			previous = &s.state.Tasks[i]
		}
		if err := task.validateSubtaskStartSchedulesAfter(previous); err != nil {
			return err
		}
	}
	if err := next.validate(); err != nil {
		return err
	}
	err := s.save(next)
	if err != nil {
		return i18n.Wrap("storage.save", err)
	}
	s.state, s.revision = next, s.revision+1
	return nil
}

func (s *Store) save(next State) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A process with a stale snapshot must not overwrite newer rows, even
	// if two launches reached the same file through different Windows paths.
	var revision int64
	if err = tx.QueryRow("SELECT revision FROM settings WHERE id = 1").Scan(&revision); err != nil {
		return err
	}
	if revision != s.revision {
		return i18n.Error("storage.staleSnapshot")
	}
	if err = writeSnapshot(tx, s.state, next, s.revision+1); err != nil {
		return err
	}
	return tx.Commit()
}
