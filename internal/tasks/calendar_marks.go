package tasks

import (
	"strings"
	"time"

	"github.com/6tail/lunar-go/HolidayUtil"
	lunarcal "github.com/6tail/lunar-go/calendar"
)

// WorkdayKind describes the statutory work/rest arrangement of a date.
type WorkdayKind uint8

const (
	// WorkdayNone is an ordinary weekday with no special arrangement.
	WorkdayNone WorkdayKind = iota
	// WorkdayRest is a weekend or a statutory holiday.
	WorkdayRest
	// WorkdayShift is an adjusted workday: a weekend worked to make up for a
	// holiday, shown as 班.
	WorkdayShift
)

// DayMark is the calendar annotation of one date: its lunar date, festival or
// solar term, and the official work/rest arrangement.
type DayMark struct {
	Lunar                string // e.g. 冬月初二
	LunarMonth, LunarDay int    // A negative month number denotes a leap month.
	Festival             string // statutory festival, lunar festival or solar term
	Holiday              string // official holiday name when the date belongs to one
	Workday              WorkdayKind
}

// LunarLabel is the short lunar date used inside a calendar cell: the month
// name on the first day of a lunar month (正月初一 → 正月), the day name
// otherwise (冬月初二 → 初二).
func (m DayMark) LunarLabel() string {
	if m.Lunar == "" {
		return ""
	}
	if strings.HasSuffix(m.Lunar, "初一") {
		return strings.TrimSuffix(m.Lunar, "初一")
	}
	if i := strings.Index(m.Lunar, "月"); i >= 0 {
		return m.Lunar[i+len("月"):]
	}
	return m.Lunar
}

// Mark computes the lunar date, festival, and bundled 2001–2027 work/rest mark.
func (d Day) Mark() DayMark { return (*HolidayCalendar)(nil).Mark(d) }

// Mark computes the date's annotations, preferring downloaded notices to the
// bundled holiday data. A nil calendar uses only the bundled data.
func (c *HolidayCalendar) Mark(d Day) DayMark {
	t := d.CalendarTime()
	if d == "" || t.IsZero() {
		return DayMark{}
	}
	year, month, day := t.Year(), int(t.Month()), t.Day()
	solar := lunarcal.NewSolarFromYmd(year, month, day)
	lunar := solar.GetLunar()
	mark := DayMark{Lunar: lunar.GetMonthInChinese() + "月" + lunar.GetDayInChinese(),
		LunarMonth: lunar.GetMonth(), LunarDay: lunar.GetDay()}
	for e := lunar.GetFestivals().Front(); e != nil; e = e.Next() {
		if name := normalizeFestival(e.Value.(string)); name != "" {
			mark.Festival = name
			break
		}
	}
	if mark.Festival == "" {
		mark.Festival = lunar.GetJieQi()
	}
	if mark.Festival == "" {
		for e := solar.GetFestivals().Front(); e != nil; e = e.Next() {
			if name := normalizeFestival(e.Value.(string)); name != "" {
				mark.Festival = name
				break
			}
		}
	}
	if holiday, known := c.noticeDay(d, t); known {
		mark.Holiday = holiday.name
		if holiday.name != "" {
			if holiday.off {
				mark.Workday = WorkdayRest
			} else {
				mark.Workday = WorkdayShift
			}
		}
	} else if holiday := HolidayUtil.GetHolidayByYmd(year, month, day); holiday != nil {
		mark.Holiday = holiday.GetName()
		if holiday.IsWork() {
			mark.Workday = WorkdayShift
		} else {
			mark.Workday = WorkdayRest
		}
	}
	if wd := t.Weekday(); mark.Workday == WorkdayNone && (wd == time.Saturday || wd == time.Sunday) {
		mark.Workday = WorkdayRest
	}
	return mark
}

// normalizeFestival drops the redundant "节" suffix the library adds to 元旦.
func normalizeFestival(name string) string {
	if name == "元旦节" {
		return "元旦"
	}
	return name
}
