package tasks

import (
	"slices"
	"strings"
	"time"

	"todo-desktop/internal/i18n"
)

const MaxLeadMinutes = 7 * 24 * 60
const clockLayout = "15:04"

// A deadline without a time ends at 23:59. Reminders and the automatic
// deadline-day alert use 09:00 instead, so a date-only deadline still
// produces a useful morning reminder.
const (
	defaultDeadlineClock = "09:00"
	deadlineEndClock     = "23:59"
)

type ReminderDelivery string

const (
	// The zero value preserves existing tasks: desktop plus DingTalk when configured.
	ReminderBoth     ReminderDelivery = ""
	ReminderDesktop  ReminderDelivery = "desktop"
	ReminderDingTalk ReminderDelivery = "dingtalk"
)

func (d ReminderDelivery) Label() string {
	switch d {
	case ReminderDesktop:
		return "桌面弹窗并响铃"
	case ReminderDingTalk:
		return "仅钉钉推送"
	default:
		return "桌面 + 钉钉推送"
	}
}

// ReminderAnchor selects what a reminder counts back from. The zero value is
// the original behavior: the task time, or the fixed reminder clock.
type ReminderAnchor string

const (
	ReminderAnchorTask     ReminderAnchor = ""
	ReminderAnchorDeadline ReminderAnchor = "deadline"
)

type ReminderOptions struct {
	Enabled     bool             `json:"enabled"`
	Anchor      ReminderAnchor   `json:"anchor,omitempty"`
	LeadMinutes int              `json:"leadMinutes,omitempty"`
	Clock       string           `json:"clock,omitempty"` // Local HH:MM on each occurrence day; empty follows the task time.
	Delivery    ReminderDelivery `json:"delivery,omitempty"`
}

// ScheduleClock returns the local time that places a recurring occurrence on
// the schedule: the task's own time, or the fixed reminder time when the task
// has none. The second result reports that the time comes from the reminder.
func (t Task) ScheduleClock() (clock string, fromReminder bool) {
	if t.Clock != "" {
		return t.Clock, false
	}
	if t.Reminder.Enabled && t.Reminder.Clock != "" {
		return t.Reminder.Clock, true
	}
	return "", false
}

func validClock(value string) bool {
	clock, err := time.Parse(clockLayout, value)
	return err == nil && clock.Format(clockLayout) == value
}

// ParseClock validates a 24-hour time typed or chosen in the UI. It returns the
// canonical HH:MM form when the input is an exact, valid time.
func ParseClock(value string) (string, bool) {
	if !validClock(value) {
		return "", false
	}
	return value, true
}

func (r ReminderOptions) validate(t Task) error {
	switch r.Delivery {
	case ReminderBoth, ReminderDesktop, ReminderDingTalk:
	default:
		return i18n.Error("validation.reminder.delivery")
	}
	switch r.Anchor {
	case ReminderAnchorTask, ReminderAnchorDeadline:
	default:
		return i18n.Error("validation.reminder.anchor")
	}
	if r.LeadMinutes < 0 || r.LeadMinutes > MaxLeadMinutes {
		return i18n.Error("validation.reminder.leadMinutes", MaxLeadMinutes)
	}
	if r.Clock != "" {
		if !validClock(r.Clock) {
			return i18n.Error("validation.reminder.clock")
		}
		if r.LeadMinutes != 0 {
			return i18n.Error("validation.reminder.fixedTimeWithLead")
		}
		if r.Anchor == ReminderAnchorDeadline {
			return i18n.Error("validation.reminder.deadlineWithFixedTime")
		}
	}
	if !r.Enabled {
		return nil
	}
	if r.Anchor == ReminderAnchorDeadline {
		if t.Deadline == "" {
			return i18n.Error("validation.reminder.deadlineRequired")
		}
		if t.Repeats() {
			return i18n.Error("validation.reminder.deadlineRecurring")
		}
		if r.LeadMinutes == 0 {
			return i18n.Error("validation.reminder.deadlineLeadRequired")
		}
		return nil
	}
	if t.Start == "" {
		return i18n.Error("validation.reminder.taskDateRequired")
	}
	if r.Clock == "" && t.Clock == "" {
		return i18n.Error("validation.reminder.taskTimeRequired")
	}
	return nil
}

type ReminderReceipt struct {
	DueUnix      int64 `json:"dueUnix"`
	LeadMinutes  int   `json:"leadMinutes"`
	Acknowledged bool  `json:"acknowledged,omitempty"`
	Pushed       bool  `json:"pushed,omitempty"`
}

