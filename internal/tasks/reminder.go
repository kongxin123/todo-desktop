package tasks

import (
	"slices"
	"strings"
	"time"

	"todo-desktop/internal/i18n"
)

const MaxLeadMinutes = 7 * 24 * 60
const clockLayout = "15:04"

const (
	DefaultOverdueDesktopMinutes  = 4 * 60
	DefaultOverdueDingTalkMinutes = 24 * 60

	// MinReminderIntervalMinutes avoids a notification loop when a saved
	// interval is small. MaxReminderIntervalMinutes bounds the repeat interval
	// of overdue reminders. MaxAdvanceOffsets bounds the lead times per task.
	MinReminderIntervalMinutes = 5
	MaxReminderIntervalMinutes = 7 * 24 * 60
	MaxAdvanceOffsets          = 4
)

// DefaultOverdueOptions repeats the desktop notification every four hours and
// the DingTalk push once a day after a one-off task misses its deadline. The
// first repeat comes one interval after the deadline, so it never duplicates
// the deadline-day alert.
func DefaultOverdueOptions() OverdueOptions {
	return OverdueOptions{Enabled: true, DesktopMinutes: DefaultOverdueDesktopMinutes,
		DingTalkMinutes: DefaultOverdueDingTalkMinutes}
}

// DefaultAdvanceOptions ships the feature off with useful lead times; a task
// or Settings entry that enables it needs no further editing.
func DefaultAdvanceOptions() AdvanceOptions {
	return AdvanceOptions{Offsets: []int{3 * 24 * 60, 3 * 60}}
}

// OverdueOptions configures repeated reminders after a one-off deadline. A nil
// pointer on a task means "use the default"; a nil pointer in Settings means
// the same as DefaultOverdueOptions. A zero interval disables that channel.
type OverdueOptions struct {
	Enabled         bool `json:"enabled"`
	DesktopMinutes  int  `json:"desktopMinutes,omitempty"`
	DingTalkMinutes int  `json:"dingTalkMinutes,omitempty"`
}

// AdvanceOptions configures reminders before each occurrence. Offsets are
// minutes before the task time and must be unique. A zero offset is rejected.
type AdvanceOptions struct {
	Enabled bool  `json:"enabled"`
	Offsets []int `json:"offsets,omitempty"`
}

func validOverdueMinutes(n int) bool {
	return n == 0 || n >= MinReminderIntervalMinutes && n <= MaxReminderIntervalMinutes
}

func (o OverdueOptions) validate() error {
	if !validOverdueMinutes(o.DesktopMinutes) || !validOverdueMinutes(o.DingTalkMinutes) {
		return i18n.Error("validation.reminder.overdueInterval", MinReminderIntervalMinutes, MaxReminderIntervalMinutes)
	}
	if o.Enabled && o.DesktopMinutes == 0 && o.DingTalkMinutes == 0 {
		return i18n.Error("validation.reminder.overdueChannelRequired")
	}
	return nil
}

