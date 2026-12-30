//go:build cgo && imguitest

package winui

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type timelineWheelFixture struct {
	t       *testing.T
	h       *ui.Headless
	v       *imguiView
	rect    imguiBoardRect
	state   []byte
	overlay func()
}

func newTimelineWheelFixture(t *testing.T, scale float32) *timelineWheelFixture {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}, Scale: scale})
	t.Cleanup(h.Close)
	const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
	s := tasks.DefaultState()
	for i := 0; i < 36; i++ {
		s.Tasks = append(s.Tasks, tasks.Task{ID: fmt.Sprintf("wheel-task-%02d", i), Title: "Task",
			Start: from, Deadline: to, Status: tasks.Pending})
	}
	v := &imguiView{a: &app{today: from, state: s}, mode: imguiTimeline,
		timelineStart: from, timelineEnd: to, timelinePeriod: timelineYear, timelineAxisScale: timelineScaleDay}
	t.Cleanup(v.cancelClick)
	f := &timelineWheelFixture{t: t, h: h, v: v, rect: imguiBoardRect{48, 100, 1084, 608}}
	var err error
	f.state, err = json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		after, err := json.Marshal(v.a.state)
		if err != nil {
			t.Error(err)
		}
		if string(after) != string(f.state) || v.revision != 0 {
			t.Error("wheel interaction changed saved task data or triggered a saved update")
		}
		if v.timelineStart != from || v.timelineEnd != to || v.timelinePeriod != timelineYear {
			t.Error("wheel interaction changed the selected date range or preset")
		}
	})
	// Create the child windows and establish their content/scrollbar geometry
	// before injecting input. ImGui does not auto-scroll a brand-new child.
	for frame := 0; frame < 4; frame++ {
		f.frame(ui.Vec{X: -100, Y: -100})
	}
	return f
}

func (f *timelineWheelFixture) frame(mouse ui.Vec) {
	f.h.Frame(mouse, false, func() {
		f.v.drawBoardTimeline(f.rect)
		if f.overlay != nil {
			f.overlay()
		}
	})
}

func (f *timelineWheelFixture) position(mouse, scroll ui.Vec) {
	f.t.Helper()
	f.v.timelineScrollX, f.v.timelineScrollY, f.v.timelineScrollReset = scroll.X, scroll.Y, true
	// Hover is based on the preceding frame's windows. Prime the actual input
	// region, including transitions from a wheel-locked child to another pane.
	for frame := 0; frame < 3; frame++ {
		f.frame(mouse)
	}
}

func (f *timelineWheelFixture) scroll() ui.Vec {
	return ui.Vec{X: f.v.timelineScrollX, Y: f.v.timelineScrollY}
}

func (f *timelineWheelFixture) bodyPoint() ui.Vec {
	l := layoutTimeline(f.rect)
	return ui.Vec{X: l.body.x + l.body.w/2, Y: l.body.y + 90}
}

func timelineWheelNear(t *testing.T, label string, got, want, tolerance float32) {
	t.Helper()
	if math.IsNaN(float64(got)) || math.IsInf(float64(got), 0) || math.Abs(float64(got-want)) > float64(tolerance) {
		t.Fatalf("%s = %g, want %g (tolerance %g)", label, got, want, tolerance)
	}
}

func (f *timelineWheelFixture) assertNoDeferredWheel(mouse ui.Vec, want ui.Vec, dayWidth float32) {
	f.t.Helper()
	for frame := 0; frame < 3; frame++ {
		f.frame(mouse)
		got := f.scroll()
		timelineWheelNear(f.t, "idle frame scroll X", got.X, want.X, .01)
		timelineWheelNear(f.t, "idle frame scroll Y", got.Y, want.Y, .01)
		timelineWheelNear(f.t, "idle frame day width", f.v.timelineRenderedDayWidth, dayWidth, .01)
	}
}

