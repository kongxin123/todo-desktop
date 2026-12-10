package tasks_test

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"todo-desktop/internal/tasks"
)

type holidayTransport func(*http.Request) (*http.Response, error)

func (f holidayTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHolidayOpenAndInvalidRangeDoNotRequestData(t *testing.T) {
	client := &http.Client{Transport: holidayTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected network request: %s", r.URL)
		return nil, nil
	})}
	cal := tasks.OpenHolidayCalendar(t.TempDir(), client)
	for _, years := range []tasks.HolidayYears{
		{}, {From: 2028}, {To: 2028}, {From: 1899, To: 1900}, {From: 9999, To: 10000},
		{From: 2029, To: 2028}, {From: 2000, To: 2050},
	} {
		if got, err := cal.Refresh(t.Context(), years); got != (tasks.HolidayBatch{}) || err == nil {
			t.Errorf("accepted invalid download range %+v: got %+v, %v", years, got, err)
		}
	}
}

func TestHolidayRefreshCachesRestAndMakeupDays(t *testing.T) {
	dir := t.TempDir()
	years := (tasks.HolidayYears{}).Resolve(2027)
	unavailable := false
	client := &http.Client{Transport: holidayTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch filepath.Base(r.URL.Path) {
		case "2027.json":
			if unavailable {
				return nil, errors.New("offline")
			}
			body = `{"year":2027,"days":[{"name":"元旦","date":"2027-01-01","isOffDay":true}]}`
		case "2028.json":
			body = `{"year":2028,"days":[
				{"name":"元旦","date":"2027-12-31","isOffDay":true},
				{"name":"春节","date":"2028-01-22","isOffDay":false},
				{"name":"春节","date":"2028-01-26","isOffDay":true}]}`
			if unavailable {
				// The provider may return an empty year instead of HTTP 404.
				body = `{"year":2028,"papers":[],"days":[]}`
			}
		default:
			t.Fatalf("unexpected annual schedule request: %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	checkMarks := func(cal *tasks.HolidayCalendar) {
		t.Helper()
		for _, want := range []struct {
			day  tasks.Day
			name string
			kind tasks.WorkdayKind
		}{
			{"2026-02-14", "春节", tasks.WorkdayShift}, // No downloaded year: keep the bundled data.
			{"2027-01-01", "元旦", tasks.WorkdayRest},
			{"2027-12-31", "元旦", tasks.WorkdayRest}, // Supplied by the following year's notice.
			{"2028-01-08", "", tasks.WorkdayRest},   // An ordinary weekend has no holiday badge.
			{"2028-01-22", "春节", tasks.WorkdayShift},
			{"2028-01-26", "春节", tasks.WorkdayRest},
		} {
			got := cal.Mark(want.day)
			if got.Holiday != want.name || got.Workday != want.kind {
				t.Errorf("%s: got holiday %q, workday %v; want %q, %v", want.day, got.Holiday, got.Workday, want.name, want.kind)
			}
		}
	}
	cal := tasks.OpenHolidayCalendar(dir, client)
	if result, err := cal.Refresh(t.Context(), years); result != (tasks.HolidayBatch{Updated: 2}) || err != nil {
		t.Fatalf("initial refresh got %+v, err=%v", result, err)
	}
	checkMarks(cal)
	if result, err := cal.Refresh(t.Context(), years); result != (tasks.HolidayBatch{Unchanged: 2}) || err != nil {
		t.Fatalf("repeated refresh got %+v, err=%v", result, err)
	}

	unavailable = true
	reopened := tasks.OpenHolidayCalendar(dir, client)
	checkMarks(reopened)
	if result, err := reopened.Refresh(t.Context(), years); result != (tasks.HolidayBatch{Missing: 1, Failed: 1}) || err == nil {
		t.Fatalf("failed refresh got %+v, err=%v", result, err)
	}
	checkMarks(reopened)
	checkMarks(tasks.OpenHolidayCalendar(dir, client))
}

func TestHolidayRefreshRangeKeepsPartialSuccess(t *testing.T) {
	var requested []string
	client := &http.Client{Transport: holidayTransport(func(r *http.Request) (*http.Response, error) {
		name := filepath.Base(r.URL.Path)
		requested = append(requested, name)
		code, body := http.StatusOK, ""
		switch name {
		case "2028.json":
			body = `{"year":2028,"days":[{"name":"春节","date":"2028-01-26","isOffDay":true}]}`
		case "2029.json":
			code = http.StatusNotFound
		case "2030.json":
			body = `{"year":2030,"days":[{"name":"元旦","date":"2030-01-01"}]}`
		case "2031.json":
			body = `{"year":2031,"days":[{"name":"春节","date":"2031-01-25","isOffDay":false}]}`
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	dir := t.TempDir()
	cal := tasks.OpenHolidayCalendar(dir, client)
	years := tasks.HolidayYears{From: 2028, To: 2031}
	result, err := cal.Refresh(t.Context(), years)
	if want := (tasks.HolidayBatch{Updated: 2, Missing: 1, Failed: 1}); result != want || err == nil {
		t.Fatalf("refresh got %+v (%v), want %+v and a validation error", result, err, want)
	}
	if want := []string{"2028.json", "2029.json", "2030.json", "2031.json"}; !reflect.DeepEqual(requested, want) {
		t.Fatalf("requested %v, want %v", requested, want)
	}
	reopened := tasks.OpenHolidayCalendar(dir, client)
	if got, want := reopened.CachedYears(), []int{2028, 2031}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened cache has years %v, want %v", got, want)
	}
	if got := reopened.Mark("2031-01-25"); got.Holiday != "春节" || got.Workday != tasks.WorkdayShift {
		t.Fatalf("last year missing its makeup day: %+v", got)
	}
}

func TestHolidayImportKeepsValidYearsOffline(t *testing.T) {
	client := &http.Client{Transport: holidayTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("offline import made a request: %s", r.URL)
		return nil, nil
	})}
	dataDir, filesDir := t.TempDir(), t.TempDir()
	fixture := func(name, content string) string {
		path := filepath.Join(filesDir, name+".json")
		writeFixture(t, path, content)
		return path
	}
	cal := tasks.OpenHolidayCalendar(dataDir, client)
	before := fixture("previous", `{"year":2028,"days":[{"name":"春节","date":"2028-01-22","isOffDay":false}]}`)
	if result, err := cal.ImportFiles(t.Context(), []string{before}); result != (tasks.HolidayBatch{Updated: 1}) || err != nil {
		t.Fatalf("first import: %+v, %v", result, err)
	}

	const valid = "\xef\xbb\xbf" + `{"year":2029,"days":[{"name":"元旦","date":"2028-12-31","isOffDay":true}]}`
	files := []string{
		fixture("malformed", `{"year":2028,"days":[{"name":"春节","date":"2028-01-22"}]}`),
		fixture("empty", `{"year":2028,"days":[]}`),
		fixture("not-the-announcement-year", valid),
		fixture("duplicate-announcement", `{"year":2029,"days":[{"name":"元旦","date":"2028-12-31","isOffDay":false}]}`),
	}
	if result, err := cal.ImportFiles(t.Context(), files); result != (tasks.HolidayBatch{Updated: 1, Failed: 3}) || err == nil {
		t.Fatalf("mixed offline import: %+v, %v", result, err)
	}
	assertBytes(t, files[2], valid)
	reopened := tasks.OpenHolidayCalendar(dataDir, client)
	if got, want := reopened.CachedYears(), []int{2028, 2029}; !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened cache has %v, want %v", got, want)
	}
	if mark := reopened.Mark("2028-01-22"); mark.Holiday != "春节" || mark.Workday != tasks.WorkdayShift {
		t.Fatalf("invalid import overwrote an existing makeup day: %+v", mark)
	}
	if mark := reopened.Mark("2028-12-31"); mark.Holiday != "元旦" || mark.Workday != tasks.WorkdayRest {
		t.Fatalf("missing imported cross-year rest day: %+v", mark)
	}

	replacement := fixture("replacement", `{"year":2028,"days":[{"name":"春节","date":"2028-01-22","isOffDay":true}]}`)
	if result, err := reopened.ImportFiles(t.Context(), []string{replacement}); result != (tasks.HolidayBatch{Updated: 1}) || err != nil {
		t.Fatalf("replacement import: %+v, %v", result, err)
	}
	if mark := tasks.OpenHolidayCalendar(dataDir, client).Mark("2028-01-22"); mark.Holiday != "春节" || mark.Workday != tasks.WorkdayRest {
		t.Fatalf("valid replacement did not persist: %+v", mark)
	}
}

func TestHolidayRefreshUsesMirrorWhenRawIsUnreachable(t *testing.T) {
	const raw = "https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/"
	const mirror = "https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/"
	var requests []string
	client := &http.Client{Transport: holidayTransport(func(r *http.Request) (*http.Response, error) {
		address := r.URL.String()
		requests = append(requests, address)
		var body string
		switch address {
		case raw + "2028.json":
			return nil, errors.New("connection refused")
		case mirror + "2028.json":
			body = `{"year":2028,"days":[{"name":"春节","date":"2028-01-22","isOffDay":false}]}`
		case raw + "2029.json":
			body = `{"year":2029,"papers":[],"days":[]}` // Unpublished, not a connection failure.
		default:
			t.Fatalf("unexpected request: %s", address)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	dir := t.TempDir()
	cal := tasks.OpenHolidayCalendar(dir, client)
	if result, err := cal.Refresh(t.Context(), tasks.HolidayYears{From: 2028, To: 2029}); result != (tasks.HolidayBatch{Updated: 1, Missing: 1}) || err != nil {
		t.Fatalf("mirror refresh got %+v, err=%v", result, err)
	}
	want := []string{raw + "2028.json", mirror + "2028.json", raw + "2029.json"}
	if !reflect.DeepEqual(requests, want) {
		t.Fatalf("requests = %v, want %v", requests, want)
	}
	if got := tasks.OpenHolidayCalendar(dir, client).Mark("2028-01-22"); got.Holiday != "春节" || got.Workday != tasks.WorkdayShift {
		t.Fatalf("mirror makeup day not retained on reopen: %+v", got)
	}
}