func validAdvanceOffsets(offsets []int) bool {
	if len(offsets) > MaxAdvanceOffsets {
		return false
	}
	seen := make(map[int]bool, len(offsets))
	for _, n := range offsets {
		if n <= 0 || n > MaxLeadMinutes || seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}

func (a AdvanceOptions) validate() error {
	if !validAdvanceOffsets(a.Offsets) {
		return i18n.Error("validation.reminder.advanceOffsets", MaxLeadMinutes, MaxLeadMinutes, MaxAdvanceOffsets)
	}
	if a.Enabled && len(a.Offsets) == 0 {
		return i18n.Error("validation.reminder.advanceOffsetsRequired")
	}
	return nil
}

// ValidateReminderDefaults checks the saved reminder defaults on their own,
// so the Settings dialog can point at the Reminders page before saving.
func (s Settings) ValidateReminderDefaults() error {
	if o := s.OverdueReminder; o != nil {
		if err := o.validate(); err != nil {
			return err
		}
	}
	if a := s.AdvanceReminder; a != nil {
		if err := a.validate(); err != nil {
			return err
		}
	}
	return nil
}

// EffectiveOverdueOptions resolves the saved default for overdue reminders.
func (s Settings) EffectiveOverdueOptions() OverdueOptions {
	if s.OverdueReminder != nil {
		return *s.OverdueReminder
	}
	return DefaultOverdueOptions()
}

// EffectiveAdvanceOptions resolves the saved default for advance reminders.
func (s Settings) EffectiveAdvanceOptions() AdvanceOptions {
	if s.AdvanceReminder != nil {
		return *s.AdvanceReminder
	}
	return DefaultAdvanceOptions()
}

// OverdueOptions resolves the policy for one task; a task that sets no
// override follows Settings.
func (s State) OverdueOptionsFor(t Task) OverdueOptions {
	if t.OverdueReminder != nil {
		return *t.OverdueReminder
	}
	return s.Settings.EffectiveOverdueOptions()
}

// AdvanceOptions resolves the advance policy for one task.
func (s State) AdvanceOptionsFor(t Task) AdvanceOptions {
	if t.AdvanceReminder != nil {
		return *t.AdvanceReminder
	}
	return s.Settings.EffectiveAdvanceOptions()
}

// OverdueReminderEnabled reports whether a task repeats reminders once it is
// overdue, for the details view and the reminder controls.
func (s State) OverdueReminderEnabled(t Task) bool {
	o := s.OverdueOptionsFor(t)
	return o.Enabled && (o.DesktopMinutes > 0 || o.DingTalkMinutes > 0)
}

// AdvanceReminderEnabled reports whether a task has advance reminders.
func (s State) AdvanceReminderEnabled(t Task) bool {
	a := s.AdvanceOptionsFor(t)
	return a.Enabled && len(a.Offsets) > 0
}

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
	// UTCOffsetMinutes is the zone offset east of UTC used to compute DueUnix
	// when a subtask receipt was recorded, so pruning recomputes the same
	// trigger instant. Legacy receipts without it fall back to time.Local.
	UTCOffsetMinutes *int `json:"utcOffsetMinutes,omitempty"`
}

// location returns the zone in which this receipt's DueUnix was computed.
func (r ReminderReceipt) location() *time.Location {
	if r.UTCOffsetMinutes != nil {
		return time.FixedZone("", *r.UTCOffsetMinutes*60)
	}
	return time.Local
}

// zoneOffsetMinutes returns loc's offset east of UTC in minutes at an instant.
func zoneOffsetMinutes(loc *time.Location, unix int64) int {
	_, offset := time.Unix(unix, 0).In(loc).Zone()
	return offset / 60
}

// AdvanceReceipt records delivery of one preparation reminder for one
// occurrence. Day is the occurrence date and LeadMinutes selects the step.
type AdvanceReceipt struct {
	TriggerUnix  int64 `json:"triggerUnix"`
	Acknowledged bool  `json:"acknowledged,omitempty"`
	Pushed       bool  `json:"pushed,omitempty"`
	// AckSlot is the overdue slot that was acknowledged, letting a later
	// repeat stay quiet until the channel's interval elapses.
	AckSlot int64 `json:"ackSlot,omitempty"`
}

// AdvanceReceipts maps an occurrence day to its preparation steps. A day has
// one receipt per configured lead so acknowledging a three-day reminder does
// not hide the two-hour reminder.
type AdvanceReceipts map[Day]map[int]*AdvanceReceipt

// slotKey converts a time to whole minutes; used to compare repeat slots.
func slotKey(at time.Time) int64 { return at.Unix() / 60 }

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
	// AdvanceReminder is a preparation reminder placed LeadMinutes before each
	// occurrence. Its receipt lives in AdvanceReceipts, so acknowledging it
	// does not touch the ordinary reminder of the same occurrence.
	AdvanceReminder ReminderKind = "advance"
	// OverdueReminder repeats while a one-off task stays past its deadline.
	// DueUnix carries the slot start, so each repeat is delivered once.
	OverdueReminder ReminderKind = "overdue"
)

