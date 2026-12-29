//go:build cgo && imguitest

package winui

import (
	"fmt"
	"runtime"
	"testing"
	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineToolbarOffersFiveUnitsWithoutJumpingToToday(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1180, Y: 760}})
	defer h.Close()
	v := &imguiView{a: &app{today: "2026-12-26", state: tasks.DefaultState()}, timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom}
	l := layoutTimeline(imguiBoardRect{48, 100, 1084, 608})
	draw := func() { from, to := v.timelineRange(); v.drawTimelineToolbar(l, 0, from, to) }
	idle := ui.Vec{X: -100, Y: -100}
	for frame := 0; frame < 3; frame++ {
		h.Frame(idle, false, draw)
	}
	width := min(float32(80), (l.rangeRow.w-250-146-40)/5)
	for period := timelineDay; period <= timelineYear; period++ {
		// Reset the browsed range so every button is checked against the same anchor.
		v.timelineStart, v.timelineEnd, v.timelinePeriod = "2024-02-29", "2024-03-02", timelineCustom
		point := ui.Vec{X: l.rangeRow.x + 250 + 12 + float32(period)*(width+4) + width/2, Y: l.rangeRow.y + 16}
		h.Frame(point, false, draw)
		h.Frame(point, true, draw)
		h.Frame(point, false, draw)
		from, to := timelinePresetRange("2024-02-29", period)
		if v.timelineStart != from || v.timelineEnd != to || v.timelinePeriod != period {
			t.Fatalf("unit %d selected %s..%s/%d, want %s..%s", period, v.timelineStart, v.timelineEnd, v.timelinePeriod, from, to)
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
