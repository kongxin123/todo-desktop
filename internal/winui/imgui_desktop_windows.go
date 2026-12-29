package winui

import (
	"errors"
	"strconv"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

const (
	frameTimer        = 2 // independent of the 1s reminder timer
	trayRendererIdle  = 30 * time.Second
	wmShowWindow      = 0x0018
	wmEnterSizeMove   = 0x0231
	wmExitSizeMove    = 0x0232
	firstClickTimerID = 100
)

var pValidate = user.NewProc("ValidateRect")

type imguiView struct {
	a                          *app
	main                       imguiWindow
	alert                      *imguiWindow
	alertAt                    time.Time
	trayReleaseAt              time.Time
	frameErr                   error
	board                      imguiBoard
	mode                       imguiBoardMode
	scheduleStart              tasks.Day
	scheduleReveal             tasks.Day     // Keep an explicitly chosen date visible in a wide grid.
	calendarView               calendarView  // All three views share the reference day in a.day.
	calendarAnim               calendarSlide // In-flight page/view slide; dir 0 when idle.
	calendarShown              bool          // The calendar card has been drawn since it opened.
	wheelAccum                 float32       // Fractional wheel deltas accumulate to one page.
	timelineStart, timelineEnd tasks.Day
	timelinePeriod             timelineRangePeriod
	timelineAxisScale          timelineViewScale // Session-only axis granularity; never changes the date range.
	timelineRenderedDayWidth   float32
	timelineDayWidth           float32 // Zero fits automatically; wheel zoom is session-only geometry.
	timelineScrollX            float32
	timelineScrollY            float32
	timelineScrollReset        bool
	timelineReveal             tasks.Day // One-shot date focus, resolved against the measured viewport.
	timelineDrag               *imguiTimelineDrag
	timelineDisplayWidths      map[tasks.Ref]float32 // Session-only title widths; never schedule data.
	timelineChildGesture       *imguiTimelineChildGesture
	timelineExportPending      *timelineExportRequest
	timelineExportBusy         bool
	timelineExportPainting     bool
	filter                     tasks.Filter
	selected                   tasks.Ref
	revision                   uint64
	footer                     string

	modals      []imguiModal
	modalID     uint64
	modalSeen   uint64
	after       []func()
	clickID     uintptr
	clickSeq    uintptr
	clickAction func()
	clickRef    tasks.Ref
	clickAt     ui.Vec    // cursor position of the pending click's release
	doubleRef   tasks.Ref // second press of a double-click, not yet released
	// Middle-button (wheel button) gestures use their own pending timer so
	// they never cancel a pending left click and vice versa.
	middleClickID     uintptr
	middleClickSeq    uintptr
	middleClickAction func()
	middleClickRef    tasks.Ref
	middleClickAt     ui.Vec
	blankClick        string // column with a pending blank-area single click
	blankDouble       string // same column required on the second release
	dragTask          tasks.Ref
	dragCategory      string
	// columnResize holds the category whose width is being dragged, the press
	// position and its starting width. The width is committed on release.
	columnResize *imguiColumnResize
	// dividers are the current checklist column dividers in client pixels at
	// the UI scale. WM_SETCURSOR uses them to show the resize pointer.
	dividers dividerSpans

	testModal  uint64
	testResult string
}

// imguiColumnResize is one in-progress width drag of a checklist column.
type imguiColumnResize struct {
	category string
	startX   float32 // pointer position when the drag began
	width    int     // width at the start of the drag
	current  int     // width under the pointer now
}

type imguiModal struct {
	id                uint64
	title             func() string
	size              ui.Vec
	draw              func()
	dismissOnBackdrop bool
	// beforeClose is consulted when the user asks to close the dialog (the
	// title-bar close button, Escape, the backdrop or its Cancel button). It
	// returns true when closing may proceed; false keeps the dialog open, for
	// example after opening an "unsaved changes" confirmation of its own.
	beforeClose func() bool
}

// Each visible surface has its own ImGui context. The reminder's HWND and
// render target are independent of the (possibly hidden) main window.
type imguiWindow struct {
	h        hwnd
	view     *imguiView
	chrome   windowChrome
	surface  *ui.Surface
	draw     func()
	interval uintptr
	painting bool
}

func (v *imguiView) setup() error {
	v.clickSeq = firstClickTimerID
	v.middleClickSeq = firstClickTimerID + 0x100000
	return v.main.init(v, v.a.h, true, v.drawDesktop)
}

func (a *app) imguiScale() float32 {
	return float32(a.dpi*a.state.Settings.EffectiveFontSize()) / (96 * tasks.DefaultFontSize)
}

func (a *app) imguiPx(n int) int { return int(float32(n)*a.imguiScale() + .5) }

func (w *imguiWindow) init(v *imguiView, h hwnd, main bool, draw func()) error {
	w.h, w.view, w.draw = h, v, draw
	w.chrome = windowChrome{a: v.a, h: h, resizable: main, captionPx: v.a.imguiPx}
	if main {
		x, _, _ := pMetrics.Call(32) // SM_CXSIZEFRAME
		y, _, _ := pMetrics.Call(33) // SM_CYSIZEFRAME
		padding, _, _ := pMetrics.Call(92)
		w.chrome.edgeX, w.chrome.edgeY = int32(x+padding), int32(y+padding)
		w.chrome.captionTargets = 3
	}
	// The main window may start hidden. Reminders still check that their
	// renderer is available before taking over the screen.
	var err error
	if w.surface, err = ui.New(uintptr(h), !main); err != nil {
		return err
	}
	if main {
		windowProcs[h] = v.message
	} else {
		windowProcs[h] = w.message
	}
	return w.chrome.setupFrame()
}

func (w *imguiWindow) dispose() {
	if w.interval != 0 {
		pKillTimer.Call(uintptr(w.h), frameTimer)
		w.interval = 0
	}
	w.surface.Close()
	w.surface = nil
}

func (w *imguiWindow) scheduleFrames() {
	interval := uintptr(0)
	if visible(w.h) && !minimized(w.h) {
		interval = 16
		if !focused(w.h) {
			interval = 80
		}
	}
	if w.interval == interval {
		return
	}
	pKillTimer.Call(uintptr(w.h), frameTimer)
	w.interval = 0
	if interval != 0 {
		if r, _, _ := pSetTimer.Call(uintptr(w.h), frameTimer, interval, 0); r != 0 {
			w.interval = interval
		}
		invalidatePaint(w.h)
	}
}

func (w *imguiWindow) paint() {
	pValidate.Call(uintptr(w.h), 0)
	if w.painting || w.surface == nil || w.view.frameErr != nil {
		return
	}
	w.painting = true
	settings := w.view.a.state.Settings
	appearance := ui.Appearance{
		Theme: settings.EffectiveThemeFor(w.view.a.presets, w.view.a.darkMode()),
		Font:  imguiFontChoices[imguiFontIndex(settings.FontStyle)].font,
		Scale: w.view.a.imguiScale(),
	}
	err := w.surface.Render(appearance, func() {
		ui.Root()
		w.draw()
		ui.EndRoot()
	})
	w.painting = false
	v := w.view
	if err != nil {
		v.frameErr = err
		pPostQuit.Call(1)
		return
	}
	// Native window changes can send messages synchronously. Do them only
	// after submitting the current ImGui frame and releasing its context.
	pending := v.after
	v.after = nil
	for _, f := range pending {
		f()
	}
}

func (w *imguiWindow) message(m uint32, wp, lp uintptr) (uintptr, bool) {
	if m == wmSetCursor && w.view != nil && w.view.handleSetCursor() {
		// Over a column divider: keep the resize pointer instead of letting
		// ImGui reset it to the arrow.
		return 1, true
	}
	if w.surface != nil {
		if result, handled := w.surface.Message(m, wp, lp); handled {
			return result, true
		}
	}
	switch m {
	case wmNCCalcSize, wmNCHitTest, wmEraseBackground:
		return w.chrome.message(m, wp, lp)
	case wmPaint:
		w.paint()
		return 0, true
	case wmTimer:
		if wp == frameTimer {
			invalidatePaint(w.h)
			return 0, true
		}
	case wmSize, wmSetFocus, wmKillFocus, wmEnterSizeMove, wmExitSizeMove:
		if m == wmSize {
			w.chrome.updateCornerClip()
		}
		w.scheduleFrames()
	case wmShowWindow:
		// During WM_SHOWWINDOW the visible flag may not have changed yet.
		// WM_WINDOWPOSCHANGED (before the next paint) also updates the timer.
		if wp == 0 && w.interval != 0 {
			pKillTimer.Call(uintptr(w.h), frameTimer)
			w.interval = 0
		}
	case 0x0047: // WM_WINDOWPOSCHANGED
		w.scheduleFrames()
	case wmClose:
		// Forced reminder: no close/minimize action before acknowledgement.
		return 0, true
	case wmDestroy:
		w.dispose()
		return 0, true
	case wmMouseMove, wmMouseLeave, wmKeyDown, wmKeyUp,
		0x0102, 0x0106, // WM_CHAR, WM_SYSCHAR
		0x010d, 0x010e, 0x010f, // IME start, end, composition
		0x0201, wmLButtonUp, 0x0204, wmRButtonUp, 0x020a, 0x020e:
		if visible(w.h) && !minimized(w.h) {
			invalidatePaint(w.h)
		}
	}
	return 0, false
}

func (v *imguiView) message(m uint32, w, l uintptr) (uintptr, bool) {
	a := v.a
	// The main window's proc is this method, not imguiWindow.message below.
	// Answer the resize pointer here before any other handling.
	if m == wmSetCursor && v.handleSetCursor() {
		return 1, true
	}
	switch m {
	case a.tray.taskbarCreated:
		if m != 0 {
			a.tray.added, a.tray.version4 = false, false
			a.restoreTray()
			return 0, true
		}
	case wmTrayIcon:
		a.trayCallback(w, l)
		return 0, true
	case wmActivateInstance:
		a.activate()
		return 0, true
	case wmGetMinMax:
		if l != 0 {
			info := readNative[minMaxInfo](l)
			area := workArea(a.h)
			info.MinTrack.X = int32(min(a.imguiPx(930), area.width()))
			info.MinTrack.Y = int32(min(a.imguiPx(565), area.height()))
			writeNative(l, &info)
		}
		return 0, true
	case wmTimer:
		switch w {
		case clockTimer:
			now := time.Now()
			if !v.trayReleaseAt.IsZero() && !now.Before(v.trayReleaseAt) {
				v.trayReleaseAt = time.Time{}
				if !visible(a.h) {
					v.main.surface.ReleaseRenderer()
				}
			}
			a.tickUpdates(now)
			a.tickSystemTheme(now)
			a.tick(now)
			return 0, true
		case v.clickID:
			if w != 0 {
				action := v.clickAction
				v.cancelClick()
				if a.canClose() && visible(a.h) && !minimized(a.h) {
					action()
				}
				return 0, true
			}
		case v.middleClickID:
			if w != 0 {
				action := v.middleClickAction
				v.cancelMiddleClick()
				if a.canClose() && visible(a.h) && !minimized(a.h) {
					action()
				}
				return 0, true
			}
		}
	case wmKillFocus:
		if v.blankClick != "" {
			v.cancelClick()
		}
		v.blankDouble = ""
	case wmShowWindow:
		if w != 0 {
			v.trayReleaseAt = time.Time{}
		}
	case wmClose:
		if !a.canClose() {
			return 0, true
		}
		if a.addTray() {
			v.cancelClick()
			if visible(a.h) {
				show(a.h, false)
				v.trayReleaseAt = time.Now().Add(trayRendererIdle)
			}
			return 0, true
		}
		return 0, false // OS destroys the window when the tray isn't usable.
	case wmDestroy:
		v.cancelClick()
		v.main.dispose()
		a.removeTray()
		pPostQuit.Call(0)
		return 0, true
	}
	return v.main.message(m, w, l)
}

func (v *imguiView) onFrame(action func()) { v.after = append(v.after, action) }

func (v *imguiView) drawDesktop() {
	v.dividers = v.dividers[:0] // Only the checklist drawn this frame can offer resizing.
	v.clickMovedPastSlop()
	v.middleClickMovedPastSlop()
	if count := ui.LeftPressCount(); count != 0 {
		v.blankDouble = ""
		if column := v.blankClick; column != "" {
			// A new press supersedes the pending blank-area click. A double-click
			// will open the editor only when that press ends in the same column.
			v.cancelClick()
			if count == 2 {
				v.blankDouble = column
			}
		}
	}
	if (v.dragTask.TaskID != "" || v.dragCategory != "") && !ui.DragActive() {
		v.dragTask = tasks.Ref{}
		v.dragCategory = ""
	}
	bounds := ui.Available()
	v.drawTitle(bounds.X)
	p := ui.Vec{X: epPagePadding, Y: epChromeHeight}
	width, height := max(1, bounds.X-2*p.X), max(1, bounds.Y-p.Y-36)
	const sideWidth, gap = 40, 16
	ui.Place(p)
	if ui.Child("app-sidebar", ui.Vec{X: sideWidth, Y: height}, ui.ChildNoScroll) {
		v.drawSidebar()
	}
	ui.EndChild()

	divider := p.X + sideWidth + gap/2
	ui.Rule(ui.Vec{X: divider, Y: p.Y}, ui.Vec{X: divider, Y: p.Y + height}, ui.Divider)
	ui.Place(ui.Vec{X: p.X + sideWidth + gap, Y: p.Y})
	if ui.Child("app-body", ui.Vec{X: max(1, width-sideWidth-gap), Y: height}, ui.ChildNoScroll) {
		v.drawMain()
	}
	ui.EndChild()
	line := bounds.Y - 32
	ui.Rule(ui.Vec{X: 20, Y: line}, ui.Vec{X: bounds.X - 20, Y: line}, ui.Divider)
	ui.TextAt(ui.Vec{X: 20, Y: line}, ui.Vec{X: bounds.X - 20, Y: bounds.Y}, v.footer, ui.MutedInk, 12, 0)
	v.drawModal()
}

func (v *imguiView) drawTitle(width float32) {
	const size = epChromeButton
	h := v.a.h
	maximized := v.main.chrome.maximized()
	ui.Box(ui.Vec{}, ui.Vec{X: width, Y: epChromeHeight}, ui.TitleBar, ui.NoColor, 0)
	ui.TextAt(ui.Vec{X: epChromePadding}, ui.Vec{X: width - 3*size, Y: epChromeHeight}, tr("app.name"), ui.TitleInk, epTitleSize, 0)
	labels := [3]string{tr("window.closeToTray"), tr("window.maximize"), tr("window.minimize")}
	if maximized {
		labels[1] = tr("window.restore")
	}
	for i, label := range labels {
		p := ui.Vec{X: width - float32((i+1)*size)}
		ui.Place(p)
		hit := ui.Hit("caption/"+strconv.Itoa(i), ui.Vec{X: size, Y: size})
		if hit.Hovered || hit.Active {
			color := ui.HoverFill
			if hit.Active {
				color = ui.AccentSoft
			}
			ui.Box(p, ui.Vec{X: p.X + size, Y: size}, color, ui.NoColor, epRadius)
		}
		ink := ui.TitleInk
		if hit.Hovered || hit.Active {
			ink = ui.AccentText
		}
		drawCaptionIcon(ui.Vec{X: p.X + size/2, Y: size / 2}, i, maximized, ink)
		ui.Tip(label)
		if !hit.Pressed {
			continue
		}
		v.onFrame(func() {
			switch i {
			case frameClose:
				send(h, wmClose, 0, 0)
			case frameMinimize:
				v.cancelClick()
				send(h, wmSysCommand, scMinimize, 0)
			case frameMaximize:
				command := uintptr(scMaximize)
				if maximized {
					command = scRestore
				}
				send(h, wmSysCommand, command, 0)
			}
		})
	}
}

// Element Plus Close, Minus and FullScreen icon paths, at a 16px scale.
func drawCaptionIcon(at ui.Vec, icon int, maximized bool, rgb uint32) {
	stroke := func(x, y, endX, endY float32) {
		ui.Rule(ui.Vec{X: at.X + x, Y: at.Y + y}, ui.Vec{X: at.X + endX, Y: at.Y + endY}, rgb)
	}
	switch {
	case icon == frameClose:
		stroke(-5, -5, 5, 5)
		stroke(5, -5, -5, 5)
	case icon == frameMinimize:
		stroke(-6, 0, 6, 0)
	case maximized:
		stroke(-2, -4, -2, -6)
		stroke(-2, -6, 6, -6)
		stroke(6, -6, 6, 2)
		stroke(6, 2, 4, 2)
		ui.Box(ui.Vec{X: at.X - 5, Y: at.Y - 3}, ui.Vec{X: at.X + 3, Y: at.Y + 5}, ui.NoColor, rgb, 0)
	default:
		for _, x := range []float32{-1, 1} {
			for _, y := range []float32{-1, 1} {
				stroke(x*6, y*2, x*6, y*6)
				stroke(x*6, y*6, x*2, y*6)
			}
		}
	}
}

func (v *imguiView) open(title string, size ui.Vec, draw func()) {
	v.openModal(title, size, false, draw)
}

// A task editor can stay open underneath Settings when the language changes.
func (v *imguiView) openLocalized(key string, size ui.Vec, draw func()) {
	v.addModal(func() string { return tr(key) }, size, false, draw)
}

func (v *imguiView) openModal(title string, size ui.Vec, dismissOnBackdrop bool, draw func()) {
	v.addModal(func() string { return title }, size, dismissOnBackdrop, draw)
}

func (v *imguiView) addModal(title func() string, size ui.Vec, dismissOnBackdrop bool, draw func()) {
	v.cancelClick()
	v.modalID++
	v.modals = append(v.modals, imguiModal{id: v.modalID, title: title, size: size, draw: draw, dismissOnBackdrop: dismissOnBackdrop})
	invalidatePaint(v.a.h)
}

// setBeforeClose installs the close guard on the top dialog. Call it right
// after the dialog was opened so it survives translation of the title.
func (v *imguiView) setBeforeClose(check func() bool) {
	if n := len(v.modals); n != 0 {
		v.modals[n-1].beforeClose = check
	}
}

func (v *imguiView) close() {
	if n := len(v.modals); n != 0 {
		v.modals[n-1] = imguiModal{}
		v.modals = v.modals[:n-1]
	}
}

// requestClose asks the top dialog whether it may close and closes it when
// allowed. Dialogs with unsaved edits use beforeClose to ask first.
func (v *imguiView) requestClose() bool {
	n := len(v.modals)
	if n == 0 {
		return true
	}
	check := v.modals[n-1].beforeClose
	if check != nil && !check() {
		return false
	}
	v.close()
	return true
}

func (v *imguiView) drawModal() {
	if len(v.modals) == 0 {
		return
	}
	m := v.modals[len(v.modals)-1]
	if !ui.Modal("##application-dialog", m.size) {
		return
	}
	firstFrame := v.modalSeen != m.id
	if firstFrame {
		ui.ClearActive()
		v.modalSeen = m.id
	}
	// Do not reuse the click that opened the detail as a backdrop dismissal.
	dismiss := m.dismissOnBackdrop && !firstFrame && ui.ModalBackdropClicked()
	ui.PushID(strconv.FormatUint(m.id, 10))
	p, width := ui.Cursor(), ui.Available().X
	ui.TextAt(p, ui.Vec{X: p.X + width - 34, Y: p.Y + 32}, m.title(), ui.Ink, 18, 0)
	ui.Place(ui.Vec{X: p.X + width - 28, Y: p.Y})
	close := ui.Hit("close-dialog", ui.Vec{X: 28, Y: 28})
	ink := ui.MutedInk
	if close.Hovered || (close.Focused && close.NavVisible) {
		ink = ui.AccentText
	}
	drawCaptionIcon(ui.Vec{X: p.X + width - 14, Y: p.Y + 14}, frameClose, false, ink)
	ui.Tip(tr("common.close"))
	if dismiss || close.Pressed || ui.ModalEscape() {
		if !v.requestClose() {
			// A confirmation or warning now sits above this dialog. Leave the
			// rest of the frame to that dialog.
			ui.PopID()
			ui.EndModal()
			return
		}
	} else {
		ui.Place(ui.Vec{X: p.X, Y: p.Y + 42})
		m.draw()
	}
	ui.PopID()
	if len(v.modals) == 0 {
		ui.ClosePopup()
	}
	ui.EndModal()
}

func (v *imguiView) prompt(title, body string, confirmed func()) {
	first := true
	v.open(title, ui.Vec{X: 490, Y: 262}, func() {
		if ui.Child("prompt-text", ui.Vec{Y: max(1, ui.Available().Y-49)}, 0) {
			ui.Wrap(body, ui.TextRegular)
		}
		ui.EndChild()
		width := float32(92)
		if confirmed != nil {
			width += 100
		}
		p := ui.Cursor()
		p.X += max(0, ui.Available().X-width)
		ui.Place(p)
		if first {
			ui.FocusNext(true)
			first = false
		}
		if confirmed == nil {
			if ui.Button(tr("common.ack"), 92, ui.Primary) {
				v.close()
			}
			return
		}
		cancel := ui.Button(tr("common.cancel"), 92, ui.Plain)
		ui.SameLine()
		yes := ui.Button(tr("common.confirm"), 92, ui.Primary)
		if cancel || yes {
			v.close()
			if yes {
				confirmed()
			}
		}
	})
}

func (v *imguiView) confirm(title, body string, confirmed func()) { v.prompt(title, body, confirmed) }
func (v *imguiView) warn(body string)                             { v.prompt(tr("app.name"), body, nil) }
func (v *imguiView) notice(s string)                              { v.footer = s }

// confirmDiscard asks before closing a dialog with unsaved edits. Closing the
// confirmation itself or choosing Keep editing returns to the dialog.
func (v *imguiView) confirmDiscard(onDiscard func()) {
	first := true
	v.open(tr("task.editor.unsavedTitle"), ui.Vec{X: 490, Y: 262}, func() {
		if ui.Child("prompt-text", ui.Vec{Y: max(1, ui.Available().Y-49)}, 0) {
			ui.Wrap(tr("task.editor.unsavedBody"), ui.TextRegular)
		}
		ui.EndChild()
		width := float32(108)*2 + 8
		p := ui.Cursor()
		p.X += max(0, ui.Available().X-width)
		ui.Place(p)
		if first {
			ui.FocusNext(true)
			first = false
		}
		keep := ui.Button(tr("task.editor.keepEditing")+"###discard-keep", 108, ui.Plain)
		ui.SameLine()
		discard := ui.Button(tr("task.editor.discardClose")+"###discard-close", 108, ui.Primary)
		if keep || discard {
			v.close()
			if discard {
				onDiscard()
			}
		}
	})
}

func (v *imguiView) boardChanged() {
	v.cancelClick()
	v.revision++
}

func (v *imguiView) refresh(keep tasks.Ref) {
	v.pruneBoardCategories()
	v.selected = keep
	v.boardChanged()
	invalidatePaint(v.a.h)
}

func (v *imguiView) update(change func(*tasks.State) error) error {
	if err := v.a.update(change); err != nil {
		return err
	}
	v.refresh(v.selected)
	return nil
}

func (v *imguiView) changeStatus(row tasks.Occurrence, status tasks.Status) bool {
	if row.StoredStatus() == status {
		return true
	}
	ref := row.Ref()
	if err := v.update(func(s *tasks.State) error { return s.SetStatus(ref, status) }); err != nil {
		v.warn(trError(err))
		return false
	}
	v.selected = ref
	v.notice(tr("status.updated", statusText(status)))
	return true
}

// singleClickDelay bounds how long a single-click action waits for a possible
// second click. Waiting the full system interval (500 ms by default) made
// every click feel sluggish, so actions fire sooner: a following double-click
// still runs only the double action, because the second press cancels the
// pending timer. 400 ms stays long enough for an ordinary double-click.
func singleClickDelay() uintptr {
	interval, _, _ := pDoubleClickTime.Call()
	return min(interval, 400)
}

func (v *imguiView) queueClick(ref tasks.Ref) {
	if v.queueSingleClick(func() { v.perform(ref, v.a.state.Settings.SingleClick) }) {
		v.clickRef = ref
	}
}

func (v *imguiView) queueSingleClick(action func()) bool {
	v.cancelClick()
	v.clickSeq++
	v.clickID, _, _ = pSetTimer.Call(uintptr(v.a.h), v.clickSeq, singleClickDelay(), 0)
	if v.clickID == 0 {
		action()
		return false
	}
	v.clickAction, v.clickAt = action, ui.MousePos()
	return true
}

// clickMovedPastSlop fires a pending single click as soon as the pointer
// leaves the double-click range: no second click can land on the item any
// more, so waiting out the timer would only add latency.
func (v *imguiView) clickMovedPastSlop() {
	if v.clickID == 0 || v.clickAction == nil {
		return
	}
	pos, slop := ui.MousePos(), ui.MouseClickSlop()
	dx, dy := pos.X-v.clickAt.X, pos.Y-v.clickAt.Y
	if dx*dx+dy*dy <= slop*slop {
		return
	}
	action := v.clickAction
	v.cancelClick()
	action()
}

func (v *imguiView) cancelClick() {
	v.timelineChildGesture = nil
	if v.clickID != 0 {
		pKillTimer.Call(uintptr(v.a.h), v.clickID)
		v.clickID = 0
	}
	v.clickAction = nil
	v.clickRef, v.doubleRef = tasks.Ref{}, tasks.Ref{}
	v.cancelMiddleClick()
	v.blankClick, v.blankDouble = "", ""
}

func (v *imguiView) queueMiddleClick(ref tasks.Ref) {
	v.cancelMiddleClick()
	v.middleClickSeq++
	v.middleClickID, _, _ = pSetTimer.Call(uintptr(v.a.h), v.middleClickSeq, singleClickDelay(), 0)
	if v.middleClickID == 0 {
		v.perform(ref, v.a.state.Settings.WheelClick)
		return
	}
	v.middleClickAction = func() { v.perform(ref, v.a.state.Settings.WheelClick) }
	v.middleClickRef, v.middleClickAt = ref, ui.MousePos()
}

func (v *imguiView) middleClickMovedPastSlop() {
	if v.middleClickID == 0 || v.middleClickAction == nil {
		return
	}
	pos, slop := ui.MousePos(), ui.MouseClickSlop()
	dx, dy := pos.X-v.middleClickAt.X, pos.Y-v.middleClickAt.Y
	if dx*dx+dy*dy <= slop*slop {
		return
	}
	action := v.middleClickAction
	v.cancelMiddleClick()
	action()
}

func (v *imguiView) cancelMiddleClick() {
	if v.middleClickID != 0 {
		pKillTimer.Call(uintptr(v.a.h), v.middleClickID)
		v.middleClickID = 0
	}
	v.middleClickAction = nil
	v.middleClickRef = tasks.Ref{}
}

func (v *imguiView) perform(ref tasks.Ref, action tasks.Action) {
	if len(v.modals) != 0 || v.alert != nil {
		return
	}
	row, ok := v.a.state.Occurrence(ref, time.Now())
	if !ok {
		return
	}
	switch action {
	case tasks.ViewTask:
		v.taskViewer(row)
	case tasks.EditTask:
		v.taskEditor(row)
	case tasks.FinishTask:
		// Finishing an already completed occurrence restores the status it
		// had before it was completed.
		v.changeStatus(row, row.FinishStatus())
	case tasks.ToggleDone:
		status := tasks.Done
		if row.Status == tasks.Done {
			status = tasks.Pending
		}
		v.changeStatus(row, status)
	case tasks.StartTask:
		v.changeStatus(row, tasks.Active)
	}
}

func (v *imguiView) showReminder(item tasks.Reminder) {
	if v.alert != nil || time.Now().Before(v.alertAt) {
		return
	}
	v.cancelClick()
	a := v.a
	var owner hwnd
	if visible(a.h) && !minimized(a.h) {
		owner = a.h
	}
	title := reminderTitle(item)
	area := workArea(owner)
	x, y, width, height := center(owner, min(a.imguiPx(508), area.width()), min(a.imguiPx(240), area.height()))
	h, err := createWindow(wsExTopMost, wsPopup|wsCaption, reminderWindowClass, title, x, y, width, height, owner, 0)
	if err != nil {
		v.notice(tr("reminder.openFailed"))
		v.alertAt = time.Now().Add(15 * time.Second)
		return
	}
	window := &imguiWindow{}
	var failed string
	if err := window.init(v, h, false, func() {
		bounds := ui.Available()
		ui.Box(ui.Vec{}, bounds, ui.Panel, ui.LightBorder, 0)
		ui.TextAt(ui.Vec{X: 16}, ui.Vec{X: bounds.X - 16, Y: epChromeHeight}, title, ui.Ink, 18, 0)
		ui.Place(ui.Vec{X: 20, Y: 58})
		if ui.Child("reminder-body", ui.Vec{X: bounds.X - 40, Y: bounds.Y - 114}, 0) {
			ui.Wrap(item.Title, ui.TextTitle)
			ui.Text(reminderTimesText(item), ui.TextRegular)
			hint := reminderHint(item)
			if hint == "" {
				hint = tr("reminder.ackHint")
			}
			ui.Wrap(hint, ui.TextMuted)
			if failed != "" {
				ui.Wrap(failed, ui.TextDanger)
			}
		}
		ui.EndChild()
		ui.Place(ui.Vec{X: bounds.X - 136, Y: bounds.Y - 48})
		if ui.Button(tr("reminder.ack"), 116, ui.Primary) {
			err := v.update(func(s *tasks.State) error { return s.RecordReminder(item.Key, true, false, time.Local) })
			if err != nil && !errors.Is(err, tasks.ErrStaleReminder) {
				failed = trError(err)
				return
			}
			v.notice(tr("reminder.ackNotice"))
			v.onFrame(v.closeReminder)
		}
	}); err != nil {
		window.dispose()
		pDestroyWindow.Call(uintptr(h))
		v.notice(tr("reminder.renderFailed", trError(err)))
		v.alertAt = time.Now().Add(15 * time.Second)
		return
	}
	v.alert = window
	enable(a.h, false)
	show(h, true)
	window.scheduleFrames()
	pSetForeground.Call(uintptr(h))
	pMessageBeep.Call(mbWarning)
}

func (v *imguiView) closeReminder() {
	if v.alert == nil {
		return
	}
	alert := v.alert
	v.alert = nil
	// Re-enable before destroying the active popup to restore focus normally.
	enable(v.a.h, true)
	pDestroyWindow.Call(uintptr(alert.h))
	alert.dispose()
	if visible(v.a.h) && !minimized(v.a.h) {
		pSetForeground.Call(uintptr(v.a.h))
	}
}
