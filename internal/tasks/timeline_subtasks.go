package tasks

import (
	"slices"
	"strings"
	"time"
)

// SubtaskTimelineItem is one scheduled subtask on an actionable parent occurrence.
// Effective start and deadline dates resolve independently from the parent; a
// child with no dates inherits the parent's range, while undated schedules stay hidden.
type SubtaskTimelineItem struct {
	Occurrence
	Subtask    Subtask
	Start, End Day
}

// SubtaskTimelineBounds projects a child's display interval without changing its
// saved schedule or reminder semantics. Legacy starts are clipped to the real
// parent start; repeating children use their occurrence day as that boundary.
func (parent Occurrence) SubtaskTimelineBounds(child Subtask) (Day, Day, bool) {
	for _, day := range []Day{child.Start, child.Deadline} {
		if day != "" {
			if _, ok := ParseDay(string(day)); !ok {
				return "", "", false
			}
		}
	}
	if parent.Task.Repeats() && (child.Start != "" || child.Deadline != "") {
		return "", "", false
	}
	schedule := parent.EffectiveSubtaskSchedule(child)
	start, end := schedule.Start, schedule.Deadline
	if start == "" {
		start = end
	}
	bound := parent.Task.Start
	if parent.Task.Repeats() {
		bound = parent.Day
	}
	if start != "" && bound != "" && start < bound {
		start = bound
	}
	if end == "" || end < start {
		end = start
	}
	return start, end, start != ""
}

// SubtaskTimeline returns child schedules that overlap the inclusive viewport.
// Parent occurrence dates remain the action references even when child dates extend
// beyond the parent's range or the parent itself has no dates.
func (s State) SubtaskTimeline(from, to Day, f Filter, now time.Time) []SubtaskTimelineItem {
	if !timelineRangeValid(from, to) {
		return nil
	}
	seen := make(map[string]bool)
	out := make([]SubtaskTimelineItem, 0)
	appendItem := func(parent Occurrence, child Subtask, start, end Day) {
		key := parent.Task.ID + "\x00" + string(parent.Day) + "\x00" + child.ID
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, SubtaskTimelineItem{Occurrence: parent, Subtask: child, Start: start, End: end})
	}
	for _, parent := range s.Timeline(from, to, f, now) {
		for _, child := range parent.Task.Subtasks {
			start, end, ok := parent.Occurrence.SubtaskTimelineBounds(child)
			if ok && end >= from && start <= to {
				appendItem(parent.Occurrence, child, start, end)
			}
		}
	}
	// A child's own effective dates can put it in view while its parent's dates
	// do not overlap. Check all one-off parents, retaining the true action ref.
	for _, task := range s.Tasks {
		if task.Repeats() || !f.MatchesCategory(task.CategoryID) || !timelineTaskDatesValid(task) {
			continue
		}
		parent := occurrence(task, task.Start, now)
		if !f.matchesStatus(parent.Status) {
			continue
		}
		for _, child := range task.Subtasks {
			start, end, ok := parent.SubtaskTimelineBounds(child)
			if ok && end >= from && start <= to {
				appendItem(parent, child, start, end)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b SubtaskTimelineItem) int {
		for _, order := range [...]int{
			strings.Compare(a.Occurrence.Task.CategoryID, b.Occurrence.Task.CategoryID),
			strings.Compare(string(a.Start), string(b.Start)),
			strings.Compare(a.Occurrence.Task.Title, b.Occurrence.Task.Title),
			strings.Compare(a.Occurrence.Task.ID, b.Occurrence.Task.ID),
			strings.Compare(string(a.Occurrence.Day), string(b.Occurrence.Day)),
			strings.Compare(a.Subtask.ID, b.Subtask.ID),
		} {
			if order != 0 {
				return order
			}
		}
		return 0
	})
	return out
}
