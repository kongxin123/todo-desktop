//go:build cgo && imguitest

package winui

import (
	"fmt"
	"runtime"
	"testing"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type holidayYearPickerTest struct {
	t       *testing.T
	h       *ui.Headless
	v       *imguiView
	draw    func()
	card    imguiBoardRect
	got     tasks.HolidayYears
	applied int
}

func newHolidayYearPickerTest(t *testing.T, scale float32, current tasks.HolidayYears) *holidayYearPickerTest {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	h := ui.NewHeadlessWithConfig(ui.HeadlessConfig{LogicalSize: ui.Vec{X: 1000, Y: 800}, Scale: scale})
	t.Cleanup(h.Close)
	v := &imguiView{a: &app{today: "2026-12-26", state: tasks.DefaultState()}}
	f := &holidayYearPickerTest{t: t, h: h, v: v}
	v.editHolidayYearRange(current, func(years tasks.HolidayYears) {
		f.got, f.applied = years, f.applied+1
	})
	f.draw = func() { v.drawModal() }
	// Centered 560x700 dialog: 16 padding, 42 title, 22 shortcut heading,
	// one 40px button row, 18 gap, 62 fields, 16 gap.
	f.card = imguiBoardRect{236, 266, 528, datePickerCardHeight}
	for frame := 0; frame < 3; frame++ {
		h.Frame(ui.Vec{X: -100, Y: -100}, false, f.draw)
	}
	return f
}

func (f *holidayYearPickerTest) click(p ui.Vec) {
	f.t.Helper()
	f.h.Frame(p, false, f.draw)
	f.h.Frame(p, true, f.draw)
	f.h.Frame(p, false, f.draw)
}

func (f *holidayYearPickerTest) day(month, day tasks.Day) ui.Vec {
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

func holidayAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestHolidayYearRangePickerLinkedSelection(t *testing.T) {
	nav := func(f *holidayYearPickerTest, forward bool) {
		x := f.card.x + datePickerCardPad + datePickerNavButtonW/2
		if forward {
			x = f.card.x + f.card.w - datePickerCardPad - datePickerNavButtonW/2
		}
		f.click(ui.Vec{X: x, Y: f.card.y + 4 + epControlHeight/2})
	}
	for _, tc := range []struct {
		name             string
		current          tasks.HolidayYears
		startMonth       tasks.Day
		firstNav         int // +1 next year, -1 previous year, 0 none
		first, second    tasks.Day
		secondNav        int
		secondMonth      tasks.Day
		wantFrom, wantTo int
	}{
		{name: "same year", current: tasks.HolidayYears{2027, 2028}, startMonth: "2027-01-01", first: "2027-01-05", second: "2027-01-20", secondMonth: "2027-01-01", wantFrom: 2027, wantTo: 2027},
		{name: "cross year", current: tasks.HolidayYears{2027, 2028}, startMonth: "2027-01-01", first: "2027-01-10", second: "2028-01-15", secondNav: 1, secondMonth: "2028-01-01", wantFrom: 2027, wantTo: 2028},
		{name: "reverse order", current: tasks.HolidayYears{2027, 2028}, startMonth: "2028-01-01", firstNav: 1, first: "2028-01-10", secondNav: -1, second: "2027-01-15", secondMonth: "2027-01-01", wantFrom: 2027, wantTo: 2028},
		{name: "default resolves current and next", current: tasks.HolidayYears{}, startMonth: "2026-01-01", first: "2026-01-05", second: "2026-01-06", secondMonth: "2026-01-01", wantFrom: 2026, wantTo: 2026},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHolidayYearPickerTest(t, 1, tc.current)
			for i := 0; i < holidayAbs(tc.firstNav); i++ {
				nav(f, tc.firstNav > 0)
			}
			f.click(f.day(tc.startMonth, tc.first))
			if f.applied != 0 || len(f.v.modals) != 1 {
				t.Fatalf("first click applied or opened another dialog: applied=%d modals=%d", f.applied, len(f.v.modals))
			}
			for i := 0; i < holidayAbs(tc.secondNav); i++ {
				nav(f, tc.secondNav > 0)
			}
			f.click(f.day(tc.secondMonth, tc.second))
			if f.applied != 0 {
				t.Fatal("range applied before confirmation")
			}
			f.click(ui.Vec{X: 700, Y: 710})
			if f.applied != 1 || len(f.v.modals) != 0 || f.got != (tasks.HolidayYears{From: tc.wantFrom, To: tc.wantTo}) {
				t.Fatalf("applied %d %+v with %d dialogs, want %d..%d", f.applied, f.got, len(f.v.modals), tc.wantFrom, tc.wantTo)
			}
		})
	}
}

