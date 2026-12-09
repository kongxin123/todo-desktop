package tasks

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"todo-desktop/internal/dingtalk"
)

type Status string

const (
	Pending  Status = "pending"
	Active   Status = "active"
	Done     Status = "done"
	Canceled Status = "canceled"
)

var Statuses = [...]Status{Pending, Active, Done, Canceled}

func (s Status) Label() string {
	switch s {
	case Pending:
		return "待办"
	case Active:
		return "进行中"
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
)

var Actions = [...]Action{NoAction, ViewTask, EditTask, FinishTask, ToggleDone, StartTask}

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
	default:
		return "仅选择（不执行动作）"
	}
}

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const DefaultCategoryName = "未分类"

type Task struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Notes      string          `json:"notes,omitempty"`
	CategoryID string          `json:"categoryId,omitempty"`
	Start      Day             `json:"start,omitempty"`
	Clock      string          `json:"time,omitempty"`
	ColorID    string          `json:"color"`
	Repeat     Repeat          `json:"repeat"`
	Reminder   ReminderOptions `json:"reminder"`
	Subtasks   []Subtask       `json:"subtasks,omitempty"`

	Status   Status                  `json:"status"`
	History  map[Day]Status          `json:"occurrenceStatus,omitempty"`
	Receipts map[Day]ReminderReceipt `json:"reminderReceipts,omitempty"`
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
	if s := t.History[d]; s != "" {
		return s
	}
	return Pending
}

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
)

type Settings struct {
	SingleClick             Action          `json:"singleClick"`
	RightClick              Action          `json:"rightClick"`
	DoubleClick             Action          `json:"doubleClick"`
	DisableBlankDoubleClick bool            `json:"disableBlankDoubleClick,omitempty"` // Legacy name; controls both blank-area gestures.
	Robot                   dingtalk.Config `json:"dingtalk"`
	ScheduleDays            int             `json:"scheduleDays"`
}

type State struct {
	Version      int        `json:"version"`
	Categories   []Category `json:"categories"`
	Tasks        []Task     `json:"tasks"`
	Settings     Settings   `json:"settings"`
	CustomColors []Color    `json:"customColors,omitempty"`
}

func DefaultState() State {
	return State{Version: 1, Settings: Settings{
		SingleClick: ViewTask, RightClick: EditTask, DoubleClick: FinishTask, ScheduleDays: DefaultScheduleDays,
	}}
}

func (s State) clone() State {
	s.Categories = slices.Clone(s.Categories)
	s.CustomColors = slices.Clone(s.CustomColors)
	s.Tasks = slices.Clone(s.Tasks)
	for i := range s.Tasks {
		t := &s.Tasks[i]
		t.History = maps.Clone(t.History)
		t.Receipts = maps.Clone(t.Receipts)
		t.Subtasks = slices.Clone(t.Subtasks)
		for i := range t.Subtasks {
			t.Subtasks[i].Completed = maps.Clone(t.Subtasks[i].Completed)
		}
	}
	return s
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("无法生成唯一编号")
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
			return errors.New("分类不存在")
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
		return errors.New("分类不存在，或不可排序")
	}
	if position < 0 || position >= len(s.Categories) {
		return errors.New("分类排序位置无效")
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
		return errors.New("分类不存在，或不可删除")
	}
	s.Categories = slices.Delete(s.Categories, i, i+1)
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
	t.Title = strings.TrimSpace(t.Title)
	t.Status, t.History, t.Receipts = Pending, nil, nil
	items, err := subtaskDefinitions(t.Subtasks)
	if err != nil {
		return err
	}
	t.Subtasks = items
	if err := s.validateTask(t); err != nil {
		return err
	}
	if t.ID == "" {
		id, err := newID()
		if err != nil {
			return err
		}
		t.ID = id
		s.Tasks = append(s.Tasks, t)
		return nil
	}
	i := s.taskIndex(t.ID)
	if i < 0 {
		return errors.New("任务不存在")
	}
	old := s.Tasks[i]
	switch {
	case t.Repeats() && old.Repeats():
		t.History = old.History
		maps.DeleteFunc(t.History, func(day Day, _ Status) bool { return !t.occursOn(day) })
	case t.Repeats():
		if old.Status != Pending && t.occursOn(old.Start) {
			t.History = map[Day]Status{old.Start: old.Status}
		}
	case old.Repeats():
		t.Status = old.statusOn(t.Start)
	default:
		t.Status = old.Status
	}
	if t.Clock == old.Clock && t.Reminder == old.Reminder {
		t.Receipts = old.Receipts
		maps.DeleteFunc(t.Receipts, func(day Day, _ ReminderReceipt) bool { return !t.occursOn(day) })
	}
	t.keepSubtaskCompletion(old)
	s.Tasks[i] = t
	return nil
}

