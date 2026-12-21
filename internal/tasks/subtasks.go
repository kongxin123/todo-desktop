package tasks

import (
	"strings"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
)

// Subtask is a named checklist item. A completed one-off item uses the empty
// day; a repeating task tracks completion on each individual occurrence date.
type Subtask struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Completed map[Day]struct{} `json:"completed,omitempty"`
}

func (t Task) subtaskDay(day Day) Day {
	if !t.Repeats() {
		return ""
	}
	return day
}

func (o Occurrence) SubtaskDone(item Subtask) bool {
	_, done := item.Completed[o.Task.subtaskDay(o.Day)]
	return done
}

func (o Occurrence) SubtaskProgress() (done, total int) {
	for _, item := range o.Task.Subtasks {
		if o.SubtaskDone(item) {
			done++
		}
	}
	return done, len(o.Task.Subtasks)
}

// SetSubtaskDone changes only the selected item's completion, never the
// parent task's status or reminder receipts.
func (s *State) SetSubtaskDone(ref Ref, id string, done bool) error {
	i := s.taskIndex(ref.TaskID)
	if i < 0 || !s.Tasks[i].occursOn(ref.Day) {
		return i18n.Error("validation.task.occurrenceNotFound")
	}
	t := &s.Tasks[i]
	for i := range t.Subtasks {
		if item := &t.Subtasks[i]; item.ID == id {
			day := t.subtaskDay(ref.Day)
			if done {
				item.complete(day)
			} else {
				delete(item.Completed, day)
				if len(item.Completed) == 0 {
					item.Completed = nil
				}
			}
			return nil
		}
	}
	return i18n.Error("validation.subtask.notFound")
}

func (s *Subtask) complete(day Day) {
	if s.Completed == nil {
		s.Completed = make(map[Day]struct{})
	}
	s.Completed[day] = struct{}{}
}

// EnsureSubtaskIDs assigns stable IDs to subtask definitions that were just
// added in an editor dialog, so their checkboxes can be toggled before the
// task is saved.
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
		definitions = append(definitions, Subtask{ID: item.ID, Title: item.Title})
	}
	return definitions, nil
}

// Keep completion by stable item ID when a title or other task field changes.
// When crossing between one-off and repeating, carry only the matching date.
func (t *Task) keepSubtaskCompletion(old Task) {
	if len(t.Subtasks) == 0 || len(old.Subtasks) == 0 {
		return
	}
	previous := make(map[string]map[Day]struct{}, len(old.Subtasks))
	for _, item := range old.Subtasks {
		previous[item.ID] = item.Completed
	}
	for i := range t.Subtasks {
		item := &t.Subtasks[i]
		for day := range previous[item.ID] {
			if !old.Repeats() && t.Repeats() {
				day = old.Start
			}
			if !old.Repeats() && !t.Repeats() || t.occursOn(day) {
				item.complete(t.subtaskDay(day))
			}
		}
	}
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
		for day := range item.Completed {
			if t.Repeats() && !t.occursOn(day) || !t.Repeats() && day != "" {
				return i18n.Error("validation.subtask.completionDate")
			}
		}
	}
	return nil
}
