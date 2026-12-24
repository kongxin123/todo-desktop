//go:build cgo && imguitest

package winui

import (
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineCompressedNonRepeatingHitPadding(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		for _, action := range []string{"click", "drag"} {
			t.Run(side+"/"+action, func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1280, Y: 200}})
				defer h.Close()

				const from, to = tasks.Day("2026-01-01"), tasks.Day("2026-12-31")
				const dayWidth = float32(3)
				task := tasks.Task{ID: "compressed", Title: "Compressed interval", Start: "2026-12-10", Deadline: "2026-12-11", Status: tasks.Pending}
				item := tasks.TimelineItem{Start: task.Start, End: task.Deadline}
				item.Task, item.Status = task, tasks.Pending
				s := tasks.DefaultState()
				s.Tasks = append(s.Tasks, task)
				v := &imguiView{a: &app{today: "2026-12-23", state: s}, mode: imguiTimeline, timelineZoom: timelineYear}
				defer v.cancelClick()
				row := imguiBoardRect{40, 40, 1095, 38}
				bar, ok := timelineBarRect(row, item, from, to, dayWidth)
				if !ok {
					t.Fatal("compressed interval has no visible bar")
				}
				hit := timelineHitRect(bar)
				if bar.w < 4.79 || bar.w > 4.81 || hit.w != 12 {
					t.Fatalf("fixture must have a 4.8px bar and 12px hit target: bar=%+v hit=%+v", bar, hit)
				}
				press := ui.Vec{X: hit.x + 1, Y: row.y + row.h/2}
				if side == "right" {
					press.X = hit.x + hit.w - 1
				}
				if press.X >= bar.x && press.X <= bar.x+bar.w {
					t.Fatal("fixture press must be in hit padding, outside the visible bar")
				}
				draw := func() { v.drawTimelineItem(row, item, from, to, dayWidth) }
				for frame := 0; frame < 2; frame++ {
					h.Frame(press, false, draw)
				}
				h.Frame(press, true, draw)
				drag := v.timelineDrag
				if drag == nil {
					t.Fatal("press in expanded hit target did not start an interaction")
				}
				if drag.kind != timelineMove {
					t.Errorf("press in hit padding chose mode %v, want move", drag.kind)
				}
				if drag.clickCanceled {
					t.Error("stationary press in hit padding canceled the click")
				}
				if drag.moved || drag.previewStart != task.Start || drag.previewDeadline != task.Deadline {
					t.Errorf("stationary press changed the interval: %+v", drag)
				}

				if action == "click" {
					h.Frame(press, false, func() {
						draw()
						v.finishTimelineDrag()
					})
					if v.timelineDrag != nil {
						t.Error("release did not finish the interaction")
					}
					if v.clickRef != item.Ref() {
						t.Errorf("click in hit padding was swallowed: queued ref %+v, want %+v", v.clickRef, item.Ref())
					}
					return
				}

				motion := press
				motion.X += 12 // Four days at the year-scale fixture's 3px/day.
				h.Frame(motion, true, draw)
				drag = v.timelineDrag
				if drag == nil {
					t.Fatal("drag from hit padding lost its interaction")
				}
				if !drag.moved || drag.previewStart != "2026-12-14" || drag.previewDeadline != "2026-12-15" {
					t.Errorf("drag from hit padding must translate both endpoints by four days: %+v", drag)
				}
				// Check the real draw path's preview without committing a reschedule.
			})
		}
	}
}
