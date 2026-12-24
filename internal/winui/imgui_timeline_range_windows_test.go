//go:build cgo

package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestTimelinePresetRangeUsesCalendarBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name             string
		anchor           tasks.Day
		period           timelineZoom
		wantFrom, wantTo tasks.Day
	}{
		{"Monday-first week", "2026-12-23", timelineWeek, "2026-12-21", "2026-12-27"},
		{"week crosses year", "2027-01-01", timelineWeek, "2026-12-28", "2027-01-03"},
		{"leap February", "2024-02-29", timelineMonth, "2024-02-01", "2024-02-29"},
		{"non-leap century", "1900-02-28", timelineMonth, "1900-02-01", "1900-02-28"},
		{"leap century", "2000-02-29", timelineMonth, "2000-02-01", "2000-02-29"},
		{"leap quarter", "2024-02-29", timelineQuarter, "2024-01-01", "2024-03-31"},
		{"last quarter", "2026-12-31", timelineQuarter, "2026-10-01", "2026-12-31"},
		{"leap year", "2024-02-29", timelineYear, "2024-01-01", "2024-12-31"},
		{"first supported week", "1900-01-01", timelineWeek, "1900-01-01", "1900-01-07"},
		{"first supported year", "1900-12-31", timelineYear, "1900-01-01", "1900-12-31"},
		{"last supported week", "9999-12-31", timelineWeek, "9999-12-27", "9999-12-31"},
		{"last supported month", "9999-12-31", timelineMonth, "9999-12-01", "9999-12-31"},
		{"last supported quarter", "9999-12-31", timelineQuarter, "9999-10-01", "9999-12-31"},
		{"last supported year", "9999-12-31", timelineYear, "9999-01-01", "9999-12-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to := timelinePresetRange(tc.anchor, tc.period)
			if from != tc.wantFrom || to != tc.wantTo {
				t.Fatalf("preset %d at %s = %s..%s, want %s..%s", tc.period, tc.anchor, from, to, tc.wantFrom, tc.wantTo)
			}
			if issue := timelineRangeIssue(from, to); issue != "" {
				t.Fatalf("preset produced invalid bounds: %s", issue)
			}
		})
	}
	for _, anchor := range []tasks.Day{"", "bad", "1900-02-29", "1899-12-31", "10000-01-01"} {
		if from, to := timelinePresetRange(anchor, timelineYear); from != "" || to != "" {
			t.Errorf("invalid anchor %q produced %s..%s", anchor, from, to)
		}
	}
}

