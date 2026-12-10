# 任务日程官网

纯静态站点，无构建步骤：直接上传 `site/` 目录到任意静态托管即可（根路径使用，`index.html` 在目录顶层）。

## 目录

```text
site/
  index.html            单页官网
  release.sh            按 VERSION 同步页面上的版本号与下载地址
  assets/
    css/style.css
    js/site.js          视图切换、主题对比、滚动入场
    app-icon.png        应用图标（来源 winres/app-icon.png）
    favicon.png         32×32
    favicon-64.png      64×64
    og-image.png        1200×630 分享图
    screens/            界面截图，均为本机实际运行截取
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
| `night.jpg` | 1349×869 | 夜间主题清单 |
| `detail-checklist.png` | 1232×560 | 清单行放大细节 |
| `detail-holiday.png` | 1188×312 | 农历 / 节气 / 班休放大细节 |

## 发布新版本后

`index.html` 里的版本号和下载地址与 `VERSION` 保持一致。发版后运行：

```sh
sh site/release.sh          # 写入当前 VERSION
sh site/release.sh --check  # 只检查，不一致时以非零状态退出
```

脚本只改这两处，不碰其他内容。发布新版时先确认 GitHub Releases 里已有对应的 ZIP，再更新页面。
