package tasks

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"todo-desktop/internal/i18n"
)

// Subtask is a named checklist item. A one-off task stores its status under
// the empty day; a repeating task tracks status on each occurrence date.
// Missing entries are Pending.
type Subtask struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Statuses map[Day]Status `json:"statuses,omitempty"`
}

// UnmarshalJSON reads the legacy completed map (a set of done dates) as Done
// statuses, so older JSON data keeps its checked subtasks.
func (s *Subtask) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID        string                  `json:"id"`
		Title     string                  `json:"title"`
		Statuses  map[Day]Status          `json:"statuses,omitempty"`
		Completed map[Day]json.RawMessage `json:"completed,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	s.ID, s.Title, s.Statuses = raw.ID, raw.Title, nil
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
		// Statuses are owned by the occurrence actions (SetSubtaskStatus);
		// PutTask keeps them by item ID in keepSubtaskCompletion instead.
		definitions = append(definitions, Subtask{ID: item.ID, Title: item.Title})
	}
	return definitions, nil
}

// Keep statuses by stable item ID when a title or other task field changes.
// When crossing between one-off and repeating, carry only the matching date.
func (t *Task) keepSubtaskCompletion(old Task) {
	if len(t.Subtasks) == 0 || len(old.Subtasks) == 0 {
		return
	}
	previous := make(map[string]map[Day]Status, len(old.Subtasks))
	for _, item := range old.Subtasks {
		previous[item.ID] = item.Statuses
	}
	for i := range t.Subtasks {
		item := &t.Subtasks[i]
		for day, status := range previous[item.ID] {
			if !old.Repeats() && t.Repeats() {
				day = old.Start
			}
			if !old.Repeats() && !t.Repeats() || t.occursOn(day) {
				item.setStatus(t.subtaskDay(day), status)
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
		for day, status := range item.Statuses {
			if t.Repeats() && !t.occursOn(day) || !t.Repeats() && day != "" {
				return i18n.Error("validation.subtask.completionDate")
			}
			if status == Pending || !slices.Contains(Statuses[:], status) {
				return i18n.Error("validation.subtask.status")
			}
		}
	}
	return nil
}