func TestTimelineDayCountIsInclusiveAndDoesNotSaturate(t *testing.T) {
	for _, tc := range []struct {
		from, to tasks.Day
		want     int
	}{
		{"2026-12-23", "2026-12-23", 1},
		{"1900-01-01", "1900-12-31", 365},
		{"2000-01-01", "2000-12-31", 366},
		{"2024-02-28", "2024-03-01", 3},
		{"2026-03-07", "2026-03-10", 4},
		{"1900-01-01", "9999-12-31", 2958464},
		{"", "2026-12-23", 0},
		{"2026-12-23", "", 0},
		{"2026-12-24", "2026-12-23", 0},
		{"2026-02-30", "2026-03-01", 0},
	} {
		if got := timelineDayCount(tc.from, tc.to); got != tc.want {
			t.Errorf("day count %q..%q = %d, want %d", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestTimelineRangeIssueValidatesBothBoundsAndInclusiveLimit(t *testing.T) {
	const from = tasks.Day("2020-01-01")
	for _, tc := range []struct {
		name     string
		from, to tasks.Day
		want     string
	}{
		{"single day", from, from, ""},
		{"exactly 3660 days", from, from.Add(3659), ""},
		{"3661 days", from, from.Add(3660), "timeline.validation.rangeTooLong"},
		{"full supported calendar", "1900-01-01", "9999-12-31", "timeline.validation.rangeTooLong"},
		{"missing start", "", from, "timeline.validation.dateInvalid"},
		{"missing end", from, "", "timeline.validation.dateInvalid"},
		{"invalid start", "2026-02-30", "2026-03-01", "timeline.validation.dateInvalid"},
		{"invalid end", "2026-02-01", "2026-02-30", "timeline.validation.dateInvalid"},
		{"below supported calendar", "1899-12-31", "1900-01-01", "timeline.validation.dateInvalid"},
		{"above supported calendar", "9999-12-31", "10000-01-01", "timeline.validation.dateInvalid"},
		{"reversed dates", "2026-03-01", "2026-02-28", "timeline.validation.dateOrder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := timelineRangeIssue(tc.from, tc.to); got != tc.want {
				t.Fatalf("range issue %q..%q = %q, want %q", tc.from, tc.to, got, tc.want)
			}
		})
	}
}

func TestTimelineShiftRangeUsesPeriodAndPreservesCustomLength(t *testing.T) {
	for _, tc := range []struct {
		name             string
		from, to         tasks.Day
		period           timelineZoom
		direction        int
		wantFrom, wantTo tasks.Day
	}{
		{"week crosses year", "2026-12-28", "2027-01-03", timelineWeek, 1, "2027-01-04", "2027-01-10"},
		{"month enters leap February", "2024-01-01", "2024-01-31", timelineMonth, 1, "2024-02-01", "2024-02-29"},
		{"month leaves leap February", "2024-02-01", "2024-02-29", timelineMonth, 1, "2024-03-01", "2024-03-31"},
		{"quarter crosses year", "2023-10-01", "2023-12-31", timelineQuarter, 1, "2024-01-01", "2024-03-31"},
		{"year leaves leap year", "2024-01-01", "2024-12-31", timelineYear, 1, "2025-01-01", "2025-12-31"},
		{"custom crosses month", "2026-01-30", "2026-02-02", timelineCustom, 1, "2026-02-03", "2026-02-06"},
		{"custom backward over leap day", "2024-02-28", "2024-03-01", timelineCustom, -1, "2024-02-25", "2024-02-27"},
		{"custom multiple pages", "2024-02-28", "2024-03-01", timelineCustom, 2, "2024-03-05", "2024-03-07"},
		{"zero direction", "2024-02-01", "2024-02-29", timelineMonth, 0, "2024-02-01", "2024-02-29"},
		{"first week cannot page back", "1900-01-01", "1900-01-07", timelineWeek, -1, "1900-01-01", "1900-01-07"},
		{"last week cannot page forward", "9999-12-27", "9999-12-31", timelineWeek, 1, "9999-12-27", "9999-12-31"},
		{"last year cannot page forward", "9999-01-01", "9999-12-31", timelineYear, 1, "9999-01-01", "9999-12-31"},
		{"custom lower overflow is atomic", "1900-01-01", "1900-01-02", timelineCustom, -1, "1900-01-01", "1900-01-02"},
		{"custom upper overflow is atomic", "9999-12-29", "9999-12-30", timelineCustom, 1, "9999-12-29", "9999-12-30"},
		{"invalid input remains unchanged", "2026-02-30", "2026-03-01", timelineCustom, 1, "2026-02-30", "2026-03-01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to := timelineShiftRange(tc.from, tc.to, tc.period, tc.direction)
			if from != tc.wantFrom || to != tc.wantTo {
				t.Fatalf("shift = %s..%s, want %s..%s", from, to, tc.wantFrom, tc.wantTo)
			}
		})
	}
}

func TestTimelineRangeInitializesOnceAndZoomCannotRenormalizeIt(t *testing.T) {
	v := &imguiView{
		a:             &app{today: "2026-12-23"},
		timelineStart: "2026-12-23",
		timelineZoom:  timelineMonth,
	}
	from, to := v.timelineRange()
	if from != "2026-12-01" || to != "2026-12-31" || v.timelinePeriod != timelineMonth {
		t.Fatalf("initial month = %s..%s, period %d", from, to, v.timelinePeriod)
	}
	// December starts on a Tuesday. The former month -> week -> month path
	// replaced December 1 with November 30 and then with November 1.
	for round := 0; round < 10; round++ {
		for _, zoom := range []timelineZoom{timelineWeek, timelineMonth, timelineQuarter, timelineYear} {
			v.setTimelineZoom(zoom)
			gotFrom, gotTo := v.timelineRange()
			if gotFrom != from || gotTo != to || v.timelinePeriod != timelineMonth {
				t.Fatalf("round %d zoom %d moved range to %s..%s, period %d", round, zoom, gotFrom, gotTo, v.timelinePeriod)
			}
		}
	}
}

func TestTimelineZoomRoundTripsKeepCustomRangeAndSelection(t *testing.T) {
	const from, to = tasks.Day("2026-12-10"), tasks.Day("2027-02-04")
	selected := tasks.Ref{TaskID: "selected-occurrence", Day: "2026-12-15"}
	v := &imguiView{
		a:              &app{today: "2026-12-23"},
		timelineStart:  from,
		timelineEnd:    to,
		timelinePeriod: timelineCustom,
		timelineZoom:   timelineMonth,
		selected:       selected,
	}
	for round := 0; round < 10; round++ {
		for _, zoom := range []timelineZoom{timelineYear, timelineQuarter, timelineWeek, timelineMonth} {
			v.setTimelineZoom(zoom)
			gotFrom, gotTo := v.timelineRange()
			if gotFrom != from || gotTo != to || v.timelinePeriod != timelineCustom || v.selected != selected {
				t.Fatalf("round %d zoom %d changed custom bounds, period, or selection: %s..%s period %d selected %+v", round, zoom, gotFrom, gotTo, v.timelinePeriod, v.selected)
			}
		}
	}
}

func TestTimelinePresetsUseTodayWithoutChangingGranularity(t *testing.T) {
	for _, tc := range []struct {
		period           timelineZoom
		wantFrom, wantTo tasks.Day
	}{
		{timelineWeek, "2026-12-21", "2026-12-27"},
		{timelineMonth, "2026-12-01", "2026-12-31"},
		{timelineQuarter, "2026-10-01", "2026-12-31"},
		{timelineYear, "2026-01-01", "2026-12-31"},
	} {
		v := &imguiView{
			a:              &app{today: "2026-12-23"},
			timelineStart:  "2024-02-10",
			timelineEnd:    "2024-02-12",
			timelinePeriod: timelineCustom,
			timelineZoom:   timelineQuarter,
		}
		v.setTimelinePreset(tc.period)
		if v.timelineStart != tc.wantFrom || v.timelineEnd != tc.wantTo || v.timelinePeriod != tc.period || v.timelineZoom != timelineQuarter {
			t.Fatalf("preset %d = %s..%s period %d zoom %d", tc.period, v.timelineStart, v.timelineEnd, v.timelinePeriod, v.timelineZoom)
		}
	}
}

func TestTimelinePagingDoesNotDependOnDisplayGranularity(t *testing.T) {
	for _, zoom := range []timelineZoom{timelineWeek, timelineMonth, timelineQuarter, timelineYear} {
		for _, tc := range []struct {
			period           timelineZoom
			from, to         tasks.Day
			wantFrom, wantTo tasks.Day
		}{
			{timelineMonth, "2024-02-01", "2024-02-29", "2024-03-01", "2024-03-31"},
			{timelineCustom, "2024-02-27", "2024-03-01", "2024-03-02", "2024-03-05"},
		} {
			v := &imguiView{
				a:              &app{today: "2026-12-23"},
				timelineStart:  tc.from,
				timelineEnd:    tc.to,
				timelinePeriod: tc.period,
				timelineZoom:   zoom,
			}
			v.shiftTimelinePage(1)
			if v.timelineStart != tc.wantFrom || v.timelineEnd != tc.wantTo || v.timelineZoom != zoom || v.timelinePeriod != tc.period {
				t.Fatalf("zoom %d period %d next page = %s..%s", zoom, tc.period, v.timelineStart, v.timelineEnd)
			}
			v.shiftTimelinePage(-1)
			if v.timelineStart != tc.from || v.timelineEnd != tc.to {
				t.Fatalf("zoom %d period %d round trip = %s..%s, want %s..%s", zoom, tc.period, v.timelineStart, v.timelineEnd, tc.from, tc.to)
			}
		}
	}
}

func TestTimelineSetPageUsesRangePeriodAndRetainsCustomLength(t *testing.T) {
	for _, tc := range []struct {
		name             string
		period           timelineZoom
		page             tasks.Day
		wantFrom, wantTo tasks.Day
	}{
		{"month despite week granularity", timelineMonth, "2027-02-18", "2027-02-01", "2027-02-28"},
		{"quarter despite week granularity", timelineQuarter, "2027-05-15", "2027-04-01", "2027-06-30"},
		{"year despite week granularity", timelineYear, "2024-02-29", "2024-01-01", "2024-12-31"},
		{"custom retains eleven days", timelineCustom, "2027-01-30", "2027-01-30", "2027-02-09"},
		{"custom fits below upper boundary", timelineCustom, "9999-12-31", "9999-12-21", "9999-12-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &imguiView{
				a:              &app{today: "2026-12-23"},
				timelineStart:  "2026-12-10",
				timelineEnd:    "2026-12-20",
				timelinePeriod: tc.period,
				timelineZoom:   timelineWeek,
			}
			v.setTimelinePage(tc.page)
			if v.timelineStart != tc.wantFrom || v.timelineEnd != tc.wantTo || v.timelinePeriod != tc.period || v.timelineZoom != timelineWeek {
				t.Fatalf("page = %s..%s period %d zoom %d, want %s..%s period %d", v.timelineStart, v.timelineEnd, v.timelinePeriod, v.timelineZoom, tc.wantFrom, tc.wantTo, tc.period)
			}
		})
	}
}
