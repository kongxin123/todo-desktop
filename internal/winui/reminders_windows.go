package winui

import (
	"context"
	"errors"
	"time"

	"todo-desktop/internal/dingtalk"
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
}

type pushResult struct {
	key tasks.ReminderKey
	cfg dingtalk.Config
	err error
}

func (a *app) tick(now time.Time) {
	if today := tasks.DayOf(now); today != a.today {
		if a.day == a.today {
			a.day = today
		}
		a.today = today
		a.refresh(tasks.Ref{})
	}
	a.pollRobot(now)
	due := a.state.DueReminders(now)
	if item := a.reminders.nextPush(now, due); item != nil {
		a.push(*item)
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
	d := a.openDialog("任务日程 · 强制提醒", 508, 231, true)
	if d == nil {
		return
	}
	d.label(item.Title, 24, 19, 460, 81)
	d.label("任务时间："+item.Due.Format("2006-01-02 15:04"), 24, 107, 460, 24)
	d.hint("请确认你已看到提醒。确认不会改变任务状态。", 24, 143, 460, 24)
	ok := d.button(idOK, "确认提醒", 368, 183, 116)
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
		a.notice("已确认提醒 · 任务状态不变")
	}
	d.show(ok, idOK)
	pMessageBeep.Call(mbWarning)
}

func (a *app) push(item tasks.Reminder) {
	r := &a.reminders
	cfg := a.state.Settings.Robot
	ctx, cancel := context.WithCancel(a.ctx)
	ch := make(chan pushResult, 1)
	r.pushing, r.cancelPush = ch, cancel
	body := "任务提醒\n" + item.Title + "\n任务时间：" + item.Due.Format("2006-01-02 15:04")
	go func() { ch <- pushResult{item.Key, cfg, a.sendRobot(ctx, cfg, body)} }()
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
	setText(status, "测试消息正在发送…")
	go func() { ch <- a.sendRobot(a.ctx, cfg, "任务日程：这是一条钉钉机器人测试消息。") }()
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
		} else if a.state.Settings.Robot == result.cfg {
			if r.retryAt == nil {
				r.retryAt = make(map[tasks.ReminderKey]time.Time)
			}
			r.retryAt[result.key] = now.Add(time.Minute)
			a.notice("钉钉推送失败：" + result.err.Error() + "；此提醒稍后重试")
		}
	default:
	}
	if r.receipt != nil && !now.Before(r.saveAt) {
		key := *r.receipt
		err := a.update(func(s *tasks.State) error { return s.RecordReminder(key, false, true, now.Location()) })
		if err == nil || errors.Is(err, tasks.ErrStaleReminder) {
			r.receipt = nil
			a.notice("已发送钉钉提醒")
		} else {
			r.saveAt = now.Add(10 * time.Second)
			a.notice("钉钉已接收消息，但保存发送记录失败；将重试保存，不会立即重发")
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
