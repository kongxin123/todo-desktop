package tasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	holidayURL       = "https://raw.githubusercontent.com/NateScarlet/holiday-cn/master/%d.json"
	holidayMirrorURL = "https://cdn.jsdelivr.net/gh/NateScarlet/holiday-cn@master/%d.json"
	maxHolidaySize   = 64 << 10
	holidayTimeout   = 8 * time.Second
	minHolidayYear   = 1900
	maxHolidayYear   = 9999
	MaxHolidayYears  = 50
)

// HolidayYears is an inclusive range of notice years, not dates in the notice.
// The zero value follows the current and following year.
type HolidayYears struct {
	From int `json:"from"`
	To   int `json:"to"`
}

func (r HolidayYears) Resolve(year int) HolidayYears {
	if r == (HolidayYears{}) {
		return HolidayYears{year, min(year+1, maxHolidayYear)}
	}
	return r
}

func (r HolidayYears) Validate() error {
	if r == (HolidayYears{}) {
		return nil
	}
	if r.From < minHolidayYear || r.To > maxHolidayYear || r.From > r.To {
		return fmt.Errorf("班休缓存年份须在 %d–%d 之间，起始年不能晚于结束年", minHolidayYear, maxHolidayYear)
	}
	if r.To-r.From+1 > MaxHolidayYears {
		return fmt.Errorf("班休缓存范围最多包含 %d 年", MaxHolidayYears)
	}
	return nil
}

// HolidayBatch counts the results of a download or import. Missing means the
// source has no data for a requested year; it is not a failed request.
type HolidayBatch struct {
	Updated, Unchanged, Missing, Failed int
}

func (b *HolidayBatch) record(updated bool, err error) {
	switch {
	case err != nil:
		b.Failed++
	case updated:
		b.Updated++
	default:
		b.Unchanged++
	}
}

type holidayDay struct {
	name string
	off  bool
}

type holidayYear map[Day]holidayDay

// HolidayCalendar overlays cached annual notices on the bundled schedule. Reads
// can run while a background download or import updates the local cache.
type HolidayCalendar struct {
	dir    string
	client *http.Client
	saveMu sync.Mutex // Serialize disk and memory updates without blocking readers on file I/O.
	mu     sync.RWMutex
	years  map[int]holidayYear
}

// OpenHolidayCalendar loads the local cache without making any requests.
func OpenHolidayCalendar(dataDir string, client *http.Client) *HolidayCalendar {
	if client == nil {
		client = &http.Client{
			Timeout: holidayTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	c := &HolidayCalendar{dir: filepath.Join(dataDir, "holiday-cache"), client: client, years: make(map[int]holidayYear)}
	entries, _ := os.ReadDir(c.dir)
	for _, entry := range entries {
		yearText, ok := strings.CutSuffix(entry.Name(), ".json")
		year, err := strconv.Atoi(yearText)
		if !ok || err != nil || year < minHolidayYear || year > maxHolidayYear || !entry.Type().IsRegular() {
			continue
		}
		if days := loadHolidayYear(filepath.Join(c.dir, entry.Name()), year); days != nil {
			c.years[year] = days
		}
	}
	return c
}

func (c *HolidayCalendar) CachedYears() []int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.Sorted(maps.Keys(c.years))
}

// Refresh downloads the requested years. The caller resolves the range and
// decides when to go online. Each valid year is saved independently.
func (c *HolidayCalendar) Refresh(ctx context.Context, years HolidayYears) (HolidayBatch, error) {
	var result HolidayBatch
	if years == (HolidayYears{}) {
		return result, errors.New("缺少班休缓存年份范围")
	}
	if err := years.Validate(); err != nil {
		return result, err
	}
	var failures []error
	for year := years.From; year <= years.To; year++ {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		updated, missing, err := c.refreshYear(ctx, year)
		if err != nil {
			if stopped := ctx.Err(); stopped != nil {
				return result, errors.Join(append(failures, stopped)...)
			}
			failures = append(failures, fmt.Errorf("%d 年班休：%w", year, err))
		}
		if missing {
			result.Missing++
		} else {
			result.record(updated, err)
		}
	}
	return result, errors.Join(failures...)
}

func (c *HolidayCalendar) refreshYear(ctx context.Context, year int) (updated, missing bool, err error) {
	body, err := c.fetch(ctx, year)
	if err != nil || body == nil {
		return false, err == nil, err
	}
	_, days, err := parseHolidayYear(body, year)
	if err != nil || days == nil {
		return false, err == nil, err
	}
	updated, err = c.cacheNotice(ctx, year, days, body)
	return updated, false, err
}

// ImportFiles reads local annual JSON files without accessing the data sources.
// The first valid file for each notice year in the batch is used.
func (c *HolidayCalendar) ImportFiles(ctx context.Context, paths []string) (HolidayBatch, error) {
	var result HolidayBatch
	var failures []error
	imported := make(map[int]bool)
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		updated, err := c.importFile(ctx, path, imported)
		if err != nil {
			if stopped := ctx.Err(); stopped != nil {
				return result, errors.Join(append(failures, stopped)...)
			}
			failures = append(failures, fmt.Errorf("%s：%w", filepath.Base(path), err))
		}
		result.record(updated, err)
	}
	return result, errors.Join(failures...)
}

