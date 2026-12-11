package tasks

import (
	"time"

	lunarcal "github.com/6tail/lunar-go/calendar"
)

// LunarDate is a lunar (阴历) calendar date. Month is negative for a leap
// month, matching the lunar library: 2025's leap sixth month is -6. Day
// counts from 1. Year is the lunar year the month belongs to, which can differ
// from the Gregorian year around New Year.
type LunarDate struct {
	Year, Month, Day int
}

// SolarDay converts the lunar date to the Gregorian date it falls on. ok is
// false when the date does not exist, such as day 30 of a 29-day month, or
// when the year is outside the range the lunar library supports.
func (l LunarDate) SolarDay() (Day, bool) {
	if l.Year < 1900 || l.Year > 2100 || l.Month == 0 || l.Month < -12 || l.Month > 12 || l.Day < 1 || l.Day > 30 {
		return "", false
	}
	month := lunarcal.NewLunarYear(l.Year).GetMonth(l.Month)
	if month == nil || l.Day > month.GetDayCount() {
		return "", false
	}
	solar := lunarcal.NewLunarFromYmd(l.Year, l.Month, l.Day).GetSolar()
	day := DayOf(time.Date(solar.GetYear(), time.Month(solar.GetMonth()), solar.GetDay(), 0, 0, 0, 0, time.UTC))
	return day, day != ""
}

// LunarOf returns the lunar date of a Gregorian day. ok is false for an empty
// day or a date the lunar library cannot represent.
func LunarOf(d Day) (LunarDate, bool) {
	t, ok := ParseDay(string(d))
	if !ok {
		return LunarDate{}, false
	}
	date := t.CalendarTime()
	// The last supported lunar year can end in the next Gregorian year.
	if date.Year() < 1900 || date.Year() > 2101 {
		return LunarDate{}, false
	}
	lunar := lunarcal.NewSolarFromYmd(date.Year(), int(date.Month()), date.Day()).GetLunar()
	l := LunarDate{Year: lunar.GetYear(), Month: lunar.GetMonth(), Day: lunar.GetDay()}
	if l.Year < 1900 || l.Year > 2100 {
		return LunarDate{}, false
	}
	return l, true
}

// LunarMonths lists the months of a lunar year in calendar order, with leap
// months negative. It returns nil when the year is outside the supported
// range.
func LunarMonths(year int) []int {
	if year < 1900 || year > 2100 {
		return nil
	}
	var months []int
	for e := lunarcal.NewLunarYear(year).GetMonthsInYear().Front(); e != nil; e = e.Next() {
		months = append(months, e.Value.(*lunarcal.LunarMonth).GetMonth())
	}
	return months
}

// LunarMonthDays is the number of days in a lunar month, 29 or 30, or 0 when
// the month does not exist.
func LunarMonthDays(year, month int) int {
	if year < 1900 || year > 2100 {
		return 0
	}
	m := lunarcal.NewLunarYear(year).GetMonth(month)
	if m == nil {
		return 0
	}
	return m.GetDayCount()
}

// lunarMonthText and lunarDayText are the Chinese month and day names the
// lunar calendar and the date picker share. They do not follow the UI
// language: a lunar date is always written with these names.
var lunarMonthText = [...]string{"", "正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}

var lunarDayText = [...]string{"", "初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
	"十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
	"廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十"}

// LunarMonthName is the short Chinese name of a lunar month, such as 正月 or
// 闰六月. An invalid month returns "".
func LunarMonthName(month int) string {
	if month < -12 || month > 12 || month == 0 {
		return ""
	}
	n := month
	if n < 0 {
		n = -n
	}
	name := lunarMonthText[n]
	if month < 0 {
		name = "闰" + name
	}
	return name + "月"
}

// LunarDayName is the Chinese name of a lunar day, such as 初二. An invalid
// day returns "".
func LunarDayName(day int) string {
	if day < 1 || day > 30 {
		return ""
	}
	return lunarDayText[day]
}

// String is the full Chinese lunar date, such as 冬月初二 or 闰六月初一.
func (l LunarDate) String() string {
	month, day := LunarMonthName(l.Month), LunarDayName(l.Day)
	if month == "" || day == "" {
		return ""
	}
	return month + day
}
