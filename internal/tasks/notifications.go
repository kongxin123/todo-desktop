package tasks

import (
	"slices"
	"strconv"
	"time"

	"todo-desktop/internal/i18n"
)

// NotificationKind classifies a history entry so the panel can group alerts,
// preventing ordinary reminders from being mixed with deadline alerts.
type NotificationKind string

const (
	NotificationReminder       NotificationKind = ""
	NotificationDeadline       NotificationKind = "deadline"
	NotificationDeadlineStrong NotificationKind = "deadline-strong"
	NotificationOverdue        NotificationKind = "overdue"
	NotificationAdvance        NotificationKind = "advance"
	NotificationSubtask        NotificationKind = "subtask"
)

// MaxNotifications bounds the saved history. Older unpinned entries are
// removed first so a pinned message stays readable for a long time.
const MaxNotifications = 300

// Notification is one line in the notification history. It is not a delivery
// receipt: the same reminder can be acknowledged on the desktop and pushed to
// DingTalk, and each independent delivery becomes its own entry so the panel
// can show which channel already handled it.
type Notification struct {
	ID     string           `json:"id"`
	Kind   NotificationKind `json:"kind,omitempty"`
	TaskID string           `json:"taskId,omitempty"`
	// SubtaskID marks a reminder that belongs to one subtask rather than the
	// parent task.
	SubtaskID string `json:"subtaskId,omitempty"`
	TaskTitle string `json:"taskTitle,omitempty"`
	// Body is the pre-rendered time line, so the panel shows the message as it
	// was announced even after the task is edited or deleted.
	Body string    `json:"body,omitempty"`
	At   time.Time `json:"at"`
	// Day and Slot identify the occurrence and reminder slot that produced the
	// entry, so the panel can open the right occurrence and a restart does not
	// log the same delivery twice.
	Day     Day   `json:"day,omitempty"`
	Slot    int64 `json:"slot,omitempty"`
	Desktop bool  `json:"desktop,omitempty"`
	Pushed  bool  `json:"pushed,omitempty"`
	Read    bool  `json:"read,omitempty"`
	Pinned  bool  `json:"pinned,omitempty"`
}

// NotificationKey identifies one delivery of one reminder. The image is stored
// separately per channel so read/unread stays independent from push success.
type NotificationKey struct {
	Reminder ReminderKey
	Title    string
	Body     string
	Kind     NotificationKind
}

// NotificationFrom builds a history entry for a reminder that was just
// announced. created is the wall clock when the reminder was detected; it is
// stored in the entry and used for ordering and grouping.
func NotificationFrom(item Reminder, created time.Time, desktop, pushed bool) Notification {
	return Notification{
		ID:        newNotificationID(created),
		Kind:      reminderNotificationKind(item.Key),
		TaskID:    item.Key.TaskID,
		SubtaskID: item.Key.SubtaskID,
		TaskTitle: item.Title,
		Body:      NotificationBody(item),
		At:        created,
		Day:       item.Key.Day,
		Slot:      item.Key.DueUnix,
		Desktop:   desktop,
		Pushed:    pushed,
	}
}

// RecordNotification adds one reminder delivery to the history. A reminder
// that already has an entry from the same occurrence and slot keeps that entry
// and only gains the channel that just handled it: desktop and DingTalk are
// independent, the panel still shows one line per reminder. The scheduler runs
// every second and a restart re-detects reminders announced before the app
// closed, so an existing delivery is never appended twice.
func (s *State) RecordNotification(item Reminder, created time.Time, desktop, pushed bool) {
	kind := reminderNotificationKind(item.Key)
	for i := range s.Notifications {
		n := &s.Notifications[i]
		if n.TaskID != item.Key.TaskID || n.SubtaskID != item.Key.SubtaskID || n.Kind != kind || n.Day != item.Key.Day || n.Slot != item.Key.DueUnix {
			continue
		}
		n.Desktop, n.Pushed = n.Desktop || desktop, n.Pushed || pushed
		return
	}
	s.AddNotification(NotificationFrom(item, created, desktop, pushed))
}

func reminderNotificationKind(key ReminderKey) NotificationKind {
	if key.SubtaskID != "" {
		return NotificationSubtask
	}
	switch key.Kind {
	case DeadlineReminder:
		return NotificationDeadline
	case DeadlineStrong:
		return NotificationDeadlineStrong
	case OverdueReminder:
		return NotificationOverdue
	case AdvanceReminder:
		return NotificationAdvance
	default:
		return NotificationReminder
	}
}

// NotificationBody is the time description stored with an entry. The app
// cannot translate it later, so it uses the neutral date and time format.
func NotificationBody(item Reminder) string {
	if item.Trigger.IsZero() {
		return ""
	}
	return item.Trigger.Format(notificationTimeLayout)
}

const notificationTimeLayout = "2006-01-02 15:04"

