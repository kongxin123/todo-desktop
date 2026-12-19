package winui

import (
	"context"
	"errors"
	"time"

	"todo-desktop/internal/tasks"
)

const holidayCheckInterval = 24 * time.Hour

type holidayJob string

const (
	holidayAutomatic holidayJob = "automatic"
	holidayManual    holidayJob = "manual"
	holidayImport    holidayJob = "import"
)

type holidayJobResult struct {
	batch tasks.HolidayBatch
	err   error
}

// The UI thread owns the loop; only one worker downloads or imports at a time.
type holidaySyncLoop struct {
	next       time.Time
	checked    tasks.HolidayYears
	job        holidayJob
	result     <-chan holidayJobResult
	cancel     context.CancelFunc
	stopping   bool
	choosing   bool
	lastJob    holidayJob
	lastResult holidayJobResult
	message    string
	details    error
	cacheLabel string
}

func (s *holidaySyncLoop) busy() bool { return s.choosing || s.result != nil }

func (s *holidaySyncLoop) start(parent context.Context, job holidayJob, run func(context.Context) (tasks.HolidayBatch, error)) {
	ctx, cancel := context.WithCancel(parent)
	result := make(chan holidayJobResult, 1)
	s.job, s.result, s.cancel = job, result, cancel
	go func() {
		batch, err := run(ctx)
		result <- holidayJobResult{batch, err}
	}()
}

func (s *holidaySyncLoop) stop() {
	if s.cancel != nil && !s.stopping {
		s.stopping = true
		s.cancel()
	}
}

func (s *holidaySyncLoop) finish(done holidayJobResult) {
	s.cancel()
	s.lastJob, s.lastResult = s.job, done
	s.localizeSummary()
	s.details = done.err
	if errors.Is(done.err, context.Canceled) && done.batch.Failed == 0 {
		s.details = nil
	}
	s.job, s.result, s.cancel, s.stopping = "", nil, nil, false
}

func (s *holidaySyncLoop) localizeSummary() {
	if s.lastJob == "" {
		return
	}
	label := tr("holiday.job." + string(s.lastJob))
	b := s.lastResult.batch
	if s.lastResult.err == nil && b.Updated == 0 && b.Unchanged > 0 && b.Missing == 0 && b.Failed == 0 {
		s.message = tr("holiday.summary.unchanged", label, b.Unchanged)
		return
	}
	if errors.Is(s.lastResult.err, context.Canceled) {
		label = tr("holiday.summary.stopped", label)
	}
	s.message = tr("holiday.summary.done", label, b.Updated, b.Unchanged)
	if b.Missing != 0 {
		s.message = tr("holiday.summary.missing", s.message, b.Missing)
	}
	if b.Failed != 0 {
		s.message = tr("holiday.summary.failed", s.message, b.Failed)
	}
}

func (a *app) startHolidayRefresh(now time.Time, years tasks.HolidayYears, job holidayJob) {
	sync := &a.holidaySync
	if a.holidays == nil || sync.busy() {
		return
	}
	settings := a.state.Settings
	// A manual check of the saved range also satisfies the next automatic check.
	if settings.CalendarHolidaySync && years == settings.CalendarHolidayYears.Resolve(now.Year()) {
		sync.next, sync.checked = now.Add(holidayCheckInterval), years
	}
	sync.start(a.ctx, job, func(ctx context.Context) (tasks.HolidayBatch, error) {
		return a.holidays.Refresh(ctx, years)
	})
}

func (a *app) tickHolidays(now time.Time) {
	if a.holidays == nil {
		return
	}
	sync := &a.holidaySync
	settings := a.state.Settings
	years := settings.CalendarHolidayYears.Resolve(now.Year())
	if !settings.CalendarHolidaySync {
		sync.next = time.Time{}
	}
	if sync.job == holidayAutomatic && (!settings.CalendarHolidaySync || sync.checked != years) {
		sync.stop()
	}
	if sync.result != nil {
		select {
		case done := <-sync.result:
			manual := sync.job != holidayAutomatic
			sync.finish(done)
			if done.batch.Updated != 0 {
				sync.cacheLabel = ""
				if a.imgui != nil {
					a.imgui.board.month = nil
					a.imgui.board.previousMonth = nil
				}
			}
			if a.imgui != nil {
				if manual {
					a.imgui.notice(sync.message)
				}
				invalidatePaint(a.h)
			}
		default:
			return
		}
	}
	if settings.CalendarHolidaySync && !sync.choosing && (sync.checked != years || !now.Before(sync.next)) {
		a.startHolidayRefresh(now, years, holidayAutomatic)
	}
}
