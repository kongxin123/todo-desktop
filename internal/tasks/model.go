package tasks

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/i18n"
)

type Status string

const (
	Pending  Status = "pending"
	Active   Status = "active"
	Done     Status = "done"
	Canceled Status = "canceled"
	// Overdue is derived from the deadline and the current time. It is never
	// stored on a task or occurrence.
	Overdue Status = "overdue"
)

// Statuses are the statuses a user can assign and that are stored in data.
var Statuses = [...]Status{Pending, Active, Done, Canceled}

// FilterStatuses lists every status a filter can match, including the derived
// overdue status.
var FilterStatuses = [...]Status{Pending, Active, Overdue, Done, Canceled}

func (s Status) Label() string {
	switch s {
	case Pending:
		return "待办"
	case Active:
		return "进行中"
	case Overdue:
		return "已逾期"
	case Done:
		return "已完成"
	case Canceled:
		return "已取消"
	default:
		return "全部状态"
	}
}

func (s Status) Closed() bool { return s == Done || s == Canceled }

type Action string

const (
	NoAction   Action = "none"
	ViewTask   Action = "view"
	EditTask   Action = "edit"
	FinishTask Action = "finish"
	ToggleDone Action = "toggle-done"
	StartTask  Action = "start"

	BlankNewTask   Action = "new-task"
	ClearSelection Action = "clear-selection"
)

var Actions = [...]Action{NoAction, ViewTask, EditTask, FinishTask, ToggleDone, StartTask}

// BlankActions apply to a click on the empty area of a task column, where no
// task is under the pointer, so task-specific actions do not make sense.
var BlankActions = [...]Action{BlankNewTask, ClearSelection, NoAction}

func (a Action) Label() string {
	switch a {
	case ViewTask:
		return "查看任务"
	case EditTask:
		return "编辑任务"
	case FinishTask:
		return "标记完成"
	case ToggleDone:
		return "切换待办 / 完成"
	case StartTask:
		return "标记进行中"
	case BlankNewTask:
		return "新建任务"
	case ClearSelection:
		return "取消选择"
	default:
		return "仅选择（不执行动作）"
	}
}

// BlankLabel is the option label for a blank-area gesture; "仅选择" only
// describes task rows.
func (a Action) BlankLabel() string {
	if a == NoAction {
		return "不执行动作"
	}
	return a.Label()
}

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const DefaultCategoryName = "未分类"

type Task struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Notes         string `json:"notes,omitempty"`
	CategoryID    string `json:"categoryId,omitempty"`
	Start         Day    `json:"start,omitempty"`
	Clock         string `json:"time,omitempty"`
	Deadline      Day    `json:"deadline,omitempty"`
	DeadlineClock string `json:"deadlineTime,omitempty"`
	// LunarStart and LunarDeadline record that the user entered the date on
	// the lunar calendar. The stored Start and Deadline are always Gregorian,
	// so scheduling, reminders and sorting are unchanged; the flags only keep
	// the form showing the lunar spelling the user typed.
	LunarStart    bool            `json:"lunarStart,omitempty"`
	LunarDeadline bool            `json:"lunarDeadline,omitempty"`
	ColorID       string          `json:"color"`
	Repeat        Repeat          `json:"repeat"`
	Reminder      ReminderOptions `json:"reminder"`
	// Per-task overrides for the reminder defaults in Settings. Nil means the
	// task follows the saved default.
	OverdueReminder *OverdueOptions `json:"overdueReminder,omitempty"`
	AdvanceReminder *AdvanceOptions `json:"advanceReminder,omitempty"`
	Subtasks        []Subtask       `json:"subtasks,omitempty"`
	// Pinned tasks stay at the top of their checklist column in every sort
	// mode.
	Pinned bool `json:"pinned,omitempty"`

	Status Status `json:"status"`
	// PreviousStatus and PreviousHistory remember the status an occurrence
	// had before it was marked done, so the finish action can restore it.
	// They are only set while the occurrence is done.
	PreviousStatus  Status         `json:"previousStatus,omitempty"`
	PreviousHistory map[Day]Status `json:"previousOccurrenceStatus,omitempty"`
	History         map[Day]Status `json:"occurrenceStatus,omitempty"`
	// CompletedAt records when a one-off task was marked done. Zero means the
	// time is unknown (data saved before completion times were tracked), so
	// cleanup waits one full delay before removing it.
	CompletedAt int64 `json:"completedAt,omitempty"`
	// CompletedHistory records when each completed occurrence of a repeating
	// task was marked done, so automatic cleanup can remove old ones.
	CompletedHistory map[Day]int64 `json:"completedOccurrenceAt,omitempty"`
	// Cleaned lists occurrence dates of a repeating task removed by automatic
	// cleanup. They no longer occur in any view and never become pending again.
	Cleaned  map[Day]struct{}        `json:"cleanedOccurrences,omitempty"`
	Receipts map[Day]ReminderReceipt `json:"reminderReceipts,omitempty"`
	// AdvanceReceipts and OverdueReceipts record the new delivery kinds
	// without changing the meaning of Receipts.
	AdvanceReceipts AdvanceReceipts          `json:"advanceReceipts,omitempty"`
	OverdueReceipts map[int64]AdvanceReceipt `json:"overdueReceipts,omitempty"`
	DeadlineReceipt *DeadlineReceipt         `json:"deadlineReceipt,omitempty"`
}

func (t Task) Repeats() bool { return t.Repeat.Unit != NoRepeat }
func (t Task) occursOn(d Day) bool {
	if !t.Repeats() {
		return t.Start == d
	}
	return d != "" && t.NextDate(d) == d
}

func (t Task) statusOn(d Day) Status {
	if !t.Repeats() {
		return t.Status
	}
	if _, cleaned := t.Cleaned[d]; cleaned {
		// A cleaned occurrence is closed and hidden from every view.
		return Done
	}
	if s := t.History[d]; s != "" {
		return s
	}
	return Pending
}

// CleanedOn reports whether automatic cleanup removed this occurrence date of
// a repeating task. Cleaned dates are hidden from every view.
func (t Task) CleanedOn(d Day) bool {
	_, cleaned := t.Cleaned[d]
	return cleaned
}

func (t Task) cleanedOn(d Day) bool { return t.CleanedOn(d) }

func validPreviousStatus(s Status) bool {
	return s != "" && s != Done && slices.Contains(Statuses[:], s)
}

func (t Task) previousStatusOn(d Day) Status {
	if !t.Repeats() {
		return t.PreviousStatus
	}
	return t.PreviousHistory[d]
}

func (t *Task) setPreviousStatusOn(d Day, status Status) {
	if !t.Repeats() {
		t.PreviousStatus = status
		return
	}
	if status == "" {
		delete(t.PreviousHistory, d)
		if len(t.PreviousHistory) == 0 {
			t.PreviousHistory = nil
		}
		return
	}
	if t.PreviousHistory == nil {
		t.PreviousHistory = make(map[Day]Status)
	}
	t.PreviousHistory[d] = status
}

