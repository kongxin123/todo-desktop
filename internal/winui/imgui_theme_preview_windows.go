package winui

import (
	"strconv"

	ui "todo-desktop/internal/imgui"
	"todo-desktop/internal/theme"
)

var previewTabs = [...]string{"settings.theme.preview.list", "settings.theme.preview.calendar", "settings.theme.preview.dialog"}

// The sample uses the same resolved palette as the real UI, but does not read
// tasks or install the draft on the live renderer. Tabs are the only controls.
func drawThemePreview(p theme.Palette, tab *int) {
	const height = 250
	width := min(ui.Available().X, 560)
	if width < 185 {
		return
	}
	ui.Text(tr("settings.theme.preview"), ui.TextRegular)
	at := ui.Cursor()
	*tab = drawImguiTabs(imguiBoardRect{at.X, at.Y, width, epControlHeight}, "preview-tab/", previewTabs[:], *tab)
	ui.Place(ui.Vec{X: at.X, Y: at.Y + epControlHeight + 9})
	at = ui.Cursor()
	frame := imguiBoardRect{at.X, at.Y, width, height}
	frame.box(p.Background, p.Border, 6)
	title := imguiBoardRect{frame.x + 1, frame.y + 1, width - 2, 31}
	title.box(p.TitleBar, ui.NoColor, 5)
	imguiBoardRect{title.x + 10, title.y, title.w - 86, title.h}.text(tr("app.name"), p.TitleInk, 14, 0)
	for i := range 3 {
		drawCaptionIcon(ui.Vec{X: title.x + title.w - 12 - float32(i)*23, Y: title.y + 15}, i, false, p.TitleInk)
	}
	title.bottomRule(p.Divider)
	body := imguiBoardRect{frame.x + 9, frame.y + 39, frame.w - 18, frame.h - 48}
	switch *tab {
	case 0:
		drawListThemeSample(body, p)
	case 1:
		drawCalendarThemeSample(body, p)
	case 2:
		drawDialogThemeSample(body, p)
	}
	ui.Space(height)
}

func drawListThemeSample(r imguiBoardRect, p theme.Palette) {
	sidebar := imguiBoardRect{r.x, r.y, 27, 28}
	sidebar.box(p.Panel, p.Border, 4)
	sidebar.text("+", p.AccentText, 16, .5)
	ui.Rule(imguiBoardPoint(r.x+34, r.y), imguiBoardPoint(r.x+34, r.y+r.h), p.Divider)
	r.x, r.w = r.x+42, r.w-42
	header := imguiBoardRect{r.x, r.y, r.w, 27}
	header.bottomRule(p.Divider)
	header.text(tr("board.tab.checklist"), p.AccentText, 14, 0)
	ui.Rule(imguiBoardPoint(header.x, header.y+header.h), imguiBoardPoint(header.x+min(r.w, ui.TextWidth(tr("board.tab.checklist"))+8), header.y+header.h), p.Accent)
	list := imguiBoardRect{r.x, r.y + 34, r.w, 144}
	list.box(p.Panel, p.Border, 4)
	imguiBoardRect{list.x + 8, list.y, list.w - 16, 28}.text(tr("settings.theme.preview.bucket"), p.Ink, 14, 0)
	labels := [...]string{"settings.theme.preview.plan", "settings.theme.preview.followup", "settings.theme.preview.review"}
	for i, label := range labels {
		row := imguiBoardRect{list.x + 2, list.y + 29 + float32(i)*36, list.w - 14, 36}
		fill, ink := p.Panel, p.Text
		switch i {
		case 0:
			fill = p.AccentSoft
		case 1:
			fill = p.Hover
		case 2:
			ink = p.Muted
		}
		row.box(fill, ui.NoColor, 0)
		row.bottomRule(p.Divider)
		if i == 0 {
			row.inset(1, 1).box(ui.NoColor, p.Focus, 3)
		}
		mark := imguiBoardRect{row.x + 6, row.y + 12, 11, 11}
		mark.box(fill, p.Border, 3)
		caption := imguiBoardRect{row.x + 23, row.y + 1, row.w - 27, 19}
		detail := imguiBoardRect{caption.x, row.y + 18, caption.w, 16}
		if i == 2 {
			mark.box(p.SuccessSoft, p.SuccessEdge, 3)
			ui.Rule(imguiBoardPoint(mark.x+2, mark.y+5), imguiBoardPoint(mark.x+5, mark.y+8), p.Success)
			ui.Rule(imguiBoardPoint(mark.x+5, mark.y+8), imguiBoardPoint(mark.x+9, mark.y+3), p.Success)
			ui.StruckTextAt(caption.start(), caption.end(), tr(label), ink, 14)
			detail.text(tr("status.done"), p.Success, 12, 0)
		} else {
			caption.text(tr(label), ink, 14, 0)
			if i == 0 {
				detail.text(tr("status.active"), p.AccentText, 12, 0)
			} else {
				detail.text(tr("settings.theme.preview.overdue"), p.Overdue, 12, 0)
			}
		}
	}
	imguiBoardRect{list.x + list.w - 8, list.y + 36, 5, 61}.box(p.Scrollbar, ui.NoColor, 3)
	imguiBoardRect{r.x, r.y + 178, r.w, 22}.text(tr("settings.theme.preview.footer"), p.Muted, 12, 0)
}