func TestTimelineWheelRoutesRawAxesWithoutChangingDates(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wheel     ui.Vec
		shift     bool
		wantXSign int
		wantYSign int
	}{
		{name: "ordinary wheel down", wheel: ui.Vec{Y: -1}, wantYSign: 1},
		{name: "ordinary wheel up", wheel: ui.Vec{Y: 1}, wantYSign: -1},
		{name: "shift wheel right", wheel: ui.Vec{Y: -1}, shift: true, wantXSign: 1},
		{name: "shift wheel left", wheel: ui.Vec{Y: 1}, shift: true, wantXSign: -1},
		{name: "physical wheel right", wheel: ui.Vec{X: -1}, wantXSign: 1},
		{name: "physical wheel left", wheel: ui.Vec{X: 1}, wantXSign: -1},
		{name: "shift preserves physical wheel", wheel: ui.Vec{X: -1}, shift: true, wantXSign: 1},
		{name: "physical and vertical axes remain independent", wheel: ui.Vec{X: -1, Y: -1}, wantXSign: 1, wantYSign: 1},
		{name: "zero input", wheel: ui.Vec{}, wantXSign: 0, wantYSign: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimelineWheelFixture(t, 1)
			mouse := f.bodyPoint()
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Shift(tc.shift)
			f.h.Wheel(tc.wheel.X, tc.wheel.Y)
			f.frame(mouse)
			f.h.Shift(false)
			after := f.scroll()
			for _, axis := range []struct {
				name  string
				delta float32
				sign  int
			}{{"X", after.X - before.X, tc.wantXSign}, {"Y", after.Y - before.Y, tc.wantYSign}} {
				if (axis.sign == 0 && axis.delta != 0) || (axis.sign > 0 && axis.delta <= 0) || (axis.sign < 0 && axis.delta >= 0) {
					t.Errorf("%s delta = %g, want sign %d; before=%+v after=%+v", axis.name, axis.delta, axis.sign, before, after)
				}
			}
			timelineWheelNear(t, "pan keeps date cell width", f.v.timelineRenderedDayWidth, dayWidth, .01)
			f.assertNoDeferredWheel(mouse, after, dayWidth)
		})
	}
}

func TestTimelineWheelHoverIsLimitedToVisibleDatePanes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		point      func(timelineLayout) ui.Vec
		wheel      ui.Vec
		shift      bool
		wantScroll bool
	}{
		{"axis shift wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.axis.x + 80, Y: l.axis.y + 12} }, ui.Vec{Y: -1}, true, true},
		{"axis physical wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.axis.x + 80, Y: l.axis.y + 12} }, ui.Vec{X: -1}, false, true},
		{"axis ordinary wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.axis.x + 80, Y: l.axis.y + 12} }, ui.Vec{Y: -1}, false, false},
		{"name column ordinary wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.names.x + 20, Y: l.names.y + 90} }, ui.Vec{Y: -1}, false, false},
		{"name column shift wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.names.x + 20, Y: l.names.y + 90} }, ui.Vec{Y: -1}, true, false},
		{"name column physical wheel", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.names.x + 20, Y: l.names.y + 90} }, ui.Vec{X: -1}, false, false},
		{"task column heading", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.names.x + 20, Y: l.axis.y + 12} }, ui.Vec{Y: -1}, true, false},
		{"toolbar", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.rangeRow.x + 60, Y: l.rangeRow.y + 12} }, ui.Vec{Y: -1}, true, false},
		{"footer", func(l timelineLayout) ui.Vec { return ui.Vec{X: l.actions.x + 20, Y: l.actions.y + 12} }, ui.Vec{X: -1}, false, false},
		{"outside board", func(l timelineLayout) ui.Vec { return ui.Vec{X: 12, Y: l.body.y + 90} }, ui.Vec{Y: -1}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimelineWheelFixture(t, 1)
			mouse := tc.point(layoutTimeline(f.rect))
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Shift(tc.shift)
			f.h.Wheel(tc.wheel.X, tc.wheel.Y)
			f.frame(mouse)
			f.h.Shift(false)
			after := f.scroll()
			if tc.wantScroll {
				if after.X <= before.X {
					t.Errorf("date-axis hover did not move dates: before=%+v after=%+v", before, after)
				}
			} else {
				timelineWheelNear(t, "non-target horizontal scroll", after.X, before.X, .01)
			}
			timelineWheelNear(t, "non-body vertical scroll", after.Y, before.Y, .01)
			timelineWheelNear(t, "pan keeps date cell width", f.v.timelineRenderedDayWidth, dayWidth, .01)
			f.assertNoDeferredWheel(mouse, after, dayWidth)
		})
	}
}

func TestTimelineShiftWheelHasTheSameStepOverBodyAndAxis(t *testing.T) {
	// Default ImGui scrolling happens in NewFrame, before drawBoardTimeline.
	// A manual body handler must not add another step to that already-consumed
	// wheel. The fixed axis has no default scrolling and is a useful comparison.
	f := newTimelineWheelFixture(t, 1)
	l := layoutTimeline(f.rect)
	var steps []float32
	for _, mouse := range []ui.Vec{f.bodyPoint(), {X: l.axis.x + 80, Y: l.axis.y + 12}} {
		f.position(mouse, ui.Vec{X: 384, Y: 152})
		before := f.scroll()
		f.h.Shift(true)
		f.h.Wheel(0, -1)
		f.frame(mouse)
		f.h.Shift(false)
		after := f.scroll()
		steps = append(steps, after.X-before.X)
		timelineWheelNear(t, "shift keeps task rows stationary", after.Y, before.Y, .01)
		f.assertNoDeferredWheel(mouse, after, f.v.timelineRenderedDayWidth)
	}
	if steps[0] <= 0 || steps[1] <= 0 {
		t.Fatalf("both date panes must accept Shift+wheel: %v", steps)
	}
	timelineWheelNear(t, "body and axis consume one step each", steps[0], steps[1], .01)
}

