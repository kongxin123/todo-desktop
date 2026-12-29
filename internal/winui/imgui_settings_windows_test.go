package winui

import (
	"testing"

	"todo-desktop/internal/dingtalk"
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
	draft := tasks.Settings{DarkMode: true, CalendarWheel: true, ChecklistMinColumns: 4, TimelineAdaptive: true}
	draft.Robot.Keyword = "  test keyword  "
	got, _, err := prepareSettings(draft, holidayYearInputs{"2027", "2029"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.DarkMode || !got.CalendarWheel || got.ChecklistMinColumns != 4 || !got.TimelineAdaptive {
		t.Fatalf("save lost edits from other pages: %+v", got)
	}
	if got.CalendarHolidayYears != (tasks.HolidayYears{From: 2027, To: 2029}) || got.Robot.Keyword != "test keyword" {
		t.Fatalf("save did not apply the holiday year and robot fields: %+v", got)
	}
}

// The Webhook and signing secret fields are password inputs with an eye
// button. Each secret field keeps its own reveal state; the keyword field is
// never masked. The state is page-local and is not part of saved settings.
func TestRobotSecretFieldsRevealIndependently(t *testing.T) {
	var cfg dingtalk.Config
	reveal := [2]bool{}
	fields := robotSettingsFields(&cfg, &reveal)
	if len(fields) != 3 {
		t.Fatalf("fields = %d, want 3", len(fields))
	}
	if fields[0].secret != &reveal[0] || fields[1].secret != &reveal[1] || fields[2].secret != nil {
		t.Fatal("only the Webhook and signing secret fields should be masked")
	}
	if fields[0].value != &cfg.Webhook || fields[1].value != &cfg.Secret || fields[2].value != &cfg.Keyword {
		t.Fatal("fields are bound to the wrong robot settings")
	}
	*fields[0].secret = true
	if !reveal[0] || reveal[1] {
		t.Fatalf("revealing the Webhook changed the signing secret: %v", reveal)
	}
}

func TestCleanupDraftRoundTripsDelay(t *testing.T) {
	for _, minutes := range []int{0, 45, 120, 3 * 24 * 60} {
		d := newCleanupDraft(minutes)
		var s tasks.Settings
		d.apply(&s)
		if s.CompletedCleanupMinutes != minutes {
			t.Fatalf("round trip %d minutes = %d", minutes, s.CompletedCleanupMinutes)
		}
	}
	d := newCleanupDraft(0)
	if d.enabled || d.amount != "7" || d.unit != 2 {
		t.Fatalf("default draft = %+v, want never with a 7 day starting value", d)
	}
	d.enabled, d.amount, d.unit = true, " 2 ", 1
	var s tasks.Settings
	d.apply(&s)
	if s.CompletedCleanupMinutes != 120 {
		t.Fatalf("2 hours = %d minutes, want 120", s.CompletedCleanupMinutes)
	}
	d.amount = "abc"
	d.apply(&s)
	if s.CompletedCleanupMinutes != -1 {
		t.Fatalf("invalid draft applied %d, want a rejected sentinel", s.CompletedCleanupMinutes)
	}
}