// RestoreStatus returns the status recorded before the occurrence was marked
// done. Tasks completed before previous statuses were saved fall back to Pending.
func (o Occurrence) RestoreStatus() Status {
	if status := o.Task.previousStatusOn(o.Day); validPreviousStatus(status) {
		return status
	}
	return Pending
}

// FinishStatus is the status the finish action sets: Done for an open
// occurrence, or the status it had before when it is already done.
func (o Occurrence) FinishStatus() Status {
	if o.StoredStatus() == Done {
		return o.RestoreStatus()
	}
	return Done
}

// effectiveStatus resolves the status shown for an occurrence at now. A
// one-off task past its deadline stays stored as pending or active, but is
// shown and filtered as overdue until it is completed or canceled.
func (t Task) effectiveStatus(d Day, now time.Time) Status {
	if t.Overdue(now) {
		return Overdue
	}
	return t.statusOn(d)
}

// StoredStatus is the status saved on the task or occurrence, without the
// derived overdue state.
func (o Occurrence) StoredStatus() Status { return o.Task.statusOn(o.Day) }

func (t Task) RepeatLabel() string {
	if !t.Repeats() {
		return "—"
	}
	unit := map[RepeatUnit]string{Daily: "天", Weekly: "周", Monthly: "月", Yearly: "年"}[t.Repeat.Unit]
	if t.Repeat.Every == 1 {
		return "每" + unit
	}
	return fmt.Sprintf("每 %d %s", t.Repeat.Every, unit)
}

const (
	DefaultScheduleDays = 7
	MaxScheduleDays     = 31

	// Checklist column widths are stored per category, in logical pixels at
	// the default font size. The bounds keep a column wide enough for a
	// readable title and narrow enough to leave room for a neighbor.
	MinColumnWidth = 120
	MaxColumnWidth = 720

	// ChecklistMinColumns is the number of category columns the checklist
	// keeps on screen when all categories do not fit. Zero keeps the default,
	// so data written before this setting existed keeps its old behavior.
	DefaultChecklistMinColumns = 3
	MinChecklistMinColumns     = 1
	MaxChecklistMinColumns     = 6
)

// TaskSort chooses the order of rows inside each checklist column. Pinned
// tasks always come first; the zero value keeps the original smart order.
type TaskSort string

const (
	TaskSortDefault TaskSort = ""
	TaskSortManual  TaskSort = "manual"
	TaskSortTitle   TaskSort = "title"
	TaskSortStatus  TaskSort = "status"
)

var TaskSorts = [...]TaskSort{TaskSortDefault, TaskSortManual, TaskSortTitle, TaskSortStatus}

// code maps a sort mode to its saved integer, and back. The zero code is the
// default order.
func (m TaskSort) code() int {
	switch m {
	case TaskSortManual:
		return 1
	case TaskSortTitle:
		return 2
	case TaskSortStatus:
		return 3
	default:
		return 0
	}
}

func taskSortFromCode(code int) TaskSort {
	switch code {
	case 1:
		return TaskSortManual
	case 2:
		return TaskSortTitle
	case 3:
		return TaskSortStatus
	default:
		return TaskSortDefault
	}
}

type Settings struct {
	SingleClick          Action          `json:"singleClick"`
	RightClick           Action          `json:"rightClick"`
	DoubleClick          Action          `json:"doubleClick"`
	WheelClick           Action          `json:"wheelClick"`
	WheelDoubleClick     Action          `json:"wheelDoubleClick"`
	BlankClick           Action          `json:"blankClick"`
	BlankDoubleClick     Action          `json:"blankDoubleClick"`
	Robot                dingtalk.Config `json:"dingtalk"`
	ScheduleDays         int             `json:"scheduleDays"`
	DarkMode             bool            `json:"darkMode,omitempty"` // Classic fallback when no preset is selected.
	ThemePreset          string          `json:"themePreset,omitempty"`
	ThemeID              string          `json:"themeId,omitempty"`
	ThemeMode            ThemeMode       `json:"themeMode,omitempty"`
	SystemLight          ThemeChoice     `json:"systemLight,omitzero"` // Theme used while Windows is in light mode.
	SystemDark           ThemeChoice     `json:"systemDark,omitzero"`  // Theme used while Windows is in dark mode.
	CustomThemes         []Theme         `json:"customThemes,omitempty"`
	FontSize             int             `json:"fontSize,omitempty"`
	FontStyle            FontStyle       `json:"fontStyle,omitempty"`
	Language             string          `json:"language,omitempty"` // Empty keeps the original Simplified Chinese UI.
	AutoCheckUpdates     bool            `json:"autoCheckUpdates,omitempty"`
	CalendarLunar        bool            `json:"calendarLunar"`
	CalendarFestival     bool            `json:"calendarFestival"`
	CalendarWorkday      bool            `json:"calendarWorkday"`
	CalendarWheel        bool            `json:"calendarWheel"`
	CalendarHolidaySync  bool            `json:"calendarHolidaySync,omitempty"`
	CalendarHolidayYears HolidayYears    `json:"calendarHolidayYears,omitzero"`
	ChecklistMinColumns  int             `json:"checklistMinColumns,omitempty"`
	ColumnWidths         map[string]int  `json:"columnWidths,omitempty"` // category ID to logical px
	TimelineAdaptive     bool            `json:"timelineAdaptive"`       // Fit timeline cells to task titles; false keeps the original layout.
	// Reminder defaults. Nil means "not configured", so every call site falls
	// back to the constants in reminder.go.
	OverdueReminder *OverdueOptions `json:"overdueReminder,omitempty"`
	AdvanceReminder *AdvanceOptions `json:"advanceReminder,omitempty"`
	// CompletedCleanupMinutes deletes completed tasks this many minutes after
	// they were marked done. Zero means never delete them.
	CompletedCleanupMinutes int      `json:"completedCleanupMinutes,omitempty"`
	TaskSort                TaskSort `json:"taskSort,omitempty"`
}

// EffectiveChecklistMinColumns resolves zero, which means the setting was
// never saved, to the default. Values outside the supported range are invalid
// and do not occur in saved data.
func (s Settings) EffectiveChecklistMinColumns() int {
	if s.ChecklistMinColumns < MinChecklistMinColumns || s.ChecklistMinColumns > MaxChecklistMinColumns {
		return DefaultChecklistMinColumns
	}
	return s.ChecklistMinColumns
}

