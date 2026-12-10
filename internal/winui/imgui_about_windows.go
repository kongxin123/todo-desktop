package winui

import (
	ui "todo-desktop/internal/imgui"
)

// Product links shown in the About dialog. The website is the project's
// official page; the repository is where source and release ZIPs are published.
const (
	projectWebsiteURL = "https://todo.52safe.top/"
	projectGitHubURL  = "https://github.com/kongxin123/todo-desktop"
)

func (v *imguiView) aboutEditor() {
	version := v.a.version
	if version == "" {
		version = "开发版本"
	}
	v.open("关于任务日程", ui.Vec{X: 560, Y: 396}, func() {
		ui.Text("任务日程", ui.TextTitle)
		ui.Text("版本 "+version, ui.TextMuted)
		ui.Space(4)
		ui.Text("官网", ui.TextRegular)
		ui.SameLine()
		if ui.Button("打开官网###about-website", 84, ui.Link) {
			v.openAboutLink(projectWebsiteURL)
		}
		ui.SameLine()
		ui.Text(projectWebsiteURL, ui.TextRegular)
		ui.Tip("用默认浏览器打开 " + projectWebsiteURL)
		ui.Text("GitHub", ui.TextRegular)
		ui.SameLine()
		if ui.Button("打开仓库###about-github", 84, ui.Link) {
			v.openAboutLink(projectGitHubURL)
		}
		ui.SameLine()
		ui.Text(projectGitHubURL, ui.TextRegular)
		ui.Tip("用默认浏览器打开 " + projectGitHubURL)
		ui.Line()
		ui.Wrap("本机待办清单、月历和周期日程。任务保存在这台电脑的 SQLite 文件中，不经过云端；钉钉推送和班休联网更新只有在设置中开启后才使用网络。", ui.TextSmall)
		ui.Wrap("界面使用 Dear ImGui，农历、节日和节气由 lunar-go 计算；班休在线数据来自 holiday-cn。以上组件按各自的许可分发。", ui.TextSmall)
		ui.Line()
		_ = v.taskDialogFooter("关闭", "")
	})
}

// openAboutLink leaves the dialog open and explains a failure to start the
// browser, so the URL stays available to copy from the dialog.
func (v *imguiView) openAboutLink(url string) {
	if !openURL(url) {
		v.warn("无法打开浏览器，请手动复制访问：\n" + url)
	}
}
