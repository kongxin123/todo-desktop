//go:build cgo && imguitest

package winui

import (
	"fmt"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
	"todo-desktop/internal/theme"
)

// All input below is delivered to a private ImGui context, never the desktop.
type timelineRangePickerTest struct {
	t    *testing.T
	h    *ui.Headless
	v    *imguiView
	draw func()
	card imguiBoardRect
}

func newTimelineRangePickerTest(t *testing.T, scale float32) *timelineRangePickerTest {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 800}, Scale: scale})
	t.Cleanup(h.Close)
	h.SetTheme(theme.ClassicPreset(false).Scheme)
	v := &imguiView{a: &app{today: "2026-12-26", state: tasks.DefaultState()},
		timelineStart: "2026-12-01", timelineEnd: "2026-12-31", timelinePeriod: timelineMonth}
	v.timelineRangeEditor()
	f := &timelineRangePickerTest{t: t, h: h, v: v, draw: func() { v.drawModal() },
		// Centered 560x700 dialog: 16 padding, 42 title, 22 shortcut
		// heading, two 40px button rows, 18 gap, 62 fields, 16 gap,
		// plus the 34px picker view tab row inside the card above the day grid.
		card: imguiBoardRect{236, 306, 528, datePickerCardHeight}}
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, f.draw)
	}
	return f
}

func (f *timelineRangePickerTest) click(p ui.Vec) {
	f.t.Helper()
	f.h.Frame(p, false, f.draw)
	f.h.Frame(p, true, f.draw)
	f.h.Frame(p, false, f.draw)
}

func (f *timelineRangePickerTest) day(month, day tasks.Day) ui.Vec {
	f.t.Helper()
	d := month.CalendarTime()
	for i, cell := range datePickerSolarCells(d.Year(), d.Month()) {
		if cell.day == day {
			return ui.Vec{X: f.card.x + datePickerCardPad + (float32(i%7)+.5)*(f.card.w-2*datePickerCardPad)/7,
				Y: f.card.y + datePickerCardHeader + 4 + datePickerViewTabsHeight + datePickerWeekdayRow + (float32(i/7)+.5)*datePickerCellHeight}
		}
	}
	f.t.Fatalf("%s is not in the displayed month %s", day, month)
	return ui.Vec{}
}

func (f *timelineRangePickerTest) assertUnapplied() {
	f.t.Helper()
	if f.v.timelineStart != "2026-12-01" || f.v.timelineEnd != "2026-12-31" || f.v.revision != 0 {
		f.t.Fatalf("range changed before Apply: %s..%s revision %d", f.v.timelineStart, f.v.timelineEnd, f.v.revision)
	}
	if len(f.v.modals) != 1 {
		f.t.Fatalf("date selection opened another calendar: %d dialogs", len(f.v.modals))
	}
}

func TestTimelineRangePickerBothDateFieldsAreVisibleAndEditable(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			f := newTimelineRangePickerTest(t, scale)
			for _, field := range []struct {
				name string
				x    float32
			}{
				{name: "start", x: 236},
				{name: "end", x: 506},
			} {
				// Check the date value's text, below the label, through actual
				// submitted glyphs. A label or blank white background cannot pass.
				if _, _, ok := f.h.GlyphBounds(ui.Vec{X: field.x + 8, Y: 252}, ui.Vec{X: field.x + 250, Y: 280}); !ok {
					t.Errorf("%s date value is not visible at scale %g", field.name, scale)
				}
				f.h.Frame(ui.Vec{X: -100, Y: -100}, false, func() { ui.ClearActive(); f.draw() })
				active := false
				f.draw = func() { f.v.drawModal(); active = ui.InputActive() }
				f.click(ui.Vec{X: field.x + 129, Y: 266})
				if !active {
					t.Errorf("%s date input is not editable at its own position at scale %g", field.name, scale)
				}
			}
			f.click(ui.Vec{X: 500, Y: 266})
			if ui.InputActive() {
				t.Error("date inputs overlap the gap between the two columns")
			}
		})
	}
}

