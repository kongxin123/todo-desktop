//go:build cgo

package winui

import (
	"testing"
	"todo-desktop/internal/tasks"
)

func TestTimelineDayViewAndPaging(t *testing.T) {
	for _, day := range []tasks.Day{"1900-01-01", "2024-02-29", "2026-12-31", "9999-12-31"} {
		from, to := timelinePresetRange(day, timelineDay)
		if from != day || to != day {
			t.Fatalf("day view at %s = %s..%s", day, from, to)
		}
	}
	for _, tc := range []struct {
		from, want tasks.Day
		direction  int
	}{
		{"2024-02-28", "2024-02-29", 1}, {"2024-02-29", "2024-03-01", 1},
		{"2027-01-01", "2026-12-31", -1}, {"1900-01-01", "1900-01-01", -1},
		{"9999-12-31", "9999-12-31", 1},
	} {
		from, to := timelineShiftRange(tc.from, tc.from, timelineDay, tc.direction)
		if from != tc.want || to != tc.want {
			t.Fatalf("day shift %s/%d = %s..%s, want %s", tc.from, tc.direction, from, to, tc.want)
		}
	}
}

func TestTimelineUnitSwitchPreservesBrowsedDate(t *testing.T) {
	for _, period := range []timelineRangePeriod{timelineDay, timelineWeek, timelineMonth, timelineQuarter, timelineYear} {
		v := &imguiView{a: &app{today: "2026-12-26"}, timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom, timelineDayWidth: 128}
		v.setTimelineUnit(period)
		wantFrom, wantTo := timelinePresetRange("2024-02-29", period)
		if v.timelineStart != wantFrom || v.timelineEnd != wantTo || v.timelinePeriod != period || v.timelineDayWidth != 128 {
			t.Fatalf("unit %d jumped away from browsed date: %s..%s period=%d zoom=%g", period, v.timelineStart, v.timelineEnd, v.timelinePeriod, v.timelineDayWidth)
		}
	}
}

func TestTimelineDayShortcutUsesToday(t *testing.T) {
	v := &imguiView{a: &app{today: "2026-12-26"}, timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom}
	v.setTimelinePreset(timelineDay)
	if v.timelineStart != v.a.today || v.timelineEnd != v.a.today || v.timelinePeriod != timelineDay {
		t.Fatalf("today shortcut = %s..%s/%d", v.timelineStart, v.timelineEnd, v.timelinePeriod)
	}
}
