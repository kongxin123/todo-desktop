package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestPrepareSettingsReportsWhichTabToFix(t *testing.T) {
	for _, test := range []struct {
		name         string
		years        holidayYearInputs
		robotEnabled bool
		want         settingsTab
	}{
		{"holiday years in the wrong order", holidayYearInputs{"2028", "2027"}, false, settingsCalendar},
		{"enabled robot without a webhook", holidayYearInputs{}, true, settingsDingTalk},
	} {
		t.Run(test.name, func(t *testing.T) {
			var draft tasks.Settings
			draft.Robot.Enabled = test.robotEnabled
			_, page, err := prepareSettings(draft, test.years)
			if err == nil || page != test.want {
				t.Fatalf("save routed to page %d with error %v; want a validation error on page %d", page, err, test.want)
			}
		})
	}
}

func TestPrepareSettingsPreservesDraftFields(t *testing.T) {
	draft := tasks.Settings{DarkMode: true, CalendarWheel: true, ChecklistMinColumns: 4}
	draft.Robot.Keyword = "  test keyword  "
	got, _, err := prepareSettings(draft, holidayYearInputs{"2027", "2029"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.DarkMode || !got.CalendarWheel || got.ChecklistMinColumns != 4 {
		t.Fatalf("save lost edits from other pages: %+v", got)
	}
	if got.CalendarHolidayYears != (tasks.HolidayYears{From: 2027, To: 2029}) || got.Robot.Keyword != "test keyword" {
		t.Fatalf("save did not apply the holiday year and robot fields: %+v", got)
	}
}
