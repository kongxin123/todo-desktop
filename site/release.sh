#!/bin/sh
# Keep the site's download and changelog in sync with VERSION and the release notes.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
if ! command -v python >/dev/null 2>&1 && ! command -v python3 >/dev/null 2>&1; then
  printf '需要 python 或 python3\n' >&2
  exit 1
fi
py=$(command -v python || command -v python3)

"$py" -I - "$root" "${1:-}" <<'PY'
import json
import re
import sys
from pathlib import Path

root = Path(sys.argv[1])
mode = sys.argv[2]
if mode not in ('', '--check'):
    sys.exit('用法：sh site/release.sh [--check]')
version = (root / 'VERSION').read_text(encoding='utf-8').strip()
if not re.fullmatch(r'v(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}', version):
    sys.exit('VERSION 必须为 vX.Y.Z')

# Require the newest entry and the exact same items as the Release body.
try:
    entries = json.loads((root / 'site/changelog.json').read_text(encoding='utf-8'))
    latest = entries[0]
    if latest['version'] != version:
        raise ValueError('最新更新日志版本必须是 ' + version)
    sections = latest['sections']
    labels = [('added', '新增'), ('improved', '改进'), ('fixed', '修复')]
    if [(s['kind'], s['title']) for s in sections] != labels:
        raise ValueError('更新日志必须依次包含新增、改进、修复')
    notes = []
    for section in sections:
        items = section['items']
        if not isinstance(items, list) or not all(isinstance(item, str) and item.strip() for item in items):
            raise ValueError('更新条目必须是非空文本列表')
        if items:
            notes.append('## ' + section['title'] + '\n\n' + '\n'.join('- ' + item for item in items))
    release = (root / 'docs/releases' / (version + '.md')).read_text(encoding='utf-8').strip()
    if not notes or '\n\n'.join(notes) != release:
        raise ValueError('官网更新日志与 Release 正文不一致')
except (OSError, ValueError, IndexError, KeyError, TypeError) as e:
    sys.exit(str(e))

index = root / 'site/index.html'
html = index.read_text(encoding='utf-8')
updated, badges = re.subn(r'(<span class="version">)v[0-9.]+(</span>)', r'\g<1>' + version + r'\g<2>', html)
download_prefix = 'https://github.com/kongxin123/todo-desktop/releases/download/'
zip_url = download_prefix + f'{version}/TaskCalendar-ImGui-{version}-windows-x64.zip'
updated, links = re.subn(r'href="' + re.escape(download_prefix) + r'[^"]+"', f'href="{zip_url}"', updated)
if not badges or not links:
    sys.exit('官网缺少版本标记或下载链接')
if mode == '--check':
    if updated != html:
        sys.exit('官网版本或下载链接不一致，请运行 sh site/release.sh')
elif updated != html:
    index.write_text(updated, encoding='utf-8', newline='\n')
print('官网版本、下载地址和更新日志与 ' + version + ' 一致')
PY
