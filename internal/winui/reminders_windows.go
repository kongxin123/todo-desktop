package winui

import (
	"context"
	"errors"
	"time"

	"todo-desktop/internal/dingtalk"
	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
)

type reminderLoop struct {
	pushing                chan pushResult
	cancelPush             context.CancelFunc
	pushAt                 time.Time
	retryAt                map[tasks.ReminderKey]time.Time
	saveAt                 time.Time
	receipt                *tasks.ReminderKey
	testing                chan error
	testDialog             *dialog
	testButton, testStatus hwnd
	// toasted remembers which reminders already produced a Windows
	// notification, so the 1s tick does not repeat it while the alert waits.
	toasted map[tasks.ReminderKey]bool
	// logged remembers reminders already written to the history, so the tick
	// does not refresh and re-save the state every second while an alert waits
	// for acknowledgment. Desktop and DingTalk are merged in the history row.
	logged map[tasks.ReminderKey]bool
}

type pushResult struct {
	key  tasks.ReminderKey
	item tasks.Reminder
	cfg  dingtalk.Config
	err  error
}

func (a *app) tick(now time.Time) {
	if today := tasks.DayOf(now); today != a.today {
		if a.day == a.today {
			a.day = today
		}
		a.today = today
		a.refresh(tasks.Ref{})
	}
	nextOverdue := a.state.NextOverdueAt(now)
	if !a.overdueAt.IsZero() && !now.Before(a.overdueAt) && a.imgui != nil {
		a.refresh(tasks.Ref{})
	}
	a.overdueAt = nextOverdue
	a.cleanupCompleted(now)
	a.tickHolidays(now)
	a.pollRobot(now)
	due := a.state.DueNotifications(now)
	if item := a.reminders.nextPush(now, due); item != nil {
		a.push(*item)
	}
	for _, item := range due {
		if item.ShowLocal {
			a.showWindowsNotification(item)
		}
	}
	if a.imgui != nil && a.imgui.alert == nil && a.messageDepth == 0 {
		for _, item := range due {
			if item.ShowLocal {
				a.imgui.showReminder(item)
				break
			}
		}
	}
}

// cleanupCompleted deletes completed tasks and completed occurrences once the
// configured delay has passed. One-off tasks disappear entirely; repeating
// tasks keep the series and drop only the completed dates.
func (a *app) cleanupCompleted(now time.Time) {
	if a.store == nil || !a.state.CompletedCleanupPending(now) {
		return
	}
	removed, changed := 0, false
	if err := a.update(func(s *tasks.State) error {
		removed, changed = s.CleanCompleted(now)
		return nil
	}); err != nil {
		return
	}
	if !changed {
		return
	}
	if a.imgui != nil {
		a.imgui.refresh(tasks.Ref{})
	} else if a.board != nil || a.list != 0 {
		a.refresh(tasks.Ref{})
	}
	if removed > 0 {
		a.notice(tr("settings.tasks.cleanup.notice", removed))
	}
}

// showWindowsNotification posts each due reminder once to the Windows
// notification area, in addition to the in-app alert. Keeping the record only
// in memory means a restart can post it again, which is how the alert itself
// recovers after the app was closed at the reminder time.
func (a *app) showWindowsNotification(item tasks.Reminder) {
	r := &a.reminders
	if r.toasted[item.Key] {
		return
	}
	if r.toasted == nil {
		r.toasted = make(map[tasks.ReminderKey]bool)
	}
	// Bounded: drop entries that no longer correspond to any open reminder.
	if len(r.toasted) > 64 {
		clear(r.toasted)
	}
	toast := a.toast
	if toast == nil {
		toast = a.showToast
	}
	if toast(reminderTitle(item), item.Title+"\n"+reminderTimesText(item)) {
		r.toasted[item.Key] = true
		a.recordNotification(item, true, false)
	}
}

// recordNotification adds one delivery to the history. RecordNotification
// merges desktop and DingTalk for the same reminder, so the 1s tick and a
// restart do not duplicate entries. A reminder already logged in this process
// is skipped; the domain check covers a restart, where an entry from the
// previous run already exists.
func (a *app) recordNotification(item tasks.Reminder, desktop, pushed bool) {
	r := &a.reminders
	if r.logged[item.Key] {
		return
	}
	if r.logged == nil {
		r.logged = make(map[tasks.ReminderKey]bool)
	}
	if len(r.logged) > 128 {
		clear(r.logged)
	}
	created := time.Now()
	if err := a.update(func(s *tasks.State) error {
		s.RecordNotification(item, created, desktop, pushed)
		return nil
	}); err != nil {
		// The reminder itself was delivered; a failed history write must not
		// make the app retry the notification.
		return
	}
	r.logged[item.Key] = true
	if a.imgui != nil {
		a.imgui.boardChanged()
	}
}

