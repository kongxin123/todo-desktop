package tasks

import "time"

const (
	// CompletedCleanupMinutes is the delay after a task is marked done before
	// automatic cleanup removes it. Zero in Settings means never.
	MinCompletedCleanupMinutes = 1
	MaxCompletedCleanupMinutes = 10 * 365 * 24 * 60
)

func (s State) cleanupCutoff(now time.Time) (int64, bool) {
	minutes := s.Settings.CompletedCleanupMinutes
	if minutes <= 0 {
		return 0, false
	}
	return now.Add(-time.Duration(minutes) * time.Minute).Unix(), true
}

// CompletedCleanupPending reports whether CleanCompleted would change the state.
func (s State) CompletedCleanupPending(now time.Time) bool {
	cutoff, ok := s.cleanupCutoff(now)
	if !ok {
		return false
	}
	for _, t := range s.Tasks {
		if !t.Repeats() {
			if t.Status == Done && (t.CompletedAt == 0 || t.CompletedAt <= cutoff) {
				return true
			}
			continue
		}
		for day, status := range t.History {
			if status != Done {
				continue
			}
			at, tracked := t.CompletedHistory[day]
			if !tracked || at == 0 || at <= cutoff {
				return true
			}
		}
		for day, at := range t.CompletedHistory {
			if t.History[day] != Done || at == 0 || at <= cutoff {
				return true
			}
		}
	}
	return false
}

// CleanCompleted deletes completed one-off tasks and the completed occurrence
// records of repeating tasks once they are older than the configured delay.
// Completed records without a timestamp (from older versions) are stamped with
// now first, so they are cleaned after a full delay instead of at once.
func (s *State) CleanCompleted(now time.Time) (removed int, changed bool) {
	cutoff, ok := s.cleanupCutoff(now)
	if !ok {
		return 0, false
	}
	nowUnix := now.Unix()
	kept := s.Tasks[:0]
	for _, t := range s.Tasks {
		if !t.Repeats() {
			if t.Status != Done {
				kept = append(kept, t)
				continue
			}
			switch {
			case t.CompletedAt == 0:
				t.CompletedAt = nowUnix
				changed = true
			case t.CompletedAt <= cutoff:
				removed++
				changed = true
				continue
			}
			kept = append(kept, t)
			continue
		}
		for day, at := range t.CompletedHistory {
			if t.History[day] != Done {
				delete(t.CompletedHistory, day)
				changed = true
				continue
			}
			switch {
			case at == 0:
				t.CompletedHistory[day] = nowUnix
				changed = true
			case at <= cutoff:
				delete(t.History, day)
				delete(t.PreviousHistory, day)
				delete(t.CompletedHistory, day)
				delete(t.Receipts, day)
				delete(t.AdvanceReceipts, day)
				for i := range t.Subtasks {
					delete(t.Subtasks[i].Statuses, day)
					if len(t.Subtasks[i].Statuses) == 0 {
						t.Subtasks[i].Statuses = nil
					}
					delete(t.Subtasks[i].Receipts, day)
					if len(t.Subtasks[i].Receipts) == 0 {
						t.Subtasks[i].Receipts = nil
					}
				}
				if t.Cleaned == nil {
					t.Cleaned = make(map[Day]struct{})
				}
				t.Cleaned[day] = struct{}{}
				removed++
				changed = true
			}
		}
		for day, status := range t.History {
			if status != Done {
				continue
			}
			if _, tracked := t.CompletedHistory[day]; tracked {
				continue
			}
			if t.CompletedHistory == nil {
				t.CompletedHistory = make(map[Day]int64)
			}
			t.CompletedHistory[day] = nowUnix
			changed = true
		}
		if len(t.PreviousHistory) == 0 {
			t.PreviousHistory = nil
		}
		if len(t.CompletedHistory) == 0 {
			t.CompletedHistory = nil
		}
		if len(t.Receipts) == 0 {
			t.Receipts = nil
		}
		if len(t.AdvanceReceipts) == 0 {
			t.AdvanceReceipts = nil
		}
		kept = append(kept, t)
	}
	s.Tasks = kept
	return removed, changed
}