// DeadlineReceipt records delivery for the task's current deadline. AnchorUnix
// invalidates the whole receipt when the deadline date or time changes;
// ReminderTriggerUnix re-arms only the pre-deadline reminder when its lead
// changes.
type DeadlineReceipt struct {
	AnchorUnix          int64 `json:"anchorUnix"`
	ReminderTriggerUnix int64 `json:"reminderTriggerUnix,omitempty"`
	ReminderAck         bool  `json:"reminderAcknowledged,omitempty"`
	ReminderPushed      bool  `json:"reminderPushed,omitempty"`
	StrongAck           bool  `json:"strongAcknowledged,omitempty"`
}

type ReminderKind string

const (
	// The zero value is the original reminder tied to one task occurrence.
	OccurrenceReminder ReminderKind = ""
	DeadlineReminder   ReminderKind = "deadline"
	DeadlineStrong     ReminderKind = "deadline-strong"
)

type ReminderKey struct {
	Ref
	Kind ReminderKind
	// Keep the existing receipt format: the trigger is DueUnix minus the lead.
	// A fixed clock is its own anchor with zero lead, independent of Task.Clock.
	// For deadline reminders DueUnix is the deadline anchor time.
	DueUnix     int64
	LeadMinutes int
}

func (r ReminderReceipt) matches(k ReminderKey) bool {
	return k.Kind == OccurrenceReminder && r.DueUnix == k.DueUnix && r.LeadMinutes == k.LeadMinutes
}

type Reminder struct {
	Key              ReminderKey
	Title            string
	Due              time.Time // The optional task time, not necessarily the reminder time.
	Deadline         time.Time // The deadline instant, for deadline reminders.
	DeadlineDateOnly bool      // The deadline has no time, so it ends at the end of the day.
	Trigger          time.Time
	ShowLocal        bool
	Push             bool
}

func clockOn(d Day, value string, loc *time.Location) time.Time {
	clock, err := time.Parse(clockLayout, value)
	if d == "" || err != nil {
		return time.Time{}
	}
	date := d.CalendarTime()
	return time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
}

func (t Task) deadlineClockOr(fallback string) string {
	if t.DeadlineClock != "" {
		return t.DeadlineClock
	}
	return fallback
}

// DeadlineAt is the end of the deadline day unless the task sets a time.
func (t Task) DeadlineAt(loc *time.Location) time.Time {
	return clockOn(t.Deadline, t.deadlineClockOr(deadlineEndClock), loc)
}

// deadlineAnchor is when the deadline-day alert fires and the reference point
// for "before deadline" reminders.
func (t Task) deadlineAnchor(loc *time.Location) time.Time {
	return clockOn(t.Deadline, t.deadlineClockOr(defaultDeadlineClock), loc)
}

// StrongReminderAt is the automatic deadline-day alert time for this task.
func (t Task) StrongReminderAt(loc *time.Location) time.Time {
	return t.deadlineAnchor(loc)
}

func (t Task) Overdue(now time.Time) bool {
	if t.Deadline == "" || t.Status.Closed() {
		return false
	}
	deadline := t.DeadlineAt(now.Location())
	return !deadline.IsZero() && now.After(deadline)
}

