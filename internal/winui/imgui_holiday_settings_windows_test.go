package winui

import (
	"testing"

	"todo-desktop/internal/tasks"
)

func TestHolidayYearInputsRoundTrip(t *testing.T) {
	input := newHolidayYearInputs(tasks.HolidayYears{From: 2028, To: 2030})
	if input.from != "2028" || input.to != "2030" {
		t.Fatalf("newHolidayYearInputs = %+v", input)
	}
	years, err := input.years()
	if err != nil || years != (tasks.HolidayYears{From: 2028, To: 2030}) {
		t.Fatalf("years() = %+v, %v", years, err)
	}
	empty, err := (holidayYearInputs{}).years()
	if err != nil || empty != (tasks.HolidayYears{}) {
		t.Fatalf("empty years() = %+v, %v", empty, err)
	}
	if _, err := (holidayYearInputs{"2028", "2027"}).years(); err == nil {
		t.Fatal("reversed years were accepted")
	}
}