func TestTimelineShiftWheelCombinesPhysicalAndVerticalInputExactlyOnce(t *testing.T) {
	f := newTimelineWheelFixture(t, 1)
	mouse := f.bodyPoint()
	measure := func(wheel ui.Vec) float32 {
		f.position(mouse, ui.Vec{X: 384, Y: 152})
		before := f.scroll()
		f.h.Shift(true)
		f.h.Wheel(wheel.X, wheel.Y)
		f.frame(mouse)
		f.h.Shift(false)
		after := f.scroll()
		timelineWheelNear(t, "shift wheel must not move task rows", after.Y, before.Y, .01)
		f.assertNoDeferredWheel(mouse, after, f.v.timelineRenderedDayWidth)
		return after.X - before.X
	}
	physical, shifted := measure(ui.Vec{X: -1}), measure(ui.Vec{Y: -1})
	if physical <= 0 || shifted <= 0 {
		t.Fatalf("both horizontal input sources must work: physical=%g shifted=%g", physical, shifted)
	}
	timelineWheelNear(t, "mixed input is the sum of its raw axes", measure(ui.Vec{X: -1, Y: -1}), physical+shifted, 1)
	timelineWheelNear(t, "opposing raw axes cancel", measure(ui.Vec{X: 1, Y: -1}), 0, .01)
}

func TestTimelineConsecutiveWheelFramesConsumeExactlyOneNativeStep(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wheel ui.Vec
		shift bool
		step  ui.Vec
	}{
		{"ordinary vertical", ui.Vec{Y: -1}, false, ui.Vec{Y: 70}},
		{"shift horizontal", ui.Vec{Y: -1}, true, ui.Vec{X: 28}},
		{"physical horizontal", ui.Vec{X: -1}, false, ui.Vec{X: 28}},
		{"shift physical horizontal", ui.Vec{X: -1}, true, ui.Vec{X: 28}},
		{"diagonal raw input", ui.Vec{X: -1, Y: -1}, false, ui.Vec{X: 28, Y: 70}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// At 100% DPI the normal 14px ImGui font scrolls two lines in X
			// and five in Y. Assert exact steps, not merely that scrolling moved.
			f := newTimelineWheelFixture(t, 1)
			mouse := f.bodyPoint()
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Shift(tc.shift)
			for frame := 1; frame <= 4; frame++ {
				f.h.Wheel(tc.wheel.X, tc.wheel.Y)
				f.frame(mouse)
				after := f.scroll()
				timelineWheelNear(t, "consecutive frame X", after.X, before.X+float32(frame)*tc.step.X, .01)
				timelineWheelNear(t, "consecutive frame Y", after.Y, before.Y+float32(frame)*tc.step.Y, .01)
			}
			f.h.Shift(false)
			f.assertNoDeferredWheel(mouse, f.scroll(), dayWidth)
		})
	}
}

func TestTimelineCtrlWheelZoomAnchorsDateAndKeepsFontSize(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			f := newTimelineWheelFixture(t, scale)
			mouse := f.bodyPoint()
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			for _, shift := range []bool{false, true} {
				before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
				pointerX := mouse.X - layoutTimeline(f.rect).body.x
				pointerDate := (before.X + pointerX) / dayWidth
				var fontBefore, fontAfter ui.Vec
				f.h.Frame(mouse, false, func() {
					fontBefore = ui.TextSize("Ctrl wheel changes date geometry only", epSmallFontSize)
					f.v.drawBoardTimeline(f.rect)
				})
				f.h.Ctrl(true)
				f.h.Shift(shift)
				f.h.Wheel(0, 1)
				f.h.Frame(mouse, false, func() {
					f.v.drawBoardTimeline(f.rect)
					fontAfter = ui.TextSize("Ctrl wheel changes date geometry only", epSmallFontSize)
				})
				f.h.Ctrl(false)
				f.h.Shift(false)
				after, zoomWidth := f.scroll(), f.v.timelineRenderedDayWidth
				timelineWheelNear(t, "one Ctrl notch zooms date cells", zoomWidth, dayWidth*1.15, .02)
				timelineWheelNear(t, "date under pointer stays anchored", (after.X+pointerX)/zoomWidth, pointerDate, .08)
				timelineWheelNear(t, "zoom does not scroll task rows", after.Y, before.Y, .01)
				timelineWheelNear(t, "font width", fontAfter.X, fontBefore.X, .01)
				timelineWheelNear(t, "font height", fontAfter.Y, fontBefore.Y, .01)
				f.assertNoDeferredWheel(mouse, after, zoomWidth)
				f.h.Ctrl(true)
				f.h.Wheel(0, -1)
				f.frame(mouse)
				f.h.Ctrl(false)
				timelineWheelNear(t, "opposite Ctrl notch restores date width", f.v.timelineRenderedDayWidth, dayWidth, .02)
				timelineWheelNear(t, "opposite zoom restores anchored scroll", f.scroll().X, before.X, 2/scale)
			}
		})
	}
}

