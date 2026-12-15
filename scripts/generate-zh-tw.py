#!/usr/bin/env python3
"""Generate the built-in zh-TW language pack from the Simplified Chinese pack.

Character conversion uses Windows' LCMapStringEx(LCMAP_TRADITIONAL_CHINESE),
which is available on the Windows machines this project builds on. A short
phrase table then applies Taiwan-standard UI wording that character-by-character
conversion cannot infer (e.g. 文件 -> 檔案, 保存 -> 儲存, 日歷 -> 日曆).
"""

from __future__ import annotations

import ctypes
import json
from ctypes import wintypes
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "internal/i18n/packs/zh-cn.json"
TARGET = ROOT / "internal/i18n/packs/zh-tw.json"

LCMAP_TRADITIONAL_CHINESE = 0x04000000

# Phrases are applied longest-first to the Simplified Chinese input before
# character conversion. Keep the table deliberately small: only words whose
# Traditional spelling differs from the Windows mapping or differs between
# Taiwan and other Chinese regions.
TERM_OVERRIDES = {
    "文件夹": "資料夾",
    "文件名": "檔名",
    "文件": "檔案",
    "文档": "文件",
    "保存": "儲存",
    "设置": "設定",
    "数据": "資料",
    "数据库": "資料庫",
    "存储": "儲存",
    "备注": "備註",
    "冲突": "衝突",
    "云同步": "雲端同步",
    "日历": "日曆",
    "日历年": "日曆年",
    "万年历": "萬年曆",
    "农历": "農曆",
    "界面": "介面",
    "日期范围": "日期範圍",
    "范围": "範圍",
    "适用于": "適用於",
    "复制": "複製",
    "重复": "重複",
    "程序": "程式",
    "应用程序": "應用程式",
    "启动应用": "啟動應用程式",
    "应用按": "應用依",
    "窗口": "視窗",
    "屏幕": "螢幕",
    "打印机": "印表機",
    "打印": "列印",
    "搜索": "搜尋",
    "查看": "檢視",
    "视图": "檢視",
    "信息": "資訊",
    "消息": "訊息",
    "默认": "預設",
    "软件": "軟體",
    "硬件": "硬體",
    "字体": "字型",
    "字符": "字元",
    "缓存": "快取",
    "内存": "記憶體",
    "网络": "網路",
    "在线": "線上",
    "离线": "離線",
    "联网": "聯網",
    "后台": "背景",
    "国务院": "行政院",
    "托盘": "托盤",
    "磁盘": "磁碟",
    "硬盘": "硬碟",
    "软盘": "軟碟",
    "光盘": "光碟",
    "优盘": "隨身碟",
    "网盘": "雲端硬碟",
    "自定义": "自訂",
    "创建": "建立",
    "添加": "新增",
    "打开任务": "開啟任務",
    "鼠标": "滑鼠",
    "键盘": "鍵盤",
    "登录": "登入",
    "导入": "匯入",
    "支持": "支援",
    "加载": "載入",
    "内置": "內建",
    "菜单": "選單",
    "弹出菜单": "彈出式選單",
    "控件": "控制項",
    "交互": "互動",
    "链接": "連結",
    "标识": "代碼",
    "示例": "範例",
    "绘制": "繪製",
    "滚动条": "捲軸",
    "滚动": "捲動",
    "周": "週",
    "后天": "後天",
    "后": "後",
    "于": "於",
    "里": "裡",
    "并": "並",
    "其余": "其餘",
    "谷雨": "穀雨",
}

# Phrases applied after character conversion. Windows maps 岩 to 巖 even in
# place names and product names, so a few words need their Taiwan spelling
# restored once the conversion is done.
POST_TERMS = {
    "霧巖灰": "霧岩灰",
}

# These values are literal Chinese lunar date names, not UI sentences. Force
# the Taiwan-style Traditional spelling of the twelfth month (臘月, not 臘月).
LUNAR_MONTHS = ["", "正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "臘"]
LUNAR_LABELS = {
    f"{prefix}{name}月": f"{prefix}{LUNAR_MONTHS[month]}月"
    for month in range(1, 13)
    for name in ([LUNAR_MONTHS[month]] if month != 12 else ["腊"])
    for prefix in ("", "闰")
}


def traditional(text: str) -> str:
    kernel32 = ctypes.windll.kernel32
    kernel32.LCMapStringEx.argtypes = [
        wintypes.LPCWSTR, wintypes.UINT, wintypes.LPCWSTR, wintypes.INT,
        wintypes.LPWSTR, wintypes.INT, wintypes.LPVOID, wintypes.LPVOID, wintypes.UINT,
    ]
    kernel32.LCMapStringEx.restype = wintypes.INT
    needed = kernel32.LCMapStringEx(
        "zh-CN", LCMAP_TRADITIONAL_CHINESE, text, len(text), None, 0, None, None, 0,
    )
    if not needed:
        raise OSError(ctypes.get_last_error(), "LCMapStringEx failed")
    buffer = ctypes.create_unicode_buffer(needed + 1)
    written = kernel32.LCMapStringEx(
        "zh-CN", LCMAP_TRADITIONAL_CHINESE, text, len(text),
        buffer, needed + 1, None, None, 0,
    )
    if not written:
        raise OSError(ctypes.get_last_error(), "LCMapStringEx failed")
    return buffer.value


def apply_terms(text: str) -> str:
    out = []
    i = 0
    while i < len(text):
        for size in range(min(6, len(text) - i), 0, -1):
            piece = text[i:i + size]
            if piece in TERM_OVERRIDES:
                out.append(TERM_OVERRIDES[piece])
                i += size
                break
        else:
            out.append(text[i])
            i += 1
    return "".join(out)


def apply_post_terms(text: str) -> str:
    for source, target in POST_TERMS.items():
        text = text.replace(source, target)
    return text


def main() -> None:
    source = json.loads(SOURCE.read_text(encoding="utf-8"))
    target = dict(source)
    target["locale"] = "zh-tw"
    target["name"] = "繁體中文"
    target["messages"] = {
        key: LUNAR_LABELS.get(text, apply_post_terms(traditional(apply_terms(text))))
        for key, text in source["messages"].items()
    }
    TARGET.write_text(json.dumps(target, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")


if __name__ == "__main__":
    main()
