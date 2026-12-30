package tasks

import (
	"slices"
	"strings"
	"time"

	"todo-desktop/internal/i18n"
)

// TimelineItem is an actionable occurrence with its inclusive display bounds.
// A one-off retains Task.Start as Occurrence.Day, even for a deadline-only task;
// the display bounds do not change the reference used by occurrence actions.
// Repeating occurrences are individual one-day items, never a series duration.
type TimelineItem struct {
	Occurrence
	Start, End Day
}

// Timeline returns items overlapping the inclusive range, keeping their full
// bounds rather than clipping them to the viewport. Items are ordered by display
// start, title, task ID and occurrence day, independently of checklist sorting.
func (s State) Timeline(from, to Day, f Filter, now time.Time) []TimelineItem {
	if !timelineRangeValid(from, to) {
		return nil
	}
	var out []TimelineItem
	for _, t := range s.Tasks {
		if !timelineTaskDatesValid(t) {
			continue
		}
		if !f.MatchesCategory(t.CategoryID) {
			continue
		}
		if t.Repeats() {
			for day := t.NextDate(from); day != "" && day <= to; day = t.NextDate(day.Add(1)) {
				if t.cleanedOn(day) {
					continue
				}
				o := occurrence(t, day, now)
				if f.matchesStatus(o.Status) {
					out = append(out, TimelineItem{Occurrence: o, Start: day, End: day})
				}
			}
			continue
		}
		start, end := t.Start, t.Deadline
		if start == "" {
			start = end
		}
		// Old editors allowed a deadline before the start. Keep the known start
		// as a point instead of swapping the dates into an invented duration.
		if end == "" || end < start {
			end = start
		}
		if start == "" || start > to || end < from {
			continue
		}
		o := occurrence(t, t.Start, now)
		if f.matchesStatus(o.Status) {
			out = append(out, TimelineItem{Occurrence: o, Start: start, End: end})
		}
	}
	slices.SortStableFunc(out, func(a, b TimelineItem) int {
		for _, n := range [...]int{
			strings.Compare(string(a.Start), string(b.Start)),
			strings.Compare(a.Task.Title, b.Task.Title),
			strings.Compare(a.Task.ID, b.Task.ID),
			strings.Compare(string(a.Day), string(b.Day)),
		} {
			if n != 0 {
				return n
			}
		}
		return 0
	})
	return out
}

// MaxTimelineDays bounds the inclusive day span of a timeline query so a
// repeating task cannot expand millions of occurrences in one request. Long
// projects are inspected in consecutive ranges without changing stored dates.
const MaxTimelineDays = 3660

func timelineRangeValid(from, to Day) bool {
	if from == "" || to == "" || from > to {
		return false
	}
	if _, ok := ParseDay(string(from)); !ok {
		return false
	}
	if _, ok := ParseDay(string(to)); !ok {
		return false
	}
	// Unix seconds avoid time.Duration saturation across the calendar limits.
	days := (to.CalendarTime().Unix()-from.CalendarTime().Unix())/86400 + 1
	return days <= MaxTimelineDays
}

// Timeline is also used while recovering old snapshots. Do not let malformed
// legacy dates or repeat rules turn into an unbounded date loop.
func timelineTaskDatesValid(t Task) bool {
	valid := func(d Day) bool {
		_, ok := ParseDay(string(d))
		return d == "" || ok
	}
	if !valid(t.Start) || !valid(t.Deadline) || !valid(t.Repeat.Until) {
		return false
	}
	if !t.Repeats() {
		return true
	}
	r := t.Repeat
	if t.Start == "" || r.Every < 1 || r.Every > 3650 || (r.Weekdays > 127) ||
		(r.Weekdays != 0 && r.Unit != Weekly) || (r.Until != "" && r.Until < t.Start) {
		return false
	}
	switch r.Unit {
	case Daily, Weekly, Monthly, Yearly:
		return true
	default:
		return false
	}
}