func TestTimelineRangePickerLinkedSelection(t *testing.T) {
	for _, tc := range []struct {
		name             string
		first, second    tasks.Day
		month            tasks.Day
		nextMonth        bool
		wantFrom, wantTo tasks.Day
	}{
		{name: "forward", first: "2026-12-10", second: "2026-12-20", month: "2026-12-01", wantFrom: "2026-12-10", wantTo: "2026-12-20"},
		{name: "reverse", first: "2026-12-20", second: "2026-12-10", month: "2026-12-01", wantFrom: "2026-12-10", wantTo: "2026-12-20"},
		{name: "same day", first: "2026-12-10", second: "2026-12-10", month: "2026-12-01", wantFrom: "2026-12-10", wantTo: "2026-12-10"},
		{name: "next month and year", first: "2026-12-20", second: "2027-01-15", month: "2027-01-01", nextMonth: true, wantFrom: "2026-12-20", wantTo: "2027-01-15"},
		{name: "adjacent month cell", first: "2026-12-30", second: "2027-01-02", month: "2026-12-01", wantFrom: "2026-12-30", wantTo: "2027-01-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimelineRangePickerTest(t, 1)
			f.click(f.day("2026-12-01", tc.first))
			f.assertUnapplied()
			// The incomplete draft must not submit or open a warning dialog.
			f.click(ui.Vec{X: 700, Y: 710})
			f.assertUnapplied()
			if tc.nextMonth {
				f.click(ui.Vec{X: f.card.x + f.card.w - datePickerCardPad - datePickerNavButtonW - datePickerNavGap - datePickerNavButtonW/2,
					Y: f.card.y + 4 + epControlHeight/2})
				f.assertUnapplied()
			}
			f.click(f.day(tc.month, tc.second))
			f.assertUnapplied()
			f.click(ui.Vec{X: 700, Y: 710})
			if f.v.timelineStart != tc.wantFrom || f.v.timelineEnd != tc.wantTo || f.v.timelinePeriod != timelineCustom || len(f.v.modals) != 0 {
				t.Fatalf("applied %s..%s/%d with %d dialogs, want %s..%s/custom", f.v.timelineStart, f.v.timelineEnd, f.v.timelinePeriod, len(f.v.modals), tc.wantFrom, tc.wantTo)
			}
		})
	}
}

func TestTimelineRangePickerReselectsAndKeepsUnsavedGuard(t *testing.T) {
	f := newTimelineRangePickerTest(t, 1)
	f.click(f.day("2026-12-01", "2026-12-10"))
	f.click(f.day("2026-12-01", "2026-12-20"))
	f.click(f.day("2026-12-01", "2026-12-25"))
	f.click(ui.Vec{X: 700, Y: 710})
	f.assertUnapplied() // The third click cleared the previously complete range.
	if f.v.requestClose() || len(f.v.modals) != 2 {
		t.Fatal("closing a partial range did not ask before discarding")
	}
	f.v.close() // Continue editing through the same shared close guard.
	f.click(f.day("2026-12-01", "2026-12-27"))
	f.click(ui.Vec{X: 700, Y: 710})
	if f.v.timelineStart != "2026-12-25" || f.v.timelineEnd != "2026-12-27" || len(f.v.modals) != 0 {
		t.Fatal("continuing after the discard prompt lost the range anchor")
	}
}

func TestTimelineRangePickerCancelDiscardsWithoutApplying(t *testing.T) {
	f := newTimelineRangePickerTest(t, 1)
	f.click(f.day("2026-12-01", "2026-12-10"))
	f.click(f.day("2026-12-01", "2026-12-20"))
	f.click(ui.Vec{X: 590, Y: 710})
	if len(f.v.modals) != 2 {
		t.Fatal("Cancel failed to guard the changed draft")
	}
	// The discard confirmation is centered at 490x262; choose Discard.
	f.click(ui.Vec{X: 680, Y: 490})
	if len(f.v.modals) != 0 || f.v.timelineStart != "2026-12-01" || f.v.timelineEnd != "2026-12-31" {
		t.Fatalf("discard changed the active range or stayed open: %s..%s / %d", f.v.timelineStart, f.v.timelineEnd, len(f.v.modals))
	}
}

