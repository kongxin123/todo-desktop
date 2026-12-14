#!/bin/sh
# Keep the site's download, changelog and generated changelog pages in sync.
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

download_prefix = 'https://github.com/kongxin123/todo-desktop/releases/download/'
zip_url = download_prefix + f'{version}/TaskCalendar-ImGui-{version}-windows-x64.zip'

# The homepage shows only the newest few entries; the full list lives on its
# own page and is fetched one batch at a time.
LATEST_COUNT = 3
PAGE_SIZE = 5
seen = set()
derived = []
for entry in entries:
    item = dict(entry)
    tag = item.get('version', '')
    if not re.fullmatch(r'v(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}', tag) or tag in seen:
        sys.exit('更新日志版本无效或重复：' + str(tag))
    seen.add(tag)
    item['download'] = download_prefix + f'{tag}/TaskCalendar-ImGui-{tag}-windows-x64.zip'
    derived.append(item)

latest_doc = {'version': version, 'entries': derived[:LATEST_COUNT]}
chunks = [derived[i:i + PAGE_SIZE] for i in range(0, len(derived), PAGE_SIZE)]
page_docs = {
    f'page-{i + 1}.json': {'page': i + 1, 'pages': len(chunks), 'total': len(derived), 'entries': chunk}
    for i, chunk in enumerate(chunks)
}

def render(doc):
    return json.dumps(doc, ensure_ascii=False, indent=2) + '\n'

expected = {'changelog-latest.json': render(latest_doc)}
expected.update({f'changelog/pages/{name}': render(doc) for name, doc in page_docs.items()})
stale = sorted(
    path.relative_to(root / 'site').as_posix()
    for path in (root / 'site/changelog/pages').glob('*.json')
    if path.relative_to(root / 'site').as_posix() not in expected
) if (root / 'site/changelog/pages').is_dir() else []

index = root / 'site/index.html'
html = index.read_text(encoding='utf-8')
updated, badges = re.subn(r'(<span class="version">)v[0-9.]+(</span>)', r'\g<1>' + version + r'\g<2>', html)
updated, links = re.subn(r'href="' + re.escape(download_prefix) + r'[^"]+"', f'href="{zip_url}"', updated)
# Cache-bust local CSS/JS so a release's changed assets are always fetched.
asset_version = version.lstrip('v').replace('.', '')
def bust(asset_html):
    # Replace the extension and any previous ?v= query string.
    return re.sub(r'(assets/(?:css/style\.css|js/(?:site|i18n)\.js))(\?v=[0-9]+)?"',
                  lambda m: m.group(1) + '?v=' + asset_version + '"', asset_html)
updated = bust(updated)
changelog_html = (root / 'site/changelog.html').read_text(encoding='utf-8')
busted_changelog = bust(changelog_html)
if not badges or not links:
    sys.exit('官网缺少版本标记或下载链接')

if mode == '--check':
    if updated != html or busted_changelog != changelog_html:
        sys.exit('官网版本或下载链接不一致，请运行 sh site/release.sh')
    changed = [name for name, content in expected.items()
               if not (root / 'site' / name).is_file() or (root / 'site' / name).read_text(encoding='utf-8') != content]
    if stale:
        changed.extend(stale)
    if changed:
        sys.exit('更新日志数据未同步（' + '、'.join(changed) + '），请运行 sh site/release.sh')
else:
    if updated != html:
        index.write_text(updated, encoding='utf-8', newline='\n')
    if busted_changelog != changelog_html:
        (root / 'site/changelog.html').write_text(busted_changelog, encoding='utf-8', newline='\n')
    for name, content in expected.items():
        path = root / 'site' / name
        path.parent.mkdir(parents=True, exist_ok=True)
        if not path.is_file() or path.read_text(encoding='utf-8') != content:
            path.write_text(content, encoding='utf-8', newline='\n')
    for name in stale:
        (root / 'site' / name).unlink()
print('官网版本、下载地址、首页摘要和更新日志分页与 ' + version + ' 一致')
PY