// ChecklistColumnWidths assigns logical widths to the visible checklist
// columns. A saved width wins. Unsaved columns share the board evenly so every
// category fits when possible; with too many categories they stay at the
// minimum width and the board scrolls horizontally. If that would show fewer
// than minVisible columns at once, the unsaved columns widen until at least
// that many fit.
func ChecklistColumnWidths(saved map[string]int, ids []string, boardWidth, gap float32, minVisible int) []float32 {
	widths := make([]float32, len(ids))
	fixed, unsaved := float32(0), 0
	for i, id := range ids {
		if width, ok := saved[id]; ok && width > 0 {
			widths[i] = float32(width)
			fixed += float32(width)
		} else {
			unsaved++
		}
	}
	gaps := float32(max(0, len(ids)-1)) * gap
	available := boardWidth - fixed - gaps
	// Fit every unsaved column when the board is wide enough. Otherwise use the
	// minimum width and let the board scroll, but never show fewer columns than
	// requested; that many may slightly overhang the scrollbar gutter.
	share := available / float32(max(1, unsaved))
	if share < float32(MinColumnWidth) {
		visible := float32(max(1, min(unsaved, minVisible)))
		share = max(float32(MinColumnWidth), (boardWidth-(visible-1)*gap)/visible)
	}
	for i := range widths {
		if widths[i] == 0 {
			widths[i] = share
		}
	}
	return widths
}

// UnmarshalJSON keeps old JSON data working. The former
// disableBlankDoubleClick flag mapped both blank-area gestures to nothing,
// and data without a blank choice defaults to creating a task.
func (s *Settings) UnmarshalJSON(data []byte) error {
	type plain Settings
	current := plain(*s)
	if err := json.Unmarshal(data, &current); err != nil {
		return err
	}
	var legacy struct {
		DisableBlankDoubleClick bool `json:"disableBlankDoubleClick"`
		Accent                  int  `json:"accent"`
	}
	if err := json.Unmarshal(data, &legacy); err != nil {
		return err
	}
	*s = Settings(current)
	if legacy.DisableBlankDoubleClick {
		s.BlankClick, s.BlankDoubleClick = NoAction, NoAction
	}
	if s.BlankClick == "" {
		s.BlankClick = BlankNewTask
	}
	if s.BlankDoubleClick == "" {
		s.BlankDoubleClick = BlankNewTask
	}
	// Middle-button (wheel) gestures had no action before; old data keeps
	// them disabled until the user chooses an action.
	if s.WheelClick == "" {
		s.WheelClick = NoAction
	}
	if s.WheelDoubleClick == "" {
		s.WheelDoubleClick = NoAction
	}
	// Old JSON has no calendar switches; keep the same defaults as the
	// database migration: lunar dates and work/rest marks on, festivals off,
	// and the wheel enabled.
	var calendar struct {
		Lunar    *bool `json:"calendarLunar"`
		Festival *bool `json:"calendarFestival"`
		Workday  *bool `json:"calendarWorkday"`
		Wheel    *bool `json:"calendarWheel"`
	}
	if err := json.Unmarshal(data, &calendar); err != nil {
		return err
	}
	if calendar.Lunar == nil {
		s.CalendarLunar = true
	}
	if calendar.Workday == nil {
		s.CalendarWorkday = true
	}
	if calendar.Wheel == nil {
		s.CalendarWheel = true
	}
	return s.importThemeAccent(legacy.Accent)
}

type State struct {
	Version      int        `json:"version"`
	Categories   []Category `json:"categories"`
	Tasks        []Task     `json:"tasks"`
	Settings     Settings   `json:"settings"`
	CustomColors []Color    `json:"customColors,omitempty"`
	// Notifications keeps a bounded history for the notification panel. It is
	// never written to the legacy JSON file.
	Notifications []Notification `json:"-"`
}

func DefaultState() State {
	return State{Version: 1, Settings: Settings{
		SingleClick: ViewTask, RightClick: EditTask, DoubleClick: FinishTask,
		WheelClick: NoAction, WheelDoubleClick: NoAction,
		BlankClick: BlankNewTask, BlankDoubleClick: BlankNewTask, ScheduleDays: DefaultScheduleDays,
		CalendarLunar: true, CalendarWorkday: true, CalendarWheel: true,
	}}
}

func (s State) clone() State {
	s.Categories = slices.Clone(s.Categories)
	s.CustomColors = slices.Clone(s.CustomColors)
	s.Tasks = slices.Clone(s.Tasks)
	s.Notifications = slices.Clone(s.Notifications)
	s.Settings.ColumnWidths = maps.Clone(s.Settings.ColumnWidths)
	s.Settings.CustomThemes = slices.Clone(s.Settings.CustomThemes)
	if s.Settings.OverdueReminder != nil {
		o := *s.Settings.OverdueReminder
		s.Settings.OverdueReminder = &o
	}
	if s.Settings.AdvanceReminder != nil {
		a := *s.Settings.AdvanceReminder
		a.Offsets = slices.Clone(a.Offsets)
		s.Settings.AdvanceReminder = &a
	}
	for i := range s.Tasks {
		t := &s.Tasks[i]
		t.History = maps.Clone(t.History)
		t.PreviousHistory = maps.Clone(t.PreviousHistory)
		t.CompletedHistory = maps.Clone(t.CompletedHistory)
		t.Cleaned = maps.Clone(t.Cleaned)
		t.Receipts = maps.Clone(t.Receipts)
		t.OverdueReceipts = maps.Clone(t.OverdueReceipts)
		if t.AdvanceReceipts != nil {
			t.AdvanceReceipts = maps.Clone(t.AdvanceReceipts)
			for day, steps := range t.AdvanceReceipts {
				copied := make(map[int]*AdvanceReceipt, len(steps))
				for lead, step := range steps {
					if step != nil {
						value := *step
						step = &value
					}
					copied[lead] = step
				}
				t.AdvanceReceipts[day] = copied
			}
		}
		if t.DeadlineReceipt != nil {
			receipt := *t.DeadlineReceipt
			t.DeadlineReceipt = &receipt
		}
		if t.OverdueReminder != nil {
			o := *t.OverdueReminder
			t.OverdueReminder = &o
		}
		if t.AdvanceReminder != nil {
			a := *t.AdvanceReminder
			a.Offsets = slices.Clone(a.Offsets)
			t.AdvanceReminder = &a
		}
		t.Subtasks = slices.Clone(t.Subtasks)
		for i := range t.Subtasks {
			t.Subtasks[i].Statuses = maps.Clone(t.Subtasks[i].Statuses)
			t.Subtasks[i].Receipts = maps.Clone(t.Subtasks[i].Receipts)
		}
	}
	return s
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", i18n.Error("storage.id.generate")
	}
	return hex.EncodeToString(b[:]), nil
}

func (s State) taskIndex(id string) int {
	return slices.IndexFunc(s.Tasks, func(t Task) bool { return t.ID == id })
}

func (s State) categoryIndex(id string) int {
	return slices.IndexFunc(s.Categories, func(c Category) bool { return c.ID == id })
}

func (s State) CategoryName(id string) string {
	if i := s.categoryIndex(id); i >= 0 {
		return s.Categories[i].Name
	}
	return DefaultCategoryName
}

func (s *State) PutCategory(id, name string) error {
	name = strings.TrimSpace(name)
	if err := s.validateCategoryName(id, name); err != nil {
		return err
	}
	if id != "" {
		i := s.categoryIndex(id)
		if i < 0 {
			return i18n.Error("validation.category.notFound")
		}
		s.Categories[i].Name = name
		return nil
	}
	id, err := newID()
	if err == nil {
		s.Categories = append(s.Categories, Category{ID: id, Name: name})
	}
	return err
}

