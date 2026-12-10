package winui

import (
	"strconv"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
)

func lunarText(mark tasks.DayMark, short bool) string {
	if mark.Lunar == "" {
		return ""
	}
	if language().ID() == i18n.DefaultLocale {
		if short {
			return mark.LunarLabel()
		}
		return mark.Lunar
	}
	if short && mark.LunarDay != 1 {
		return tr("calendar.lunar.day", mark.LunarDay)
	}
	month := strconv.Itoa(mark.LunarMonth)
	if mark.LunarMonth < 0 {
		month = tr("calendar.lunar.leap", -mark.LunarMonth)
	}
	if short {
		return tr("calendar.lunar.month", month)
	}
	return tr("calendar.lunar.full", month, mark.LunarDay)
}

func festivalText(name string) string {
	if key := festivalKeys[name]; key != "" {
		return tr("calendar.festival." + key)
	}
	return name // Imported notices and uncommon regional observances.
}

var festivalKeys = map[string]string{
	"元旦": "newYear", "春节": "springFestival", "除夕": "newYearsEve", "元宵节": "lantern",
	"清明节": "qingming", "清明": "qingmingTerm", "劳动节": "labour", "端午节": "dragonBoat",
	"七夕节": "qixi", "中元节": "ghost", "中秋节": "midAutumn", "重阳节": "doubleNinth",
	"国庆节": "nationalDay", "腊八节": "laba", "寒衣节": "winterClothes", "下元节": "xiayuan",
	"妇女节": "womensDay", "儿童节": "childrensDay", "建军节": "armyDay", "教师节": "teachersDay",
	"小寒": "minorCold", "大寒": "majorCold", "立春": "startSpring", "雨水": "rainWater",
	"惊蛰": "awakening", "春分": "springEquinox", "谷雨": "grainRain", "立夏": "startSummer",
	"小满": "grainBuds", "芒种": "grainInEar", "夏至": "summerSolstice", "小暑": "minorHeat",
	"大暑": "majorHeat", "立秋": "startAutumn", "处暑": "endHeat", "白露": "whiteDew",
	"秋分": "autumnEquinox", "寒露": "coldDew", "霜降": "frostDescent", "立冬": "startWinter",
	"小雪": "minorSnow", "大雪": "majorSnow", "冬至": "winterSolstice",
}
