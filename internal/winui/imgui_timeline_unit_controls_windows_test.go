//go:build cgo && imguitest

package winui

import (
	"fmt"
	"runtime"
	"testing"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineToolbarViewButtonsOnlySwitchAxisScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	v := &imguiView{a: &app{today: "2026-12-26", state: tasks.DefaultState()},
		timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom,
		timelineDayWidth: 128, timelineScrollX: 18, timelineScrollY: 9,
		selected: tasks.Ref{TaskID: "kept", Day: "2024-03-01"}, revision: 3}
	l := layoutTimeline(imguiBoardRect{48, 100, 1084, 608})
	draw := func() { from, to := v.timelineRange(); v.drawTimelineToolbar(l, 0, from, to) }
	idle := ui.Vec{X: -100, Y: -100}
	for frame := 0; frame < 3; frame++ {
		h.Frame(idle, false, draw)
	}
	width := min(float32(80), (l.rangeRow.w-250-146-40)/5)
	for period := timelineDay; period <= timelineYear; period++ {
		point := ui.Vec{X: l.rangeRow.x + 250 + 12 + float32(period)*(width+4) + width/2, Y: l.rangeRow.y + 16}
		h.Frame(point, false, draw)
		h.Frame(point, true, draw)
		h.Frame(point, false, draw)
		want := timelineAxisScaleForPeriod(period)
		if v.effectiveTimelineAxisScale() != want || v.timelineAxisScale != want {
			t.Fatalf("view button %d selected scale %d, want %d", period, v.effectiveTimelineAxisScale(), want)
		}
		if v.timelineStart != "2024-02-29" || v.timelineEnd != "2024-03-02" || v.timelinePeriod != timelineCustom {
			t.Fatalf("view button %d changed range: %s..%s/%d", period, v.timelineStart, v.timelineEnd, v.timelinePeriod)
		}
		if v.timelineDayWidth != 128 || v.timelineScrollX != 18 || v.timelineScrollY != 9 || v.revision != 3 {
			t.Fatalf("view button %d changed zoom/scroll/revision: width=%g scroll=%g,%g revision=%d", period, v.timelineDayWidth, v.timelineScrollX, v.timelineScrollY, v.revision)
		}
		if v.selected != (tasks.Ref{TaskID: "kept", Day: "2024-03-01"}) {
			t.Fatalf("view button %d cleared selection: %+v", period, v.selected)
		}
	}
}

func TestTimelineDateShortcutsAreDraftUntilApplied(t *testing.T) {
	for period := timelineDay; period <= timelineYear; period++ {
		t.Run(fmt.Sprint(period), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 700}})
			defer h.Close()
			v := &imguiView{a: &app{today: "2026-12-26", state: tasks.DefaultState()}, timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom}
			v.timelineRangeEditor()
			draw := func() { v.drawModal() }
			idle := ui.Vec{X: -100, Y: -100}
			for frame := 0; frame < 3; frame++ {
				h.Frame(idle, false, draw)
			}
			// A centered 560x700 modal, 16px padding and a 42px title row.
			width := float32((560 - 32 - 16) / 3)
			point := ui.Vec{X: 220 + 16 + float32(int(period)%3)*(width+12) + width/2, Y: 92 + float32(int(period)/3)*40}
			h.Frame(point, false, draw)
			h.Frame(point, true, draw)
			h.Frame(point, false, draw)
			if v.timelineStart != "2024-02-29" || v.timelineEnd != "2024-03-02" {
				t.Fatal("shortcut applied before confirmation")
			}
			if v.requestClose() {
				t.Fatal("shortcut did not change the draft or dirty-close guard was lost")
			}
			// Discard confirmation proves draft changed; close it to return to range editor.
			v.close()
			point = ui.Vec{X: 700, Y: 660}
			h.Frame(point, false, draw)
			h.Frame(point, true, draw)
			h.Frame(point, false, draw)
			wantFrom, wantTo := timelinePresetRange(v.a.today, period)
			if v.timelineStart != wantFrom || v.timelineEnd != wantTo || v.timelinePeriod != period {
				t.Fatalf("shortcut %d applied %s..%s/%d, want %s..%s", period, v.timelineStart, v.timelineEnd, v.timelinePeriod, wantFrom, wantTo)
			}
		})
	}
}