// MoveCategory puts a defined category at the given zero-based final position.
// Tasks refer to category IDs, so moving a category only changes its order.
func (s *State) MoveCategory(id string, position int) error {
	from := s.categoryIndex(id)
	if from < 0 {
		return i18n.Error("validation.category.cannotMove")
	}
	if position < 0 || position >= len(s.Categories) {
		return i18n.Error("validation.category.invalidPosition")
	}
	category := s.Categories[from]
	switch {
	case from < position:
		copy(s.Categories[from:position], s.Categories[from+1:position+1])
	case from > position:
		copy(s.Categories[position+1:from+1], s.Categories[position:from])
	default:
		return nil
	}
	s.Categories[position] = category
	return nil
}

func (s *State) DeleteCategory(id string) error {
	i := s.categoryIndex(id)
	if i < 0 {
		return i18n.Error("validation.category.cannotDelete")
	}
	s.Categories = slices.Delete(s.Categories, i, i+1)
	delete(s.Settings.ColumnWidths, id)
	for i := range s.Tasks {
		if s.Tasks[i].CategoryID == id {
			s.Tasks[i].CategoryID = ""
		}
	}
	return nil
}

// PutTask replaces editable fields, including subtask definitions. It keeps
// history and subtask completion wherever the original occurrence still exists.
func (s *State) PutTask(t Task) error {
	return s.PutTaskAt(t, time.Now())
}

// PutTaskAt is PutTask with an explicit clock for completion timestamps.
func (s *State) PutTaskAt(t Task, now time.Time) error {
	// A task or subtask title can hold several lines, so keep the internal
	// breaks but drop surrounding blank lines.
	t.Title = strings.TrimSpace(strings.ReplaceAll(t.Title, "\r\n", "\n"))
	// A one-off task's editor may change its stored status; keep the requested
	// value while the history fields are rebuilt below.
	requestedStatus := t.Status
	t.Status, t.History, t.Receipts, t.DeadlineReceipt = Pending, nil, nil, nil
	t.PreviousStatus, t.PreviousHistory = "", nil
	t.CompletedAt, t.CompletedHistory, t.Cleaned = 0, nil, nil
	// Delivery records are owned by the scheduler, not by the editor draft.
	t.AdvanceReceipts, t.OverdueReceipts = nil, nil
	items, err := subtaskDefinitions(t.Subtasks)
	if err != nil {
		return err
	}
	t.Subtasks = items
	i := -1
	var priorTask *Task
	if t.ID != "" {
		i = s.taskIndex(t.ID)
		if i < 0 {
			return i18n.Error("validation.task.notFound")
		}
		priorTask = &s.Tasks[i]
	}
	t.normalizeSubtaskSchedule(priorTask)
	if err := s.validateTask(t); err != nil {
		return err
	}
	// Validate before carrying or pruning any history and receipt maps. Existing
	// legacy starts remain editable when their related schedule is unchanged.
	if err := t.validateSubtaskStartSchedulesAfter(priorTask); err != nil {
		return err
	}
	if t.ID == "" {
		id, err := newID()
		if err != nil {
			return err
		}
		t.ID = id
		// A new one-off task may be created directly in another status. The
		// status was reset above, so apply the requested one only now that the
		// task shape is known. Repeating tasks keep per-date history instead.
		if !t.Repeats() && slices.Contains(Statuses[:], requestedStatus) {
			t.Status = requestedStatus
			if requestedStatus == Done {
				t.CompletedAt = now.Unix()
			}
		}
		s.Tasks = append(s.Tasks, t)
		return nil
	}
	old := s.Tasks[i]
	switch {
	case t.Repeats() && old.Repeats():
		cleaned := maps.Clone(old.Cleaned)
		maps.DeleteFunc(cleaned, func(day Day, _ struct{}) bool { return !t.occursOn(day) })
		if len(cleaned) != 0 {
			t.Cleaned = cleaned
		}
		t.History = maps.Clone(old.History)
		maps.DeleteFunc(t.History, func(day Day, _ Status) bool { return !t.occursOn(day) || t.cleanedOn(day) })
		if len(t.History) == 0 {
			t.History = nil
		}
		t.PreviousHistory = maps.Clone(old.PreviousHistory)
		maps.DeleteFunc(t.PreviousHistory, func(day Day, _ Status) bool { return !t.occursOn(day) || t.cleanedOn(day) })
		if len(t.PreviousHistory) == 0 {
			t.PreviousHistory = nil
		}
		t.CompletedHistory = maps.Clone(old.CompletedHistory)
		maps.DeleteFunc(t.CompletedHistory, func(day Day, _ int64) bool {
			return !t.occursOn(day) || t.cleanedOn(day) || t.History[day] != Done
		})
		if len(t.CompletedHistory) == 0 {
			t.CompletedHistory = nil
		}
	case t.Repeats():
		if old.Status != Pending && t.occursOn(old.Start) {
			t.History = map[Day]Status{old.Start: old.Status}
			if old.Status == Done && old.CompletedAt > 0 {
				t.CompletedHistory = map[Day]int64{old.Start: old.CompletedAt}
			}
		}
		if old.Status == Done && validPreviousStatus(old.PreviousStatus) && t.occursOn(old.Start) {
			t.PreviousHistory = map[Day]Status{old.Start: old.PreviousStatus}
		}
	case old.Repeats():
		t.Status = old.statusOn(t.Start)
		t.PreviousStatus = ""
		if t.Status == Done && old.occursOn(t.Start) && !old.cleanedOn(t.Start) {
			t.CompletedAt = old.CompletedHistory[t.Start]
			if validPreviousStatus(old.previousStatusOn(t.Start)) {
				t.PreviousStatus = old.previousStatusOn(t.Start)
			}
		}
	default:
		t.Status = old.Status
		t.PreviousStatus = old.PreviousStatus
		if t.Status == Done {
			t.CompletedAt = old.CompletedAt
		}
	}
	// The editor can change the stored status of a one-off task directly. An
	// empty draft status keeps the carried-over status chosen above. A task
	// converted from a repeating series keeps the occurrence status carried
	// above; its editor applies a new choice with SetStatus afterwards.
	if !t.Repeats() && !old.Repeats() && slices.Contains(Statuses[:], requestedStatus) && requestedStatus != t.Status {
		if requestedStatus == Done {
			t.PreviousStatus = ""
			switch {
			case t.Status != Done:
				t.PreviousStatus = t.Status
			case validPreviousStatus(old.PreviousStatus):
				t.PreviousStatus = old.PreviousStatus
			}
			if t.Status != Done {
				t.CompletedAt = now.Unix()
			}
		} else {
			t.PreviousStatus = ""
			t.CompletedAt = 0
		}
		t.Status = requestedStatus
	}
	// Changing delivery does not rearm a channel that already notified at this time.
	r, previous := t.Reminder, old.Reminder
	if r.Enabled == previous.Enabled && r.Clock == previous.Clock && r.LeadMinutes == previous.LeadMinutes &&
		r.Anchor == previous.Anchor && (r.Clock != "" || t.Clock == old.Clock) {
		t.Receipts = old.Receipts
		maps.DeleteFunc(t.Receipts, func(day Day, _ ReminderReceipt) bool { return !t.occursOn(day) || t.cleanedOn(day) })
	}
	// Deadline receipts stay valid while the deadline itself is unchanged.
	// Clearing the deadline also clears its delivery history. The pre-deadline
	// schedule is compared by its resolved trigger, so changing the lead or
	// re-enabling the reminder re-arms it while the strong alert is kept.
	t.DeadlineReceipt = nil
	if t.Deadline != "" && t.Deadline == old.Deadline && t.DeadlineClock == old.DeadlineClock && !t.Repeats() {
		if receipt := old.DeadlineReceipt; receipt != nil {
			kept := *receipt
			trigger, previous := t.deadlineReminderOn(time.UTC).Trigger, old.deadlineReminderOn(time.UTC).Trigger
			if trigger.IsZero() || !trigger.Equal(previous) {
				kept.ReminderTriggerUnix = 0
				kept.ReminderAck, kept.ReminderPushed = false, false
			}
			t.DeadlineReceipt = &kept
		}
	}
	t.AdvanceReceipts = keptAdvanceReceipts(old.AdvanceReceipts, t)
	t.OverdueReceipts = keptOverdueReceipts(old.OverdueReceipts, t)
	t.keepSubtaskCompletion(old)
	s.Tasks[i] = t
	return nil
}

