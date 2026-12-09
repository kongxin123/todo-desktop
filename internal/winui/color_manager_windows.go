package winui

import (
	"fmt"
	"unsafe"

	"todo-desktop/internal/tasks"
)

func (a *app) colorEditor() {
	d := a.openDialog("颜色管理", 558, 306, false)
	if d == nil {
		return
	}
	const (
		listID = 401 + iota
		nameID
		hexID
		swatchID
		deleteID
	)
	const (
		lbAddString   = 0x0180
		lbReset       = 0x0184
		lbSetSelected = 0x0186
		lbGetSelected = 0x0188
		lbnSelChange  = 1
		enChange      = 0x0300
	)
	d.heading("自定义颜色", 20, 18, 194, 24)
	list := d.optionsList(listID, 20, 47, 194, 201)
	d.label("颜色名称", 236, 19, 302, 24)
	name := d.edit(nameID, "", 236, 47, 302, epControlHeight, esAutoHScroll, 64)
	d.label("颜色值", 236, 96, 235, 24)
	d.label("预览", 486, 96, 52, 24)
	hexField := d.edit(hexID, "", 236, 120, 235, epControlHeight, esAutoHScroll, 32)
	preview := d.colorSwatch(swatchID, 486, 120, 52, epControlHeight)
	d.hint("格式：#RRGGBB（例如 #409EFF）。", 236, 160, 302, 21)
	d.hint("删除颜色后，使用它的任务会改用灰色，任务及历史记录不变。", 236, 197, 302, 43)
	remove := d.button(deleteID, "删除…", 236, 254, 80)
	d.button(idCancel, "关闭", 330, 254, 94)
	save := d.button(idOK, "新增颜色", 444, 254, 94)

	selected := func() (tasks.Color, bool) {
		i := int(int32(send(list, lbGetSelected, 0, 0))) - 1 // Index zero is the new-color entry.
		if i >= 0 && i < len(a.state.CustomColors) {
			return a.state.CustomColors[i], true
		}
		return tasks.Color{}, false
	}
	updatePreview := func() {
		rgb, err := tasks.ParseColorHex(text(hexField))
		preview(rgb, err == nil)
	}
	syncSelection := func() {
		c, ok := selected()
		value, button := "", "新增颜色"
		if ok {
			value, button = colorHex(c.RGB), "保存修改"
		}
		setText(name, c.Label)
		setText(hexField, value)
		setText(save, button)
		enable(remove, ok)
		updatePreview()
	}
	fillColors := func(selectedID string) {
		send(list, lbReset, 0, 0)
		sendPtr(list, lbAddString, 0, unsafe.Pointer(utf16("＋ 新建颜色")))
		iSelect := 0
		for i, c := range a.state.CustomColors {
			sendPtr(list, lbAddString, 0, unsafe.Pointer(utf16(c.Label)))
			if c.ID == selectedID {
				iSelect = i + 1
			}
		}
		send(list, lbSetSelected, uintptr(iSelect), 0)
		syncSelection()
	}
	fillColors("")
	d.onCommand = func(id, code int) {
		switch {
		case id == listID && code == lbnSelChange:
			syncSelection()
			return
		case id == hexID && code == enChange:
			updatePreview()
			return
		case code != 0:
			return
		}
		c, ok := selected()
		var nextID string
		var err error
		switch id {
		case idOK:
			rgb, parseErr := tasks.ParseColorHex(text(hexField))
			if parseErr != nil {
				a.warn(d.h, parseErr.Error())
				pSetFocus.Call(uintptr(hexField))
				return
			}
			colorName := text(name)
			err = a.update(func(s *tasks.State) error {
				var putErr error
				nextID, putErr = s.PutCustomColor(c.ID, colorName, rgb)
				return putErr
			})
		case deleteID:
			if !ok || !a.confirm(d.h, "删除颜色", "确定删除颜色「"+c.Label+"」？使用它的任务会改用灰色，任务及历史记录不变。") {
				return
			}
			err = a.update(func(s *tasks.State) error { return s.DeleteCustomColor(c.ID) })
		default:
			return
		}
		if err != nil {
			a.warn(d.h, err.Error())
			return
		}
		fillColors(nextID)
		if id == deleteID {
			pSetFocus.Call(uintptr(name))
		}
		a.refresh(tasks.Ref{})
		a.notice("自定义颜色已更新")
	}
	d.show(name, idOK)
}

func colorHex(rgb uint32) string { return fmt.Sprintf("#%06X", rgb) }

func (d *dialog) colorSwatch(id, x, y, width, height int) func(uint32, bool) {
	h := d.place(control(d.h, "STATIC", "", ssNoPrefix, 0, id, d.a.small), x, y, width, height)
	bg := uint32(epFillLight)
	paintControl(h, func(dc uintptr, r rect, _ bool) {
		fill(dc, r, epWhite, false)
		roundedBox(dc, r, bg, epBorder, d.a.px(epRadius))
	})
	return func(rgb uint32, valid bool) {
		label := ""
		bg = epFillLight
		if valid {
			bg, label = rgb, colorHex(rgb)
		}
		setText(h, label)
		invalidatePaint(h)
	}
}
