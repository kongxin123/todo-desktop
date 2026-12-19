//go:build cgo

package winui

import (
	"testing"
	"time"

	"todo-desktop/internal/tasks"
)

func TestCalendarSlideDirectionFollowsNavigation(t *testing.T) {
	for _, test := range []struct {
		name             string
		fromV, toV       calendarView
		fromDay, toDay   tasks.Day
		want             int
	}{
		{"next month slides forward", calendarDayView, calendarDayView, "2026-12-11", "2027-01-11", 1},
		{"previous month slides back", calendarDayView, calendarDayView, "2026-12-11", "2026-11-11", -1},
		{"next year in month view", calendarMonthView, calendarMonthView, "2026-12-11", "2027-12-11", 1},
		{"next decade in year view", calendarYearView, calendarYearView, "2026-12-11", "2036-12-11", 1},
		{"drilling into a year slides forward", calendarYearView, calendarMonthView, "2026-12-11", "2024-12-11", 1},
		{"drilling into a month slides forward", calendarMonthView, calendarDayView, "2026-12-11", "2026-02-11", 1},
		{"going up a level slides back", calendarDayView, calendarMonthView, "2026-12-11", "2026-12-11", -1},
		{"going up to the year view slides back", calendarMonthView, calendarYearView, "2026-12-11", "2026-12-11", -1},
		{"picking another day in the same month does not slide", calendarDayView, calendarDayView, "2026-12-11", "2026-12-20", 0},
		{"picking the same page does not slide", calendarMonthView, calendarMonthView, "2026-12-11", "2026-12-20", 0},
		{"same page in year view does not slide", calendarYearView, calendarYearView, "2026-01-01", "2026-12-31", 0},
		{"empty day does not slide", calendarDayView, calendarDayView, "", "2026-12-11", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := calendarSlideDirection(test.fromV, test.fromDay, test.toV, test.toDay); got != test.want {
				t.Fatalf("calendarSlideDirection(%v, %s, %v, %s) = %d, want %d",
					test.fromV, test.fromDay, test.toV, test.toDay, got, test.want)
			}
		})
	}
}

func TestCalendarSlideRunsAndFinishes(t *testing.T) {
	v := &imguiView{mode: imguiCalendar, calendarShown: true,
		a: &app{day: "2026-12-11", today: "2026-12-11"}}
	v.setBoardDay("2027-01-11")
	if v.calendarAnim.dir != 1 || v.calendarAnim.fromDay != "2026-12-11" || v.calendarAnim.fromView != calendarDayView {
		t.Fatalf("slide state = %+v, want forward slide from 2026-12-11", v.calendarAnim)
	}
	if progress, sliding := v.calendarSlideProgress(); !sliding || progress < 0 || progress >= 1 {
		t.Fatalf("progress = %v, sliding = %t; want an in-flight slide", progress, sliding)
	}
	v.calendarAnim.started = time.Now().Add(-calendarSlideDuration)
	if _, sliding := v.calendarSlideProgress(); sliding {
		t.Fatal("a slide older than the duration must have finished")
	}
}

func TestCalendarSlideSkipsSelectionInsideTheSameMonth(t *testing.T) {
	v := &imguiView{mode: imguiCalendar, calendarShown: true,
		a: &app{day: "2026-12-11", today: "2026-12-11"}}
	v.setBoardDay("2026-12-20")
	if v.calendarAnim.dir != 0 {
		t.Fatalf("selecting a day in the same month started a slide: %+v", v.calendarAnim)
	}
	if v.a.day != "2026-12-20" {
		t.Fatalf("day = %s, want 2026-12-20", v.a.day)
	}
}

func TestCalendarViewSwitchSlidesAndResetsOnModeChange(t *testing.T) {
	v := &imguiView{mode: imguiCalendar, calendarShown: true, calendarView: calendarYearView,
		a: &app{day: "2026-12-11", today: "2026-12-11"}}
	v.chooseCalendarYear(2024)
	if v.calendarAnim.dir != 1 || v.calendarAnim.fromView != calendarYearView || v.calendarAnim.fromDay != "2026-12-11" {
		t.Fatalf("slide state = %+v, want forward slide from the year view", v.calendarAnim)
	}
	if v.calendarView != calendarMonthView || v.a.day != "2024-12-11" {
		t.Fatalf("view=%v day=%s, want month view on 2024-12-11", v.calendarView, v.a.day)
	}
	// Going back up from the day grid to the year overview slides the other way.
	v.showCalendarView(calendarYearView, v.a.day)
	if v.calendarAnim.dir != -1 || v.calendarAnim.fromView != calendarMonthView {
		t.Fatalf("slide state = %+v, want backward slide from the month overview", v.calendarAnim)
	}
	v.mode = imguiCalendar
	v.setBoardMode(imguiChecklist)
	if v.calendarAnim.dir != 0 || v.calendarShown {
		t.Fatalf("leaving the calendar kept slide state: %+v", v.calendarAnim)
	}
}

func TestCalendarSlideStartsFromLatestPageDuringRapidPaging(t *testing.T) {
	v := &imguiView{mode: imguiCalendar, calendarShown: true,
		a: &app{day: "2026-12-11", today: "2026-12-11"}}
	v.setBoardDay("2027-01-11")
	v.setBoardDay("2027-02-11")
	if v.calendarAnim.fromDay != "2027-01-11" || v.calendarAnim.dir != 1 {
		t.Fatalf("second slide started from %s (dir %d), want the latest page 2027-01-11",
			v.calendarAnim.fromDay, v.calendarAnim.dir)
	}
}

func TestCalendarMonthCacheKeepsPreviousPage(t *testing.T) {
	s := tasks.DefaultState()
	v := &imguiView{a: &app{state: s, day: "2026-12-11", today: "2026-12-11"}}
	december := v.boardMonth(imguiBoardMonthStart("2026-12-11"))
	january := v.boardMonth(imguiBoardMonthStart("2027-01-11"))
	if v.board.month != january || v.board.previousMonth != december {
		t.Fatal("advancing a month must keep the previous month cached for the slide")
	}
	if got := v.boardMonth(imguiBoardMonthStart("2026-12-11")); got != december {
		t.Fatal("the outgoing month should be served from the cache during a slide")
	}
}