// keptAdvanceReceipts carries preparation acknowledgements across an edit. A
// receipt stays valid only while its occurrence still exists and its lead is
// still configured; the scheduler also compares the trigger time, so editing a
// task time re-arms the reminder.
func keptAdvanceReceipts(before AdvanceReceipts, t Task) AdvanceReceipts {
	if len(before) == 0 {
		return nil
	}
	leads := make(map[int]bool, MaxAdvanceOffsets)
	if t.AdvanceReminder != nil {
		for _, lead := range t.AdvanceReminder.Offsets {
			leads[lead] = true
		}
	}
	out := make(AdvanceReceipts)
	for day, steps := range before {
		if !t.occursOn(day) {
			continue
		}
		for lead, receipt := range steps {
			if receipt == nil || !leads[lead] {
				continue
			}
			if out[day] == nil {
				out[day] = make(map[int]*AdvanceReceipt)
			}
			copied := *receipt
			out[day][lead] = &copied
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// keptOverdueReceipts carries the repeats already handled for the same
// deadline. Changing the deadline makes every old slot meaningless.
func keptOverdueReceipts(before map[int64]AdvanceReceipt, t Task) map[int64]AdvanceReceipt {
	if len(before) == 0 || t.Deadline == "" || t.Repeats() {
		return nil
	}
	options := t.OverdueReminder
	if options == nil {
		return nil
	}
	loc := time.UTC
	deadline := t.DeadlineAt(loc)
	var out map[int64]AdvanceReceipt
	for slot, receipt := range before {
		at := time.Unix(slot, 0)
		if !validOverdueSlot(deadline, at, *options) {
			continue
		}
		if out == nil {
			out = make(map[int64]AdvanceReceipt)
		}
		out[slot] = receipt
	}
	return out
}

// validOverdueSlot reports whether slot is a repeat boundary for the deadline
// under these options. Both channels define boundaries, so a receipt survives
// even when one interval changes.
func validOverdueSlot(deadline, at time.Time, o OverdueOptions) bool {
	if deadline.IsZero() || !at.After(deadline) {
		return false
	}
	for _, minutes := range [...]int{o.DesktopMinutes, o.DingTalkMinutes} {
		if minutes <= 0 {
			continue
		}
		interval := time.Duration(minutes) * time.Minute
		steps := at.Sub(deadline) / interval
		if steps > 0 && deadline.Add(interval*steps).Equal(at) {
			return true
		}
	}
	return false
}

// MoveTask changes only a task's category, for all its occurrences.
// An empty categoryID moves the task to 未分类.
func (s *State) MoveTask(id, categoryID string) error {
	i := s.taskIndex(id)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	if categoryID != "" && s.categoryIndex(categoryID) < 0 {
		return i18n.Error("validation.category.notFound")
	}
	s.Tasks[i].CategoryID = categoryID
	return nil
}

// SetTaskPinned pins or unpins a task. Pinned tasks sort first in their
// checklist column in every sort mode.
func (s *State) SetTaskPinned(id string, pinned bool) error {
	i := s.taskIndex(id)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	s.Tasks[i].Pinned = pinned
	return nil
}

// MoveChecklistTask applies a drag in any checklist sort mode. Switching to
// manual first snapshots the unfiltered display order so unrelated rows (also
// in other columns or hidden by a filter) do not jump back to creation order.
// A repeating task moves as a series, with its occurrences kept together.
func (s *State) MoveChecklistTask(id, before, after string, today Day, now time.Time) error {
	if (before == "") == (after == "") {
		return i18n.Error("validation.task.invalidPosition")
	}
	target := before
	if target == "" {
		target = after
	}
	from, to := s.taskIndex(id), s.taskIndex(target)
	if from < 0 || to < 0 {
		return i18n.Error("validation.task.notFound")
	}
	if s.Tasks[from].CategoryID != s.Tasks[to].CategoryID || s.Tasks[from].Pinned != s.Tasks[to].Pinned {
		return i18n.Error("validation.task.invalidPosition")
	}
	if id == target {
		return nil
	}
	if s.Settings.TaskSort != TaskSortManual {
		rank := make(map[string]int, len(s.Tasks))
		for _, row := range s.Checklist(today, Filter{}, now) {
			if _, ok := rank[row.Task.ID]; !ok {
				rank[row.Task.ID] = len(rank)
			}
		}
		// Fully cleaned series may not have a visible occurrence; retain them
		// after the projected tasks, in their original relative order.
		for _, task := range s.Tasks {
			if _, ok := rank[task.ID]; !ok {
				rank[task.ID] = len(rank)
			}
		}
		slices.SortStableFunc(s.Tasks, func(a, b Task) int { return rank[a.ID] - rank[b.ID] })
	}
	if err := s.MoveTaskWithinCategory(id, before, after); err != nil {
		return err
	}
	s.Settings.TaskSort = TaskSortManual
	return nil
}

// MoveTaskWithinCategory puts task id before or after another task in the same
// category. It changes only the order of State.Tasks; the other fields of both
// tasks stay as they are. Tasks in other categories keep their relative order.
func (s *State) MoveTaskWithinCategory(id, before, after string) error {
	from := s.taskIndex(id)
	if from < 0 {
		return i18n.Error("validation.task.notFound")
	}
	moved := s.Tasks[from]
	source := moved.CategoryID
	if before != "" {
		to := s.taskIndex(before)
		if to < 0 {
			return i18n.Error("validation.task.notFound")
		}
		if s.Tasks[to].CategoryID != source {
			return i18n.Error("validation.task.invalidPosition")
		}
		rest := slices.Delete(slices.Clone(s.Tasks), from, from+1)
		index := slices.IndexFunc(rest, func(t Task) bool { return t.ID == before })
		rest = slices.Insert(rest, index, moved)
		s.Tasks = rest
		return nil
	}
	if after != "" {
		to := s.taskIndex(after)
		if to < 0 {
			return i18n.Error("validation.task.notFound")
		}
		if s.Tasks[to].CategoryID != source {
			return i18n.Error("validation.task.invalidPosition")
		}
		rest := slices.Delete(slices.Clone(s.Tasks), from, from+1)
		index := slices.IndexFunc(rest, func(t Task) bool { return t.ID == after })
		rest = slices.Insert(rest, index+1, moved)
		s.Tasks = rest
		return nil
	}
	return i18n.Error("validation.task.invalidPosition")
}

func (s *State) DeleteTask(id string) error {
	i := s.taskIndex(id)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	s.Tasks = slices.Delete(s.Tasks, i, i+1)
	return nil
}

type Ref struct {
	TaskID string
	Day    Day
}

type Occurrence struct {
	Task   Task
	Day    Day
	Status Status
}

func (o Occurrence) Ref() Ref { return Ref{o.Task.ID, o.Day} }

func occurrence(t Task, day Day, now time.Time) Occurrence {
	return Occurrence{t, day, t.effectiveStatus(day, now)}
}

func (s State) Occurrence(ref Ref, now time.Time) (Occurrence, bool) {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) || s.Tasks[i].cleanedOn(ref.Day) {
		return Occurrence{}, false
	}
	return occurrence(s.Tasks[i], ref.Day, now), true
}

// SetStatus changes the stored status of an occurrence. Completed records are
// stamped with the current time so automatic cleanup can measure the delay.
func (s *State) SetStatus(ref Ref, status Status) error {
	return s.SetStatusAt(ref, status, time.Now())
}

// SetStatusAt is SetStatus with an explicit clock for completion timestamps.
func (s *State) SetStatusAt(ref Ref, status Status, now time.Time) error {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) || s.Tasks[i].cleanedOn(ref.Day) {
		return i18n.Error("validation.task.occurrenceNotFound")
	}
	if !slices.Contains(Statuses[:], status) {
		return i18n.Error("validation.task.status")
	}
	t := &s.Tasks[i]
	if t.statusOn(ref.Day) == status {
		return nil
	}
	if status == Done {
		// Remember the stored status being replaced so finishing an already
		// completed task again can restore it. A derived overdue status is
		// never stored; the open status underneath it is what gets restored.
		if current := t.statusOn(ref.Day); current != Done {
			t.setPreviousStatusOn(ref.Day, current)
		}
	} else {
		t.setPreviousStatusOn(ref.Day, "")
	}
	if !t.Repeats() {
		t.Status = status
		if status == Done {
			if t.CompletedAt == 0 {
				t.CompletedAt = now.Unix()
			}
		} else {
			t.CompletedAt = 0
		}
	} else {
		// Keep an explicitly reopened occurrence in the checklist, even
		// when its date is no longer the current item of the series.
		if t.History == nil {
			t.History = make(map[Day]Status)
		}
		t.History[ref.Day] = status
		if status == Done {
			if t.CompletedHistory == nil {
				t.CompletedHistory = make(map[Day]int64)
			}
			if t.CompletedHistory[ref.Day] == 0 {
				t.CompletedHistory[ref.Day] = now.Unix()
			}
		} else {
			delete(t.CompletedHistory, ref.Day)
			if len(t.CompletedHistory) == 0 {
				t.CompletedHistory = nil
			}
		}
	}
	return nil
}

// Filter matches any selected category and any selected status. An empty
// group is unrestricted. An empty category ID selects uncategorized tasks.
type Filter struct {
	CategoryIDs []string
	Statuses    []Status
}

func (f Filter) MatchesCategory(id string) bool {
	return len(f.CategoryIDs) == 0 || slices.Contains(f.CategoryIDs, id)
}

func (f Filter) matchesStatus(s Status) bool {
	return len(f.Statuses) == 0 || slices.Contains(f.Statuses, s)
}

// Checklist includes all one-off tasks, a current item per series, and any
// occurrences with explicitly set statuses. The calendar expands every date.
// Pinned tasks come first; the rest follow the saved checklist sort mode.
func (s State) Checklist(today Day, f Filter, now time.Time) []Occurrence {
	var out []Occurrence
	for _, t := range s.Tasks {
		if !f.MatchesCategory(t.CategoryID) {
			continue
		}
		appendOn := func(d Day) {
			if t.cleanedOn(d) {
				return
			}
			if o := occurrence(t, d, now); f.matchesStatus(o.Status) {
				out = append(out, o)
			}
		}
		if !t.Repeats() {
			appendOn(t.Start)
			continue
		}
		for day := range t.History {
			appendOn(day)
		}
		day := t.NextDate(today)
		for day != "" && t.statusOn(day).Closed() {
			day = t.NextDate(day.Add(1))
		}
		if day == "" {
			day = t.PrevDate(today)
		}
		for day != "" && t.cleanedOn(day) {
			day = t.PrevDate(day.Add(-1))
		}
		if day != "" && t.History[day] == "" {
			appendOn(day)
		}
	}
	sortChecklist(out, s.Settings.TaskSort)
	return out
}

// statusRank orders statuses for the status sort: open tasks first in their
// workflow order, then closed ones.
func statusRank(s Status) int {
	switch s {
	case Pending:
		return 0
	case Active:
		return 1
	case Overdue:
		return 2
	case Done:
		return 3
	case Canceled:
		return 4
	default:
		return 5
	}
}

// sortChecklist orders checklist rows: pinned tasks first, then the chosen
// mode. Manual order is the saved task order; the checklist is built from
// State.Tasks in that order, so the rows keep it.
func sortChecklist(rows []Occurrence, mode TaskSort) {
	if mode == TaskSortManual {
		// Rows already arrive in saved task order, which is the manual order.
		// Only pinned tasks need to move ahead of unpinned ones. Rows of the
		// same repeating task keep a stable date order because its history
		// dates are collected from a map.
		slices.SortStableFunc(rows, func(a, b Occurrence) int {
			if a.Task.Pinned != b.Task.Pinned {
				if a.Task.Pinned {
					return -1
				}
				return 1
			}
			if a.Task.ID == b.Task.ID {
				return compareChecklistTiming(a, b)
			}
			return 0
		})
		return
	}
	slices.SortStableFunc(rows, func(a, b Occurrence) int {
		if a.Task.Pinned != b.Task.Pinned {
			if a.Task.Pinned {
				return -1
			}
			return 1
		}
		if mode == TaskSortTitle {
			if n := strings.Compare(strings.ToLower(a.Task.Title), strings.ToLower(b.Task.Title)); n != 0 {
				return n
			}
			return compareChecklistTieBreak(a, b)
		}
		if mode == TaskSortStatus {
			if n := statusRank(a.Status) - statusRank(b.Status); n != 0 {
				return n
			}
			if n := compareChecklistTiming(a, b); n != 0 {
				return n
			}
			return compareChecklistTieBreak(a, b)
		}
		if n := compareDefaultOrder(a, b); n != 0 {
			return n
		}
		return compareChecklistTieBreak(a, b)
	})
}

func compareChecklistTiming(a, b Occurrence) int {
	if a.Day == "" && b.Day != "" {
		return 1
	}
	if a.Day != "" && b.Day == "" {
		return -1
	}
	if n := strings.Compare(string(a.Day), string(b.Day)); n != 0 {
		return n
	}
	return strings.Compare(a.Task.Clock, b.Task.Clock)
}

func compareDefaultOrder(a, b Occurrence) int {
	openFirst := func(s Status) int {
		if s.Closed() {
			return 1
		}
		return 0
	}
	if n := openFirst(a.Status) - openFirst(b.Status); n != 0 {
		return n
	}
	return compareChecklistTiming(a, b)
}

func compareChecklistTieBreak(a, b Occurrence) int {
	for _, n := range [...]int{
		strings.Compare(a.Task.Title, b.Task.Title), strings.Compare(a.Task.ID, b.Task.ID),
	} {
		if n != 0 {
			return n
		}
	}
	return 0
}

func (s State) onDates(from, to Day, f Filter, now time.Time, visit func(Task, Day, Status)) {
	for _, t := range s.Tasks {
		if !f.MatchesCategory(t.CategoryID) {
			continue
		}
		for d := t.NextDate(from); d != "" && d <= to; d = t.NextDate(d.Add(1)) {
			if t.cleanedOn(d) {
				continue
			}
			if status := t.effectiveStatus(d, now); f.matchesStatus(status) {
				visit(t, d, status)
			}
		}
	}
}

func (s State) OnDate(day Day, f Filter, now time.Time) []Occurrence {
	var out []Occurrence
	s.onDates(day, day, f, now, func(t Task, d Day, status Status) {
		out = append(out, Occurrence{t, d, status})
	})
	sortOccurrences(out)
	return out
}

func (s State) DayCounts(from, to Day, f Filter, now time.Time) map[Day]int {
	out := make(map[Day]int)
	s.onDates(from, to, f, now, func(_ Task, day Day, _ Status) { out[day]++ })
	return out
}

// Series is a repeating task shown in the series overview. It has no
// single date: Day is the representative date for actions and Ended reports
// whether the rule has no occurrences left on or after the reference date.
type Series struct {
	Task    Task
	Day     Day
	Status  Status
	Ended   bool
	History int
	Done    int
}

// SeriesList returns every repeating task matching f, ordered by title.
// A status filter applies to the representative occurrence only.
func (s State) SeriesList(today Day, f Filter) []Series {
	var out []Series
	for _, t := range s.Tasks {
		if !t.Repeats() || !f.MatchesCategory(t.CategoryID) {
			continue
		}
		day, ended := t.SeriesDate(today)
		item := Series{Task: t, Day: day, Ended: ended, History: len(t.History)}
		item.Status = t.statusOn(day)
		for _, status := range t.History {
			if status == Done {
				item.Done++
			}
		}
		if !f.matchesStatus(item.Status) {
			continue
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b Series) int {
		if n := strings.Compare(a.Task.Title, b.Task.Title); n != 0 {
			return n
		}
		return strings.Compare(a.Task.ID, b.Task.ID)
	})
	return out
}

// OnDates expands occurrences in one pass for a calendar range, inclusive.
// Each day's rows have the same order as OnDate's result.
func (s State) OnDates(from, to Day, f Filter, now time.Time) map[Day][]Occurrence {
	out := make(map[Day][]Occurrence)
	s.onDates(from, to, f, now, func(t Task, day Day, status Status) {
		out[day] = append(out[day], Occurrence{t, day, status})
	})
	for _, rows := range out {
		sortOccurrences(rows)
	}
	return out
}

func sortOccurrences(rows []Occurrence) {
	openFirst := func(s Status) int {
		if s.Closed() {
			return 1
		}
		return 0
	}
	slices.SortFunc(rows, func(a, b Occurrence) int {
		if n := openFirst(a.Status) - openFirst(b.Status); n != 0 {
			return n
		}
		if a.Day == "" && b.Day != "" {
			return 1
		}
		if a.Day != "" && b.Day == "" {
			return -1
		}
		for _, n := range [...]int{
			strings.Compare(string(a.Day), string(b.Day)), strings.Compare(a.Task.Clock, b.Task.Clock),
			strings.Compare(a.Task.Title, b.Task.Title), strings.Compare(a.Task.ID, b.Task.ID),
		} {
			if n != 0 {
				return n
			}
		}
		return 0
	})
}

func (s State) validateCategoryName(id, name string) error {
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.ContainsRune(name, 0) {
		return i18n.Error("validation.category.nameLength")
	}
	if name == DefaultCategoryName {
		return i18n.Error("validation.category.reservedName", DefaultCategoryName)
	}
	for _, c := range s.Categories {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return i18n.Error("validation.category.duplicateName")
		}
	}
	return nil
}