func (c *HolidayCalendar) importFile(ctx context.Context, path string, imported map[int]bool) (bool, error) {
	body, err := readHolidayFile(path)
	if err != nil {
		return false, err
	}
	year, days, err := parseHolidayYear(body, 0)
	if err != nil {
		return false, err
	}
	if days == nil {
		return false, errors.New("文件没有班休记录")
	}
	if imported[year] {
		return false, fmt.Errorf("本批已导入 %d 年的公告", year)
	}
	updated, err := c.cacheNotice(ctx, year, days, body)
	if err == nil {
		imported[year] = true
	}
	return updated, err
}

func (c *HolidayCalendar) cacheNotice(ctx context.Context, year int, days holidayYear, body []byte) (bool, error) {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.RLock()
	unchanged := maps.Equal(c.years[year], days)
	c.mu.RUnlock()
	if unchanged {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := saveHolidayYear(c.dir, year, body); err != nil {
		return false, err
	}
	c.mu.Lock()
	c.years[year] = days
	c.mu.Unlock()
	return true, nil
}

func (c *HolidayCalendar) noticeDay(d Day, date time.Time) (holidayDay, bool) {
	if c == nil {
		return holidayDay{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Notice files use the year in the notice's title. The next year's
	// New Year holiday can add rest or makeup days in this December.
	year := date.Year()
	if date.Month() == time.December {
		if day, ok := c.years[year+1][d]; ok {
			return day, true
		}
	}
	if current := c.years[year]; current != nil {
		day, listed := current[d]
		// A published notice replaces that year's bundled exceptions. For
		// December, keep the fallback until the next notice is also known.
		return day, listed || date.Month() != time.December || c.years[year+1] != nil
	}
	return holidayDay{}, false
}

func (c *HolidayCalendar) fetch(ctx context.Context, year int) ([]byte, error) {
	body, primaryErr := c.fetchFrom(ctx, fmt.Sprintf(holidayURL, year))
	if primaryErr == nil || ctx.Err() != nil {
		return body, primaryErr
	}
	body, mirrorErr := c.fetchFrom(ctx, fmt.Sprintf(holidayMirrorURL, year))
	if mirrorErr != nil {
		return nil, errors.Join(fmt.Errorf("GitHub Raw: %w", primaryErr), fmt.Errorf("jsDelivr: %w", mirrorErr))
	}
	return body, nil
}

func (c *HolidayCalendar) fetchFrom(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		// Next year's arrangement may not have been published yet.
		return nil, nil
	case http.StatusOK:
		return readHolidayData(resp.Body)
	default:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
}

func readHolidayData(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxHolidaySize+1))
	if err == nil && (len(body) == 0 || len(body) > maxHolidaySize) {
		err = errors.New("班休数据大小无效")
	}
	return body, err
}

// A zero expected year lets an import take the year from the JSON itself.
func parseHolidayYear(body []byte, expected int) (int, holidayYear, error) {
	var data struct {
		Year int `json:"year"`
		Days []struct {
			Name     string `json:"name"`
			Date     string `json:"date"`
			IsOffDay *bool  `json:"isOffDay"`
		} `json:"days"`
	}
	if !utf8.Valid(body) {
		return 0, nil, errors.New("班休文件应为 UTF-8 编码")
	}
	if err := json.Unmarshal(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")), &data); err != nil {
		return 0, nil, fmt.Errorf("班休 JSON 格式无效：%w", err)
	}
	year := data.Year
	if year < minHolidayYear || year > maxHolidayYear || data.Days == nil {
		return 0, nil, errors.New("班休年份或数据格式无效")
	}
	if expected != 0 && year != expected {
		return 0, nil, fmt.Errorf("公告年份 %d 与所需年份 %d 不符", year, expected)
	}
	if len(data.Days) == 0 {
		// An empty annual file may exist before the notice is released.
		return year, nil, nil
	}
	days := make(holidayYear, len(data.Days))
	for _, entry := range data.Days {
		d, ok := ParseDay(entry.Date)
		name := strings.TrimSpace(entry.Name)
		if !ok || entry.IsOffDay == nil || name == "" || len(name) > 128 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return 0, nil, fmt.Errorf("班休记录无效：%q", entry.Date)
		}
		date := d.CalendarTime()
		if date.Year() != year && !(date.Year() == year-1 && date.Month() == time.December) {
			return 0, nil, fmt.Errorf("班休日期不在公告范围内：%s", d)
		}
		if _, duplicate := days[d]; duplicate {
			return 0, nil, fmt.Errorf("班休日期重复：%s", d)
		}
		days[d] = holidayDay{name: name, off: *entry.IsOffDay}
	}
	return year, days, nil
}

func readHolidayFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通 JSON 文件")
	}
	return readHolidayData(file)
}

func loadHolidayYear(path string, year int) holidayYear {
	body, err := readHolidayFile(path)
	if err != nil {
		return nil
	}
	_, days, _ := parseHolidayYear(body, year)
	return days
}

func saveHolidayYear(dir string, year int, body []byte) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".holiday-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(body); err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, fmt.Sprintf("%d.json", year)))
}