func (r *reminderLoop) nextPush(now time.Time, due []tasks.Reminder) *tasks.Reminder {
	if r.pushing != nil || r.receipt != nil || now.Before(r.pushAt) {
		return nil
	}
	var next *tasks.Reminder
	var earliest time.Time
	var activeRetries map[tasks.ReminderKey]time.Time
	for i := range due {
		item := &due[i]
		if !item.Push {
			continue
		}
		at := r.retryAt[item.Key]
		if !at.IsZero() {
			if activeRetries == nil {
				activeRetries = make(map[tasks.ReminderKey]time.Time)
			}
			activeRetries[item.Key] = at
		}
		// First attempts take precedence over retries, including when many
		// earlier reminders have already failed and become eligible again.
		if !now.Before(at) && (next == nil || at.Before(earliest)) {
			next, earliest = item, at
		}
	}
	r.retryAt = activeRetries
	return next
}

func (a *app) showReminder(item tasks.Reminder) {
	a.cancelClick()
	d := a.openDialog(reminderTitle(item), 508, 231, true)
	if d == nil {
		return
	}
	d.label(item.Title, 24, 19, 460, 74)
	d.label(reminderTimesText(item), 24, 98, 460, 44)
	d.hint(reminderHint(item), 24, 143, 460, 24)
	ok := d.button(idOK, tr("reminder.ack"), 368, 183, 116)
	d.onCommand = func(id, code int) {
		if id != idOK || code != 0 {
			return
		}
		err := a.update(func(s *tasks.State) error { return s.RecordReminder(item.Key, true, false, time.Local) })
		if err != nil && !errors.Is(err, tasks.ErrStaleReminder) {
			a.warn(d.h, err.Error())
			return
		}
		d.close()
		a.notice(tr("reminder.ackNotice"))
	}
	d.show(ok, idOK)
	pMessageBeep.Call(mbWarning)
}

const reminderTimeLayout = "2006-01-02 15:04"

func reminderLabel(row tasks.Occurrence) string {
	if at := row.ReminderAt(time.Local); !at.IsZero() {
		return at.Format(reminderTimeLayout)
	}
	return tr("reminder.disabled")
}

// deadlineAlertText describes the automatic deadline-day alert for viewers.
func deadlineAlertText(t tasks.Task) string {
	if t.Deadline == "" {
		return ""
	}
	return tr("reminder.deadlineDay", t.StrongReminderAt(time.Local).Format(reminderTimeLayout))
}

func reminderTimesText(item tasks.Reminder) string {
	return reminderTimes(language(), item)
}

func reminderTimes(c *i18n.Catalog, item tasks.Reminder) string {
	switch item.Key.Kind {
	case tasks.AdvanceReminder:
		text := c.Text("reminder.triggerTime", item.Trigger.Format(reminderTimeLayout))
		if item.Due.IsZero() {
			return text
		}
		if item.AdvanceReference == tasks.AdvanceFromDeadline {
			// The deadline is the reference, so show it as the reminder's task
			// time line rather than repeating the trigger.
			return text + "\n" + c.Text("reminder.deadlineTime", item.Due.Format(reminderTimeLayout))
		}
		if !item.Due.Equal(item.Trigger) {
			text += "\n" + c.Text("reminder.taskTime", item.Due.Format(reminderTimeLayout))
		}
		return text
	case tasks.OverdueReminder:
		deadline := item.Deadline.Format(reminderTimeLayout)
		if item.DeadlineDateOnly {
			deadline = c.Text("reminder.endOfDay", item.Deadline.Format("2006-01-02"))
		}
		return c.Text("reminder.deadlineTime", deadline)
	}
	if !item.Deadline.IsZero() {
		deadline := item.Deadline.Format(reminderTimeLayout)
		if item.DeadlineDateOnly {
			deadline = c.Text("reminder.endOfDay", item.Deadline.Format("2006-01-02"))
		}
		text := c.Text("reminder.deadlineTime", deadline)
		if !item.Due.IsZero() {
			text += "\n" + c.Text("reminder.taskTime", item.Due.Format(reminderTimeLayout))
		}
		if item.Key.Kind == tasks.DeadlineReminder {
			text = c.Text("reminder.triggerTime", item.Trigger.Format(reminderTimeLayout)) + "\n" + text
		}
		return text
	}
	text := c.Text("reminder.triggerTime", item.Trigger.Format(reminderTimeLayout))
	if !item.Due.IsZero() && !item.Due.Equal(item.Trigger) {
		text += "\n" + c.Text("reminder.taskTime", item.Due.Format(reminderTimeLayout))
	}
	return text
}