func (s State) validateTask(t Task) error {
	if strings.TrimSpace(t.Title) == "" || utf8.RuneCountInString(t.Title) > 120 || strings.ContainsRune(t.Title, 0) {
		return i18n.Error("validation.task.titleLength")
	}
	if utf8.RuneCountInString(t.Notes) > 4000 || strings.ContainsRune(t.Notes, 0) {
		return i18n.Error("validation.task.notesLength")
	}
	if t.CategoryID != "" && s.categoryIndex(t.CategoryID) < 0 {
		return i18n.Error("validation.task.categoryNotFound")
	}
	if _, ok := s.lookupColor(t.ColorID); !ok {
		return i18n.Error("validation.task.colorNotFound")
	}
	if !slices.Contains(Statuses[:], t.Status) {
		return i18n.Error("validation.task.status")
	}
	if t.PreviousStatus != "" && (!validPreviousStatus(t.PreviousStatus) || t.Status != Done) {
		return i18n.Error("validation.task.previousStatus")
	}
	if _, ok := ParseDay(string(t.Start)); t.Start != "" && !ok {
		return i18n.Error("validation.task.date")
	}
	if t.Clock != "" && (t.Start == "" || !validClock(t.Clock)) {
		return i18n.Error("validation.task.time")
	}
	if err := t.Reminder.validate(t); err != nil {
		return err
	}
	if t.OverdueReminder != nil {
		if err := t.OverdueReminder.validate(); err != nil {
			return err
		}
		if t.Deadline == "" {
			return i18n.Error("validation.reminder.overdueDeadlineRequired")
		}
	}
	if t.AdvanceReminder != nil {
		if err := t.AdvanceReminder.validate(); err != nil {
			return err
		}
		if t.AdvanceReminder.Enabled && t.Clock == "" && t.Reminder.Clock == "" && t.Deadline == "" {
			// The lead is counted back from a task time, a fixed reminder time
			// or a deadline; without any of them it could never fire.
			return i18n.Error("validation.reminder.advanceAnchorRequired")
		}
	}
	if _, ok := ParseDay(string(t.Deadline)); t.Deadline != "" && !ok {
		return i18n.Error("validation.task.deadlineDate")
	}
	if t.DeadlineClock != "" {
		if t.Deadline == "" || !validClock(t.DeadlineClock) {
			return i18n.Error("validation.task.deadlineTime")
		}
	}
	if t.Repeats() && t.Deadline != "" {
		return i18n.Error("validation.task.recurringWithDeadline")
	}
	if r := t.DeadlineReceipt; r != nil {
		// ReminderTriggerUnix may outlive a disabled reminder; it is then
		// ignored and cleared on the next edit.
		if t.Deadline == "" || t.Repeats() || r.AnchorUnix <= 0 ||
			(r.ReminderTriggerUnix != 0 && r.ReminderTriggerUnix >= r.AnchorUnix) {
			return i18n.Error("validation.task.deadlineReceipt")
		}
	}
	r := t.Repeat
	if t.Repeats() {
		if t.Start == "" || r.Every < 1 || r.Every > 3650 {
			return i18n.Error("validation.task.repeatInterval")
		}
		if r.Weekdays > 127 || (r.Weekdays != 0 && r.Unit != Weekly) {
			return i18n.Error("validation.task.repeatWeekdays")
		}
		if r.Until != "" {
			if _, ok := ParseDay(string(r.Until)); !ok || r.Until < t.Start {
				return i18n.Error("validation.task.repeatEnd")
			}
		}
		if t.NextDate(t.Start) == "" {
			return i18n.Error("validation.task.repeatNoDates")
		}
	}
	for day, status := range t.History {
		if !t.Repeats() || !t.occursOn(day) || !slices.Contains(Statuses[:], status) || t.cleanedOn(day) {
			return i18n.Error("validation.task.repeatHistory")
		}
	}
	for day, status := range t.PreviousHistory {
		if !t.Repeats() || !t.occursOn(day) || !validPreviousStatus(status) || t.History[day] != Done {
			return i18n.Error("validation.task.previousStatus")
		}
	}
	for day := range t.Cleaned {
		if !t.Repeats() || !t.occursOn(day) {
			return i18n.Error("validation.task.repeatHistory")
		}
	}
	for day, at := range t.CompletedHistory {
		if !t.Repeats() || !t.occursOn(day) || t.History[day] != Done || at < 0 {
			return i18n.Error("validation.task.repeatHistory")
		}
	}
	if t.CompletedAt < 0 || t.CompletedAt > 0 && (t.Repeats() || t.Status != Done) {
		return i18n.Error("validation.task.previousStatus")
	}
	return t.validateSubtasks()
}

