//go:build cgo

package winui

import (
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

const (
	notificationRowHeight = 58
	// notificationRowPitch leaves one pixel between rows. Rows are positioned
	// from the list start, and the list ends with a zero-height item at the
	// next row so the final cursor move is backed by submitted content.
	notificationRowPitch = notificationRowHeight + 1
)

// notificationPanel is the history browser: every announced reminder, with
// read state, pinning, per-entry task jump and the three clear scopes.
func (v *imguiView) notificationPanel() {
	v.openLocalized("notifications.title", ui.Vec{X: 640, Y: 580}, func() {
		items := v.a.state.SortedNotifications()
		unread := v.a.state.NotificationUnread()
		p := ui.Cursor()
		label := tr("notifications.allRead")
		if unread > 0 {
			label = tr("notifications.unreadCount", unread)
		}
		ui.TextAt(p, ui.Vec{X: p.X + ui.Available().X, Y: p.Y + 20}, label, ui.MutedInk, 13, 0)
		ui.Space(20)
		if len(items) == 0 {
			ui.Wrap(tr("notifications.empty"), ui.TextMuted)
		}
		if ui.Child("notification-list", ui.Vec{Y: max(1, ui.Available().Y-88)}, 0) {
			start := ui.Cursor()
			for i, item := range items {
				v.drawNotificationRow(item, ui.Vec{X: start.X, Y: start.Y + float32(i)*notificationRowPitch})
			}
			if len(items) > 0 {
				// End on a real (zero-height) item so the list contains every
				// row's full height and no pending cursor move is left behind.
				ui.Place(ui.Vec{X: start.X, Y: start.Y + float32(len(items))*notificationRowPitch})
				ui.Space(0)
			}
		}
		ui.EndChild()
		ui.Line()
		ui.Space(4)
		v.drawNotificationActions(items)
	})
}

// drawNotificationRow paints one history line at row. Every row position comes
// from the list start instead of the cursor left by the previous row, so no
// trailing SetCursorPos call moves past the submitted items and ImGui's
// boundary check stays satisfied. Clicking the text toggles the read state.
func (v *imguiView) drawNotificationRow(n tasks.Notification, row ui.Vec) {
	ui.PushID("notification/" + n.ID)
	ui.Place(row)
	width := ui.Available().X
	// Reserve one row for the three same-height action buttons on the right:
	// mark read, pin and open task. They share one style and never overlap.
	const actionWidth, actionGap = 70, 8
	actionsWidth := float32(3*actionWidth + 2*actionGap)
	textWidth := max(1, width-24-actionsWidth-actionGap)
	if n.Pinned {
		imguiBoardRect{row.X, row.Y, width, notificationRowHeight}.box(ui.AccentSoft, ui.NoColor, epRadius)
	}
	if ui.Hit("toggle-read", ui.Vec{X: textWidth + 22, Y: notificationRowHeight}).Pressed {
		v.setNotification(n.ID, !n.Read, n.Pinned)
	}
	title := n.TaskTitle
	if title == "" {
		title = tr("notifications.title")
	}
	titleInk := ui.MutedInk
	if !n.Read {
		ui.Box(ui.Vec{X: row.X + 6, Y: row.Y + notificationRowHeight/2 - 3},
			ui.Vec{X: row.X + 12, Y: row.Y + notificationRowHeight/2 + 3}, ui.Accent, ui.NoColor, 3)
		titleInk = ui.Ink
	}
	imguiBoardRect{row.X + 24, row.Y + 3, textWidth, 20}.text(title, titleInk, epFontSize, 0)
	meta := tr("notifications.kind."+notificationKindKey(n.Kind)) + " · " + notificationTime(n.At)
	imguiBoardRect{row.X + 24, row.Y + 23, textWidth, 16}.text(meta, ui.MutedInk, epSmallFontSize, 0)
	channels := notificationChannels(n)
	detail := channels
	if n.Body != "" {
		detail = n.Body + " · " + channels
	}
	if detail != "" {
		imguiBoardRect{row.X + 24, row.Y + 39, textWidth, 16}.text(detail, ui.MutedInk, epSmallFontSize, 0)
	}

	readKey, pinKey := "notifications.markRead", "notifications.pin"
	if n.Read {
		readKey = "notifications.markUnread"
	}
	if n.Pinned {
		pinKey = "notifications.unpin"
	}
	x := row.X + width - actionsWidth
	ui.Place(ui.Vec{X: x, Y: row.Y + (notificationRowHeight-32)/2})
	if ui.Button(tr(readKey)+"###notification-read", actionWidth, ui.Plain) {
		v.setNotification(n.ID, !n.Read, n.Pinned)
	}
	ui.SameLine()
	if ui.Button(tr(pinKey)+"###notification-pin", actionWidth, ui.Plain) {
		v.setNotification(n.ID, n.Read, !n.Pinned)
	}
	ui.SameLine()
	if ui.Button(tr("notifications.jumpTask")+"###notification-jump", actionWidth, ui.Plain) {
		v.openNotificationTask(n)
	}
	ui.PopID()
}

// notificationChannels names the delivery channels that handled the reminder.
func notificationChannels(n tasks.Notification) string {
	switch {
	case n.Desktop && n.Pushed:
		return tr("notifications.desktop") + " · " + tr("notifications.pushed")
	case n.Pushed:
		return tr("notifications.pushed")
	case n.Desktop:
		return tr("notifications.desktop")
	default:
		return ""
	}
}

func notificationKindKey(kind tasks.NotificationKind) string {
	switch kind {
	case tasks.NotificationDeadline:
		return "deadline"
	case tasks.NotificationDeadlineStrong:
		return "deadlineStrong"
	case tasks.NotificationOverdue:
		return "overdue"
	case tasks.NotificationAdvance:
		return "advance"
	case tasks.NotificationSubtask:
		return "subtask"
	default:
		return "reminder"
	}
}

func notificationTime(at time.Time) string { return at.Format(reminderTimeLayout) }

func (v *imguiView) setNotification(id string, read, pinned bool) {
	if err := v.update(func(s *tasks.State) error { return s.MarkNotification(id, read, pinned) }); err != nil {
		v.warn(trError(err))
	}
}

// openNotificationTask opens the details of the reminder's occurrence. An
// overdue or deadline entry stores the deadline day rather than the task's
// start day, so the task itself resolves the occurrence it should show.
func (v *imguiView) openNotificationTask(n tasks.Notification) {
	row, ok := v.a.state.OccurrenceForNotification(n, v.a.today, time.Now())
	if !ok {
		v.notice(tr("notifications.taskMissing"))
		v.warn(tr("notifications.taskMissing"))
		return
	}
	v.taskViewer(row)
}

// drawNotificationActions offers "mark all read" and the clear scopes. Pinned
// entries survive clearing until they are unpinned.
func (v *imguiView) drawNotificationActions(items []tasks.Notification) {
	unread := 0
	read, unpinned := 0, 0
	for _, n := range items {
		if !n.Read {
			unread++
		}
		if n.Pinned {
			continue
		}
		unpinned++
		if n.Read {
			read++
		}
	}
	ui.Disabled(unread == 0)
	if ui.Button(tr("notifications.markAllRead")+"###notification-mark-all", 116, ui.Plain) {
		v.markAllNotificationsRead()
	}
	ui.EndDisabled()
	ui.SameLine()
	for _, scope := range []struct {
		kind  tasks.NotificationClear
		key   string
		count int
	}{
		{tasks.ClearReadNotifications, "notifications.clearRead", read},
		{tasks.ClearUnpinnedNotifications, "notifications.clearUnpinned", unpinned},
		{tasks.ClearAllNotifications, "notifications.clearAll", unpinned},
	} {
		ui.Disabled(scope.count == 0)
		if ui.Button(tr(scope.key)+"###"+scope.key, 0, ui.Plain) {
			v.clearNotifications(scope.kind)
		}
		ui.EndDisabled()
		ui.SameLine()
	}
}

func (v *imguiView) markAllNotificationsRead() {
	if err := v.update(func(s *tasks.State) error {
		for _, n := range s.Notifications {
			if !n.Read {
				if err := s.MarkNotificationRead(n.ID, true); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		v.warn(trError(err))
	}
}

func (v *imguiView) clearNotifications(scope tasks.NotificationClear) {
	removed := 0
	if err := v.update(func(s *tasks.State) error {
		removed = s.ClearNotifications(scope)
		return nil
	}); err != nil {
		v.warn(trError(err))
		return
	}
	if removed > 0 {
		v.notice(tr("notifications.cleared", removed))
	}
}
