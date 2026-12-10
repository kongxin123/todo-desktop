package winui

import ui "todo-desktop/internal/imgui"

// Product links shown in the About dialog. The website is the project's
// official page; the repository is where source and release ZIPs are published.
const (
	projectWebsiteURL = "https://todo.52safe.top/"
	projectGitHubURL  = "https://github.com/kongxin123/todo-desktop"
)

func (v *imguiView) aboutEditor() {
	v.open(tr("about.title", tr("app.name")), ui.Vec{X: 596, Y: 396}, func() {
		if ui.Child("about-info", imguiTaskDialogBodySize(), 0) {
			version := v.a.version
			if version == "" {
				version = tr("about.development_version")
			}
			ui.Text(tr("app.name"), ui.TextTitle)
			ui.Text(tr("about.version", version), ui.TextMuted)
			ui.Space(4)
			ui.Text(tr("about.website"), ui.TextRegular)
			ui.SameLine()
			if ui.Button(tr("about.open_website")+"###about-website", 0, ui.Link) {
				v.openAboutLink(projectWebsiteURL)
			}
			ui.SameLine()
			ui.Wrap(projectWebsiteURL, ui.TextRegular)
			ui.Tip(tr("about.open_tip", projectWebsiteURL))
			ui.Text(tr("about.github"), ui.TextRegular)
			ui.SameLine()
			if ui.Button(tr("about.open_github")+"###about-github", 0, ui.Link) {
				v.openAboutLink(projectGitHubURL)
			}
			ui.SameLine()
			ui.Wrap(projectGitHubURL, ui.TextRegular)
			ui.Tip(tr("about.open_tip", projectGitHubURL))
			ui.Line()
			ui.Wrap(tr("about.local_data"), ui.TextSmall)
			ui.Wrap(tr("about.components"), ui.TextSmall)
		}
		ui.EndChild()
		v.taskDialogFooter(tr("common.close")+"###about-close", "")
	})
}

// openAboutLink leaves the dialog open and explains a failure to start the
// browser, so the URL stays available to copy from the dialog.
func (v *imguiView) openAboutLink(url string) {
	if !openURL(url) {
		v.warn(tr("about.open_failed", url))
	}
}
