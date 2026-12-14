# 任务日程官网

纯静态站点，无构建步骤：直接上传 `site/` 目录到任意静态托管即可（根路径使用，`index.html` 在目录顶层）。支持三种语言（简体、繁体、英文）与明暗两种站点配色。

## 目录

```text
site/
  index.html            单页官网；文案元素带 data-i18n 标记
  changelog.html        完整更新日志页，分页加载
  changelog-latest.json 首页用的最近三个版本（由 release.sh 生成）
  changelog/pages/      更新日志分页数据（由 release.sh 生成）
  release.sh            按 VERSION 同步版本号、下载地址与更新日志数据
  assets/
    css/style.css       含浅色与夜间两套 CSS 变量（html[data-theme="dark"]）
    js/i18n.js          三语文案字典与语言切换
    js/site.js          站点外观模式（跟随系统 / 浅色 / 深色）、视图切换、外观对比、滚动入场
    app-icon.png        应用图标（来源 winres/app-icon.png）
    favicon.png         32×32
    favicon-64.png      64×64
    og-image.png        1200×630 分享图
    screens/            界面截图，均为本机实际运行截取；d_*.jpg / d_*.png 是同画面的夜间主题版本
```

## 截图来源

截图在 Windows 上用 `-data-dir` 指向演示数据启动程序后截取，界面为 16 px 字号、微软雅黑、浅色主题；夜间图为同一数据切换夜间主题后的清单页。演示数据只放在临时目录，不进入仓库。

截图尺寸：

| 文件 | 尺寸 | 内容 |
| --- | --- | --- |
| `list.jpg` | 1349×869 | 任务清单（浅色） |
| `hero.jpg` | 1349×677 | 首屏截图，`list.jpg` 截去底部空行 |
| `calendar.jpg` | 1349×869 | 任务日历 |
| `schedule.jpg` | 1349×869 | 周期日程 |
| `series.jpg` | 1349×869 | 重复任务 |
| `settings.jpg` | 1100×1304 | 设置 · 外观与任务日历显示 |
| `detail.jpg` | 1100×1132 | 任务详情 |
| `editor.jpg` | 1100×1116 | 编辑任务 |
| `reminder.jpg` | 1100×1116 | 编辑任务中的提醒设置 |
| `d_hero.jpg` | 1349×677 | 首屏的夜间版本 |
| `d_list.jpg` / `d_calendar.jpg` / `d_schedule.jpg` / `d_series.jpg` | 1349×869 | 四种视图的夜间版本 |
| `d_detail.jpg` / `d_editor.jpg` / `d_reminder.jpg` / `d_settings.jpg` | 1100×1132 / 1116 / 1116 / 1304 | 对话框的夜间版本 |
| `d_detail_checklist.png` / `d_detail_holiday.png` | 1232×560 / 1188×240 | 细节放大的夜间版本 |
| `detail-checklist.png` | 1232×560 | 清单行放大细节 |
| `detail-holiday.png` | 1188×312 | 农历 / 节气 / 班休放大细节 |

## 同步新版本

发版前，在 [changelog.json](changelog.json) 顶部添加与 `VERSION` 对应的一条记录，依次填写「新增」「改进」「修复」。没有改动的类别保留空列表。非空类别的标题和条目须与该版本的 GitHub Release 正文一致。

```sh
sh site/release.sh          # 同步版本号、下载链接与更新日志数据
sh site/release.sh --check  # 只检查，不一致时以非零状态退出
```

脚本会从 `changelog.json` 生成并维护以下数据，提交时一并上传：

- `changelog-latest.json`：首页「更新日志」区块用的最近三个版本。
- `changelog/pages/page-N.json`：更新日志页的数据，每页 5 条；页面先取第 1 页，点「加载更早的版本」再取下一页。
- 每条记录都带 `download` 字段，指向该版本的 `TaskCalendar-ImGui-<版本>-windows-x64.zip`，页面上的「下载此版本」按钮直接使用它。

首页不再读取完整 `changelog.json`，保持首屏轻量；[changelog.html](changelog.html) 是独立的更新日志页，与首页共用外观模式和三语切换。`--check` 同时校验版本号、下载链接和这些数据文件，任一缺失或过期都会失败。新增历史版本时只改 `changelog.json` 再运行脚本，多余的分页文件会自动删除。

待 Release 发布后，确认官网链接指向该版本的 Windows x64 ZIP。

## 多语言

语言由 [i18n.js](assets/js/i18n.js) 内置字典驱动，以简体中文、繁體中文、英文三种为主。切换优先级：`?lang=` 参数 → localStorage（用户上次选择）→ 浏览器默认语言 → 默认简体。首次访问会按浏览器语言自动选择，用户手动选择后会被记住，不被后续刷新覆盖。用户选择写入 localStorage 并同步到 URL（`?lang=zh-TW` / `?lang=en`），可分享、可被搜索引擎按 `hreflang` 收录。新增语言时复制一份字典并补全键值即可；缺键自动回退到简体中文。带 `{1}` 占位的文案在 HTML 上用 `data-i18n-arg` 指向另一个键，例如更新日志页标题的 `changelog.pageTitle` 会代入 `brand`。

注意：界面截图全部是简体中文版应用的实拍，繁体和英文页面在截图下方显示一行「截图为简体中文界面」的说明（`note.screenshots` 键，简体下为空）。

## 站点明暗配色

站点为夜间时，页面上的界面截图也会换成夜间主题版本（`shot-light` / `shot-dark` 成对出现，由 CSS 按 `html[data-theme]` 切换）。「外观」预览默认跟随站点配色；手动点选浅色或夜间后，仅此处的预览会保留所选配色，刷新页面后恢复跟随。

- 外观模式：跟随系统 / 浅色 / 深色，由顶栏的三段图标按钮切换，默认跟随系统。`html[data-theme-mode]` 保存模式，`html[data-theme]` 保存最终解析出的明暗。
- 优先级：localStorage（`taskcalendar.site.theme`，值为 `system` / `light` / `dark`）→ 默认 `system`。选择在 `<head>` 内联脚本中完成，深色模式下不会闪白屏。
- 手动选择浅色或深色后不受系统影响；切回「跟随系统」时按 `prefers-color-scheme` 显示，并在系统切换时实时更新。按钮支持左右方向键、Home、End，提示文字随语言切换。
- 两套配色都满足 WCAG AA 对比度（正文 ≥ 7:1，辅助文字 ≥ 5:1）。

