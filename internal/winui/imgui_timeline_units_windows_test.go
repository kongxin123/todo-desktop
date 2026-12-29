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

// The day/week/month/quarter/year toolbar buttons change only the date-axis
// perspective. They must leave the browsed date range, zoom and selection alone.
func TestTimelineAxisScaleSwitchKeepsRangeAndGeometry(t *testing.T) {
	selected := tasks.Ref{TaskID: "selected", Day: "2024-02-29"}
	for _, scale := range []timelineViewScale{timelineScaleDay, timelineScaleWeek, timelineScaleMonth, timelineScaleQuarter, timelineScaleYear} {
		v := &imguiView{
			a:                   &app{today: "2026-12-26"},
			timelineStart:       "2024-02-29",
			timelineEnd:         "2024-03-02",
			timelinePeriod:      timelineCustom,
			timelineDayWidth:    128,
			timelineScrollX:     42,
			timelineScrollY:     17,
			timelineScrollReset: true,
			timelineReveal:      "2024-03-01",
			selected:            selected,
			revision:            7,
		}
		v.setTimelineAxisScale(scale)
		if v.effectiveTimelineAxisScale() != scale {
			t.Fatalf("axis scale = %d, want %d", v.effectiveTimelineAxisScale(), scale)
		}
		if v.timelineStart != "2024-02-29" || v.timelineEnd != "2024-03-02" || v.timelinePeriod != timelineCustom {
			t.Fatalf("scale %d changed range: %s..%s period=%d", scale, v.timelineStart, v.timelineEnd, v.timelinePeriod)
		}
		if v.timelineDayWidth != 128 || v.timelineScrollX != 42 || v.timelineScrollY != 17 || !v.timelineScrollReset {
			t.Fatalf("scale %d changed zoom/scroll: width=%g scroll=%g,%g reset=%t", scale, v.timelineDayWidth, v.timelineScrollX, v.timelineScrollY, v.timelineScrollReset)
		}
		if v.timelineReveal != "2024-03-01" || v.selected != selected || v.revision != 7 {
			t.Fatalf("scale %d changed reveal/selection/revision: reveal=%q selected=%+v revision=%d", scale, v.timelineReveal, v.selected, v.revision)
		}
	}
}

func TestTimelineAxisScaleDefaultsToRangePeriod(t *testing.T) {
	for _, tc := range []struct {
		period timelineRangePeriod
		want   timelineViewScale
	}{
		{timelineDay, timelineScaleDay},
		{timelineWeek, timelineScaleWeek},
		{timelineMonth, timelineScaleMonth},
		{timelineQuarter, timelineScaleQuarter},
		{timelineYear, timelineScaleYear},
		{timelineCustom, timelineScaleMonth},
	} {
		v := &imguiView{timelinePeriod: tc.period}
		if got := v.effectiveTimelineAxisScale(); got != tc.want {
			t.Fatalf("period %d default axis scale = %d, want %d", tc.period, got, tc.want)
		}
	}
}

func TestTimelineAxisScaleRejectsInvalidValues(t *testing.T) {
	v := &imguiView{timelinePeriod: timelineWeek, timelineAxisScale: timelineScaleQuarter}
	v.setTimelineAxisScale(timelineScaleAuto)
	if v.timelineAxisScale != timelineScaleQuarter || v.effectiveTimelineAxisScale() != timelineScaleQuarter {
		t.Fatalf("invalid scale changed perspective: stored=%d effective=%d", v.timelineAxisScale, v.effectiveTimelineAxisScale())
	}
	v.setTimelineAxisScale(timelineViewScale(255))
	if v.effectiveTimelineAxisScale() != timelineScaleQuarter {
		t.Fatalf("unknown scale changed perspective: %d", v.effectiveTimelineAxisScale())
	}
}

func TestTimelineDayShortcutUsesToday(t *testing.T) {
	v := &imguiView{a: &app{today: "2026-12-26"}, timelineStart: "2024-02-29", timelineEnd: "2024-03-02", timelinePeriod: timelineCustom}
	v.setTimelinePreset(timelineDay)
	if v.timelineStart != v.a.today || v.timelineEnd != v.a.today || v.timelinePeriod != timelineDay {
		t.Fatalf("today shortcut = %s..%s/%d", v.timelineStart, v.timelineEnd, v.timelinePeriod)
	}
}

// Each explicit perspective fixes the date-axis granularity even when the
// geometry would otherwise choose a sparser density.
func TestTimelineTicksForScaleRespectsPerspective(t *testing.T) {
	const from, days = tasks.Day("2026-01-01"), 365
	// 12px/day over a year would normally compress to monthly/quarterly ticks.
	_, auto := timelineTicksForScale(from, days, 12, timelineScaleAuto)
	cases := []struct {
		scale timelineViewScale
		want  int
	}{
		{timelineScaleDay, 365},
		{timelineScaleWeek, 53},  // every Sunday plus the range start
		{timelineScaleMonth, 12}, // first day of each month (Jan 1 is also the range start)
		{timelineScaleQuarter, 4},
		{timelineScaleYear, 1},
	}
	for _, tc := range cases {
		major, minor := timelineTicksForScale(from, days, 12, tc.scale)
		if len(minor) != tc.want {
			t.Errorf("scale %d minor ticks = %d, want %d (major=%d auto=%d)", tc.scale, len(minor), tc.want, len(major), len(auto))
		}
		if len(major) == 0 || major[0].offset != 0 || major[0].span <= 0 {
			t.Errorf("scale %d major ticks = %+v", tc.scale, major)
		}
		for _, tick := range append(major, minor...) {
			if tick.span <= 0 || tick.offset < 0 || tick.offset+tick.span > days || tick.label == "" {
				t.Errorf("scale %d bad tick: %+v", tc.scale, tick)
			}
		}
	}
	if len(auto) >= 365 {
		t.Fatalf("automatic density at 12px/day unexpectedly daily: %d", len(auto))
	}
}