type ReminderKey struct {
	Ref
	// SubtaskID is set only for a subtask's own reminder; an empty ID is the
	// parent task's reminder.
	SubtaskID string
	Kind      ReminderKind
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
	// AdvanceReference marks what an advance reminder counts back from.
	AdvanceReference AdvanceReference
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

// advanceRemindersOn returns the preparation reminders for one occurrence.
// They count back from the task time, or from the deadline for a deadline
// reminder, and use the same delivery selection as the ordinary reminder.
func (t Task) advanceRemindersOn(d Day, o AdvanceOptions, loc *time.Location) []Reminder {
	if !o.Enabled || len(o.Offsets) == 0 {
		return nil
	}
	anchor, reference := t.advanceAnchor(d, loc)
	if anchor.IsZero() {
		return nil
	}
	out := make([]Reminder, 0, len(o.Offsets))
	for _, lead := range o.Offsets {
		trigger := anchor.Add(-time.Duration(lead) * time.Minute)
		out = append(out, Reminder{
			Key: ReminderKey{Ref: Ref{t.ID, d}, Kind: AdvanceReminder,
				DueUnix: slotKey(trigger) * 60, LeadMinutes: lead},
			Title: t.Title, Due: anchor, AdvanceReference: reference, Trigger: trigger,
		})
	}
	return out
}

// AdvanceReference tells the UI and the push body what an advance reminder
// counts from.
type AdvanceReference string

const (
	AdvanceFromTask     AdvanceReference = ""
	AdvanceFromDeadline AdvanceReference = "deadline"
)

// advanceAnchor is the moment an advance reminder counts back from: the task
// time, the fixed reminder time, or the deadline of a task that has no time of
// its own. A one-off task with no deadline and no time cannot use preparation
// reminders, which validateTask rejects.
func (t Task) advanceAnchor(d Day, loc *time.Location) (time.Time, AdvanceReference) {
	if anchor := clockOn(d, t.Clock, loc); !anchor.IsZero() {
		return anchor, AdvanceFromTask
	}
	if t.Reminder.Enabled && t.Reminder.Clock != "" {
		if anchor := clockOn(d, t.Reminder.Clock, loc); !anchor.IsZero() {
			return anchor, AdvanceFromTask
		}
	}
	if anchor := t.deadlineAnchor(loc); !anchor.IsZero() {
		return anchor, AdvanceFromDeadline
	}
	return time.Time{}, AdvanceFromTask
}

// overdueRemindersOn returns the repeat slot that includes now for a one-off
// task past its deadline. The first slot starts one interval after the
// deadline, so the repeat never duplicates the deadline-day alert. The slot
// that contains now is the only one recovered after a long absence, and the
// first interval after the deadline still belongs to the alert period: it is
// sent as the strong alert plus repeats only for intervals that already
// elapsed in full.
func (t Task) overdueRemindersOn(now time.Time, o OverdueOptions, loc *time.Location) []Reminder {
	if !o.Enabled || t.Deadline == "" || t.Repeats() || t.Status.Closed() {
		return nil
	}
	deadline := t.DeadlineAt(loc)
	if deadline.IsZero() || !now.After(deadline) {
		return nil
	}
	var out []Reminder
	for _, channel := range [...]struct {
		minutes int
		push    bool
	}{{o.DesktopMinutes, false}, {o.DingTalkMinutes, true}} {
		if channel.minutes <= 0 {
			continue
		}
		interval := time.Duration(channel.minutes) * time.Minute
		steps := now.Sub(deadline) / interval
		if steps < 1 {
			// Still inside the first interval: the deadline alert covers it.
			continue
		}
		slot := deadline.Add(interval * steps)
		item := Reminder{
			Key: ReminderKey{Ref: Ref{t.ID, t.Deadline}, Kind: OverdueReminder,
				DueUnix: slot.Unix()},
			Title: t.Title, Deadline: deadline, DeadlineDateOnly: t.DeadlineClock == "",
			Trigger: slot,
		}
		if channel.push {
			item.Push = true
		} else {
			item.ShowLocal = true
		}
		out = append(out, item)
	}
	return out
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
	loc := now.Location()
	for _, t := range s.Tasks {
		if t.Reminder.Enabled && t.Reminder.Anchor != ReminderAnchorDeadline {
			// A lead can reach into a future occurrence day. Fixed reminders have no lead.
			through := DayOf(now.Add(time.Duration(t.Reminder.LeadMinutes) * time.Minute))
			d := t.PrevDate(through)
			if d != "" {
				item := t.reminderOn(d, loc)
				// After shutdown or sleep, recover only the latest triggered occurrence.
				if now.Before(item.Trigger) {
					d = t.PrevDate(d.Add(-1))
					if d != "" {
						item = t.reminderOn(d, loc)
					}
				}
				if !item.Trigger.IsZero() && !t.statusOn(d).Closed() && !now.Before(item.Trigger) {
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
			}
		}
		out = append(out, s.advanceReminders(t, now)...)
		out = append(out, s.subtaskDueReminders(t, now)...)
	}
	sortReminders(out)
	return out
}

// advanceReminders returns the preparation reminders of this task that are due
// and not yet delivered. Each lead is resolved separately: the latest
// occurrence whose trigger for that lead has passed is the only one delivered,
// so a long absence produces one reminder per lead instead of replaying every
// missed day. Each lead also keeps its own receipt, so acknowledging the
// three-day reminder still leaves the two-hour reminder pending.
func (s State) advanceReminders(t Task, now time.Time) []Reminder {
	o := s.AdvanceOptionsFor(t)
	if !o.Enabled || len(o.Offsets) == 0 {
		return nil
	}
	loc := now.Location()
	var out []Reminder
	for _, lead := range o.Offsets {
		d := t.advanceOccurrence(now, lead)
		if d == "" || t.statusOn(d).Closed() {
			continue
		}
		for _, item := range t.advanceRemindersOn(d, AdvanceOptions{Enabled: true, Offsets: []int{lead}}, loc) {
			if item.Trigger.IsZero() || now.Before(item.Trigger) {
				continue
			}
			receipt := t.AdvanceReceipts[d][lead]
			acknowledged := receipt != nil && receipt.Acknowledged && receipt.TriggerUnix == item.Trigger.Unix()
			pushed := receipt != nil && receipt.Pushed && receipt.TriggerUnix == item.Trigger.Unix()
			item.ShowLocal = t.Reminder.Delivery != ReminderDingTalk && !acknowledged
			item.Push = t.Reminder.Delivery != ReminderDesktop && s.Settings.Robot.Enabled && !pushed
			if item.ShowLocal || item.Push {
				out = append(out, item)
			}
		}
	}
	return out
}

// advanceOccurrence finds the latest occurrence whose advance trigger for this
// lead is due at now. The first candidate is the latest day whose anchor could
// still be within the lead window; one step further back covers a task clock
// later than the current time of day. A one-off task with only a deadline
// anchors on the deadline itself.
func (t Task) advanceOccurrence(now time.Time, lead int) Day {
	if t.Start == "" {
		if t.Deadline == "" {
			return ""
		}
		return t.Deadline
	}
	d := t.PrevDate(DayOf(now.Add(time.Duration(lead) * time.Minute)))
	if d == "" {
		return ""
	}
	if anchor, _ := t.advanceAnchor(d, now.Location()); !anchor.IsZero() &&
		now.Before(anchor.Add(-time.Duration(lead)*time.Minute)) {
		d = t.PrevDate(d.Add(-1))
	}
	return d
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
			if !receipt.StrongAck {
				item := t.strongReminder(loc)
				item.ShowLocal = true
				out = append(out, item)
			}
			// Repeats start after the deadline-day alert; they continue until
			// the task is completed or canceled.
			out = append(out, s.overdueReminders(t, now, loc)...)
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

// overdueReminders returns the due overdue repeat for one task, honoring its
// per-channel settings and the receipt of the current slot.
func (s State) overdueReminders(t Task, now time.Time, loc *time.Location) []Reminder {
	o := s.OverdueOptionsFor(t)
	var out []Reminder
	for _, item := range t.overdueRemindersOn(now, o, loc) {
		// Receipts are per slot, so acknowledging one repeat silences that
		// slot only; the next interval is a fresh slot and alerts again, which
		// is what the configured interval asks for.
		receipt, delivered := t.OverdueReceipts[item.Key.DueUnix]
		if item.ShowLocal && delivered && receipt.Acknowledged {
			item.ShowLocal = false
		}
		if item.Push && (delivered && receipt.Pushed || !s.Settings.Robot.Enabled) {
			item.Push = false
		}
		if item.ShowLocal || item.Push {
			out = append(out, item)
		}
	}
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
		if key.SubtaskID != "" {
			return s.recordSubtaskReminder(t, key, acknowledged, pushed, loc)
		}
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
	case AdvanceReminder:
		if !t.occursOn(key.Day) {
			return ErrStaleReminder
		}
		o := s.AdvanceOptionsFor(*t)
		var match *Reminder
		for _, item := range t.advanceRemindersOn(key.Day, o, loc) {
			if item.Key == key {
				item := item
				match = &item
				break
			}
		}
		if match == nil {
			return ErrStaleReminder
		}
		if t.AdvanceReceipts == nil {
			t.AdvanceReceipts = make(AdvanceReceipts)
		}
		steps := t.AdvanceReceipts[key.Day]
		if steps == nil {
			steps = make(map[int]*AdvanceReceipt)
			t.AdvanceReceipts[key.Day] = steps
		}
		step := steps[key.LeadMinutes]
		if step == nil || step.TriggerUnix != match.Trigger.Unix() {
			step = &AdvanceReceipt{TriggerUnix: match.Trigger.Unix()}
		}
		step.Acknowledged = step.Acknowledged || acknowledged
		step.Pushed = step.Pushed || pushed
		steps[key.LeadMinutes] = step
		return nil
	case OverdueReminder:
		// A result for a slot that no longer exists must not acknowledge the
		// next slot after the task was completed and then reopened.
		if t.Status.Closed() || t.Deadline == "" || t.Repeats() {
			return ErrStaleReminder
		}
		deadline := t.DeadlineAt(loc)
		at := time.Unix(key.DueUnix, 0)
		o := s.OverdueOptionsFor(*t)
		if deadline.IsZero() || !at.After(deadline) || !o.Enabled {
			return ErrStaleReminder
		}
		if !validOverdueSlot(deadline, at, o) {
			return ErrStaleReminder
		}
		if t.OverdueReceipts == nil {
			t.OverdueReceipts = make(map[int64]AdvanceReceipt)
		}
		r := t.OverdueReceipts[key.DueUnix]
		r.Acknowledged = r.Acknowledged || acknowledged
		r.Pushed = r.Pushed || pushed
		if acknowledged {
			r.AckSlot = key.DueUnix
		}
		t.OverdueReceipts[key.DueUnix] = r
		if len(t.OverdueReceipts) > 64 {
			// Older slots can no longer fire, so keep only the newest 32.
			var slots []int64
			for slot := range t.OverdueReceipts {
				slots = append(slots, slot)
			}
			slices.Sort(slots)
			for _, slot := range slots[:len(slots)-32] {
				delete(t.OverdueReceipts, slot)
			}
		}
		return nil
	default:
		return ErrStaleReminder
	}
}

// recordSubtaskReminder stores acknowledgement and push state for one
// subtask reminder on its occurrence, matching the schedule currently saved.
func (s *State) recordSubtaskReminder(t *Task, key ReminderKey, acknowledged, pushed bool, loc *time.Location) error {
	if loc == nil {
		loc = time.Local
	}
	j := slices.IndexFunc(t.Subtasks, func(item Subtask) bool { return item.ID == key.SubtaskID })
	if j < 0 || !t.occursOn(key.Day) || t.cleanedOn(key.Day) {
		return ErrStaleReminder
	}
	item := &t.Subtasks[j]
	expected := t.subtaskReminderOn(*item, key.Day, loc)
	if expected.Key != key {
		return ErrStaleReminder
	}
	if row := occurrence(*t, key.Day, time.Now()); row.SubtaskStatus(*item).Closed() {
		return ErrStaleReminder
	}
	day := t.subtaskDay(key.Day)
	if item.Receipts == nil {
		item.Receipts = make(map[Day]ReminderReceipt)
	}
	r := item.Receipts[day]
	if !r.matches(key) {
		r = ReminderReceipt{DueUnix: key.DueUnix, LeadMinutes: key.LeadMinutes}
	}
	offset := zoneOffsetMinutes(loc, expected.Key.DueUnix)
	if r.UTCOffsetMinutes == nil || *r.UTCOffsetMinutes != offset {
		r.UTCOffsetMinutes = &offset
	}
	r.Acknowledged = r.Acknowledged || acknowledged
	r.Pushed = r.Pushed || pushed
	item.Receipts[day] = r
	return nil
}

func (t *Task) deadlineReceipt(anchorUnix int64) DeadlineReceipt {
	if r := t.DeadlineReceipt; r != nil && r.AnchorUnix == anchorUnix {
		return *r
	}
	return DeadlineReceipt{AnchorUnix: anchorUnix}
}