func (s State) validate() error {
	if s.Version != 1 {
		return i18n.Error("validation.version")
	}
	for _, action := range [...]Action{s.Settings.SingleClick, s.Settings.RightClick, s.Settings.DoubleClick, s.Settings.WheelClick, s.Settings.WheelDoubleClick} {
		if !slices.Contains(Actions[:], action) {
			return i18n.Error("validation.settings.mouseAction")
		}
	}
	for _, action := range [...]Action{s.Settings.BlankClick, s.Settings.BlankDoubleClick} {
		if !slices.Contains(BlankActions[:], action) {
			return i18n.Error("validation.settings.blankMouseAction")
		}
	}
	if n := s.Settings.ScheduleDays; n < 1 || n > MaxScheduleDays {
		return i18n.Error("validation.settings.scheduleDays", MaxScheduleDays)
	}
	if err := s.Settings.CalendarHolidayYears.Validate(); err != nil {
		return err
	}
	if n := s.Settings.EffectiveFontSize(); n < MinFontSize || n > MaxFontSize {
		return i18n.Error("validation.settings.fontSize", MinFontSize, MaxFontSize)
	}
	if n := s.Settings.ChecklistMinColumns; n != 0 && (n < MinChecklistMinColumns || n > MaxChecklistMinColumns) {
		return i18n.Error("validation.settings.checklistMinColumns", MinChecklistMinColumns, MaxChecklistMinColumns)
	}
	if n := s.Settings.CompletedCleanupMinutes; n != 0 && (n < MinCompletedCleanupMinutes || n > MaxCompletedCleanupMinutes) {
		return i18n.Error("validation.settings.completedCleanupMinutes", MinCompletedCleanupMinutes, MaxCompletedCleanupMinutes)
	}
	if !slices.Contains(TaskSorts[:], s.Settings.TaskSort) {
		return i18n.Error("validation.settings.taskSort")
	}
	for id, width := range s.Settings.ColumnWidths {
		if width < MinColumnWidth || width > MaxColumnWidth {
			return i18n.Error("validation.settings.columnWidth", MinColumnWidth, MaxColumnWidth)
		}
		// The empty ID is the 未分类 column; any other ID must exist.
		if id != "" && s.categoryIndex(id) < 0 {
			return i18n.Error("validation.settings.columnCategory")
		}
	}
	switch s.Settings.FontStyle {
	case FontSystem, FontYaHei, FontYaHeiBold, FontDengXian, FontSimSun:
	default:
		return i18n.Error("validation.settings.fontStyle")
	}
	if err := s.Settings.Robot.Validate(); err != nil {
		return err
	}
	if o := s.Settings.OverdueReminder; o != nil {
		if err := o.validate(); err != nil {
			return err
		}
	}
	if a := s.Settings.AdvanceReminder; a != nil {
		if err := a.validate(); err != nil {
			return err
		}
	}
	if id := s.Settings.Language; id != "" && !i18n.ValidLocale(id) {
		return i18n.Error("validation.settings.language")
	}
	if err := s.Settings.validateThemes(); err != nil {
		return err
	}
	if err := s.validateCustomColors(); err != nil {
		return err
	}
	categoryIDs := make(map[string]bool)
	for _, c := range s.Categories {
		if c.ID == "" || categoryIDs[c.ID] {
			return i18n.Error("validation.category.id")
		}
		categoryIDs[c.ID] = true
		if err := s.validateCategoryName(c.ID, c.Name); err != nil {
			return err
		}
	}
	taskIDs := make(map[string]bool)
	for _, t := range s.Tasks {
		if t.ID == "" || taskIDs[t.ID] {
			return i18n.Error("validation.task.id")
		}
		taskIDs[t.ID] = true
		if err := s.validateTask(t); err != nil {
			return err
		}
	}
	return nil
}
