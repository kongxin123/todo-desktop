//go:build cgo && imguitest

package winui

import (
	"fmt"
	"math"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

func TestTimelineAxisLabelsCenterInCalendarCellsAcrossScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	const from = tasks.Day("2026-12-01")
	v := &imguiView{a: &app{today: "2026-11-30"}}
	viewport := imguiBoardRect{40, 40, 800, timelineHeaderHeight}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, tc := range []struct {
			name, label  string
			x, dayWidth  float32
			offset, span int
		}{
			{"date", "01 Tue", 40, 128, 1, 1},
			{"time", "09:00", 40, 96, 2, 1},
			{"cjk-month", "2026 · 十二月", 40, 92.5, 0, 3},
			{"partial-month", "2026 · December", 40, 80, 1, 2},
			{"panned-group", "2026 · 十二月", -160, 128, 0, 4},
		} {
			for _, major := range []bool{false, true} {
				t.Run(fmt.Sprintf("scale=%g/%s/major=%t", scale, tc.name, major), func(t *testing.T) {
					tick := timelineTick{offset: float32(tc.offset), span: float32(tc.span), label: tc.label, major: major}
					var majorTicks, minorTicks []timelineTick
					y := viewport.y + 25
					if major {
						majorTicks, y = []timelineTick{tick}, viewport.y+1
					} else {
						minorTicks = []timelineTick{tick}
					}
					axis := imguiBoardRect{tc.x, viewport.y, 8 * tc.dayWidth, viewport.h}
					draw := func() {
						ui.PushClipRect(viewport.start(), viewport.end())
						v.drawTimelineAxis(axis, from, 8, tc.dayWidth, viewport.x, viewport.w, majorTicks, minorTicks)
						ui.PopClipRect()
					}
					for frame := 0; frame < 2; frame++ {
						h.Frame(ui.Vec{X: -100, Y: -100}, false, draw)
					}
					actualMin, actualMax, ok := h.GlyphBounds(viewport.start(), viewport.end())
					if !ok {
						t.Fatal("axis label did not submit visible glyphs")
					}
					// Center the measured advance box in the complete calendar cell,
					// not its visible remainder after horizontal panning. Draw the
					// reference left-aligned at that independent centered origin so
					// glyph side bearings and physical-pixel snapping are preserved.
					var cellCenter float32
					h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
						advance := ui.TextSize(tc.label, epSmallFontSize).X
						cellCenter = tc.x + (float32(tc.offset)+float32(tc.span)/2)*tc.dayWidth
						x := cellCenter - advance/2
						ui.PushClipRect(viewport.start(), viewport.end())
						ui.TextAt(ui.Vec{X: x, Y: y}, ui.Vec{X: x + advance + 1, Y: y + 23}, tc.label, ui.Ink, epSmallFontSize, 0)
						ui.PopClipRect()
					})
					wantMin, wantMax, ok := h.GlyphBounds(viewport.start(), viewport.end())
					if !ok {
						t.Fatal("centered reference label is not visible")
					}
					if math.Abs(float64(actualMin.X-wantMin.X)) > 1/float64(scale) || math.Abs(float64(actualMax.X-wantMax.X)) > 1/float64(scale) {
						t.Fatalf("label glyphs x=%g..%g, want centered x=%g..%g in calendar cell centered at %g", actualMin.X, actualMax.X, wantMin.X, wantMax.X, cellCenter)
					}
					if actualMin.Y != wantMin.Y || actualMax.Y != wantMax.Y {
						t.Fatalf("horizontal alignment changed vertical geometry: got y=%g..%g want %g..%g", actualMin.Y, actualMax.Y, wantMin.Y, wantMax.Y)
					}
				})
			}
		}
	}
}

func TestTimelineAxisNarrowLabelsStayInsideCalendarCells(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	v := &imguiView{a: &app{today: "2026-11-30"}}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for _, width := range []float32{.5, 1, 4, 8, 10, 12, 18, 24, 38} {
			for _, major := range []bool{false, true} {
				t.Run(fmt.Sprintf("scale=%g/width=%g/major=%t", scale, width, major), func(t *testing.T) {
					axis := imguiBoardRect{100, 40, width, timelineHeaderHeight}
					tick := timelineTick{span: 1, label: "2026 · 十二月 09:00", major: major}
					var majorTicks, minorTicks []timelineTick
					if major {
						majorTicks = []timelineTick{tick}
					} else {
						minorTicks = []timelineTick{tick}
					}
					for frame := 0; frame < 2; frame++ {
						h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
							v.drawTimelineAxis(axis, "2026-12-01", 1, width, 0, 1000, majorTicks, minorTicks)
						})
					}
					lo, hi, ok := h.GlyphBounds(ui.Vec{}, ui.Vec{X: 1000, Y: 400})
					if ok && (lo.X < axis.x || hi.X > axis.x+axis.w || lo.Y < axis.y || hi.Y > axis.y+axis.h) {
						t.Fatalf("narrow label escaped its cell: glyphs %v..%v cell %+v", lo, hi, axis)
					}
				})
			}
		}
	}
}

func TestTimelineAlignmentGlyphBoundsExcludeFillsAndRespectClip(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := ui.NewHeadless()
	defer h.Close()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h.Configure(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 400}, Scale: scale})
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
				imguiBoardRect{20, 20, 300, 200}.box(0x123456, 0xffffff, 8)
			})
		}
		if lo, hi, ok := h.GlyphBounds(ui.Vec{}, ui.Vec{X: 1000, Y: 400}); ok {
			t.Fatalf("scale %g: solid fills reported as glyphs: %v..%v", scale, lo, hi)
		}
		const clipX = float32(110)
		for frame := 0; frame < 2; frame++ {
			h.Frame(ui.Vec{X: -100, Y: -100}, false, func() {
				ui.PushClipRect(ui.Vec{X: clipX, Y: 40}, ui.Vec{X: 140, Y: 100})
				ui.TextAt(ui.Vec{X: 100, Y: 40}, ui.Vec{X: 300, Y: 64}, "Calendar 日期", ui.Ink, epFontSize, 0)
				ui.PopClipRect()
			})
		}
		lo, hi, ok := h.GlyphBounds(ui.Vec{}, ui.Vec{X: 1000, Y: 400})
		if !ok || lo.X < clipX || hi.X > 140 || lo.Y < 40 || hi.Y > 100 {
			t.Fatalf("scale %g: glyph bounds ignored draw-command clipping: %v..%v ok=%t", scale, lo, hi, ok)
		}
		if _, _, ok := h.GlyphBounds(ui.Vec{X: 20, Y: 20}, ui.Vec{X: 80, Y: 100}); ok {
			t.Fatalf("scale %g: glyph bounds ignored observation region", scale)
		}
	}
}