// MoveTask changes only a task's category, for all its occurrences.
// An empty categoryID moves the task to 未分类.
func (s *State) MoveTask(id, categoryID string) error {
	i := s.taskIndex(id)
	if i < 0 {
		return errors.New("任务不存在")
	}
	if categoryID != "" && s.categoryIndex(categoryID) < 0 {
		return errors.New("分类不存在")
	}
	s.Tasks[i].CategoryID = categoryID
	return nil
}

func (s *State) DeleteTask(id string) error {
	i := s.taskIndex(id)
	if i < 0 {
		return errors.New("任务不存在")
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

func occurrence(t Task, day Day) Occurrence { return Occurrence{t, day, t.statusOn(day)} }

func (s State) Occurrence(ref Ref) (Occurrence, bool) {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) {
		return Occurrence{}, false
	}
	return occurrence(s.Tasks[i], ref.Day), true
}

func (s *State) SetStatus(ref Ref, status Status) error {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) {
		return errors.New("这一次任务已不存在")
	}
	if !slices.Contains(Statuses[:], status) {
		return errors.New("任务状态无效")
	}
	t := &s.Tasks[i]
	if !t.Repeats() {
		t.Status = status
	} else {
		// Keep an explicitly reopened occurrence in the checklist, even
		// when its date is no longer the current item of the series.
		if t.History == nil {
			t.History = make(map[Day]Status)
		}
		t.History[ref.Day] = status
	}
	return nil
}

type Filter struct {
	CategoryID string
	ByCategory bool
	Status     Status
}

func (f Filter) matchesTask(t Task) bool     { return !f.ByCategory || f.CategoryID == t.CategoryID }
func (f Filter) matchesStatus(s Status) bool { return f.Status == "" || f.Status == s }

