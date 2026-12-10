package winui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/tasks"
)

type holidayYearInputs struct{ from, to string }

func newHolidayYearInputs(years tasks.HolidayYears) holidayYearInputs {
	if years == (tasks.HolidayYears{}) {
		return holidayYearInputs{}
	}
	return holidayYearInputs{strconv.Itoa(years.From), strconv.Itoa(years.To)}
}

func (input holidayYearInputs) years() (tasks.HolidayYears, error) {
	from, to := strings.TrimSpace(input.from), strings.TrimSpace(input.to)
	if from == "" && to == "" {
		return tasks.HolidayYears{}, nil
	}
	first, err1 := strconv.Atoi(from)
	last, err2 := strconv.Atoi(to)
	if len(from) != 4 || len(to) != 4 || err1 != nil || err2 != nil || first == 0 || last == 0 {
		return tasks.HolidayYears{}, errors.New("请填写两个四位年份，或将两栏都留空")
	}
	years := tasks.HolidayYears{From: first, To: last}
	return years, years.Validate()
}

func (v *imguiView) drawHolidaySettings(next *tasks.Settings, input *holidayYearInputs) {
	a := v.a
	sync := &a.holidaySync
	ui.Check("自动更新班休（需联网）", &next.CalendarHolidaySync)
	ui.Text("缓存年份", ui.TextRegular)
	ui.SameLine()
	ui.Input("班休起始年", &input.from, ui.Vec{X: 84}, 0)
	ui.SameLine()
	ui.Text("至", ui.TextRegular)
	ui.SameLine()
	ui.Input("班休结束年", &input.to, ui.Vec{X: 84}, 0)
	ui.Wrap(fmt.Sprintf("两栏留空时用今年和明年，最多可选 %d 年。立即更新使用当前输入；自动更新使用已保存的范围。", tasks.MaxHolidayYears), ui.TextSmall)
	if sync.cacheLabel == "" {
		sync.cacheLabel = holidayCacheLabel(a.holidays.CachedYears())
	}
	ui.Wrap(sync.cacheLabel, ui.TextSmall)
	ui.Disabled(sync.busy())
	update := ui.Button("立即更新", 104, ui.Plain)
	ui.SameLine()
	importFiles := ui.Button("导入离线数据…", 148, ui.Plain)
	ui.EndDisabled()
	if update {
		years, err := input.years()
		if err != nil {
			v.warn(err.Error())
		} else {
			now := time.Now()
			a.startHolidayRefresh(now, years.Resolve(now.Year()), holidayManual)
		}
	}
	if importFiles {
		// The native picker runs a modal message loop. Release the ImGui
		// context before Win32 can dispatch another paint or timer message.
		v.onFrame(v.pickHolidayImport)
	}
	if sync.result != nil {
		ui.SameLine()
		ui.Disabled(sync.stopping)
		if ui.Button("停止", 64, ui.Plain) {
			sync.stop()
		}
		ui.EndDisabled()
	}
	ui.Wrap("离线导入可多选年度 JSON。通过校验的文件会更新同年的缓存；其他年份不受影响。", ui.TextSmall)
	switch {
	case sync.choosing:
		ui.Text("正在选择离线文件…", ui.TextSmall)
	case sync.stopping:
		ui.Text("正在停止，已写入的缓存会保留。", ui.TextSmall)
	case sync.result != nil:
		ui.Text("正在"+string(sync.job)+"…", ui.TextSmall)
	case sync.message != "":
		ui.Wrap(sync.message, ui.TextRegular)
	}
	if !sync.busy() && sync.details != nil && ui.Button("查看失败原因", 128, ui.Link) {
		v.warn(sync.details.Error())
	}
}

func (v *imguiView) pickHolidayImport() {
	a := v.a
	sync := &a.holidaySync
	if sync.busy() {
		return
	}
	sync.choosing = true
	paths, err := chooseHolidayFiles(a.h)
	sync.choosing = false
	if err != nil {
		v.warn(err.Error())
	} else if len(paths) != 0 {
		sync.start(a.ctx, holidayImport, func(ctx context.Context) (tasks.HolidayBatch, error) {
			return a.holidays.ImportFiles(ctx, paths)
		})
	}
	invalidatePaint(a.h)
}

func holidayCacheLabel(years []int) string {
	if len(years) == 0 {
		return "暂无下载或导入的班休缓存，使用内置安排。"
	}
	var ranges []string
	for i := 0; i < len(years); {
		start := years[i]
		for i++; i < len(years) && years[i] == years[i-1]+1; i++ {
		}
		end := years[i-1]
		if start == end {
			ranges = append(ranges, strconv.Itoa(start))
		} else {
			ranges = append(ranges, fmt.Sprintf("%d–%d", start, end))
		}
		if len(ranges) == 8 && i < len(years) {
			return fmt.Sprintf("已缓存 %d 年：%s 等", len(years), strings.Join(ranges, "、"))
		}
	}
	return fmt.Sprintf("已缓存 %d 年：%s", len(years), strings.Join(ranges, "、"))
}