func TestTimelineCtrlKeepsPhysicalHorizontalWheelIndependent(t *testing.T) {
	for _, shift := range []bool{false, true} {
		t.Run(fmt.Sprintf("shift-%t", shift), func(t *testing.T) {
			f := newTimelineWheelFixture(t, 1)
			mouse := f.bodyPoint()
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Ctrl(true)
			f.h.Shift(shift)
			f.h.Wheel(-1, 0)
			f.frame(mouse)
			f.h.Ctrl(false)
			f.h.Shift(false)
			after := f.scroll()
			if after.X <= before.X {
				t.Errorf("Ctrl must not discard physical horizontal input: before=%+v after=%+v", before, after)
			}
			timelineWheelNear(t, "physical X does not zoom", f.v.timelineRenderedDayWidth, dayWidth, .01)
			timelineWheelNear(t, "physical X does not move task rows", after.Y, before.Y, .01)
			f.assertNoDeferredWheel(mouse, after, dayWidth)
		})
	}
}

func TestTimelineCtrlWheelHoverExcludesNonDateControls(t *testing.T) {
	for _, region := range []string{"names", "heading", "toolbar", "footer", "outside"} {
		t.Run(region, func(t *testing.T) {
			f := newTimelineWheelFixture(t, 1)
			l := layoutTimeline(f.rect)
			mouse := map[string]ui.Vec{
				"names":   {X: l.names.x + 20, Y: l.names.y + 90},
				"heading": {X: l.names.x + 20, Y: l.axis.y + 12},
				"toolbar": {X: l.rangeRow.x + 60, Y: l.rangeRow.y + 12},
				"footer":  {X: l.actions.x + 20, Y: l.actions.y + 12},
				"outside": {X: 12, Y: l.body.y + 90},
			}[region]
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Ctrl(true)
			f.h.Wheel(0, 1)
			f.frame(mouse)
			f.h.Ctrl(false)
			timelineWheelNear(t, "non-date Ctrl wheel width", f.v.timelineRenderedDayWidth, dayWidth, .01)
			timelineWheelNear(t, "non-date Ctrl wheel X", f.scroll().X, before.X, .01)
			timelineWheelNear(t, "non-date Ctrl wheel Y", f.scroll().Y, before.Y, .01)
			f.assertNoDeferredWheel(mouse, before, dayWidth)
		})
	}
}

func TestTimelineWheelDoesNotLeakThroughOpenModal(t *testing.T) {
	for _, tc := range []struct {
		name        string
		wheel       ui.Vec
		ctrl, shift bool
	}{
		{name: "ordinary wheel", wheel: ui.Vec{Y: -1}},
		{name: "shift wheel", wheel: ui.Vec{Y: -1}, shift: true},
		{name: "physical wheel", wheel: ui.Vec{X: -1}},
		{name: "ctrl wheel", wheel: ui.Vec{Y: 1}, ctrl: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimelineWheelFixture(t, 1)
			mouse := f.bodyPoint()
			f.overlay = func() {
				if ui.Modal("timeline-wheel-blocker", ui.Vec{X: 260, Y: 160}) {
					ui.Text("Timeline input is blocked", ui.TextRegular)
					ui.EndModal()
				}
			}
			f.position(mouse, ui.Vec{X: 384, Y: 152})
			before, dayWidth := f.scroll(), f.v.timelineRenderedDayWidth
			f.h.Ctrl(tc.ctrl)
			f.h.Shift(tc.shift)
			f.h.Wheel(tc.wheel.X, tc.wheel.Y)
			f.frame(mouse)
			f.h.Ctrl(false)
			f.h.Shift(false)
			timelineWheelNear(t, "modal blocks date zoom", f.v.timelineRenderedDayWidth, dayWidth, .01)
			timelineWheelNear(t, "modal blocks horizontal navigation", f.scroll().X, before.X, .01)
			timelineWheelNear(t, "modal blocks vertical navigation", f.scroll().Y, before.Y, .01)
			f.assertNoDeferredWheel(mouse, before, dayWidth)
		})
	}
}
