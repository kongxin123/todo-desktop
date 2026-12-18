package tasks

import "time"

const dayLayout = "2006-01-02"

// Day is a date on the user's calendar, without a time zone or time of day.
// The empty value represents an unscheduled task.
type Day string

func ParseDay(s string) (Day, bool) {
	t, err := time.Parse(dayLayout, s)
	if err != nil || DayOf(t) != Day(s) || s == "" {
		return "", false
	}
	return Day(s), true
}

func DayOf(t time.Time) Day {
	if t.Year() < 1900 || t.Year() > 9999 {
		return ""
	}
	return Day(t.Format(dayLayout))
}

// CalendarTime returns a UTC midnight for date arithmetic. It isn't a deadline.
func (d Day) CalendarTime() time.Time {
	t, _ := time.Parse(dayLayout, string(d))
	return t
}

func (d Day) Add(days int) Day {
	if d == "" {
		return ""
	}
	return DayOf(d.CalendarTime().AddDate(0, 0, days))
}

func daysApart(a, b time.Time) int { return int((b.Unix() - a.Unix()) / 86400) }

// WeekdayIndex is zero for Monday, six for Sunday.
func WeekdayIndex(d time.Time) int { return (int(d.Weekday()) + 6) % 7 }

type RepeatUnit string

const (
	NoRepeat RepeatUnit = ""
	Daily    RepeatUnit = "day"
	Weekly   RepeatUnit = "week"
	Monthly  RepeatUnit = "month"
	Yearly   RepeatUnit = "year"
)

// Weekdays uses a Monday-first bit mask; zero means the start date's weekday.
// Until is inclusive. Short months use their last day without shifting the anchor.
type Repeat struct {
	Unit     RepeatUnit `json:"unit,omitempty"`
	Every    int        `json:"every,omitempty"`
	Weekdays uint8      `json:"weekdays,omitempty"`
	Until    Day        `json:"until,omitempty"`
}

func (t Task) NextDate(from Day) Day { return t.dateFrom(from, 1) }
func (t Task) PrevDate(from Day) Day { return t.dateFrom(from, -1) }

// SeriesDate returns the date that represents a repeating series in the
// series overview: the next occurrence on or after today that is not already
// closed, or the last occurrence when the series has ended. Ended reports
// whether the rule has no occurrence left on or after today.
func (t Task) SeriesDate(today Day) (day Day, ended bool) {
	if !t.Repeats() || today == "" {
		return "", false
	}
	day = t.NextDate(today)
	if day == "" {
		if day = t.PrevDate(today); day == "" {
			day = t.PrevDate(t.Repeat.Until)
		}
		if day == "" {
			day = t.NextDate(t.Start)
		}
		last := day
		for day != "" && t.cleanedOn(day) {
			day = t.PrevDate(day.Add(-1))
		}
		if day == "" {
			day = last
		}
		return day, true
	}
	// Skip occurrences which were already completed, canceled or cleaned, the
	// same way the checklist picks the current item of a series. When every
	// remaining occurrence is closed, the series has nothing left to do.
	for t.statusOn(day).Closed() {
		next := t.NextDate(day.Add(1))
		if next == "" {
			for t.cleanedOn(day) {
				prev := t.PrevDate(day.Add(-1))
				if prev == "" {
					break
				}
				day = prev
			}
			return day, true
		}
		day = next
	}
	return day, false
}

// dateFrom computes the nearest occurrence, inclusive, in the given direction.
// Jump directly to an eligible day, week or month rather than scanning old dates.
func (t Task) dateFrom(from Day, dir int) Day {
	if t.Start == "" || from == "" {
		return ""
	}
	if t.Repeat.Unit == NoRepeat {
		if (dir > 0 && from <= t.Start) || (dir < 0 && from >= t.Start) {
			return t.Start
		}
		return ""
	}
	rule := t.Repeat
	if rule.Every < 1 || (dir < 0 && from < t.Start) || (dir > 0 && rule.Until != "" && from > rule.Until) {
		return ""
	}
	if from < t.Start {
		from = t.Start
	}
	if rule.Until != "" && from > rule.Until {
		from = rule.Until
	}
	start, target := t.Start.CalendarTime(), from.CalendarTime()
	inDirection := func(candidate time.Time) bool {
		if dir > 0 {
			return !candidate.Before(target)
		}
		return !candidate.After(target)
	}
	accepted := func(candidate time.Time) Day {
		d := DayOf(candidate)
		if d < t.Start || (rule.Until != "" && d > rule.Until) {
			return ""
		}
		return d
	}
	switch rule.Unit {
	case Daily:
		elapsed := daysApart(start, target)
		step := (elapsed / rule.Every) * rule.Every
		if dir > 0 && step < elapsed {
			step += rule.Every
		}
		return accepted(start.AddDate(0, 0, step))
	case Weekly:
		weekStart := start.AddDate(0, 0, -WeekdayIndex(start))
		week := daysApart(weekStart, target) / 7
		week = (week / rule.Every) * rule.Every
		mask := rule.Weekdays
		if mask == 0 {
			mask = 1 << WeekdayIndex(start)
		}
		for attempt := 0; attempt < 2 && week >= 0; attempt++ {
			for i := 0; i < 7; i++ {
				day := i
				if dir < 0 {
					day = 6 - i
				}
				if mask&(1<<day) == 0 {
					continue
				}
				candidate := weekStart.AddDate(0, 0, week*7+day)
				if inDirection(candidate) {
					return accepted(candidate)
				}
			}
			week += dir * rule.Every
		}
	case Monthly, Yearly:
		interval := rule.Every
		if rule.Unit == Yearly {
			interval *= 12
		}
		elapsed := (target.Year()-start.Year())*12 + int(target.Month()-start.Month())
		month := (elapsed / interval) * interval
		anchorMonth := start.AddDate(0, 0, 1-start.Day())
		for attempt := 0; attempt < 2 && month >= 0; attempt++ {
			first := anchorMonth.AddDate(0, month, 0)
			last := first.AddDate(0, 1, -1).Day()
			candidate := first.AddDate(0, 0, min(start.Day(), last)-1)
			if inDirection(candidate) {
				return accepted(candidate)
			}
			month += dir * interval
		}
	}
	return ""
}
