package tasks

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	DatabaseName  = "tasks.sqlite3"
	LegacyName    = "data.json"
	applicationID = 0x54434c44
	schemaVersion = 15
)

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
		return nil, fmt.Errorf("无法打开 SQLite 数据（请确认数据目录可写）：%w", err)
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
				return nil, fmt.Errorf("无法升级子任务数据：%w", err)
			}
		}
		if version < 3 {
			if _, err = tx.Exec(schemaSchedule); err != nil {
				return nil, fmt.Errorf("无法升级周期日程设置：%w", err)
			}
		}
		if version < 4 {
			if _, err = tx.Exec(schemaBlankDoubleClick); err != nil {
				return nil, fmt.Errorf("无法升级列表鼠标设置：%w", err)
			}
		}
		if version < 5 {
			if _, err = tx.Exec(schemaTheme); err != nil {
				return nil, fmt.Errorf("无法升级外观设置：%w", err)
			}
		}
		if version < 6 {
			if _, err = tx.Exec(schemaReminderClock); err != nil {
				return nil, fmt.Errorf("无法升级任务提醒时间：%w", err)
			}
		}
		if version < 7 {
			if _, err = tx.Exec(schemaReminderDelivery); err != nil {
				return nil, fmt.Errorf("无法升级任务通知方式：%w", err)
			}
		}
		if version < 8 {
			if _, err = tx.Exec(schemaFontPreferences); err != nil {
				return nil, fmt.Errorf("无法升级字体设置：%w", err)
			}
		}
		if version < 9 {
			if _, err = tx.Exec(schemaDeadline); err != nil {
				return nil, fmt.Errorf("无法升级任务截止时间：%w", err)
			}
		}
		if version < 10 {
			if _, err = tx.Exec(schemaBlankActions); err != nil {
				return nil, fmt.Errorf("无法升级空白处鼠标动作设置：%w", err)
			}
		}
		if version < 11 {
			if _, err = tx.Exec(schemaCalendarMarks); err != nil {
				return nil, fmt.Errorf("无法升级日历显示设置：%w", err)
			}
		}
		if version < 12 {
			if _, err = tx.Exec(schemaColumnWidths); err != nil {
				return nil, fmt.Errorf("无法升级清单列宽设置：%w", err)
			}
		}
		if version < 13 {
			if _, err = tx.Exec(schemaCalendarHolidaySync); err != nil {
				return nil, fmt.Errorf("无法升级班休更新设置：%w", err)
			}
		}
		if version < 14 {
			if _, err = tx.Exec(schemaCalendarHolidayYears); err != nil {
				return nil, fmt.Errorf("无法升级班休缓存年份设置：%w", err)
			}
		}
		if version < 15 {
			if _, err = tx.Exec(schemaChecklistMinColumns); err != nil {
				return nil, fmt.Errorf("无法升级分类列最少显示数量设置：%w", err)
			}
		}
		s.state, s.revision, err = readSnapshot(tx)
		if err != nil {
			return nil, err
		}
		if err = s.state.validate(); err != nil {
			return nil, fmt.Errorf("数据库内容无效，原数据未改动：%w", err)
		}
	case id == 0 && version == 0:
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM sqlite_schema").Scan(&count); err != nil {
			return nil, err
		}
		if count != 0 {
			return nil, errors.New("这不是任务日程数据库，未修改原文件")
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
			schemaChecklistMinColumns}, "\n")
		if _, err = tx.Exec(schema); err != nil {
			return nil, err
		}
		if err = writeSnapshot(tx, State{}, s.state, 0); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("无法识别此数据库或数据库版本不受支持，未修改原文件")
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
			return State{}, fmt.Errorf("无法读取旧数据：%w", err)
		}
		// Older JSON may not include the right-click or schedule display settings.
		state := State{Settings: Settings{RightClick: EditTask, BlankClick: BlankNewTask,
			BlankDoubleClick: BlankNewTask, ScheduleDays: DefaultScheduleDays,
			CalendarLunar: true, CalendarWorkday: true}}
		// The same defaults apply when the JSON has no settings object at all,
		// which skips Settings.UnmarshalJSON.
		if json.Unmarshal(data, &state) != nil {
			return State{}, fmt.Errorf("旧数据不是有效的 JSON 文件，原文件未改动：%s", path)
		}
		if err = state.validate(); err != nil {
			return State{}, fmt.Errorf("旧数据内容无效，原文件未改动：%w", err)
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
	if err := next.validate(); err != nil {
		return err
	}
	err := s.save(next)
	if err != nil {
		return fmt.Errorf("保存 SQLite 数据失败：%w", err)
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
		return errors.New("数据库已在其他窗口中改动，请退出后重新打开")
	}
	if err = writeSnapshot(tx, s.state, next, s.revision+1); err != nil {
		return err
	}
	return tx.Commit()
}
