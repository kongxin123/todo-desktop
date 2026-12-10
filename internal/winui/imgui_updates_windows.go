package winui

import (
	"errors"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/updates"
)

const updateCheckInterval = 24 * time.Hour

type updateResult struct {
	release updates.Result
	err     error
}

// Only the UI thread reads and changes this state. The request goroutine sends
// its result through a buffered channel so it never waits for the UI to exit.
type updateLoop struct {
	started time.Time
	pending <-chan updateResult
	last    updateResult
}

func (a *app) checkForUpdates(now time.Time) {
	if a.updates.pending != nil {
		return
	}
	done := make(chan updateResult, 1)
	a.updates.pending, a.updates.started = done, now
	ctx, version := a.ctx, a.version
	go func() {
		release, err := updates.Check(ctx, version, nil)
		done <- updateResult{release: release, err: err}
	}()
}

func (a *app) tickUpdates(now time.Time) {
	loop := &a.updates
	select {
	case result := <-loop.pending:
		loop.last, loop.pending = result, nil
		if visible(a.h) {
			invalidatePaint(a.h)
		}
	default:
	}
	if a.state.Settings.AutoCheckUpdates && (loop.started.IsZero() || now.Sub(loop.started) >= updateCheckInterval) {
		a.checkForUpdates(now)
	}
}

func (v *imguiView) drawUpdateSettings(automatic *bool) {
	a := v.a
	loop := &a.updates
	ui.Text(tr("settings.updates.title"), ui.TextTitle)
	ui.Text(tr("settings.updates.current", a.version), ui.TextRegular)
	imguiSettingsCheck("settings.updates.automatic", automatic, ui.Available().X)
	ui.Wrap(tr("settings.updates.hint"), ui.TextSmall)
	ui.Disabled(loop.pending != nil)
	check := ui.Button(tr("settings.updates.check")+"###check-updates", 0, ui.Plain)
	ui.EndDisabled()
	if check {
		a.checkForUpdates(time.Now())
	}
	switch {
	case loop.pending != nil:
		ui.Text(tr("settings.updates.checking"), ui.TextSmall)
	case loop.started.IsZero():
		ui.Text(tr("settings.updates.not_checked"), ui.TextSmall)
	case errors.Is(loop.last.err, updates.ErrNoWindowsPackage):
		ui.Wrap(tr("settings.updates.no_package"), ui.TextDanger)
	case loop.last.err != nil:
		ui.Wrap(tr("settings.updates.failed"), ui.TextDanger)
	case loop.last.release.ReleaseURL == "":
		ui.Wrap(tr("settings.updates.current_enough", loop.last.release.Latest), ui.TextRegular)
	default:
		ui.Text(tr("settings.updates.available", loop.last.release.Latest), ui.TextRegular)
		if ui.Button(tr("settings.updates.open_release")+"###open-update-release", 0, ui.Link) {
			page := loop.last.release.ReleaseURL
			v.onFrame(func() {
				if !openURL(page) {
					v.warn(tr("settings.updates.open_failed", page))
				}
			})
		}
	}
}