func newNotificationID(at time.Time) string {
	id, err := newID()
	if err == nil {
		return id
	}
	// Randomness is not expected to fail; keep a unique fallback.
	return "n" + strconv.FormatInt(at.UnixNano(), 10)
}

// AddNotification appends one delivery and trims the history back to the
// bound. Pinned entries survive longer than unpinned ones.
func (s *State) AddNotification(n Notification) {
	s.Notifications = append(s.Notifications, n)
	if len(s.Notifications) <= MaxNotifications {
		return
	}
	// Drop oldest unpinned entries first, then oldest pinned entries. The
	// saved order is oldest first, so scan from the front.
	excess := len(s.Notifications) - MaxNotifications
	kept := make([]Notification, 0, MaxNotifications)
	for _, n := range s.Notifications {
		if excess > 0 && !n.Pinned {
			excess--
			continue
		}
		kept = append(kept, n)
	}
	if excess > 0 {
		kept = kept[excess:]
	}
	s.Notifications = kept
}

// MarkNotification updates read and pinned state. A missing entry is stale
// after clearing and is ignored.
func (s *State) MarkNotification(id string, read, pinned bool) error {
	i := slices.IndexFunc(s.Notifications, func(n Notification) bool { return n.ID == id })
	if i < 0 {
		return i18n.Error("validation.notification.notFound")
	}
	s.Notifications[i].Read = read
	s.Notifications[i].Pinned = pinned
	return nil
}

// ToggleNotificationPin flips the pinned state; pinned entries stay at the top.
func (s *State) ToggleNotificationPin(id string) error {
	i := slices.IndexFunc(s.Notifications, func(n Notification) bool { return n.ID == id })
	if i < 0 {
		return i18n.Error("validation.notification.notFound")
	}
	s.Notifications[i].Pinned = !s.Notifications[i].Pinned
	return nil
}

// MarkNotificationRead sets the read state without touching pinning.
func (s *State) MarkNotificationRead(id string, read bool) error {
	i := slices.IndexFunc(s.Notifications, func(n Notification) bool { return n.ID == id })
	if i < 0 {
		return i18n.Error("validation.notification.notFound")
	}
	s.Notifications[i].Read = read
	return nil
}

// ClearNotifications removes the requested subset: unpinned entries, read
// entries, or everything. Pinned entries survive Read and All so a message the
// user chose to keep is not lost by the routine clear action; unpin it first to
// remove it.
type NotificationClear int

const (
	ClearReadNotifications NotificationClear = iota
	ClearUnpinnedNotifications
	ClearAllNotifications
)

func (s *State) ClearNotifications(scope NotificationClear) int {
	before := len(s.Notifications)
	s.Notifications = slices.DeleteFunc(s.Notifications, func(n Notification) bool {
		switch scope {
		case ClearUnpinnedNotifications:
			return !n.Pinned
		case ClearAllNotifications:
			return !n.Pinned
		default:
			return n.Read && !n.Pinned
		}
	})
	return before - len(s.Notifications)
}

// NotificationUnread counts unread entries for the sidebar badge.
func (s State) NotificationUnread() int {
	n := 0
	for _, item := range s.Notifications {
		if !item.Read {
			n++
		}
	}
	return n
}

// SortedNotifications returns the panel order: pinned first, then newest.
func (s State) SortedNotifications() []Notification {
	out := slices.Clone(s.Notifications)
	slices.SortStableFunc(out, func(a, b Notification) int {
		if a.Pinned != b.Pinned {
			if a.Pinned {
				return -1
			}
			return 1
		}
		return b.At.Compare(a.At)
	})
	return out
}

// OccurrenceForNotification resolves the task occurrence a notification
// refers to. Deadline and overdue entries store the deadline date rather than
// the task's start date, and a recurring entry may outlive a repeat rule that
// no longer includes its original date, so the lookup falls back to the
// task's own date or its current series occurrence instead of treating the
// task as deleted.
func (s State) OccurrenceForNotification(n Notification, today Day, now time.Time) (Occurrence, bool) {
	i := s.taskIndex(n.TaskID)
	if i < 0 {
		return Occurrence{}, false
	}
	t := s.Tasks[i]
	if !t.Repeats() {
		return occurrence(t, t.Start, now), true
	}
	day := n.Day
	if day == "" || !t.occursOn(day) || t.cleanedOn(day) {
		if today != "" {
			day, _ = t.SeriesDate(today)
		}
		if day == "" || !t.occursOn(day) || t.cleanedOn(day) {
			day = t.NextDate(t.Start)
			if day == "" || t.cleanedOn(day) {
				day = t.PrevDate(t.Start)
			}
			if day == "" || t.cleanedOn(day) {
				day = t.Start
			}
		}
	}
	if !t.occursOn(day) || t.cleanedOn(day) {
		return Occurrence{}, false
	}
	return occurrence(t, day, now), true
}
