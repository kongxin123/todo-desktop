package winui

import "testing"

func TestHolidayYearFieldWidth(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		available, widestLabel float32
		width                  float32
		sideBySide             bool
	}{
		{"wide pane keeps compact equal fields", 640, 70, 144, true},
		{"fields shrink together before stacking", 280, 72, 134, true},
		{"narrow pane stacks the fields", 168, 70, 144, false},
		{"long translation goes above a stacked field", 280, 155, 144, false},
		{"very narrow pane limits each field", 90, 70, 90, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			width, sideBySide := holidayYearFieldWidth(tt.available, tt.widestLabel)
			if width != tt.width || sideBySide != tt.sideBySide {
				t.Fatalf("field width, side by side = %.1f, %t; want %.1f, %t", width, sideBySide, tt.width, tt.sideBySide)
			}
		})
	}
}
