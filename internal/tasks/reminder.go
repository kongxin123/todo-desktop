package tasks

import (
	"errors"
	"slices"
	"strings"
	"time"
)

const MaxLeadMinutes = 7 * 24 * 60

type ReminderOptions struct {
	Enabled     bool `json:"enabled"`
	LeadMinutes int  `json:"leadMinutes,omitempty"`
}

type ReminderReceipt struct {
	DueUnix      int64 `json:"dueUnix"`
	LeadMinutes  int   `json:"leadMinutes"`
	Acknowledged bool  `json:"acknowledged,omitempty"`
	Pushed       bool  `json:"pushed,omitempty"`
}

type ReminderKey struct {
	Ref
	DueUnix     int64
	LeadMinutes int
}

func (r ReminderReceipt) matches(k ReminderKey) bool {
	return r.DueUnix == k.DueUnix && r.LeadMinutes == k.LeadMinutes
}

type Reminder struct {
	Key       ReminderKey
	Title     string
	Due       time.Time
	Trigger   time.Time
	ShowLocal bool
	Push      bool
}

func (t Task) dueOn(d Day, loc *time.Location) time.Time {
	date := d.CalendarTime()
	clock, _ := time.Parse("15:04", t.Clock)
	return time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
}

func (s State) DueReminders(now time.Time) []Reminder {
	var out []Reminder
	for _, t := range s.Tasks {
		if !t.Reminder.Enabled {
			continue
		}
		lead := time.Duration(t.Reminder.LeadMinutes) * time.Minute
		through := DayOf(now.Add(lead))
		d := t.PrevDate(through)
		if d == "" {
			continue
		}
		due := t.dueOn(d, now.Location())
		// Only the latest triggered occurrence of a series is recovered after
		// shutdown or sleep. Early reminders can target a future calendar date.
		if now.Before(due.Add(-lead)) {
			d = t.PrevDate(d.Add(-1))
			if d == "" {
				continue
			}
			due = t.dueOn(d, now.Location())
		}
		if t.statusOn(d).Closed() || now.Before(due.Add(-lead)) {
			continue
		}
		key := ReminderKey{Ref{t.ID, d}, due.Unix(), t.Reminder.LeadMinutes}
		receipt := t.Receipts[d]
		if !receipt.matches(key) {
			receipt = ReminderReceipt{}
		}
		local, push := !receipt.Acknowledged, s.Settings.Robot.Enabled && !receipt.Pushed
		if local || push {
			out = append(out, Reminder{key, t.Title, due, due.Add(-lead), local, push})
		}
	}
	slices.SortFunc(out, func(a, b Reminder) int {
		if n := a.Trigger.Compare(b.Trigger); n != 0 {
			return n
		}
		return strings.Compare(a.Key.TaskID, b.Key.TaskID)
	})
	return out
}

var ErrStaleReminder = errors.New("这次提醒已失效")

// RecordReminder keeps local acknowledgement and successful group delivery
// independent. A result from an old schedule cannot acknowledge a new one.
func (s *State) RecordReminder(key ReminderKey, acknowledged, pushed bool, loc *time.Location) error {
	i := s.taskIndex(key.TaskID)
	if i < 0 {
		return ErrStaleReminder
	}
	t := &s.Tasks[i]
	if !t.Reminder.Enabled || key.LeadMinutes != t.Reminder.LeadMinutes || !t.occursOn(key.Day) ||
		key.DueUnix != t.dueOn(key.Day, loc).Unix() {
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
}