// NextOverdueAt returns the earliest deadline among unfinished one-off tasks
// that has not passed at now, so the UI can refresh when a task turns overdue.
func (s State) NextOverdueAt(now time.Time) time.Time {
	var next time.Time
	loc := now.Location()
	for _, t := range s.Tasks {
		if t.Deadline == "" || t.Repeats() || t.Status.Closed() {
			continue
		}
		at := t.DeadlineAt(loc)
		if at.IsZero() || !now.Before(at) {
			continue
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next
}

func (t Task) reminderOn(d Day, loc *time.Location) Reminder {
	due := clockOn(d, t.Clock, loc)
	anchor, lead := due, t.Reminder.LeadMinutes
	if t.Reminder.Clock != "" {
		anchor, lead = clockOn(d, t.Reminder.Clock, loc), 0
	}
	if anchor.IsZero() {
		return Reminder{}
	}
	return Reminder{
		Key:   ReminderKey{Ref: Ref{t.ID, d}, DueUnix: anchor.Unix(), LeadMinutes: lead},
		Title: t.Title, Due: due, Trigger: anchor.Add(-time.Duration(lead) * time.Minute),
	}
}

func (t Task) deadlineReminderOn(loc *time.Location) Reminder {
	anchor := t.deadlineAnchor(loc)
	if anchor.IsZero() || !t.Reminder.Enabled || t.Reminder.Anchor != ReminderAnchorDeadline {
		return Reminder{}
	}
	lead := t.Reminder.LeadMinutes
	return Reminder{
		Key: ReminderKey{Ref: Ref{t.ID, t.Deadline}, Kind: DeadlineReminder,
			DueUnix: anchor.Unix(), LeadMinutes: lead},
		Title: t.Title, Due: clockOn(t.Start, t.Clock, loc), Deadline: t.DeadlineAt(loc),
		DeadlineDateOnly: t.DeadlineClock == "", Trigger: anchor.Add(-time.Duration(lead) * time.Minute),
	}
}

func (t Task) strongReminder(loc *time.Location) Reminder {
	anchor := t.deadlineAnchor(loc)
	if anchor.IsZero() {
		return Reminder{}
	}
	return Reminder{
		Key:   ReminderKey{Ref: Ref{t.ID, t.Deadline}, Kind: DeadlineStrong, DueUnix: anchor.Unix()},
		Title: t.Title, Due: clockOn(t.Start, t.Clock, loc), Deadline: t.DeadlineAt(loc),
		DeadlineDateOnly: t.DeadlineClock == "", Trigger: anchor,
	}
}

// ReminderAt is the configured trigger for this occurrence, or zero if disabled.
func (o Occurrence) ReminderAt(loc *time.Location) time.Time {
	if !o.Task.Reminder.Enabled {
		return time.Time{}
	}
	if o.Task.Reminder.Anchor == ReminderAnchorDeadline {
		return o.Task.deadlineReminderOn(loc).Trigger
	}
	return o.Task.reminderOn(o.Day, loc).Trigger
}

func (s State) DueReminders(now time.Time) []Reminder {
	var out []Reminder
	for _, t := range s.Tasks {
		if !t.Reminder.Enabled || t.Reminder.Anchor == ReminderAnchorDeadline {
			continue
		}
		// A lead can reach into a future occurrence day. Fixed reminders have no lead.
		through := DayOf(now.Add(time.Duration(t.Reminder.LeadMinutes) * time.Minute))
		d := t.PrevDate(through)
		if d == "" {
			continue
		}
		item := t.reminderOn(d, now.Location())
		// After shutdown or sleep, recover only the latest triggered occurrence.
		if now.Before(item.Trigger) {
			d = t.PrevDate(d.Add(-1))
			if d == "" {
				continue
			}
			item = t.reminderOn(d, now.Location())
		}
		if item.Trigger.IsZero() || t.statusOn(d).Closed() || now.Before(item.Trigger) {
			continue
		}
		receipt := t.Receipts[d]
		if !receipt.matches(item.Key) {
			receipt = ReminderReceipt{}
		}
		item.ShowLocal = t.Reminder.Delivery != ReminderDingTalk && !receipt.Acknowledged
		item.Push = t.Reminder.Delivery != ReminderDesktop && s.Settings.Robot.Enabled && !receipt.Pushed
		if item.ShowLocal || item.Push {
			out = append(out, item)
		}
	}
	sortReminders(out)
	return out
}

// DeadlineAlerts returns the configured pre-deadline reminder and the
// automatic strong alert for unfinished one-off tasks. The strong alert
// appears once on the deadline day at the deadline time, or at 09:00 when the
// deadline has no time.
func (s State) DeadlineAlerts(now time.Time) []Reminder {
	var out []Reminder
	loc := now.Location()
	today := DayOf(now)
	for _, t := range s.Tasks {
		if t.Deadline == "" || t.Repeats() || t.Status.Closed() {
			continue
		}
		anchor := t.deadlineAnchor(loc)
		if anchor.IsZero() {
			continue
		}
		var receipt DeadlineReceipt
		if r := t.DeadlineReceipt; r != nil && r.AnchorUnix == anchor.Unix() {
			receipt = *r
		}
		// The strong alert fires on the deadline day and, after the app was
		// closed then, once more on the first run past the deadline. It stays
		// acknowledged across restarts.
		if today >= t.Deadline && !now.Before(anchor) {
			if receipt.StrongAck {
				continue
			}
			item := t.strongReminder(loc)
			item.ShowLocal = true
			out = append(out, item)
			continue
		}
		// Once the strong alert was acknowledged, the earlier reminder does
		// not reappear later that day.
		if receipt.StrongAck {
			continue
		}
		if !t.Reminder.Enabled || t.Reminder.Anchor != ReminderAnchorDeadline {
			continue
		}
		item := t.deadlineReminderOn(loc)
		if item.Trigger.IsZero() || now.Before(item.Trigger) || !now.Before(anchor) {
			continue
		}
		// The receipt only applies while its recorded trigger still matches.
		reminderAck, reminderPushed := false, false
		if t.DeadlineReceipt != nil && t.DeadlineReceipt.AnchorUnix == anchor.Unix() &&
			t.DeadlineReceipt.ReminderTriggerUnix == item.Trigger.Unix() {
			reminderAck, reminderPushed = t.DeadlineReceipt.ReminderAck, t.DeadlineReceipt.ReminderPushed
		}
		item.ShowLocal = t.Reminder.Delivery != ReminderDingTalk && !reminderAck
		item.Push = t.Reminder.Delivery != ReminderDesktop && s.Settings.Robot.Enabled && !reminderPushed
		if item.ShowLocal || item.Push {
			out = append(out, item)
		}
	}
	sortReminders(out)
	return out
}

// DueNotifications merges occurrence reminders with deadline alerts in
// trigger order. The desktop UI shows the first local item and the push loop
// picks the first DingTalk item.
func (s State) DueNotifications(now time.Time) []Reminder {
	out := append(s.DueReminders(now), s.DeadlineAlerts(now)...)
	sortReminders(out)
	return out
}

func sortReminders(out []Reminder) {
	slices.SortFunc(out, func(a, b Reminder) int {
		if n := a.Trigger.Compare(b.Trigger); n != 0 {
			return n
		}
		return strings.Compare(a.Key.TaskID, b.Key.TaskID)
	})
}

var ErrStaleReminder = i18n.Error("validation.reminder.stale")

// RecordReminder keeps local acknowledgement and successful group delivery
// independent. A result from an old schedule cannot acknowledge a new one.
func (s *State) RecordReminder(key ReminderKey, acknowledged, pushed bool, loc *time.Location) error {
	i := s.taskIndex(key.TaskID)
	if i < 0 {
		return ErrStaleReminder
	}
	t := &s.Tasks[i]
	switch key.Kind {
	case DeadlineReminder:
		item := t.deadlineReminderOn(loc)
		if item.Key != key {
			return ErrStaleReminder
		}
		receipt := t.deadlineReceipt(item.Key.DueUnix)
		if receipt.ReminderTriggerUnix != item.Trigger.Unix() {
			receipt.ReminderTriggerUnix = item.Trigger.Unix()
			receipt.ReminderAck, receipt.ReminderPushed = false, false
		}
		receipt.ReminderAck = receipt.ReminderAck || acknowledged
		receipt.ReminderPushed = receipt.ReminderPushed || pushed
		t.DeadlineReceipt = &receipt
		return nil
	case DeadlineStrong:
		item := t.strongReminder(loc)
		if item.Key != key || t.Status.Closed() {
			return ErrStaleReminder
		}
		receipt := t.deadlineReceipt(item.Key.DueUnix)
		receipt.StrongAck = receipt.StrongAck || acknowledged
		t.DeadlineReceipt = &receipt
		return nil
	case OccurrenceReminder:
		if !t.Reminder.Enabled || !t.occursOn(key.Day) || key != t.reminderOn(key.Day, loc).Key {
			return ErrStaleReminder
		}
		if t.Receipts == nil {
			t.Receipts = make(map[Day]ReminderReceipt)
		}
		r := t.Receipts[key.Day]
		if !r.matches(key) {
			r = ReminderReceipt{DueUnix: key.DueUnix, LeadMinutes: key.LeadMinutes}
		}
		r.Acknowledged = r.Acknowledged || acknowledged
		r.Pushed = r.Pushed || pushed
		t.Receipts[key.Day] = r
		return nil
	default:
		return ErrStaleReminder
	}
}

func (t *Task) deadlineReceipt(anchorUnix int64) DeadlineReceipt {
	if r := t.DeadlineReceipt; r != nil && r.AnchorUnix == anchorUnix {
		return *r
	}
	return DeadlineReceipt{AnchorUnix: anchorUnix}
}
