package tasks

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
)

// Subtask is a named checklist item. A one-off task stores its status under
// the empty day; a repeating task tracks status on each occurrence date.
// Missing entries are Pending.
type Subtask struct {
	ID            string                  `json:"id"`
	Title         string                  `json:"title"`
	Statuses      map[Day]Status          `json:"statuses,omitempty"`
	Start         Day                     `json:"start,omitempty"`
	Clock         string                  `json:"time,omitempty"`
	Deadline      Day                     `json:"deadline,omitempty"`
	DeadlineClock string                  `json:"deadlineTime,omitempty"`
	Reminder      ReminderOptions         `json:"reminder,omitzero"`
	Receipts      map[Day]ReminderReceipt `json:"reminderReceipts,omitempty"`
}

// UnmarshalJSON reads the legacy completed map (a set of done dates) as Done
// statuses, so older JSON data keeps its checked subtasks.
func (s *Subtask) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID            string                  `json:"id"`
		Title         string                  `json:"title"`
		Statuses      map[Day]Status          `json:"statuses,omitempty"`
		Completed     map[Day]json.RawMessage `json:"completed,omitempty"`
		Start         Day                     `json:"start,omitempty"`
		Clock         string                  `json:"time,omitempty"`
		Deadline      Day                     `json:"deadline,omitempty"`
		DeadlineClock string                  `json:"deadlineTime,omitempty"`
		Reminder      ReminderOptions         `json:"reminder,omitempty"`
		Receipts      map[Day]ReminderReceipt `json:"reminderReceipts,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	s.ID, s.Title, s.Statuses = raw.ID, raw.Title, nil
	s.Start, s.Clock = raw.Start, raw.Clock
	s.Deadline, s.DeadlineClock, s.Reminder, s.Receipts = raw.Deadline, raw.DeadlineClock, raw.Reminder, raw.Receipts
	for day, status := range raw.Statuses {
		if status != "" && status != Pending {
			s.setStatus(day, status)
		}
	}
	for day := range raw.Completed {
		if s.Statuses[day] == "" {
			s.setStatus(day, Done)
		}
	}
	return nil
}

func (t Task) subtaskDay(day Day) Day {
	if !t.Repeats() {
		return ""
	}
	return day
}

func (o Occurrence) SubtaskStatus(item Subtask) Status {
	if status := item.Statuses[o.Task.subtaskDay(o.Day)]; status != "" {
		return status
	}
	return Pending
}

func (o Occurrence) SubtaskDone(item Subtask) bool {
	return o.SubtaskStatus(item) == Done
}

func (o Occurrence) SubtaskProgress() (done, total int) {
	for _, item := range o.Task.Subtasks {
		if o.SubtaskDone(item) {
			done++
		}
	}
	return done, len(o.Task.Subtasks)
}

// SetSubtaskStatus changes only the selected item's status on this
// occurrence, never the parent task's status or reminder receipts.
func (s *State) SetSubtaskStatus(ref Ref, id string, status Status) error {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) || s.Tasks[i].cleanedOn(ref.Day) {
		return i18n.Error("validation.task.occurrenceNotFound")
	}
	if !slices.Contains(Statuses[:], status) {
		return i18n.Error("validation.subtask.status")
	}
	t := &s.Tasks[i]
	for j := range t.Subtasks {
		if item := &t.Subtasks[j]; item.ID == id {
			item.setStatus(t.subtaskDay(ref.Day), status)
			return nil
		}
	}
	return i18n.Error("validation.subtask.notFound")
}

// SetSubtaskDone keeps the checkbox behavior: checked is Done and unchecked
// is Pending.
func (s *State) SetSubtaskDone(ref Ref, id string, done bool) error {
	status := Pending
	if done {
		status = Done
	}
	return s.SetSubtaskStatus(ref, id, status)
}

func (s *Subtask) setStatus(day Day, status Status) {
	if status == "" || status == Pending {
		delete(s.Statuses, day)
		if len(s.Statuses) == 0 {
			s.Statuses = nil
		}
		return
	}
	if s.Statuses == nil {
		s.Statuses = make(map[Day]Status)
	}
	s.Statuses[day] = status
}

// EnsureSubtaskIDs assigns stable IDs to subtask definitions that were just
// added in an editor dialog, so their status can be edited before the task
// is saved.
func (t *Task) EnsureSubtaskIDs() error {
	for i := range t.Subtasks {
		if t.Subtasks[i].ID != "" {
			continue
		}
		id, err := newID()
		if err != nil {
			return err
		}
		t.Subtasks[i].ID = id
	}
	return nil
}

func subtaskDefinitions(items []Subtask) ([]Subtask, error) {
	var definitions []Subtask
	for _, item := range items {
		if item.ID == "" {
			id, err := newID()
			if err != nil {
				return nil, err
			}
			item.ID = id
		}
		item.Title = strings.TrimSpace(strings.ReplaceAll(item.Title, "\r\n", "\n"))
		item.Start = Day(strings.TrimSpace(string(item.Start)))
		item.Clock = strings.TrimSpace(item.Clock)
		item.Deadline = Day(strings.TrimSpace(string(item.Deadline)))
		item.DeadlineClock = strings.TrimSpace(item.DeadlineClock)
		item.Reminder.Clock = strings.TrimSpace(item.Reminder.Clock)
		// Statuses and receipts are owned by the occurrence actions
		// (SetSubtaskStatus / RecordReminder); PutTask keeps them by item ID
		// in keepSubtaskCompletion instead.
		definitions = append(definitions, Subtask{ID: item.ID, Title: item.Title,
			Start: item.Start, Clock: item.Clock, Deadline: item.Deadline, DeadlineClock: item.DeadlineClock, Reminder: item.Reminder})
	}
	return definitions, nil
}

// Keep statuses by stable item ID when a title or other task field changes.
// When crossing between one-off and repeating, carry only the matching date.
func (t *Task) keepSubtaskCompletion(old Task) {
	if len(t.Subtasks) == 0 || len(old.Subtasks) == 0 {
		return
	}
	previous := make(map[string]Subtask, len(old.Subtasks))
	for _, item := range old.Subtasks {
		previous[item.ID] = item
	}
	for i := range t.Subtasks {
		item := &t.Subtasks[i]
		prev := previous[item.ID]
		for day, status := range prev.Statuses {
			if !old.Repeats() && t.Repeats() {
				day = old.Start
			}
			if !old.Repeats() && !t.Repeats() || t.occursOn(day) {
				item.setStatus(t.subtaskDay(day), status)
			}
		}
		for day, receipt := range prev.Receipts {
			if !old.Repeats() && t.Repeats() {
				day = old.Start
			}
			if !old.Repeats() && !t.Repeats() || t.occursOn(day) {
				if item.Receipts == nil {
					item.Receipts = make(map[Day]ReminderReceipt)
				}
				item.Receipts[t.subtaskDay(day)] = receipt
			}
		}
		// Changing the parent's time, date or reminder time re-arms only the
		// reminders whose trigger actually moved.
		if prev.ID != "" && (prev.Start != item.Start || prev.Clock != item.Clock || prev.Deadline != item.Deadline || prev.DeadlineClock != item.DeadlineClock ||
			prev.Reminder != item.Reminder || old.Start != t.Start || old.Clock != t.Clock || old.Deadline != t.Deadline || old.DeadlineClock != t.DeadlineClock || old.Reminder.Clock != t.Reminder.Clock) {
			pruneSubtaskReceipts(*t, item)
		}
	}
}

// normalizeSubtaskSchedule clears subtask deadlines when the parent becomes a
// series and turns a deadline-based subtask reminder into a fixed-time one,
// because a series has no deadline. It is applied when a task is saved.
// A series child with only a clock override has no date of its own; when the
// parent is converted back to a one-off task, that override is materialized on
// the parent start date so the one-off schedule stays valid. Other one-off
// saves keep rejecting a clock override without a date.
func (t *Task) normalizeSubtaskSchedule(old *Task) {
	if !t.Repeats() {
		if old == nil || !old.Repeats() {
			return
		}
		for i := range t.Subtasks {
			item := &t.Subtasks[i]
			if item.Start == "" && item.Clock != "" {
				if t.Start != "" {
					item.Start = t.Start
				} else {
					item.Clock = ""
				}
			}
		}
		return
	}
	for i := range t.Subtasks {
		item := &t.Subtasks[i]
		item.Start = ""
		item.Deadline, item.DeadlineClock = "", ""
		if item.Reminder.Enabled && item.Reminder.Anchor == ReminderAnchorDeadline {
			clock := item.Reminder.Clock
			if clock == "" {
				clock = t.Clock
			}
			if _, ok := ParseClock(clock); !ok {
				clock = "09:00"
			}
			item.Reminder = ReminderOptions{Enabled: true, Delivery: item.Reminder.Delivery, Clock: clock}
		}
		pruneSubtaskReceipts(*t, item)
	}
}

// EffectiveSubtaskSchedule resolves each complete date/time schedule independently.
// Empty date and clock fields inherit the matching parent schedule; a non-empty
// date with an empty clock is intentionally date-only. For repeating tasks the
// occurrence day replaces the parent's start date, while the subtask clock can
// still override its time. The returned Task contains only effective schedule
// fields and the parent's repeat rule.
func (t Task) EffectiveSubtaskSchedule(item Subtask) Task {
	return t.effectiveSubtaskSchedule(item, t.Start)
}

// EffectiveSubtaskSchedule resolves timing for one concrete occurrence.
func (o Occurrence) EffectiveSubtaskSchedule(item Subtask) Task {
	return o.Task.effectiveSubtaskSchedule(item, o.Day)
}

func (t Task) effectiveSubtaskSchedule(item Subtask, occurrenceDay Day) Task {
	start, clock := item.Start, item.Clock
	if t.Repeats() {
		start = occurrenceDay
		if item.Clock == "" {
			clock = t.Clock
		}
	} else if item.Start == "" {
		start, clock = t.Start, t.Clock
	}
	deadline, deadlineClock := item.Deadline, item.DeadlineClock
	if item.Deadline == "" {
		deadline, deadlineClock = t.Deadline, t.DeadlineClock
	}
	return Task{Start: start, Clock: clock, Deadline: deadline, DeadlineClock: deadlineClock, Repeat: t.Repeat}
}

// ValidateSubtaskSchedule checks one subtask's start, deadline and reminder
// against its parent task. The effective start cannot precede the parent's start;
// clocks are compared only when both schedules specify one. Repeating tasks have
// no subtask deadline, and relative reminders use the effective subtask start.
func (t Task) ValidateSubtaskSchedule(item Subtask) error {
	return t.validateSubtaskSchedule(item, true, true)
}

// validateSubtaskDateOrder rejects a subtask whose explicit deadline precedes
// its explicit start date. Structural snapshot validation skips this so legacy
// inverted dates still load.
func validateSubtaskDateOrder(item Subtask) error {
	if item.Start != "" && item.Deadline != "" && item.Deadline < item.Start {
		return i18n.Error("validation.subtask.dateOrder")
	}
	return nil
}

// validateSubtaskStartSchedulesAfter enforces the start boundary on new tasks,
// new children and explicit schedule edits, without blocking unrelated edits to
// legacy children. A parent start/time/repeat edit affects every child's boundary;
// editing one child's schedule must not revalidate unchanged legacy siblings.
// Loading a snapshot uses structural validation instead of this edit-time rule.
func (t Task) validateSubtaskStartSchedulesAfter(old *Task) error {
	checkAll := old == nil || t.Start != old.Start || t.Clock != old.Clock || t.Repeat != old.Repeat
	previous := make(map[string]Subtask)
	if !checkAll {
		for _, item := range old.Subtasks {
			previous[item.ID] = item
		}
	}
	for _, item := range t.Subtasks {
		prior, exists := previous[item.ID]
		if !checkAll && exists && item.Start == prior.Start && item.Clock == prior.Clock &&
			item.Deadline == prior.Deadline && item.DeadlineClock == prior.DeadlineClock && item.Reminder == prior.Reminder {
			continue
		}
		// Date order is a property of the child's own bounds; only a new child
		// or one whose own dates changed can introduce an inversion. Parent date
		// edits leave legacy inverted children alone unless RescheduleTask
		// normalizes them first.
		if !exists || item.Start != prior.Start || item.Deadline != prior.Deadline {
			if err := validateSubtaskDateOrder(item); err != nil {
				return err
			}
		}
		if err := t.validateSubtaskStart(item); err != nil {
			return err
		}
	}
	return nil
}

func (t Task) validateSubtaskStart(item Subtask) error {
	resolved := t.EffectiveSubtaskSchedule(item)
	if t.Start != "" && resolved.Start != "" &&
		(resolved.Start < t.Start || resolved.Start == t.Start && t.Clock != "" && resolved.Clock != "" && resolved.Clock < t.Clock) {
		return i18n.Error("validation.subtask.startBeforeParent")
	}
	return nil
}

func (t Task) validateSubtaskSchedule(item Subtask, enforceParentStart, enforceOrder bool) error {
	if _, ok := ParseDay(string(item.Start)); item.Start != "" && !ok {
		return i18n.Error("validation.task.date")
	}
	if item.Clock != "" && (item.Start == "" && !t.Repeats() || !validClock(item.Clock)) {
		return i18n.Error("validation.task.time")
	}
	if t.Repeats() && item.Start != "" {
		return i18n.Error("validation.task.date")
	}
	if _, ok := ParseDay(string(item.Deadline)); item.Deadline != "" && !ok {
		return i18n.Error("validation.task.deadlineDate")
	}
	if item.DeadlineClock != "" && (item.Deadline == "" || !validClock(item.DeadlineClock)) {
		return i18n.Error("validation.task.deadlineTime")
	}
	if t.Repeats() && item.Deadline != "" {
		return i18n.Error("validation.task.recurringWithDeadline")
	}
	if enforceOrder {
		if err := validateSubtaskDateOrder(item); err != nil {
			return err
		}
	}
	resolved := t.EffectiveSubtaskSchedule(item)
	if enforceParentStart {
		if err := t.validateSubtaskStart(item); err != nil {
			return err
		}
	}
	anchor := Task{Start: resolved.Start, Clock: resolved.Clock, Deadline: resolved.Deadline, Repeat: t.Repeat}
	return item.Reminder.validate(anchor)
}

func (t Task) validateSubtasks() error {
	seen := make(map[string]bool, len(t.Subtasks))
	for i, item := range t.Subtasks {
		if item.ID == "" || seen[item.ID] || strings.ContainsRune(item.ID, 0) {
			return i18n.Error("validation.subtask.id")
		}
		seen[item.ID] = true
		if strings.TrimSpace(item.Title) == "" || utf8.RuneCountInString(item.Title) > 120 || strings.ContainsAny(item.Title, "\x00\r") {
			return i18n.Error("validation.subtask.titleLength", i+1)
		}
		if err := t.validateSubtaskSchedule(item, false, false); err != nil {
			return err
		}
		for day, status := range item.Statuses {
			if t.Repeats() && !t.occursOn(day) || !t.Repeats() && day != "" {
				return i18n.Error("validation.subtask.completionDate")
			}
			if status == Pending || !slices.Contains(Statuses[:], status) {
				return i18n.Error("validation.subtask.status")
			}
		}
		for day := range item.Receipts {
			if t.Repeats() && (!t.occursOn(day) || t.cleanedOn(day)) || !t.Repeats() && day != "" {
				return i18n.Error("validation.subtask.completionDate")
			}
		}
	}
	return nil
}

// SubtaskReminderDay returns the day key a subtask receipt is stored under
// for an occurrence date: empty for a one-off task, the date for a series.
func (t Task) SubtaskReminderDay(day Day) Day { return t.subtaskDay(day) }

// subtaskReminderOn builds the configured reminder for one subtask on the
// given occurrence day. Fixed clocks and relative reminders follow the
// occurrence day; deadline reminders use the subtask's own deadline and are
// only valid for one-off tasks.
func (t Task) subtaskReminderOn(item Subtask, d Day, loc *time.Location) Reminder {
	r := item.Reminder
	schedule := t.effectiveSubtaskSchedule(item, d)
	if !r.Enabled || item.ID == "" {
		return Reminder{}
	}
	var anchor, deadline time.Time
	lead := r.LeadMinutes
	deadlineDateOnly := false
	switch {
	case r.Anchor == ReminderAnchorDeadline:
		clock := schedule.DeadlineClock
		if clock == "" {
			clock = defaultDeadlineClock
		}
		anchor = clockOn(schedule.Deadline, clock, loc)
		deadline = t.subtaskDeadlineAt(schedule, loc)
		deadlineDateOnly = schedule.DeadlineClock == ""
	case r.Clock != "":
		anchor = clockOn(schedule.Start, r.Clock, loc)
		lead = 0
	default:
		anchor = clockOn(schedule.Start, schedule.Clock, loc)
	}
	if anchor.IsZero() {
		return Reminder{}
	}
	trigger := anchor.Add(-time.Duration(lead) * time.Minute)
	refDay := d
	if !t.Repeats() {
		refDay = t.Start
	}
	return Reminder{
		Key: ReminderKey{Ref: Ref{t.ID, refDay}, SubtaskID: item.ID,
			DueUnix: anchor.Unix(), LeadMinutes: lead},
		Title:            t.Title + " · " + item.Title,
		Due:              clockOn(schedule.Start, schedule.Clock, loc),
		Deadline:         deadline,
		DeadlineDateOnly: deadlineDateOnly,
		Trigger:          trigger,
	}
}

// subtaskDeadlineAt is the end of a subtask's deadline day unless it sets a
// time, matching Task.DeadlineAt.
func (t Task) subtaskDeadlineAt(item Task, loc *time.Location) time.Time {
	clock := item.DeadlineClock
	if clock == "" {
		clock = deadlineEndClock
	}
	return clockOn(item.Deadline, clock, loc)
}

// SubtaskReminderAt is the configured trigger for a subtask on this
// occurrence, or zero when the subtask has no reminder.
func (o Occurrence) SubtaskReminderAt(item Subtask, loc *time.Location) time.Time {
	if !o.Task.ReminderEnabledFor(item) {
		return time.Time{}
	}
	day := o.Day
	if !o.Task.Repeats() {
		day = o.Task.Start
	}
	return o.Task.subtaskReminderOn(item, day, loc).Trigger
}

// ReminderEnabledFor reports whether the subtask has a reminder configured.
func (t Task) ReminderEnabledFor(item Subtask) bool { return item.Reminder.Enabled }

// subtaskDueReminders returns the due subtask reminders of a task at now.
func (s State) subtaskDueReminders(t Task, now time.Time) []Reminder {
	loc := now.Location()
	var out []Reminder
	for _, item := range t.Subtasks {
		r := item.Reminder
		if !r.Enabled || item.ID == "" {
			continue
		}
		var candidates []Day
		effective := t.EffectiveSubtaskSchedule(item)
		if r.Anchor == ReminderAnchorDeadline {
			if t.Repeats() || effective.Deadline == "" {
				continue
			}
			candidates = []Day{t.Start}
		} else {
			if t.Start == "" && t.Repeats() {
				continue
			}
			through := DayOf(now.Add(time.Duration(r.LeadMinutes) * time.Minute))
			if d := func() Day {
				if !t.Repeats() {
					return effective.Start
				}
				return t.PrevDate(through)
			}(); d != "" {
				candidates = append(candidates, d)
				if now.Before(t.subtaskReminderOn(item, d, loc).Trigger) {
					if prev := t.PrevDate(d.Add(-1)); prev != "" {
						candidates = []Day{prev}
					} else {
						candidates = nil
					}
				}
			}
		}
		for _, d := range candidates {
			if t.Repeats() && d == "" || t.cleanedOn(d) || t.statusOn(d).Closed() {
				continue
			}
			row := occurrence(t, d, now)
			if row.SubtaskStatus(item).Closed() {
				continue
			}
			rem := t.subtaskReminderOn(item, d, loc)
			if rem.Trigger.IsZero() || now.Before(rem.Trigger) {
				continue
			}
			receipt := item.Receipts[t.subtaskDay(d)]
			if !receipt.matches(rem.Key) {
				receipt = ReminderReceipt{}
			}
			rem.ShowLocal = r.Delivery != ReminderDingTalk && !receipt.Acknowledged
			rem.Push = r.Delivery != ReminderDesktop && s.Settings.Robot.Enabled && !receipt.Pushed
			if rem.ShowLocal || rem.Push {
				out = append(out, rem)
			}
		}
	}
	return out
}

// SetSubtaskTiming atomically updates a subtask's start, due and reminder schedule.
// Empty date/time fields inherit the matching parent schedule as independent pairs.
func (s *State) SetSubtaskTiming(taskID, id string, start Day, clock string, deadline Day, deadlineClock string, reminder ReminderOptions) error {
	i := s.taskIndex(taskID)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	t := &s.Tasks[i]
	j := slices.IndexFunc(t.Subtasks, func(item Subtask) bool { return item.ID == id })
	if j < 0 {
		return i18n.Error("validation.subtask.notFound")
	}
	item := t.Subtasks[j]
	start = Day(strings.TrimSpace(string(start)))
	clock = strings.TrimSpace(clock)
	deadline = Day(strings.TrimSpace(string(deadline)))
	deadlineClock = strings.TrimSpace(deadlineClock)
	reminder.Clock = strings.TrimSpace(reminder.Clock)
	item.Start, item.Clock, item.Deadline, item.DeadlineClock, item.Reminder = start, clock, deadline, deadlineClock, reminder
	if err := t.ValidateSubtaskSchedule(item); err != nil {
		return err
	}
	if reflect.DeepEqual(t.Subtasks[j], item) {
		return nil
	}
	t.Subtasks[j] = item
	pruneSubtaskReceipts(*t, &t.Subtasks[j])
	return nil
}

// SetSubtaskSchedule retains the legacy deadline-only API while preserving the
// subtask's independent start schedule.
func (s *State) SetSubtaskSchedule(taskID, id string, deadline Day, deadlineClock string, reminder ReminderOptions) error {
	i := s.taskIndex(taskID)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	j := slices.IndexFunc(s.Tasks[i].Subtasks, func(item Subtask) bool { return item.ID == id })
	if j < 0 {
		return i18n.Error("validation.subtask.notFound")
	}
	item := s.Tasks[i].Subtasks[j]
	return s.SetSubtaskTiming(taskID, id, item.Start, item.Clock, deadline, deadlineClock, reminder)
}

// pruneSubtaskReceipts drops delivery records that no longer match the
// subtask's current schedule, so changing a time re-arms the reminder while
// an unrelated edit keeps acknowledgements. Each receipt is checked in the
// timezone in which it was recorded (legacy receipts use the local zone), so
// its DueUnix can be recomputed identically.
func pruneSubtaskReceipts(t Task, item *Subtask) {
	if len(item.Receipts) == 0 {
		return
	}
	for day, receipt := range item.Receipts {
		occurrenceDay := day
		if !t.Repeats() {
			occurrenceDay = t.Start
		}
		loc := receipt.location()
		key := t.subtaskReminderOn(*item, occurrenceDay, loc).Key
		if !item.Reminder.Enabled || key.DueUnix == 0 || !receipt.matches(key) {
			delete(item.Receipts, day)
		}
	}
	if len(item.Receipts) == 0 {
		item.Receipts = nil
	}
}