// RescheduleTask changes only the dates of a one-off task. PutTask remains the
// single edit path so reminder receipts are rearmed or retained normally and
// all non-date task data follows the usual edit semantics.
func (s *State) RescheduleTask(id string, start, deadline Day) error {
	if start == "" && deadline == "" {
		return i18n.Error("timeline.validation.datesRequired")
	}
	if start != "" {
		if _, ok := ParseDay(string(start)); !ok {
			return i18n.Error("validation.task.date")
		}
	}
	if deadline != "" {
		if _, ok := ParseDay(string(deadline)); !ok {
			return i18n.Error("validation.task.deadlineDate")
		}
	}
	if start != "" && deadline != "" && deadline < start {
		return i18n.Error("timeline.validation.dateOrder")
	}
	i := s.taskIndex(id)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	old := s.Tasks[i]
	if old.Repeats() {
		return i18n.Error("timeline.validation.recurring")
	}
	if old.Start == start && old.Deadline == deadline {
		return nil
	}
	edited := old
	edited.Start, edited.Deadline = start, deadline
	if len(edited.Subtasks) > 0 {
		edited.Subtasks = slices.Clone(edited.Subtasks)
		for i := range edited.Subtasks {
			normalizeRescheduledSubtask(&edited.Subtasks[i], start)
		}
	}
	return s.PutTask(edited)
}

// RescheduleTaskTimes changes the dates and clock times of a one-off task,
// used by the single-day time axis where dragging shifts clock times. Empty
// clocks clear the matching time. Everything else follows RescheduleTask.
func (s *State) RescheduleTaskTimes(id string, start, deadline Day, startClock, deadlineClock string) error {
	if startClock != "" {
		if _, ok := ParseClock(startClock); !ok {
			return i18n.Error("validation.task.time")
		}
	}
	if deadlineClock != "" {
		if _, ok := ParseClock(deadlineClock); !ok {
			return i18n.Error("validation.task.deadlineTime")
		}
	}
	i := s.taskIndex(id)
	if i < 0 {
		return i18n.Error("validation.task.notFound")
	}
	if s.Tasks[i].Repeats() {
		return i18n.Error("timeline.validation.recurring")
	}
	if start == "" && deadline == "" {
		return i18n.Error("timeline.validation.datesRequired")
	}
	if start != "" {
		if _, ok := ParseDay(string(start)); !ok {
			return i18n.Error("validation.task.date")
		}
	}
	if deadline != "" {
		if _, ok := ParseDay(string(deadline)); !ok {
			return i18n.Error("validation.task.deadlineDate")
		}
	}
	if start != "" && deadline != "" && deadline < start {
		return i18n.Error("timeline.validation.dateOrder")
	}
	if startClock != "" && start == "" {
		return i18n.Error("validation.task.time")
	}
	if deadlineClock != "" && deadline == "" {
		return i18n.Error("validation.task.deadlineTime")
	}
	old := s.Tasks[i]
	if old.Start == start && old.Deadline == deadline && old.Clock == startClock && old.DeadlineClock == deadlineClock {
		return nil
	}
	edited := old
	edited.Start, edited.Deadline, edited.Clock, edited.DeadlineClock = start, deadline, startClock, deadlineClock
	if len(edited.Subtasks) > 0 {
		edited.Subtasks = slices.Clone(edited.Subtasks)
		for j := range edited.Subtasks {
			normalizeRescheduledSubtask(&edited.Subtasks[j], start)
			normalizeRescheduledSubtaskClock(&edited.Subtasks[j], start, startClock)
		}
	}
	return s.PutTask(edited)
}

// normalizeRescheduledSubtaskClock keeps an explicit child start on the moved
// parent's start day from preceding the parent's new start time, matching the
// timeline preview. Children on other days or without their own clock are
// already valid or inherit the parent clock.
func normalizeRescheduledSubtaskClock(item *Subtask, parentStart Day, parentClock string) {
	if parentStart == "" || parentClock == "" || item.Start != parentStart || item.Clock == "" {
		return
	}
	if item.Clock < parentClock {
		item.Clock = parentClock
	}
}

// normalizeRescheduledSubtask matches the timeline drag preview: a child with
// an explicit start is clamped up to the moved parent start, and a deadline
// that would precede the resulting start is normalized to that start. Children
// without dates inherit the parent and stay empty.
func normalizeRescheduledSubtask(item *Subtask, parentStart Day) {
	if parentStart == "" {
		return
	}
	if item.Start != "" && item.Start < parentStart {
		item.Start = parentStart
	}
	if item.Start != "" {
		if item.Deadline != "" && item.Deadline < item.Start {
			item.Deadline = item.Start
		}
		return
	}
	if item.Deadline != "" && item.Deadline < parentStart {
		item.Deadline = parentStart
	}
}
