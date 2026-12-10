#!/bin/sh
# 从 VERSION 生成站点里的版本号与下载地址，避免官网落后于发布。
# 用法：sh site/release.sh          按当前 VERSION 更新 site/index.html
#       sh site/release.sh --check  只检查，不一致时以非零状态退出
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
version=$(tr -d '[:space:]' < "$root/VERSION")
index="$root/site/index.html"
case "$version" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) echo "VERSION 不是 vX.Y.Z：$version" >&2; exit 1 ;;
esac
zip_url="https://github.com/kongxin123/todo-desktop/releases/download/$version/TaskCalendar-ImGui-$version-windows-x64.zip"

if ! command -v python >/dev/null 2>&1 && ! command -v python3 >/dev/null 2>&1; then
  echo "需要 python 或 python3" >&2; exit 1
fi
py=$(command -v python || command -v python3)

"$py" - "$index" "$version" "$zip_url" "${1:-}" <<'PY'
import re, sys
path, version, zip_url, mode = sys.argv[1:5]
html = open(path, encoding='utf-8').read()
updated = re.sub(r'(<span class="version">)v[0-9.]+(</span>)', r'\g<1>' + version + r'\g<2>', html)
updated = re.sub(
    r'(href="https://github\.com/kongxin123/todo-desktop/releases/download/)[^"]+(")',
    r'\g<1>' + version + '/TaskCalendar-ImGui-' + version + '-windows-x64.zip' + r'\g<2>',
    updated,
)
if mode == '--check':
    if updated != html:
        print('官网版本与 VERSION(' + version + ') 不一致，请运行 sh site/release.sh', file=sys.stderr)
        sys.exit(1)
    print('官网版本与 VERSION 一致：' + version)
else:
    if updated != html:
        open(path, 'w', encoding='utf-8').write(updated)
        print('已把官网更新到 ' + version)
    else:
        print('官网已是 ' + version)
PY