func TestHolidayYearRangePickerCancelDiscardsDraft(t *testing.T) {
	f := newHolidayYearPickerTest(t, 1, tasks.HolidayYears{2027, 2028})
	f.click(f.day("2027-01-01", "2027-01-10"))
	f.click(f.day("2027-01-01", "2027-01-20"))
	f.click(ui.Vec{X: 590, Y: 710})
	if len(f.v.modals) != 2 || f.applied != 0 {
		t.Fatalf("Cancel did not guard the changed draft: modals=%d applied=%d", len(f.v.modals), f.applied)
	}
	f.click(ui.Vec{X: 680, Y: 490})
	if len(f.v.modals) != 0 || f.applied != 0 || f.got != (tasks.HolidayYears{}) {
		t.Fatalf("discard applied or stayed open: modals=%d applied=%d got=%+v", len(f.v.modals), f.applied, f.got)
	}
}

func TestHolidayYearRangePickerPresetsAndDPI(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("scale-%g", scale), func(t *testing.T) {
			f := newHolidayYearPickerTest(t, scale, tasks.HolidayYears{})
			// Three presets share the row: This year, This year and next, Next year.
			presetWidth := float32((528 - 32 - 16) / 3)
			f.click(ui.Vec{X: 236 + 16 + presetWidth/2, Y: 146})
			f.click(ui.Vec{X: 700, Y: 710})
			if f.applied != 1 || f.got != (tasks.HolidayYears{From: 2026, To: 2026}) {
				t.Fatalf("this-year preset applied %d %+v", f.applied, f.got)
			}
			f = newHolidayYearPickerTest(t, scale, tasks.HolidayYears{})
			f.click(ui.Vec{X: 236 + 16 + presetWidth + 8 + presetWidth/2, Y: 146})
			f.click(ui.Vec{X: 700, Y: 710})
			if f.applied != 1 || f.got != (tasks.HolidayYears{}) {
				t.Fatalf("default this-and-next preset applied %d %+v, want the rolling default", f.applied, f.got)
			}
			f = newHolidayYearPickerTest(t, scale, tasks.HolidayYears{})
			f.click(ui.Vec{X: 236 + 16 + 2*(presetWidth+8) + presetWidth/2, Y: 146})
			f.click(ui.Vec{X: 700, Y: 710})
			if f.applied != 1 || f.got != (tasks.HolidayYears{From: 2027, To: 2027}) {
				t.Fatalf("next-year preset applied %d %+v", f.applied, f.got)
			}
		})
	}
}

func TestHolidayYearInputsLabelAndSet(t *testing.T) {
	var input holidayYearInputs
	if got := input.label("2026-12-26"); got != "2026-01-01 – 2027-12-31" {
		t.Fatalf("empty label = %q", got)
	}
	input.set(tasks.HolidayYears{From: 2028, To: 2030})
	if input.from != "2028" || input.to != "2030" {
		t.Fatalf("set = %+v", input)
	}
	if got := input.label("2026-12-26"); got != "2028-01-01 – 2030-12-31" {
		t.Fatalf("set label = %q", got)
	}
	input.from, input.to = "2028", "2027"
	if got := input.label("2026-12-26"); got != tr("holiday.settings.rangeInvalid") {
		t.Fatalf("invalid label = %q", got)
	}
}

func TestHolidayYearRangeErrorUsesYearBounds(t *testing.T) {
	for _, tc := range []struct {
		from, to tasks.Day
		want     bool
	}{
		{"2026-01-01", "2026-12-31", false},
		{"2026-12-31", "2027-01-01", false},
		{"2027-01-01", "2026-12-31", true},
		{"bad", "2026-12-31", true},
		{"1900-01-01", "1950-12-31", true}, // 51 years exceeds MaxHolidayYears.
	} {
		err := holidayYearRangeError(tc.from, tc.to)
		if (err != nil) != tc.want {
			t.Errorf("range error %s..%s = %v, want error %t", tc.from, tc.to, err, tc.want)
		}
	}
}
