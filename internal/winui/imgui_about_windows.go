package winui

import ui "todo-desktop/internal/imgui"

// Product links shown in the About dialog. The website is the project's
// official page; the repository is where source and release ZIPs are published.
const (
	projectWebsiteURL = "https://todo.52safe.top/"
	projectGitHubURL  = "https://github.com/kongxin123/todo-desktop"
)

func (v *imguiView) aboutEditor() {
	v.open(tr("about.title", tr("app.name")), ui.Vec{X: 606, Y: 462}, func() {
		if ui.Child("about-info", imguiTaskDialogBodySize(), 0) {
			version := v.a.version
			if version == "" {
				version = tr("about.development_version")
			}
			ui.Text(tr("about.version", version), ui.TextTitle)
			ui.Line()
			ui.Text(tr("about.links"), ui.TextTitle)
			v.drawAboutLink("about.website", "about.open_website", projectWebsiteURL)
			v.drawAboutLink("about.github", "about.open_github", projectGitHubURL)
			ui.Line()
			ui.Text(tr("about.storage"), ui.TextTitle)
			ui.Wrap(tr("about.local_data"), ui.TextRegular)
			ui.Space(4)
			ui.Text(tr("about.licenses"), ui.TextTitle)
			ui.Wrap(tr("about.components"), ui.TextRegular)
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close"), "")
	})
}

func (v *imguiView) drawAboutLink(labelKey, buttonKey, url string) {
	const rowHeight, gap = 46, 16
	p, width := ui.Cursor(), ui.Available().X
	buttonWidth := min(130, width/3)
	textWidth := width - buttonWidth - gap
	imguiBoardRect{p.X, p.Y + 2, textWidth, 20}.text(tr(labelKey), ui.Ink, epFontSize, 0)
	imguiBoardRect{p.X, p.Y + 22, textWidth, 18}.text(url, ui.MutedInk, epSmallFontSize, 0)
	ui.Place(ui.Vec{X: p.X + width - buttonWidth, Y: p.Y + (rowHeight-epControlHeight)/2})
	if ui.Button(tr(buttonKey)+"###"+buttonKey, buttonWidth, ui.Plain) {
		v.openAboutLink(url)
	}
	ui.Tip(tr("about.open_tip", url))
	ui.Place(ui.Vec{X: p.X, Y: p.Y + rowHeight})
}

// Keep the dialog open and show the URL again if the browser cannot open.
func (v *imguiView) openAboutLink(url string) {
	if !openURL(url) {
		v.warn(tr("about.open_failed", url))
	}
}