// Checklist includes all one-off tasks, a current item per series, and any
// occurrences with explicitly set statuses. The calendar expands every date.
func (s State) Checklist(today Day, f Filter) []Occurrence {
	var out []Occurrence
	for _, t := range s.Tasks {
		if !f.matchesTask(t) {
			continue
		}
		appendOn := func(d Day) {
			if o := occurrence(t, d); f.matchesStatus(o.Status) {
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
		if day != "" && t.History[day] == "" {
			appendOn(day)
		}
	}
	sortOccurrences(out)
	return out
}

func (s State) onDates(from, to Day, f Filter, visit func(Task, Day, Status)) {
	for _, t := range s.Tasks {
		if !f.matchesTask(t) {
			continue
		}
		for d := t.NextDate(from); d != "" && d <= to; d = t.NextDate(d.Add(1)) {
			if status := t.statusOn(d); f.matchesStatus(status) {
				visit(t, d, status)
			}
		}
	}
}

func (s State) OnDate(day Day, f Filter) []Occurrence {
	var out []Occurrence
	s.onDates(day, day, f, func(t Task, d Day, status Status) {
		out = append(out, Occurrence{t, d, status})
	})
	sortOccurrences(out)
	return out
}

func (s State) DayCounts(from, to Day, f Filter) map[Day]int {
	out := make(map[Day]int)
	s.onDates(from, to, f, func(_ Task, day Day, _ Status) { out[day]++ })
	return out
}

// OnDates expands occurrences in one pass for a calendar range, inclusive.
// Each day's rows have the same order as OnDate's result.
func (s State) OnDates(from, to Day, f Filter) map[Day][]Occurrence {
	out := make(map[Day][]Occurrence)
	s.onDates(from, to, f, func(t Task, day Day, status Status) {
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
		return errors.New("分类名称需填写 1–32 个字符")
	}
	if name == DefaultCategoryName {
		return errors.New("不能使用预留的分类名称「未分类」")
	}
	for _, c := range s.Categories {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return errors.New("已存在同名分类")
		}
	}
	return nil
}

func (s State) validateTask(t Task) error {
	if strings.TrimSpace(t.Title) == "" || utf8.RuneCountInString(t.Title) > 120 || strings.ContainsRune(t.Title, 0) {
		return errors.New("任务名称需填写 1–120 个字符")
	}
	if utf8.RuneCountInString(t.Notes) > 4000 || strings.ContainsRune(t.Notes, 0) {
		return errors.New("任务备注不能超过 4000 个字符")
	}
	if t.CategoryID != "" && s.categoryIndex(t.CategoryID) < 0 {
		return errors.New("找不到任务对应的分类")
	}
	if _, ok := s.lookupColor(t.ColorID); !ok {
		return errors.New("找不到任务对应的颜色")
	}
	if !slices.Contains(Statuses[:], t.Status) {
		return errors.New("任务状态无效")
	}
	if _, ok := ParseDay(string(t.Start)); t.Start != "" && !ok {
		return errors.New("日期需填写有效的 YYYY-MM-DD（1900–9999 年）")
	}
	if t.Clock != "" {
		clock, err := time.Parse("15:04", t.Clock)
		if err != nil || clock.Format("15:04") != t.Clock || t.Start == "" {
			return errors.New("填写时间时必须有日期，时间格式为 HH:MM（24 小时制）")
		}
	}
	if t.Reminder.Enabled && (t.Start == "" || t.Clock == "") {
		return errors.New("开启强制提醒前，请填写日期和时间")
	}
	if t.Reminder.LeadMinutes < 0 || t.Reminder.LeadMinutes > MaxLeadMinutes {
		return fmt.Errorf("提前时间须在 0–%d 分钟内", MaxLeadMinutes)
	}
	r := t.Repeat
	if t.Repeats() {
		if t.Start == "" || r.Every < 1 || r.Every > 3650 {
			return errors.New("周期任务需要起始日期，重复间隔应为 1–3650")
		}
		if r.Weekdays > 127 || (r.Weekdays != 0 && r.Unit != Weekly) {
			return errors.New("每周指定的星期无效")
		}
		if r.Until != "" {
			if _, ok := ParseDay(string(r.Until)); !ok || r.Until < t.Start {
				return errors.New("结束日期格式为 YYYY-MM-DD，且不能早于起始日期")
			}
		}
		if t.NextDate(t.Start) == "" {
			return errors.New("此周期设置未产生任何任务日期，请检查重复规则和结束日期")
		}
	}
	for day, status := range t.History {
		if !t.Repeats() || !t.occursOn(day) || !slices.Contains(Statuses[:], status) {
			return errors.New("周期任务的状态记录无效")
		}
	}
	return t.validateSubtasks()
}

func (s State) validate() error {
	if s.Version != 1 {
		return errors.New("不支持的数据版本")
	}
	for _, action := range [...]Action{s.Settings.SingleClick, s.Settings.RightClick, s.Settings.DoubleClick} {
		if !slices.Contains(Actions[:], action) {
			return errors.New("鼠标动作设置无效")
		}
	}
	if n := s.Settings.ScheduleDays; n < 1 || n > MaxScheduleDays {
		return fmt.Errorf("周期日程显示天数应为 1–%d 天", MaxScheduleDays)
	}
	if err := s.Settings.Robot.Validate(); err != nil {
		return err
	}
	if err := s.validateCustomColors(); err != nil {
		return err
	}
	categoryIDs := make(map[string]bool)
	for _, c := range s.Categories {
		if c.ID == "" || categoryIDs[c.ID] {
			return errors.New("分类编号缺失或重复")
		}
		categoryIDs[c.ID] = true
		if err := s.validateCategoryName(c.ID, c.Name); err != nil {
			return err
		}
	}
	taskIDs := make(map[string]bool)
	for _, t := range s.Tasks {
		if t.ID == "" || taskIDs[t.ID] {
			return errors.New("任务编号缺失或重复")
		}
		taskIDs[t.ID] = true
		if err := s.validateTask(t); err != nil {
			return err
		}
	}
	return nil
}