// reminderTitle labels the popup by what it is asking the user to notice.
func reminderTitle(item tasks.Reminder) string {
	if item.Key.SubtaskID != "" {
		return tr("reminder.title.subtask", tr("app.name"))
	}
	switch item.Key.Kind {
	case tasks.DeadlineStrong:
		return tr("reminder.title.deadline", tr("app.name"))
	case tasks.OverdueReminder:
		return tr("reminder.title.overdue", tr("app.name"))
	case tasks.AdvanceReminder:
		return tr("reminder.title.advance", tr("app.name"))
	default:
		return tr("reminder.title.required", tr("app.name"))
	}
}

// reminderHint explains what acknowledging a special alert means. An ordinary
// reminder returns an empty string and falls back to the standard hint.
func reminderHint(item tasks.Reminder) string {
	switch item.Key.Kind {
	case tasks.DeadlineStrong:
		if today := tasks.DayOf(time.Now()); today > item.Key.Day {
			return tr("reminder.overdueHint")
		}
		return tr("reminder.dueTodayHint")
	case tasks.AdvanceReminder:
		return tr("reminder.advanceHint")
	default:
		return ""
	}
}

// pushBody is the DingTalk message for one reminder, titled in the UI
// language so a push reads like the notification it mirrors.
func pushBody(item tasks.Reminder) string {
	title := tr("reminder.push.title")
	if item.Key.SubtaskID != "" {
		title = tr("reminder.push.subtaskTitle")
	}
	switch item.Key.Kind {
	case tasks.DeadlineStrong:
		title = tr("reminder.push.deadlineTitle")
	case tasks.OverdueReminder:
		title = tr("reminder.push.overdueTitle")
	case tasks.AdvanceReminder:
		title = tr("reminder.push.advanceTitle")
	}
	return title + "\n" + item.Title + "\n" + reminderTimesText(item)
}

func (a *app) push(item tasks.Reminder) {
	r := &a.reminders
	cfg := a.state.Settings.Robot
	ctx, cancel := context.WithCancel(a.ctx)
	ch := make(chan pushResult, 1)
	r.pushing, r.cancelPush = ch, cancel
	body := pushBody(item)
	go func() { ch <- pushResult{item.Key, item, cfg, a.sendRobot(ctx, cfg, body)} }()
}

func (a *app) robotChanged() {
	r := &a.reminders
	if r.cancelPush != nil {
		r.cancelPush()
	}
	r.pushAt, r.retryAt = time.Time{}, nil
}

func (a *app) testRobot(d *dialog, button, status hwnd, cfg dingtalk.Config) {
	r := &a.reminders
	ch := make(chan error, 1)
	r.testing, r.testDialog, r.testButton, r.testStatus = ch, d, button, status
	enable(button, false)
	setText(status, tr("settings.robot.testing"))
	go func() {
		ch <- a.sendRobot(a.ctx, cfg, tr("settings.robot.test_message", tr("app.name")))
	}()
}

func (a *app) pollRobot(now time.Time) {
	r := &a.reminders
	select {
	case result := <-r.pushing:
		r.cancelPush()
		r.pushing, r.cancelPush = nil, nil
		r.pushAt = now.Add(4 * time.Second)
		if result.err == nil {
			delete(r.retryAt, result.key)
			r.receipt, r.saveAt = &result.key, now
			a.recordNotification(result.item, false, true)
		} else if a.state.Settings.Robot == result.cfg {
			if r.retryAt == nil {
				r.retryAt = make(map[tasks.ReminderKey]time.Time)
			}
			r.retryAt[result.key] = now.Add(time.Minute)
			a.notice(tr("reminder.pushFailed", trError(result.err)))
		}
	default:
	}
	if r.receipt != nil && !now.Before(r.saveAt) {
		key := *r.receipt
		err := a.update(func(s *tasks.State) error { return s.RecordReminder(key, false, true, now.Location()) })
		if err == nil || errors.Is(err, tasks.ErrStaleReminder) {
			r.receipt = nil
			a.notice(tr("reminder.pushed"))
		} else {
			r.saveAt = now.Add(10 * time.Second)
			a.notice(tr("reminder.saveReceiptFailed"))
		}
	}
	select {
	case err := <-r.testing:
		if a.imgui != nil {
			a.imgui.finishRobotTest(err)
		}
		r.testing, r.testDialog = nil, nil
	default:
	}
}