func drawCalendarThemeSample(r imguiBoardRect, p theme.Palette) {
	imguiBoardRect{r.x, r.y, r.w - 63, 28}.text(tr("calendar.monthHeading", 2026, tr("settings.theme.preview.month")), p.Ink, 14, 0)
	today := imguiBoardRect{r.x + r.w - 58, r.y + 1, 58, 26}
	today.box(p.Panel, p.Border, 4)
	today.text(tr("common.today"), p.Today, 12, .5)
	grid := imguiBoardRect{r.x, r.y + 35, r.w, 153}
	grid.box(p.Panel, p.Border, 4)
	w := grid.w / 4
	for i := range 8 {
		cell := imguiBoardRect{grid.x + float32(i%4)*w, grid.y + float32(i/4)*76, w, 76}
		fill, ink := p.Panel, p.Ink
		switch i {
		case 0:
			ink = p.Faint
		case 2:
			fill, ink = p.AccentSoft, p.Today
		case 3:
			fill = p.Hover
		}
		cell.inset(1, 1).box(fill, ui.NoColor, 0)
		cell.bottomRule(p.Divider)
		if i%4 != 0 {
			ui.Rule(cell.start(), imguiBoardPoint(cell.x, cell.y+cell.h), p.Divider)
		}
		if i == 2 {
			cell.inset(2, 2).box(ui.NoColor, p.Focus, 3)
		}
		date := [...]int{30, 1, 2, 3, 4, 5, 6, 7}[i]
		imguiBoardRect{cell.x + 6, cell.y + 3, cell.w - 10, 21}.text(strconv.Itoa(date), ink, 14, 0)
		if i == 1 || i == 5 {
			label, ink, bg, edge := tr("calendar.rest"), p.Holiday, p.HolidaySoft, p.HolidayEdge
			if i == 5 {
				label, ink, bg, edge = tr("calendar.work"), p.Workday, p.WorkdaySoft, p.WorkdayEdge
			}
			badge := imguiBoardRect{cell.x + 5, cell.y + 27, min(40, cell.w-10), 18}
			badge.box(bg, edge, 3)
			badge.text(label, ink, 12, .5)
		}
		if i == 2 || i == 3 {
			// Literal task colors are not recolored by the theme.
			rgb, text, edge := uint32(0x16805a), uint32(0xffffff), ui.NoColor
			if i == 3 {
				rgb, text = 0xfff5df, 0x221e1a
				if theme.Contrast(rgb, fill) < 1.6 {
					edge = p.Muted
				}
			}
			bar := imguiBoardRect{cell.x + 5, cell.y + 51, cell.w - 10, 17}
			bar.box(rgb, edge, 3)
			bar.inset(3, 0).text(tr("settings.theme.preview.plan"), text, 12, 0)
		}
	}
}

func drawDialogThemeSample(r imguiBoardRect, p theme.Palette) {
	modal := r.inset(9, 2)
	modal.box(p.Popup, p.Border, 5)
	imguiBoardRect{modal.x + 10, modal.y + 4, modal.w - 35, 25}.text(tr("task.editor.title.edit"), p.Ink, 14, 0)
	drawCaptionIcon(ui.Vec{X: modal.x + modal.w - 14, Y: modal.y + 16}, frameClose, false, p.Muted)
	field := imguiBoardRect{modal.x + 10, modal.y + 39, modal.w - 20, 27}
	field.box(p.Field, p.Focus, 4)
	field.inset(7, 0).text(tr("settings.theme.preview.plan"), p.FieldInk, 14, 0)
	popup := imguiBoardRect{field.x, field.y + 34, field.w, 57}
	popup.box(p.Popup, p.Border, 4)
	selected := imguiBoardRect{popup.x + 3, popup.y + 3, popup.w - 6, 24}
	selected.box(p.AccentSoft, ui.NoColor, 3)
	selected.inset(5, 0).text(tr("settings.theme.preview.bucket"), p.AccentText, 12, 0)
	imguiBoardRect{popup.x + 8, popup.y + 28, popup.w - 16, 24}.text(tr("status.pending"), p.Text, 12, 0)
	ui.Rule(imguiBoardPoint(field.x, modal.y+145), imguiBoardPoint(field.x+field.w, modal.y+145), p.Divider)
	w := min(96, (field.w-5)/2)
	save := imguiBoardRect{field.x + field.w - w, modal.y + 153, w, 30}
	remove := imguiBoardRect{field.x, save.y, w, save.h}
	save.box(p.AccentFill, p.Accent, 4)
	save.text(tr("common.save"), p.OnAccent, 14, .5)
	remove.box(p.DangerFill, p.DangerFill, 4)
	remove.text(tr("task.manage.delete"), p.OnDanger, 14, .5)
}