func TestTimelineRangePickerRangeBandHasNoGapsAtEndpoints(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, tc := range []struct {
			name          string
			anchor, hover tasks.Day
			joins         [][2]tasks.Day
		}{
			{name: "adjacent-forward", anchor: "2026-12-10", hover: "2026-12-11", joins: [][2]tasks.Day{{"2026-12-10", "2026-12-11"}}},
			{name: "adjacent-reverse", anchor: "2026-12-11", hover: "2026-12-10", joins: [][2]tasks.Day{{"2026-12-10", "2026-12-11"}}},
			{name: "multiple-weeks", anchor: "2026-12-10", hover: "2026-12-20", joins: [][2]tasks.Day{{"2026-12-10", "2026-12-11"}, {"2026-12-19", "2026-12-20"}}},
			{name: "neighboring-month", anchor: "2026-12-30", hover: "2027-01-02", joins: [][2]tasks.Day{{"2026-12-30", "2026-12-31"}, {"2027-01-01", "2027-01-02"}}},
		} {
			t.Run(fmt.Sprintf("%s/scale-%g", tc.name, scale), func(t *testing.T) {
				f := newTimelineRangePickerTest(t, scale)
				var band uint32
				f.draw = func() { band = ui.ResolvePaint(ui.AccentSoft); f.v.drawModal() }
				f.click(f.day("2026-12-01", tc.anchor))
				f.h.Frame(f.day("2026-12-01", tc.hover), false, f.draw)
				for _, phase := range []string{"preview", "selected"} {
					if phase == "selected" {
						f.click(f.day("2026-12-01", tc.hover))
						if tc.hover > "2026-12-31" {
							// Picking the neighboring month's day brings that month
							// into view. Browse back without changing the selection.
							f.click(ui.Vec{X: f.card.x + datePickerCardPad + datePickerNavButtonW + datePickerNavGap + datePickerNavButtonW/2,
								Y: f.card.y + 4 + epControlHeight/2})
						}
						f.h.Frame(ui.Vec{X: -100, Y: -100}, false, f.draw)
					}
					for _, join := range tc.joins {
						a, b := f.day("2026-12-01", join[0]), f.day("2026-12-01", join[1])
						for _, offset := range []float32{-1, 1} {
							p := ui.Vec{X: (a.X+b.X)/2 + offset, Y: a.Y}
							paints := f.h.SolidPaintsAt(p)
							if len(paints) == 0 || paints[len(paints)-1] != band {
								t.Errorf("%s range band has a gap at %s/%s offset %g: paints=%#v want %#x", phase, join[0], join[1], offset, paints, band)
							}
						}
					}
				}
				f.assertUnapplied()
			})
		}
	}
}

func TestTimelineRangePickerHoverPaintAndDPI(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(string(rune('0'+int(scale*4))), func(t *testing.T) {
			f := newTimelineRangePickerTest(t, scale)
			f.click(f.day("2026-12-01", "2026-12-10"))
			var fill uint32
			draw := func() { fill = ui.ResolvePaint(ui.AccentSoft); f.draw() }
			f.h.Frame(f.day("2026-12-01", "2026-12-20"), false, draw)
			p := f.day("2026-12-01", "2026-12-15")
			paints := f.h.SolidPaintsAt(p)
			if len(paints) == 0 || paints[len(paints)-1] != fill {
				t.Fatalf("hover preview missing from intermediate date at scale %v: %#v want %#x", scale, paints, fill)
			}
			f.assertUnapplied()
			// Leaving the date grid for its weekday heading must clear the
			// preview in one frame, without clearing the selected anchor.
			f.h.Frame(ui.Vec{X: p.X, Y: f.card.y + 46}, false, draw)
			paints = f.h.SolidPaintsAt(p)
			if len(paints) != 0 && paints[len(paints)-1] == fill {
				t.Fatal("hover preview persisted after leaving the date grid")
			}
			anchor := f.day("2026-12-01", "2026-12-10")
			paints = f.h.SolidPaintsAt(anchor)
			if len(paints) == 0 || paints[len(paints)-1] != fill {
				t.Fatal("leaving the date grid cleared the selected anchor")
			}
			// A same-day range has no connecting band reaching its neighbor.
			after := f.day("2026-12-01", "2026-12-11")
			paints = f.h.SolidPaintsAt(ui.Vec{X: (anchor.X+after.X)/2 - 1, Y: anchor.Y})
			if len(paints) != 0 && paints[len(paints)-1] == fill {
				t.Fatal("single anchor incorrectly connects to an unselected date")
			}
			f.click(f.day("2026-12-01", "2026-12-20"))
			f.click(ui.Vec{X: 700, Y: 710})
			if f.v.timelineStart != "2026-12-10" || f.v.timelineEnd != "2026-12-20" || len(f.v.modals) != 0 {
				t.Fatalf("DPI %v range click failed: %s..%s dialogs=%d", scale, f.v.timelineStart, f.v.timelineEnd, len(f.v.modals))
			}
		})
	}
}

