package winui

import (
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"todo-desktop/internal/i18n"
	"todo-desktop/internal/tasks"
)

type holidayRoundTrip func(*http.Request) (*http.Response, error)

func (f holidayRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHolidayManualRefreshWorksWithAutomaticUpdatesOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(chan struct{})
		var requested []string
		client := &http.Client{Transport: holidayRoundTrip(func(r *http.Request) (*http.Response, error) {
			requested = append(requested, path.Base(r.URL.Path))
			if r.Method != http.MethodGet || r.Body != nil || r.URL.RawQuery != "" {
				t.Errorf("non-read-only request: %s %s", r.Method, r.URL)
			}
			select {
			case <-gate:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
				`{"year":2028,"days":[{"name":"元旦","date":"2028-01-01","isOffDay":true}]}`))}, nil
		})}
		dir := t.TempDir()
		a := &app{ctx: t.Context(), state: tasks.DefaultState(), holidays: tasks.OpenHolidayCalendar(dir, client)}
		now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.Local)
		a.tickHolidays(now)
		synctest.Wait()
		if len(requested) != 0 {
			t.Fatalf("automatic update is off but made requests: %v", requested)
		}

		a.startHolidayRefresh(now, tasks.HolidayYears{From: 2028, To: 2028}, holidayManual)
		synctest.Wait()
		a.tickHolidays(now.Add(time.Second)) // An in-progress manual job must not be cancelled here.
		close(gate)
		synctest.Wait()
		a.tickHolidays(now.Add(2 * time.Second))
		if !slices.Equal(requested, []string{"2028.json"}) {
			t.Fatalf("manual requests = %v, want only 2028.json", requested)
		}
		if got := tasks.OpenHolidayCalendar(dir, client).Mark("2028-01-01"); got.Holiday != "元旦" || got.Workday != tasks.WorkdayRest {
			t.Fatalf("manual update with automatic updates off was not cached: %+v", got)
		}
	})
}

func TestHolidayManualRefreshWithMatchingCacheReportsNoUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		previous := selectedLanguage.Swap(i18n.Default())
		defer selectedLanguage.Store(previous)
		client := &http.Client{Transport: holidayRoundTrip(func(r *http.Request) (*http.Response, error) {
			year := strings.TrimSuffix(path.Base(r.URL.Path), ".json")
			if year != "2028" && year != "2029" {
				return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
			}
			body := fmt.Sprintf(`{"year":%[1]s,"days":[{"name":"元旦","date":"%[1]s-01-01","isOffDay":true}]}`, year)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		a := &app{ctx: t.Context(), state: tasks.DefaultState(), holidays: tasks.OpenHolidayCalendar(t.TempDir(), client)}
		now := time.Date(2028, time.January, 1, 12, 0, 0, 0, time.Local)
		years := tasks.HolidayYears{From: 2028, To: 2029}
		if batch, err := a.holidays.Refresh(t.Context(), years); err != nil || batch.Updated != 2 {
			t.Fatalf("seed two cached years: got %+v, %v", batch, err)
		}
		refresh := func(years tasks.HolidayYears) string {
			a.startHolidayRefresh(now, years, holidayManual)
			synctest.Wait()
			a.tickHolidays(now)
			return a.holidaySync.message
		}
		if got, want := refresh(years), "手动更新完成：已检查 2 个年份，班休数据与本地缓存一致，无需更新。"; got != want {
			t.Fatalf("unchanged result = %q, want %q", got, want)
		}
		years.To = 2030
		if got := refresh(years); !strings.Contains(got, "1 年无在线数据") || strings.Contains(got, "无需更新") {
			t.Fatalf("partially unavailable result must report missing data: %q", got)
		}
	})
}

func TestHolidayAutomaticRefreshUsesSavedYears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requested []string
		client := &http.Client{Transport: holidayRoundTrip(func(r *http.Request) (*http.Response, error) {
			requested = append(requested, path.Base(r.URL.Path))
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		})}
		a := &app{ctx: t.Context(), state: tasks.DefaultState(), holidays: tasks.OpenHolidayCalendar(t.TempDir(), client)}
		a.state.Settings.CalendarHolidaySync = true
		a.state.Settings.CalendarHolidayYears = tasks.HolidayYears{From: 2020, To: 2021}
		now := time.Date(2026, time.December, 31, 23, 55, 0, 0, time.Local)
		a.tickHolidays(now)
		synctest.Wait()
		a.tickHolidays(now.Add(time.Second))
		if want := []string{"2020.json", "2021.json"}; !slices.Equal(requested, want) {
			t.Fatalf("automatic requests = %v, want %v", requested, want)
		}

		a.state.Settings.CalendarHolidayYears = tasks.HolidayYears{} // Restore the rolling default range.
		a.tickHolidays(now.Add(time.Minute))
		synctest.Wait()
		a.tickHolidays(now.Add(2 * time.Minute))
		a.tickHolidays(now.Add(10 * time.Minute)) // The date is now in 2027.
		synctest.Wait()
		if want := []string{"2020.json", "2021.json", "2026.json", "2027.json", "2027.json", "2028.json"}; !slices.Equal(requested, want) {
			t.Fatalf("requests after resetting the range and rolling into the new year = %v, want %v", requested, want)
		}
	})
}
