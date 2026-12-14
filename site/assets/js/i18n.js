// 任务日程官网 — 文案字典与语言切换
// 页面通过 data-i18n（文本）、data-i18n-alt / -aria-label / -content / -title
// 声明可翻译处；缺失时保留 HTML 里的中文原文。

(function () {
  'use strict';

  var translations = {
    'zh-CN': {
      'meta.title': '任务日程 · 一个安静的 Windows 待办与日历',
      'meta.description': '任务日程是一款 Windows 10/11 x64 待办应用：分类清单、月历、周期日程与重复任务，数据保存在本机 SQLite。农历、节日、班休、子任务和桌面提醒都内置其中。',
      'meta.ogTitle': '任务日程 · 一个安静的 Windows 待办与日历',
      'meta.ogDescription': '分类清单、月历、周期日程与重复任务；本地 SQLite 存储，原生渲染，离线可用。',
      'meta.ogImageAlt': '任务日程的主窗口截图',
      'meta.ogLocale': 'zh_CN',

      'ui.skip': '跳到正文',
      'ui.homeLabel': '任务日程首页',
      'ui.navLabel': '主导航',
      'ui.langLabel': '语言',
      'ui.themeModeLabel': '外观模式',
      'ui.lightboxOpen': '点击放大查看',
      'ui.lightboxPrev': '上一张',
      'ui.lightboxNext': '下一张',
      'ui.lightboxClose': '关闭（Esc）',
      'ui.lightboxCounter': '{1} / {2}',
      'ui.themeSystem': '跟随系统',
      'ui.themeLight': '浅色模式',
      'ui.themeDark': '深色模式',
      'brand': '任务日程',
      'nav.views': '界面',
      'nav.details': '细节',
      'nav.strengths': '优势',
      'nav.reminders': '提醒',
      'nav.appearance': '外观',
      'nav.changelog': '更新日志',
      'nav.download': '下载',

      'hero.eyebrow': 'Windows 10 / 11 · x64 · 离线可用',
      'hero.title': '把任务、日历与提醒',
      'hero.titleAccent': '收进一张安静的书桌。',
      'hero.lede': '任务日程是一款原生 Windows 待办应用。按分类并列清单，用月历看全局，用周期日程安排一周，用重复任务管好每一条长期习惯。数据只留在本机。',
      'hero.ctaDownload': '下载 Windows 版',
      'hero.ctaSource': '查看源代码',
      'hero.factsLabel': '要点',
      'hero.fact1': '本地 SQLite', 'hero.fact1Sub': '任务不经过云端',
      'hero.fact2': '双击即用', 'hero.fact2Sub': '免安装、无依赖',
      'hero.fact3': '四种视图', 'hero.fact3Sub': '清单 · 日历 · 日程 · 系列',
      'hero.fact4': '离线可用', 'hero.fact4Sub': '提醒与日历照常',
      'hero.alt': '任务日程的任务清单视图：工作、生活、学习与未分类四列并行，任务带颜色标记、截止日期和子任务进度。',
      'hero.altDark': '夜间主题下的任务清单视图：同一批任务，深色画布与更亮的强调色。',
      'hero.caption': '任务清单 · 每个分类一列，拖动任务即可换列',
      'note.screenshots': '',

      'views.eyebrow': '界面',
      'views.title': '一套数据，四种看法',
      'views.lede': '同一批任务，可以从清单、月历、周期日程或系列汇总进入。筛选条件在视图之间保持一致，切换时不会丢失上下文。',
      'views.tabsLabel': '界面视图',
      'views.tabList': '任务清单',
      'views.tabCalendar': '任务日历',
      'views.tabSchedule': '周期日程',
      'views.tabSeries': '重复任务',
      'views.listTitle': '分类并列，一眼看清',
      'views.listBody': '列宽随窗口自动计算，分类多时保留最小可见列数，其余横向滚动。拖动标题排序，拖动任务换分类。',
      'views.listAlt': '任务清单界面：四个分类列并排，显示任务颜色、截止日期与完成进度。',
      'views.calendarTitle': '月历里直接读任务',
      'views.calendarBody': '彩条沿用任务颜色，同一天多项依次排列；放不下时收成「+N」。每个日期下方还有农历、节日与班休标记。',
      'views.calendarAlt': '任务日历界面：月历格内用彩色横条显示当天任务，右侧列出当天完整清单。',
      'views.scheduleTitle': '把一周摊开来看',
      'views.scheduleBody': '1–31 天自由设定，只收录入了时间或固定提醒时间的周期任务，每天按时间排序，可随时翻页。',
      'views.scheduleAlt': '周期日程界面：连续七天分列显示带时间的重复任务，按时间排序。',
      'views.seriesTitle': '每条习惯，一行说清',
      'views.seriesBody': '重复规则、下次日期、已完成次数一目了然。已结束的系列仍保留，随时可以编辑或重新安排。',
      'views.seriesAlt': '重复任务界面：每个重复系列一行，列出重复规则、下次日期、完成情况与状态。',

      'details.eyebrow': '细节',
      'details.title': '该安静的地方安静，<br>该说清楚的地方说清楚',
      'details.lede': '颜色、截止、进度、农历和提醒都长在任务本身上，不需要额外记在别处。',

      'detail1.title': '清单行里藏着全部上下文',
      'detail1.body': '每行左侧的圆点是任务颜色，也是状态：空圈待办、实心进行中、对勾完成、横线取消。右侧直接显示截止日期、子任务进度和周期日期，逾期会转成红色。',
      'detail1.tick1': '已完成任务灰显并加删除线，不抢注意力',
      'detail1.tick2': '子任务进度<code>2/3</code>随手可见',
      'detail1.tick3': '右键编辑、双击完成，动作可自定义',
      'detail1.alt': '清单放大细节：工作与生活两列，任务左侧为彩色状态圆点，右侧标出截止日期、0/3 子任务进度与删除线已完成样式。',

      'detail2.title': '农历、节气与班休，写在格子里',
      'detail2.body': '每个日期下方显示农历，节日或节气会取而代之。班休标记按公布的节假日与调休安排显示「休」「班」，普通周末不额外标注。',
      'detail2.tick1': '内置 2001–2027 年班休数据，离线也能看',
      'detail2.tick2': '可在设置里按年份联网更新，或导入离线 JSON',
      'detail2.tick3': '农历、节日、班休三项可分别开关',
      'detail2.alt': '月历格放大细节：元旦字样旁标有「休」标记，格内是彩色任务横条。',

      'detail3.title': '任务详情，只读也完整',
      'detail3.body': '状态、时间、分类、颜色、重复规则、截止、提醒方式、子任务勾选与备注集中在一页。点击遮罩即可关闭，不会误触后面的操作。',
      'detail3.tick1': '子任务可当场勾选，周期任务按发生日期分别记录',
      'detail3.tick2': '逾期任务标注「已逾期」',
      'detail3.tick3': '名称与备注可选中复制',
      'detail3.alt': '任务详情弹窗：任务名称、状态、时间、分类、颜色、截止时间、提醒与子任务列表、备注。',

      'detail4.title': '一次编辑，安排整个系列',
      'detail4.body': '按天、周、月或年重复；按周可多选星期。生效期限支持「无限期」或起止日期，结束日包含在范围内。短月自动取月末，不会跳月。',
      'detail4.tick1': '任意一次都可单独设置状态，不影响整个系列',
      'detail4.tick2': '切换重复规则时，仍存在的日期保留原有状态',
      'detail4.tick3': '子任务共用名称，每次勾选独立保存',
      'detail4.alt': '编辑任务窗口：任务名称、分类、颜色、起始日期、任务时间、截止日期与时间、提醒开关、重复规则、子任务和备注。',

      'strengths.eyebrow': '优势',
      'strengths.title': '把省心做进底层',
      'strengths.lede': '没有账号、没有同步队列，也没有需要联网才能开始的启动页。',
      'card1.title': '数据留在本机',
      'card1.body': '任务保存在程序旁的 SQLite 文件，备份只需要复制 <code>data</code> 目录。钉钉推送和班休更新只有主动开启时才联网。',
      'card2.title': '原生绘制，不套浏览器',
      'card2.body': '界面由 Dear ImGui 与 Direct3D 11 直接绘制，没有 WebView、HTML 或前端运行时，冷启动迅速，缩放跟随系统 DPI。',
      'card3.title': '提醒不依赖窗口',
      'card3.body': '关闭到托盘后仍会提醒，到点同时发出置顶弹窗与 Windows 通知。截止当天还有一次强制提醒，确认后才消失。',
      'card4.title': '分类、状态、颜色各就其位',
      'card4.body': '分类可排序、可筛选；颜色分预设与自定义，改色会同步到引用它的任务，删除颜色只回退为灰色。',
      'card5.title': '浅色与夜间，字号随心',
      'card5.body': '12–18 px 基础字号，五种字体可选，控件与文字一起缩放。夜间主题覆盖主窗口、对话框和提醒窗口。',
      'card6.title': '单实例与开机自启',
      'card6.body': '同一登录会话只运行一个实例，重复双击会唤回已有窗口。登录自启时静默进入托盘，不打断开机。',

      'reminders.eyebrow': '提醒',
      'reminders.title': '到点就出现，<br>不需要你守着',
      'reminders.lede': '固定时间、按任务时间提前，或按截止时间倒推——三种方式覆盖了大多数实际场景。',
      'reminders.tick1': '提前 0–10080 分钟，按截止时间最多提前一周',
      'reminders.tick2': '桌面弹窗、Windows 通知与钉钉群推送可组合',
      'reminders.tick3': '退出、关机或休眠期间不提醒，重新运行后补发未完成的一次性提醒',
      'reminders.note': '钉钉推送为可选功能，Webhook 与加签密钥以明文保存在本机数据文件中。',
      'reminders.alt': '编辑任务窗口中的提醒设置：按截止时间提前 60 分钟、通知方式为桌面弹窗并响铃，并提供提前 1 天、3 天、1 周的快捷按钮。',

      'appearance.eyebrow': '外观',
      'appearance.title': '白天与夜里，都是同一种克制',
      'appearance.copy': '主窗口使用 Element Plus 的 Theme Chalk 配色逻辑，圆角、细描边和克制的强调色。夜间主题把画布压暗，同时保持文字对比度。',
      'appearance.previewLabel': '切换应用外观预览',
      'appearance.previewLight': '浅色',
      'appearance.previewDark': '夜间',
      'appearance.captionLight': '浅色主题 · Theme Chalk 默认配色',
      'appearance.captionDark': '夜间主题 · 低亮度画布与更亮的强调色',
      'appearance.siteThemeHint': '预览默认跟随站点配色；顶栏的外观按钮可选「跟随系统」「浅色」或「深色」，手动选择后会记住。',
      'appearance.lightAlt': '浅色主题下的任务清单。',
      'appearance.darkAlt': '夜间黑色主题下的任务清单。',
      'appearance.settingsAlt': '设置窗口：外观可选夜间主题、字号与字体；任务日历显示可开关农历、节日节气与班休标记，并设置班休更新年份。',
      'appearance.settingsCaption': '设置 → 外观与任务日历显示：改动保存后立即生效，重启后保留。',
      'appearance.notesTitle': '把调节权交给你',
      'appearance.notesBody': '字号 12–18 px，紧随 Windows 显示缩放；字体可选微软雅黑、加粗雅黑、等线或宋体，未安装的字体不会出现在列表里。',
      'appearance.tick1': '浅色 / 夜间主题覆盖主窗口、对话框与提醒窗口',
      'appearance.tick2': '农历、节日与节气、班休标记各自独立开关',
      'appearance.tick3': '设置按页保存，改动立即作用到当前窗口',

      'download.eyebrow': '下载',
      'download.body': 'Windows 10 / 11 x64 可直接运行，无需安装 Go、Zig 或额外的渲染 DLL。解压后双击即可，首次运行会自动创建本地数据库。',
      'download.cta': '下载 ZIP',
      'download.size': '约 9 MB',
      'download.all': '全部版本',
      'download.note': '压缩包内只包含 <code>TaskCalendar-ImGui.exe</code> 与 Dear ImGui 许可，不含任何本地数据。',
      'download.metaSystem': '系统',
      'download.metaSystemValue': 'Windows 10 / 11，x64',
      'download.metaStorage': '存储',
      'download.metaStorageValue': '程序同级 <code>data</code> 目录',
      'download.metaNetwork': '联网',
      'download.metaNetworkValue': '可选（钉钉、班休更新）',
      'download.metaSource': '来源',
      'download.metaSourceValue': 'GitHub Releases 自动构建',
      'download.verify': '每个版本都由 GitHub Actions 从对应提交重新测试、编译并打包。',

      'changelog.eyebrow': '更新日志',
      'changelog.title': '每个版本，改了什么',
      'changelog.lede': '按版本记录新增、改进与修复。每个版本都由 GitHub Actions 从对应提交重新测试、编译并打包。',
      'changelog.added': '新增',
      'changelog.improved': '改进',
      'changelog.fixed': '修复',
      'changelog.empty': '暂无更新记录。',
      'changelog.downloadVersion': '下载此版本',
      'changelog.downloadVersionTitle': '下载该版本的 Windows x64 ZIP',
      'changelog.more': '查看全部更新日志',
      'changelog.moreHint': '首页只显示最近三个版本，完整记录在更新日志页。',
      'changelog.loadMore': '加载更早的版本',
      'changelog.progress': '已显示 {1} / {2} 页',
      'changelog.back': '返回首页',
      'changelog.pageTitle': '更新日志 · {1}',
      'changelog.pageLede': '按版本记录新增、改进与修复，每个版本都可直接下载对应的 Windows x64 ZIP。',
      'changelog.pageEmpty': '暂无更新记录。',
      'footer.tagline': '一个把任务留在本机的 Windows 待办应用。',
      'footer.linksLabel': '页脚链接',
      'footer.source': '源代码',
      'footer.releases': '发布记录',
      'footer.docs': '使用说明',
      'footer.note': '界面参照 Element Plus · 由 Dear ImGui 与 Direct3D 11 绘制'
    },

    'zh-TW': {
      'meta.title': '任務日程 · 一個安靜的 Windows 待辦與行事曆',
      'meta.description': '任務日程是一款 Windows 10/11 x64 待辦應用程式：分類清單、月曆、週期行程與重複任務，資料保存在本機 SQLite。農曆、節日、班休、子任務與桌面提醒都內建其中。',
      'meta.ogTitle': '任務日程 · 一個安靜的 Windows 待辦與行事曆',
      'meta.ogDescription': '分類清單、月曆、週期行程與重複任務；本機 SQLite 儲存，原生繪製，離線可用。',
      'meta.ogImageAlt': '任務日程的主視窗截圖',
      'meta.ogLocale': 'zh_TW',

      'ui.skip': '跳到內容',
      'ui.homeLabel': '任務日程首頁',
      'ui.navLabel': '主導覽',
      'ui.langLabel': '語言',
      'ui.themeModeLabel': '外觀模式',
      'ui.lightboxOpen': '點擊放大查看',
      'ui.lightboxPrev': '上一張',
      'ui.lightboxNext': '下一張',
      'ui.lightboxClose': '關閉（Esc）',
      'ui.lightboxCounter': '{1} / {2}',
      'ui.themeSystem': '跟隨系統',
      'ui.themeLight': '淺色模式',
      'ui.themeDark': '深色模式',
      'brand': '任務日程',
      'nav.views': '介面',
      'nav.details': '細節',
      'nav.strengths': '優勢',
      'nav.reminders': '提醒',
      'nav.appearance': '外觀',
      'nav.changelog': '更新記錄',
      'nav.download': '下載',

      'hero.eyebrow': 'Windows 10 / 11 · x64 · 離線可用',
      'hero.title': '把任務、行事曆與提醒',
      'hero.titleAccent': '收進一張安靜的書桌。',
      'hero.lede': '任務日程是一款原生 Windows 待辦應用程式。按分類並列清單，用月曆看全局，用週期行程安排一週，用重複任務管好每一條長期習慣。資料只留在本機。',
      'hero.ctaDownload': '下載 Windows 版',
      'hero.ctaSource': '查看原始碼',
      'hero.factsLabel': '重點',
      'hero.fact1': '本機 SQLite', 'hero.fact1Sub': '任務不經過雲端',
      'hero.fact2': '雙擊即用', 'hero.fact2Sub': '免安裝、無相依',
      'hero.fact3': '四種檢視', 'hero.fact3Sub': '清單 · 月曆 · 行程 · 系列',
      'hero.fact4': '離線可用', 'hero.fact4Sub': '提醒與行事曆照常',
      'hero.alt': '任務日程的任務清單檢視：工作、生活、學習與未分類四欄並列，任務帶顏色標記、截止日期與子任務進度。',
      'hero.altDark': '夜間主題下的任務清單檢視：同一批任務，深色畫布與更亮的強調色。',
      'hero.caption': '任務清單 · 每個分類一欄，拖曳任務即可換欄',
      'note.screenshots': '介面截圖為簡體中文版。',

      'views.eyebrow': '介面',
      'views.title': '一套資料，四種看法',
      'views.lede': '同一批任務，可以從清單、月曆、週期行程或系列彙總進入。篩選條件在檢視之間保持一致，切換時不會遺失脈絡。',
      'views.tabsLabel': '介面檢視',
      'views.tabList': '任務清單',
      'views.tabCalendar': '任務月曆',
      'views.tabSchedule': '週期行程',
      'views.tabSeries': '重複任務',
      'views.listTitle': '分類並列，一眼看清',
      'views.listBody': '欄寬隨視窗自動計算，分類多時保留最小可見欄數，其餘橫向捲動。拖曳標題排序，拖曳任務換分類。',
      'views.listAlt': '任務清單介面：四個分類欄並排，顯示任務顏色、截止日期與完成進度。',
      'views.calendarTitle': '在月曆裡直接讀任務',
      'views.calendarBody': '彩色橫條沿用任務顏色，同一天多項依序排列；放不下時收成「+N」。每個日期下方還有農曆、節日與班休標記。',
      'views.calendarAlt': '任務月曆介面：月曆格內用彩色橫條顯示當天任務，右側列出當天完整清單。',
      'views.scheduleTitle': '把一週攤開來看',
      'views.scheduleBody': '1–31 天自由設定，只收錄有時間或固定提醒時間的週期任務，每天依時間排序，可隨時翻頁。',
      'views.scheduleAlt': '週期行程介面：連續七天分欄顯示帶時間的重複任務，依時間排序。',
      'views.seriesTitle': '每條習慣，一行說清',
      'views.seriesBody': '重複規則、下次日期、已完成次數一目了然。已結束的系列仍保留，隨時可以編輯或重新安排。',
      'views.seriesAlt': '重複任務介面：每個重複系列一列，列出重複規則、下次日期、完成情況與狀態。',

      'details.eyebrow': '細節',
      'details.title': '該安靜的地方安靜，<br>該說清楚的地方說清楚',
      'details.lede': '顏色、截止、進度、農曆與提醒都長在任務本身，不需要額外記在別處。',

      'detail1.title': '清單列裡藏著全部脈絡',
      'detail1.body': '每列左側的圓點是任務顏色，也是狀態：空心待辦、實心進行中、打勾完成、橫線取消。右側直接顯示截止日期、子任務進度與週期日期，逾期會轉成紅色。',
      'detail1.tick1': '已完成任務變灰並加刪除線，不搶注意力',
      'detail1.tick2': '子任務進度<code>2/3</code>隨手可見',
      'detail1.tick3': '右鍵編輯、雙擊完成，動作可自訂',
      'detail1.alt': '清單放大細節：工作與生活兩欄，任務左側為彩色狀態圓點，右側標出截止日期、0/3 子任務進度與刪除線完成樣式。',

      'detail2.title': '農曆、節氣與班休，寫在格子裡',
      'detail2.body': '每個日期下方顯示農曆，節日或節氣會取而代之。班休標記依公布的節假日與調整上班安排顯示「休」「班」，一般週末不額外標註。',
      'detail2.tick1': '內建 2001–2027 年班休資料，離線也能看',
      'detail2.tick2': '可在設定裡依年份連線更新，或匯入離線 JSON',
      'detail2.tick3': '農曆、節日、班休三項可分開開關',
      'detail2.alt': '月曆格放大細節：元旦字樣旁標有「休」標記，格內是彩色任務橫條。',

      'detail3.title': '任務詳情，唯讀也完整',
      'detail3.body': '狀態、時間、分類、顏色、重複規則、截止、提醒方式、子任務勾選與備註集中在同一頁。點擊遮罩即可關閉，不會誤觸後方操作。',
      'detail3.tick1': '子任務可當場勾選，週期任務依發生日期分別記錄',
      'detail3.tick2': '逾期任務標註「已逾期」',
      'detail3.tick3': '名稱與備註可選取複製',
      'detail3.alt': '任務詳情視窗：任務名稱、狀態、時間、分類、顏色、截止時間、提醒與子任務清單、備註。',

      'detail4.title': '一次編輯，安排整個系列',
      'detail4.body': '依天、週、月或年重複；依週可多選星期。生效期限支援「無限期」或起訖日期，結束日包含在範圍內。短月自動取月底，不會跳月。',
      'detail4.tick1': '任一次都可單獨設定狀態，不影響整個系列',
      'detail4.tick2': '切換重複規則時，仍存在的日期保留原有狀態',
      'detail4.tick3': '子任務共用名稱，每次勾選獨立儲存',
      'detail4.alt': '編輯任務視窗：任務名稱、分類、顏色、起始日期、任務時間、截止日期與時間、提醒開關、重複規則、子任務與備註。',

      'strengths.eyebrow': '優勢',
      'strengths.title': '把省心做進底層',
      'strengths.lede': '沒有帳號、沒有同步佇列，也沒有需要連線才能開始的啟動頁。',
      'card1.title': '資料留在本機',
      'card1.body': '任務保存在程式旁的 SQLite 檔案，備份只需要複製 <code>data</code> 目錄。釘釘推送與班休更新只有在主動開啟時才連線。',
      'card2.title': '原生繪製，不套瀏覽器',
      'card2.body': '介面由 Dear ImGui 與 Direct3D 11 直接繪製，沒有 WebView、HTML 或前端執行環境，冷啟動迅速，縮放跟隨系統 DPI。',
      'card3.title': '提醒不依賴視窗',
      'card3.body': '關閉到系統匣後仍會提醒，到點同時發出置頂彈窗與 Windows 通知。截止當天還有一次強制提醒，確認後才消失。',
      'card4.title': '分類、狀態、顏色各就各位',
      'card4.body': '分類可排序、可篩選；顏色分預設與自訂，改色會同步到引用它的任務，刪除顏色只會退回灰色。',
      'card5.title': '淺色與夜間，字級隨心',
      'card5.body': '12–18 px 基礎字級，五種字型可選，控制項與文字一起縮放。夜間主題涵蓋主視窗、對話框與提醒視窗。',
      'card6.title': '單一實例與開機自啟',
      'card6.body': '同一登入工作階段只執行一個實例，重複雙擊會喚回既有視窗。登入自啟時靜默進入系統匣，不打斷開機。',

      'reminders.eyebrow': '提醒',
      'reminders.title': '到點就出現，<br>不需要你守著',
      'reminders.lede': '固定時間、依任務時間提前，或依截止時間倒推——三種方式涵蓋了大多數實際情境。',
      'reminders.tick1': '提前 0–10080 分鐘，依截止時間最多提前一週',
      'reminders.tick2': '桌面彈窗、Windows 通知與釘釘群推送可組合',
      'reminders.tick3': '結束、關機或休眠期間不提醒，重新執行後補發未完成的一次性提醒',
      'reminders.note': '釘釘推送為選用功能，Webhook 與加簽密鑰以明文保存在本機資料檔中。',
      'reminders.alt': '編輯任務視窗中的提醒設定：依截止時間提前 60 分鐘、通知方式為桌面彈窗並響鈴，並提供提前 1 天、3 天、1 週的快速按鈕。',

      'appearance.eyebrow': '外觀',
      'appearance.title': '白天與夜裡，都是同一種克制',
      'appearance.copy': '主視窗使用 Element Plus 的 Theme Chalk 配色邏輯，圓角、細描邊與克制的強調色。夜間主題把畫布壓暗，同時維持文字對比度。',
      'appearance.previewLabel': '切換應用程式外觀預覽',
      'appearance.previewLight': '淺色',
      'appearance.previewDark': '夜間',
      'appearance.captionLight': '淺色主題 · Theme Chalk 預設配色',
      'appearance.captionDark': '夜間主題 · 低亮度畫布與更亮的強調色',
      'appearance.siteThemeHint': '預覽預設跟隨網站配色；頂欄的外觀按鈕可選「跟隨系統」「淺色」或「深色」，手動選擇後會記住。',
      'appearance.lightAlt': '淺色主題下的任務清單。',
      'appearance.darkAlt': '夜間黑色主題下的任務清單。',
      'appearance.settingsAlt': '設定視窗：外觀可選夜間主題、字級與字型；任務月曆顯示可開關農曆、節氣與班休標記，並設定班休更新年份。',
      'appearance.settingsCaption': '設定 → 外觀與任務月曆顯示：變更儲存後立即生效，重新啟動後保留。',
      'appearance.notesTitle': '把調節權交給你',
      'appearance.notesBody': '字級 12–18 px，跟隨 Windows 顯示縮放；字型可選微軟雅黑、加粗雅黑、等線或宋體，未安裝的字型不會出現在清單裡。',
      'appearance.tick1': '淺色 / 夜間主題涵蓋主視窗、對話框與提醒視窗',
      'appearance.tick2': '農曆、節日與節氣、班休標記各自獨立開關',
      'appearance.tick3': '設定按頁儲存，變更立即作用到目前視窗',

      'download.eyebrow': '下載',
      'download.body': 'Windows 10 / 11 x64 可直接執行，無需安裝 Go、Zig 或額外的繪製 DLL。解壓後雙擊即可，首次執行會自動建立本機資料庫。',
      'download.cta': '下載 ZIP',
      'download.size': '約 9 MB',
      'download.all': '所有版本',
      'download.note': '壓縮檔內只包含 <code>TaskCalendar-ImGui.exe</code> 與 Dear ImGui 授權，不含任何本機資料。',
      'download.metaSystem': '系統',
      'download.metaSystemValue': 'Windows 10 / 11，x64',
      'download.metaStorage': '儲存',
      'download.metaStorageValue': '程式同層 <code>data</code> 目錄',
      'download.metaNetwork': '連線',
      'download.metaNetworkValue': '選用（釘釘、班休更新）',
      'download.metaSource': '來源',
      'download.metaSourceValue': 'GitHub Releases 自動建置',
      'download.verify': '每個版本都由 GitHub Actions 從對應提交重新測試、編譯並打包。',

      'changelog.eyebrow': '更新記錄',
      'changelog.title': '每個版本，改了什麼',
      'changelog.lede': '依版本記錄新增、改進與修正。每個版本都由 GitHub Actions 從對應提交重新測試、編譯並打包。',
      'changelog.added': '新增',
      'changelog.improved': '改進',
      'changelog.fixed': '修正',
      'changelog.empty': '暫無更新記錄。',
      'changelog.downloadVersion': '下載此版本',
      'changelog.downloadVersionTitle': '下載該版本的 Windows x64 ZIP',
      'changelog.more': '查看全部更新記錄',
      'changelog.moreHint': '首頁只顯示最近三個版本，完整記錄在更新記錄頁。',
      'changelog.loadMore': '載入更早的版本',
      'changelog.progress': '已顯示 {1} / {2} 頁',
      'changelog.back': '返回首頁',
      'changelog.pageTitle': '更新記錄 · {1}',
      'changelog.pageLede': '依版本記錄新增、改進與修正，每個版本都可直接下載對應的 Windows x64 ZIP。',
      'changelog.pageEmpty': '暫無更新記錄。',
      'footer.tagline': '一個把任務留在本機的 Windows 待辦應用程式。',
      'footer.linksLabel': '頁尾連結',
      'footer.source': '原始碼',
      'footer.releases': '發行記錄',
      'footer.docs': '使用說明',
      'footer.note': '介面參照 Element Plus · 由 Dear ImGui 與 Direct3D 11 繪製'
    },

    'en': {
      'meta.title': 'Task Calendar · A quiet to-do list and calendar for Windows',
      'meta.description': 'Task Calendar is a to-do app for Windows 10/11 x64: category lists, a month calendar, a weekly schedule and repeating tasks, stored in a local SQLite file. Lunar dates, holidays and workday marks, subtasks and desktop reminders are built in.',
      'meta.ogTitle': 'Task Calendar · A quiet to-do list and calendar for Windows',
      'meta.ogDescription': 'Category lists, month calendar, weekly schedule and repeating tasks. Local SQLite storage, native rendering, works offline.',
      'meta.ogImageAlt': 'A screenshot of the Task Calendar main window',
      'meta.ogLocale': 'en_US',

      'ui.skip': 'Skip to content',
      'ui.homeLabel': 'Task Calendar home',
      'ui.navLabel': 'Main navigation',
      'ui.langLabel': 'Language',
      'ui.themeModeLabel': 'Appearance mode',
      'ui.lightboxOpen': 'Click to enlarge',
      'ui.lightboxPrev': 'Previous',
      'ui.lightboxNext': 'Next',
      'ui.lightboxClose': 'Close (Esc)',
      'ui.lightboxCounter': '{1} / {2}',
      'ui.themeSystem': 'Use system setting',
      'ui.themeLight': 'Light mode',
      'ui.themeDark': 'Dark mode',
      'brand': 'Task Calendar',
      'nav.views': 'Screens',
      'nav.details': 'Details',
      'nav.strengths': 'Why it works',
      'nav.reminders': 'Reminders',
      'nav.appearance': 'Appearance',
      'nav.changelog': 'Changelog',
      'nav.download': 'Download',

      'hero.eyebrow': 'Windows 10 / 11 · x64 · works offline',
      'hero.title': 'Tasks, calendar and reminders,',
      'hero.titleAccent': 'on one quiet desk.',
      'hero.lede': 'Task Calendar is a native Windows to-do app. Keep one checklist column per category, read the month at a glance, plan the week in a schedule view, and keep long-running habits in repeating tasks. Everything stays on this computer.',
      'hero.ctaDownload': 'Download for Windows',
      'hero.ctaSource': 'View source',
      'hero.factsLabel': 'Highlights',
      'hero.fact1': 'Local SQLite', 'hero.fact1Sub': 'Nothing goes to a cloud',
      'hero.fact2': 'Runs on double-click', 'hero.fact2Sub': 'No installer, no runtime',
      'hero.fact3': 'Four views', 'hero.fact3Sub': 'List · Calendar · Schedule · Series',
      'hero.fact4': 'Works offline', 'hero.fact4Sub': 'Reminders and calendar keep working',
      'hero.alt': 'The Task Calendar checklist view: Work, Life, Study and Uncategorized columns side by side, with color marks, deadlines and subtask progress.',
      'hero.altDark': 'The same checklist in the dark theme, with a darker canvas and a brighter accent.',
      'hero.caption': 'Checklist · one column per category; drag a task to move it',
      'note.screenshots': 'Screenshots show the Simplified Chinese interface.',

      'views.eyebrow': 'Screens',
      'views.title': 'One dataset, four ways to read it',
      'views.lede': 'The same tasks open as a checklist, a month calendar, a weekly schedule or a series overview. Filters carry across views, so switching never loses your place.',
      'views.tabsLabel': 'Interface views',
      'views.tabList': 'Checklist',
      'views.tabCalendar': 'Calendar',
      'views.tabSchedule': 'Schedule',
      'views.tabSeries': 'Repeating tasks',
      'views.listTitle': 'Columns side by side',
      'views.listBody': 'Column widths follow the window; when categories no longer fit, the app keeps a readable minimum visible and scrolls the rest. Reorder columns by dragging their titles, move tasks by dragging them between columns.',
      'views.listAlt': 'Checklist view: four category columns showing task colors, deadlines and completion progress.',
      'views.calendarTitle': 'Read tasks right in the month',
      'views.calendarBody': 'Colored bars follow each task\'s color and stack in order for the day; overflow collapses to "+N". Each date also carries its lunar date, festival and workday marks.',
      'views.calendarAlt': 'Calendar view: colored bars in each day cell, with the full list for the selected day on the right.',
      'views.scheduleTitle': 'Lay out the week',
      'views.scheduleBody': 'Show 1–31 days. Only repeating tasks with a time or a fixed reminder time appear, sorted by time, with paging whenever you need it.',
      'views.scheduleAlt': 'Schedule view: seven consecutive days as columns, holding timed repeating tasks in time order.',
      'views.seriesTitle': 'One line per habit',
      'views.seriesBody': 'Rule, next date and completed count at a glance. Finished series stay listed and can be edited or rescheduled at any time.',
      'views.seriesAlt': 'Repeating tasks view: one row per series with its rule, next date, completion and status.',

      'details.eyebrow': 'Details',
      'details.title': 'Quiet where it can be,<br>explicit where it matters',
      'details.lede': 'Color, deadline, progress, lunar dates and reminders live on the task itself, not in a separate note somewhere else.',

      'detail1.title': 'Every row carries its context',
      'detail1.body': 'The dot on the left is the task color and its state: an open ring means to-do, a filled dot means in progress, a check means done, a dash means cancelled. Deadlines, subtask progress and recurring dates sit on the right, and overdue deadlines turn red.',
      'detail1.tick1': 'Completed tasks are greyed out and struck through',
      'detail1.tick2': 'Subtask progress such as <code>2/3</code> stays visible',
      'detail1.tick3': 'Right-click to edit, double-click to finish; both are configurable',
      'detail1.alt': 'Checklist close-up: Work and Life columns with colored state dots, deadlines, 0/3 subtask progress and a struck-through completed row.',

      'detail2.title': 'Lunar dates, solar terms and workdays, in the cell',
      'detail2.body': 'Each date shows its lunar day; festivals and solar terms take its place when they fall that day. Workday marks follow the published holiday and make-up workday schedule, showing 休 (rest) or 班 (work), with ordinary weekends left unmarked.',
      'detail2.tick1': 'Workday data for 2001–2027 is built in and works offline',
      'detail2.tick2': 'Refresh by year in Settings, or import an offline JSON file',
      'detail2.tick3': 'Lunar dates, festivals and workday marks toggle separately',
      'detail2.alt': 'Calendar cell close-up: a 休 (rest) mark beside the New Year label, with colored task bars in the cell.',

      'detail3.title': 'Read-only, still complete',
      'detail3.body': 'Status, time, category, color, repeat rule, deadline, delivery method, subtask checks and notes gather on one page. Clicking the backdrop closes it without touching anything behind.',
      'detail3.tick1': 'Tick subtasks on the spot; repeating tasks record each date separately',
      'detail3.tick2': 'Overdue tasks are labelled "overdue"',
      'detail3.tick3': 'Title and notes can be selected and copied',
      'detail3.alt': 'Task details dialog: title, status, time, category, color, deadline, reminder and subtask list, and notes.',

      'detail4.title': 'One edit arranges the whole series',
      'detail4.body': 'Repeat every N days, weeks, months or years, and pick several weekdays for weekly rules. Validity runs indefinitely or between two inclusive dates. Short months use their last day without shifting the anchor.',
      'detail4.tick1': 'Any single occurrence can take its own status',
      'detail4.tick2': 'Dates that still match keep their status when the rule changes',
      'detail4.tick3': 'Subtasks share names; each date keeps its own checks',
      'detail4.alt': 'Task editor: title, category, color, start date, task time, deadline and time, reminder switch, repeat rule, subtasks and notes.',

      'strengths.eyebrow': 'Why it works',
      'strengths.title': 'The calm parts are built in',
      'strengths.lede': 'No account, no sync queue, and no start screen that needs a network connection.',
      'card1.title': 'Data stays on your machine',
      'card1.body': 'Tasks live in a SQLite file next to the program; backing up means copying the <code>data</code> folder. DingTalk push and holiday updates only reach the network when you turn them on.',
      'card2.title': 'Native drawing, no browser',
      'card2.body': 'The interface is drawn directly with Dear ImGui and Direct3D 11 — no WebView, HTML or front-end runtime. It starts quickly and follows the system DPI scale.',
      'card3.title': 'Reminders survive the window',
      'card3.body': 'Reminders still fire when the app is hidden in the tray, posting both a pinned popup and a Windows notification. A deadline-day alert appears once and waits for acknowledgement.',
      'card4.title': 'Categories, status and colors in place',
      'card4.body': 'Categories reorder and filter; colors come in presets or custom entries. Recoloring updates every task that uses it, and deleting a color only falls back to grey.',
      'card5.title': 'Light, dark and your own text size',
      'card5.body': 'Base size 12–18 px with five font choices, scaling controls and text together. The dark theme covers the main window, dialogs and reminder windows.',
      'card6.title': 'Single instance and sign-in launch',
      'card6.body': 'One instance runs per Windows session; launching again brings the existing window forward. Sign-in launches go quietly to the tray without interrupting startup.',

      'reminders.eyebrow': 'Reminders',
      'reminders.title': 'They show up on time,<br>without you watching',
      'reminders.lede': 'A fixed clock time, a lead before the task time, or a lead before the deadline — three modes cover most real cases.',
      'reminders.tick1': 'Lead from 0 to 10080 minutes; up to a week ahead of a deadline',
      'reminders.tick2': 'Desktop popup, Windows notification and DingTalk push can combine',
      'reminders.tick3': 'Nothing fires while the app is closed, the PC is off or asleep; one-off reminders are caught up on the next launch',
      'reminders.note': 'DingTalk push is optional. The webhook and signing secret are stored as plain text in the local data file.',
      'reminders.alt': 'Reminder settings in the task editor: 60 minutes before the deadline, desktop popup with sound, and shortcuts for 1 day, 3 days and 1 week.',

      'appearance.eyebrow': 'Appearance',
      'appearance.title': 'Day and night, the same restraint',
      'appearance.copy': 'The main window follows the Element Plus Theme Chalk palette: rounded corners, hairline borders and a restrained accent color. The dark theme lowers the canvas while keeping text contrast.',
      'appearance.previewLabel': 'Toggle the app appearance preview',
      'appearance.previewLight': 'Light',
      'appearance.previewDark': 'Dark',
      'appearance.captionLight': 'Light · Theme Chalk default palette',
      'appearance.captionDark': 'Dark · lower canvas, brighter accent',
      'appearance.siteThemeHint': 'The preview follows the site theme. The appearance buttons in the header offer system, light and dark, and remember your choice.',
      'appearance.lightAlt': 'The checklist in the light theme.',
      'appearance.darkAlt': 'The checklist in the dark theme.',
      'appearance.settingsAlt': 'Settings window: appearance offers the dark theme, text size and font; calendar display toggles lunar dates, festivals and workday marks and sets the holiday refresh years.',
      'appearance.settingsCaption': 'Settings → Appearance and calendar display: changes apply on save and persist across restarts.',
      'appearance.notesTitle': 'You keep the controls',
      'appearance.notesBody': 'Text runs 12–18 px and follows the Windows display scale. Fonts include Microsoft YaHei, bold YaHei, DengXian and SimSun; fonts that are not installed are left out of the list.',
      'appearance.tick1': 'Light and dark themes cover the main window, dialogs and reminders',
      'appearance.tick2': 'Lunar dates, festivals and solar terms, and workday marks toggle independently',
      'appearance.tick3': 'Settings save per page and apply to the current window immediately',

      'download.eyebrow': 'Download',
      'download.body': 'Runs on Windows 10 / 11 x64 with no Go, Zig or extra rendering DLLs to install. Unzip and double-click; the first run creates the local database.',
      'download.cta': 'Download ZIP',
      'download.size': 'about 9 MB',
      'download.all': 'All releases',
      'download.note': 'The archive contains only <code>TaskCalendar-ImGui.exe</code> and the Dear ImGui license — no local data.',
      'download.metaSystem': 'System',
      'download.metaSystemValue': 'Windows 10 / 11, x64',
      'download.metaStorage': 'Storage',
      'download.metaStorageValue': '<code>data</code> folder beside the program',
      'download.metaNetwork': 'Network',
      'download.metaNetworkValue': 'Optional (DingTalk, holiday updates)',
      'download.metaSource': 'Source',
      'download.metaSourceValue': 'Built by GitHub Releases',
      'download.verify': 'Every release is retested, rebuilt and rezipped by GitHub Actions from its own commit.',

      'changelog.eyebrow': 'Changelog',
      'changelog.title': 'What changed in each version',
      'changelog.lede': 'Added, improved and fixed, version by version. Every release is retested, rebuilt and rezipped by GitHub Actions from its own commit.',
      'changelog.added': 'Added',
      'changelog.improved': 'Improved',
      'changelog.fixed': 'Fixed',
      'changelog.empty': 'No release notes yet.',
      'changelog.downloadVersion': 'Download this version',
      'changelog.downloadVersionTitle': 'Download the Windows x64 ZIP for this version',
      'changelog.more': 'View the full changelog',
      'changelog.moreHint': 'The homepage lists the three newest versions; the full history has its own page.',
      'changelog.loadMore': 'Load older versions',
      'changelog.progress': 'Showing {1} of {2} pages',
      'changelog.back': 'Back to home',
      'changelog.pageTitle': 'Changelog · {1}',
      'changelog.pageLede': 'Added, improved and fixed, version by version. Each version links straight to its Windows x64 ZIP.',
      'changelog.pageEmpty': 'No release notes yet.',
      'footer.tagline': 'A Windows to-do app that keeps your tasks on your machine.',
      'footer.linksLabel': 'Footer links',
      'footer.source': 'Source code',
      'footer.releases': 'Releases',
      'footer.docs': 'Documentation',
      'footer.note': 'Interface modeled on Element Plus · drawn with Dear ImGui and Direct3D 11'
    }
  };

  var supported = ['zh-CN', 'zh-TW', 'en'];
  var storageKey = 'taskcalendar.site.lang';
  var defaultLang = 'zh-CN';

  function normalize(value) {
    if (!value) return null;
    var lower = String(value).toLowerCase().replace(/_/g, '-');
    if (lower === 'zh' || lower.indexOf('zh-cn') === 0 || lower.indexOf('zh-hans') === 0 || lower === 'zh-sg') return 'zh-CN';
    if (lower.indexOf('zh') === 0) return 'zh-TW';
    if (lower.indexOf('en') === 0) return 'en';
    return null;
  }

  function fromQuery() {
    try {
      return normalize(new URLSearchParams(window.location.search).get('lang'));
    } catch (e) {
      return null;
    }
  }

  function stored() {
    try {
      return normalize(localStorage.getItem(storageKey));
    } catch (e) {
      return null;
    }
  }

  function initialLang() {
    return fromQuery() || stored() || normalize(navigator.language) || defaultLang;
  }

  function dictionary(lang) {
    return translations[lang] || translations[defaultLang];
  }

  function setMeta(selector, value) {
    var el = document.querySelector(selector);
    if (el && value) el.setAttribute('content', value);
  }

  function apply(lang) {
    var dict = dictionary(lang);
    var fallback = translations[defaultLang];

    document.documentElement.lang = lang === 'zh-TW' ? 'zh-Hant-TW' : lang;

    document.querySelectorAll('[data-i18n]').forEach(function (el) {
      var key = el.getAttribute('data-i18n');
      var value = dict[key] != null ? dict[key] : fallback[key];
      if (value == null) return;
      // data-i18n-arg 指向另一个键，用于「更新日志 · 任务日程」这类标题。
      var argKey = el.getAttribute('data-i18n-arg');
      if (argKey) {
        var arg = dict[argKey] != null ? dict[argKey] : fallback[argKey];
        if (arg != null) value = value.replace('{1}', arg);
      }
      // 字典是站点自己的常量，允许其中少量 <code> / <br> 标记。
      el.innerHTML = value;
    });

    ['alt', 'aria-label', 'content', 'title'].forEach(function (attr) {
      document.querySelectorAll('[data-i18n-' + attr + ']').forEach(function (el) {
        var key = el.getAttribute('data-i18n-' + attr);
        var value = dict[key] != null ? dict[key] : fallback[key];
        if (value != null) el.setAttribute(attr, value);
      });
    });

    setMeta('meta[name="description"]', dict['meta.description']);
    setMeta('meta[property="og:title"]', dict['meta.ogTitle']);
    setMeta('meta[property="og:description"]', dict['meta.ogDescription']);
    setMeta('meta[property="og:image:alt"]', dict['meta.ogImageAlt']);
    setMeta('meta[property="og:locale"]', dict['meta.ogLocale']);
    setMeta('meta[name="twitter:title"]', dict['meta.ogTitle']);
    setMeta('meta[name="twitter:description"]', dict['meta.ogDescription']);

    var note = document.querySelector('.shot-note');
    if (note) {
      var text = dict['note.screenshots'] || '';
      note.textContent = text;
      note.hidden = !text;
    }

    document.querySelectorAll('[data-lang]').forEach(function (button) {
      button.setAttribute('aria-pressed', button.getAttribute('data-lang') === lang ? 'true' : 'false');
    });

    // 子页面（如 changelog.html）用 <link rel="canonical" data-canonical> 声明自己的地址。
    var link = document.querySelector('link[rel="canonical"]');
    var page = link && link.getAttribute('data-canonical');
    var suffix = lang === 'zh-CN' ? '' : '?lang=' + lang;
    if (link) link.setAttribute('href', (page || 'https://todo.52safe.top/') + suffix);

    document.dispatchEvent(new CustomEvent('site:langchange', { detail: { lang: lang } }));
  }

  function choose(lang, persist) {
    if (supported.indexOf(lang) < 0) lang = defaultLang;
    apply(lang);
    if (persist) {
      try { localStorage.setItem(storageKey, lang); } catch (e) {}
      var url = new URL(window.location.href);
      if (lang === 'zh-CN') url.searchParams.delete('lang');
      else url.searchParams.set('lang', lang);
      history.replaceState(null, '', url.pathname + url.search + url.hash);
    }
  }

  document.querySelectorAll('[data-lang]').forEach(function (button) {
    button.addEventListener('click', function () {
      choose(button.getAttribute('data-lang'), true);
    });
  });

  choose(fromQuery() || stored() || normalize(navigator.language) || defaultLang, false);

  window.siteI18n = {
    apply: apply,
    choose: choose,
    current: initialLang,
    // 子页面可据此读取文案；缺键回退到简体中文。
    dict: dictionary,
    t: function (key) {
      var lang = document.documentElement.lang === 'zh-Hant-TW' ? 'zh-TW' : document.documentElement.lang;
      var dict = dictionary(lang);
      return dict[key] != null ? dict[key] : translations[defaultLang][key];
    }
  };
})();