func TestTimelineRangePickerViewSwitchingKeepsDraft(t *testing.T) {
	f := newTimelineRangePickerTest(t, 1)
	tabW := float32((528 - 16) / 3)
	tabY := f.card.y + 4 + epControlHeight + 2 + epControlHeight/2
	dayTab := ui.Vec{X: f.card.x + datePickerCardPad + tabW/2, Y: tabY}
	monthTab := ui.Vec{X: f.card.x + datePickerCardPad + tabW + tabW/2, Y: tabY}
	yearTab := ui.Vec{X: f.card.x + datePickerCardPad + 2*tabW + tabW/2, Y: tabY}
	prevYear := ui.Vec{X: f.card.x + datePickerCardPad + datePickerNavButtonW/2, Y: f.card.y + 4 + epControlHeight/2}

	// Pick the start day, browse the year view without changing the month,
	// return to day view, and confirm the anchor is still active.
	f.click(f.day("2026-12-01", "2026-12-10"))
	f.click(yearTab)
	f.click(dayTab)
	if f.v.requestClose() {
		t.Fatal("leaving the picker with an unfinished draft did not guard")
	}
	// Close the discard confirmation with Keep editing, then complete the range.
	f.v.close()
	f.click(f.day("2026-12-01", "2026-12-20"))
	f.click(ui.Vec{X: 700, Y: 710})
	if f.v.timelineStart != "2026-12-10" || f.v.timelineEnd != "2026-12-20" || len(f.v.modals) != 0 {
		t.Fatalf("view switching lost the draft: %s..%s dialogs=%d", f.v.timelineStart, f.v.timelineEnd, len(f.v.modals))
	}
	// Month view keeps the anchor while browsing to another year.
	f = newTimelineRangePickerTest(t, 1)
	f.click(f.day("2026-12-01", "2026-12-10"))
	f.click(monthTab)
	f.click(prevYear)
	f.click(dayTab)
	f.click(f.day("2025-12-01", "2025-12-20"))
	f.click(ui.Vec{X: 700, Y: 710})
	if f.v.timelineStart != "2025-12-20" || f.v.timelineEnd != "2026-12-10" || len(f.v.modals) != 0 {
		t.Fatalf("month view browsing lost the draft: %s..%s dialogs=%d", f.v.timelineStart, f.v.timelineEnd, len(f.v.modals))
	}
}

func TestTimelineRangePickerYearViewSelection(t *testing.T) {
	f := newTimelineRangePickerTest(t, 1)
	tabW := float32((528 - 16) / 3)
	tabY := f.card.y + 4 + epControlHeight + 2 + epControlHeight/2
	yearTab := ui.Vec{X: f.card.x + datePickerCardPad + 2*tabW + tabW/2, Y: tabY}
	f.click(f.day("2026-12-01", "2026-12-10"))
	f.click(yearTab)
	// The year grid shows 2020-2031; select 2028 to jump to its month view.
	cellW := float32((528 - 16) / 4)
	yearX := f.card.x + datePickerCardPad + float32(8%4)*cellW + cellW/2
	yearY := f.card.y + datePickerCardHeader + 4 + datePickerViewTabsHeight + float32(8/4)*(datePickerCellHeight+4) + (datePickerCellHeight+4)/2
	f.click(ui.Vec{X: yearX, Y: yearY})
	// Month view is now 2028 with the selected month highlighted; select
	// January there, then pick the end day in the day grid.
	monthX := f.card.x + datePickerCardPad + cellW/2
	monthY := f.card.y + datePickerCardHeader + 4 + datePickerViewTabsHeight + (datePickerCellHeight+4)/2
	f.click(ui.Vec{X: monthX, Y: monthY})
	f.click(f.day("2028-01-01", "2028-01-15"))
	f.click(ui.Vec{X: 700, Y: 710})
	if f.v.timelineStart != "2026-12-10" || f.v.timelineEnd != "2028-01-15" || len(f.v.modals) != 0 {
		t.Fatalf("year view selection = %s..%s dialogs=%d", f.v.timelineStart, f.v.timelineEnd, len(f.v.modals))
	}
}
