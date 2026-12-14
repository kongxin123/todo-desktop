// 任务日程官网 — 交互：明暗主题、视图切换、外观对比、滚动入场与顶栏状态

(function () {
  'use strict';

  var reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  var themeStorageKey = 'taskcalendar.site.theme';
  var darkQuery = window.matchMedia('(prefers-color-scheme: dark)');
  var themeMeta = document.querySelector('meta[name="theme-color"]');
  var themeColors = { light: '#fbfbfa', dark: '#111318' };

  function t(key) {
    if (window.siteI18n && typeof window.siteI18n.t === 'function') {
      return window.siteI18n.t(key);
    }
    return '';
  }

  /* ---------- 明暗主题：跟随系统 / 浅色 / 深色 ---------- */

  function readSavedMode() {
    try {
      var saved = localStorage.getItem(themeStorageKey);
      if (saved === 'system' || saved === 'light' || saved === 'dark') return saved;
    } catch (e) {}
    return 'system';
  }

  // mode 是用户的选择，theme 是最终解析出的明暗；两者分开，跟随系统时随系统实时变化。
  function applyTheme(mode, persist) {
    if (mode !== 'system' && mode !== 'light' && mode !== 'dark') mode = 'system';
    var dark = mode === 'dark' || (mode === 'system' && darkQuery.matches);
    var theme = dark ? 'dark' : 'light';

    document.documentElement.dataset.themeMode = mode;
    document.documentElement.dataset.theme = theme;
    if (themeMeta) themeMeta.setAttribute('content', themeColors[theme]);

    var buttons = document.querySelectorAll('[data-theme-value]');
    Array.prototype.forEach.call(buttons, function (button) {
      var on = button.getAttribute('data-theme-value') === mode;
      button.setAttribute('aria-pressed', on ? 'true' : 'false');
      button.setAttribute('tabindex', on ? '0' : '-1');
    });

    if (persist) {
      try { localStorage.setItem(themeStorageKey, mode); } catch (e) {}
    }

    document.dispatchEvent(new CustomEvent('site:themechange', { detail: { theme: theme, mode: mode } }));
  }

  applyTheme(readSavedMode(), false);

  // 跟随系统时，系统切换明暗立即生效；手动选择后不受系统影响。
  if (typeof darkQuery.addEventListener === 'function') {
    darkQuery.addEventListener('change', function () {
      if (readSavedMode() !== 'system') return;
      applyTheme('system', false);
    });
  }

  var themeButtons = Array.prototype.slice.call(document.querySelectorAll('[data-theme-value]'));
  themeButtons.forEach(function (button, i) {
    button.addEventListener('click', function () {
      applyTheme(button.getAttribute('data-theme-value'), true);
    });
    // 左右方向键在三个按钮之间移动，和分段控件一致。
    button.addEventListener('keydown', function (event) {
      var next = null;
      if (event.key === 'ArrowRight') next = (i + 1) % themeButtons.length;
      else if (event.key === 'ArrowLeft') next = (i - 1 + themeButtons.length) % themeButtons.length;
      else if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = themeButtons.length - 1;
      if (next !== null) {
        event.preventDefault();
        themeButtons[next].focus();
        applyTheme(themeButtons[next].getAttribute('data-theme-value'), true);
      }
    });
  });

  /* ---------- 顶栏：滚动后加分隔线 ---------- */

  var header = document.querySelector('.site-header');
  if (header) {
    var onScroll = function () {
      header.classList.toggle('is-scrolled', window.scrollY > 8);
    };
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
  }

  /* ---------- 视图切换（带方向键支持） ---------- */

  var viewer = document.querySelector('[data-viewer]');
  if (viewer) {
    var tabs = Array.prototype.slice.call(viewer.querySelectorAll('[role="tab"]'));
    var panels = tabs.map(function (tab) {
      return document.getElementById(tab.getAttribute('aria-controls'));
    });

    var select = function (index, focusTab) {
      tabs.forEach(function (tab, i) {
        var on = i === index;
        tab.setAttribute('aria-selected', on ? 'true' : 'false');
        tab.tabIndex = on ? 0 : -1;
        if (panels[i]) panels[i].hidden = !on;
      });
      if (focusTab) tabs[index].focus();
    };

    tabs.forEach(function (tab, i) {
      tab.addEventListener('click', function () { select(i, false); });
      tab.addEventListener('keydown', function (event) {
        var next = null;
        if (event.key === 'ArrowRight') next = (i + 1) % tabs.length;
        else if (event.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length;
        else if (event.key === 'Home') next = 0;
        else if (event.key === 'End') next = tabs.length - 1;
        if (next !== null) {
          event.preventDefault();
          select(next, true);
        }
      });
    });
  }

  /* ---------- 应用外观对比（截图）：默认跟随站点，手动选择优先 ---------- */

  var compare = document.querySelector('[data-theme-compare]');
  if (compare) {
    var buttons = Array.prototype.slice.call(compare.querySelectorAll('[data-theme]'));
    var light = compare.querySelector('.theme-light');
    var dark = compare.querySelector('.theme-dark');
    var caption = compare.querySelector('[data-theme-caption]');
    var manualPreview = null;

    var syncPreview = function () {
      var preview = manualPreview || document.documentElement.dataset.theme;
      var showDark = preview === 'dark';
      if (light) light.hidden = showDark;
      if (dark) dark.hidden = !showDark;
      buttons.forEach(function (button) {
        button.setAttribute('aria-pressed', button.dataset.theme === preview ? 'true' : 'false');
      });
      if (caption) {
        var text = t(showDark ? 'appearance.captionDark' : 'appearance.captionLight');
        if (caption.textContent !== text) caption.textContent = text;
      }
    };

    buttons.forEach(function (button) {
      button.addEventListener('click', function () {
        manualPreview = button.dataset.theme;
        syncPreview();
      });
    });

    // 切换站点配色或语言时，applyTheme 都会触发此事件。
    document.addEventListener('site:themechange', syncPreview);
    syncPreview();
  }

  /* ---------- 更新日志：首页最近三个版本 + 分页页按需加载 ---------- */

  // 更新日志条目由 site/release.sh 从 changelog.json 生成：
  // changelog-latest.json 是首页摘要，changelog/pages/page-N.json 每页 5 条。
  function changelogText(key) {
    if (window.siteI18n && typeof window.siteI18n.t === 'function') {
      return window.siteI18n.t(key);
    }
    return '';
  }

  function changelogItem(entry, lang) {
    var item = document.createElement('article');
    item.className = 'changelog-entry';

    var head = document.createElement('header');
    head.className = 'changelog-head';

    var versionEl = document.createElement('span');
    versionEl.className = 'version';
    versionEl.textContent = entry.version || '';
    head.appendChild(versionEl);

    if (entry.date) {
      var dateEl = document.createElement('time');
      dateEl.className = 'changelog-date';
      dateEl.setAttribute('datetime', entry.date);
      dateEl.textContent = entry.date;
      head.appendChild(dateEl);
    }

    if (entry.download) {
      var download = document.createElement('a');
      download.className = 'changelog-download';
      download.href = entry.download;
      download.setAttribute('rel', 'noopener');
      download.textContent = changelogText('changelog.downloadVersion') || '下载此版本';
      download.title = changelogText('changelog.downloadVersionTitle') || download.textContent;
      head.appendChild(download);
    }
    item.appendChild(head);

    var body = document.createElement('div');
    body.className = 'changelog-body';

    (entry.sections || []).forEach(function (section) {
      var items = section.items || [];
      if (!items.length) return;

      var group = document.createElement('div');
      group.className = 'changelog-group';

      var title = document.createElement('h3');
      title.className = 'changelog-kind changelog-kind-' + (section.kind || 'added');
      title.textContent = changelogText('changelog.' + (section.kind || 'added')) || section.title || '';
      group.appendChild(title);

      var list = document.createElement('ul');
      items.forEach(function (text) {
        var li = document.createElement('li');
        li.textContent = text;
        list.appendChild(li);
      });
      group.appendChild(list);
      body.appendChild(group);
    });

    item.appendChild(body);
    return item;
  }

  function fetchJSON(path) {
    return fetch(path).then(function (response) {
      if (!response.ok) throw new Error(path + ' ' + response.status);
      return response.json();
    });
  }

  function currentLang() {
    return document.documentElement.lang === 'zh-Hant-TW' ? 'zh-TW' : document.documentElement.lang;
  }

  // 首页：只取摘要文件，保持首屏轻量。
  var latestRoot = document.querySelector('[data-changelog-latest]');
  if (latestRoot) {
    var latestFallback = document.querySelector('.changelog-fallback');
    var latestEntries = null;
    var showLatest = function () {
      latestRoot.innerHTML = '';
      if (!latestEntries || !latestEntries.length) {
        if (latestFallback) latestFallback.hidden = false;
        return;
      }
      if (latestFallback) latestFallback.hidden = true;
      latestEntries.forEach(function (entry) {
        latestRoot.appendChild(changelogItem(entry, currentLang()));
      });
    };
    fetchJSON('changelog-latest.json')
      .then(function (doc) {
        latestEntries = (doc && doc.entries) || [];
        showLatest();
      })
      .catch(function () {
        if (latestFallback) latestFallback.hidden = false;
      });
    document.addEventListener('site:langchange', showLatest);
  }

  // 更新日志页：首屏取第 1 页，点「加载更早的版本」再取下一页。
  var listRoot = document.querySelector('[data-changelog-list]');
  if (listRoot) {
    var listFallback = document.querySelector('.changelog-fallback');
    var loadMore = document.querySelector('[data-changelog-more]');
    var progress = document.querySelector('[data-changelog-progress]');
    var loaded = [];
    var page = 0;
    var pages = 0;
    var loading = false;

    var renderList = function () {
      listRoot.innerHTML = '';
      loaded.forEach(function (entry) {
        listRoot.appendChild(changelogItem(entry, currentLang()));
      });
      if (listFallback) listFallback.hidden = loaded.length !== 0;
    };

    var syncMore = function () {
      if (!loadMore) return;
      loadMore.hidden = page >= pages;
      loadMore.disabled = loading;
      if (progress) {
        progress.hidden = pages === 0;
        progress.textContent = (changelogText('changelog.progress') || '{1} / {2}')
          .replace('{1}', String(Math.min(page, pages)))
          .replace('{2}', String(pages));
      }
    };

    var loadNext = function () {
      if (loading || (pages > 0 && page >= pages)) return;
      loading = true;
      if (loadMore) loadMore.disabled = true;
      var next = page + 1;
      fetchJSON('changelog/pages/page-' + next + '.json')
        .then(function (doc) {
          loaded = loaded.concat(doc.entries || []);
          page = next;
          pages = doc.pages || next;
          renderList();
          syncMore();
        })
        .catch(function () {
          if (listFallback) listFallback.hidden = loaded.length !== 0;
          if (loadMore) loadMore.hidden = page >= pages;
        })
        .then(function () {
          loading = false;
          if (loadMore) loadMore.disabled = false;
        });
    };

    loadNext();
    if (loadMore) loadMore.addEventListener('click', loadNext);
    document.addEventListener('site:langchange', function () {
      renderList();
      syncMore();
    });
  }

  /* ---------- 截图放大查看 ---------- */

  // 只对「当前可见」的截图生效：明暗配对的图由 CSS 按主题只显示一张，
  // 外观预览的两张图也只显示一张，避免灯箱里混入隐藏的那一半。
  var shots = Array.prototype.slice.call(document.querySelectorAll(
    '.window-frame img, .theme-images img'
  )).filter(function (img) {
    return !img.hidden && !img.closest('[hidden]') && img.getAttribute('aria-hidden') !== 'true';
  });

  if (shots.length) {
    var lightbox = document.createElement('div');
    lightbox.className = 'lightbox';
    lightbox.setAttribute('role', 'dialog');
    lightbox.setAttribute('aria-modal', 'true');
    lightbox.setAttribute('aria-label', t('ui.lightboxOpen') || '查看大图');
    lightbox.hidden = true;
    lightbox.innerHTML =
      '<button class="lightbox-backdrop" type="button" tabindex="-1"></button>' +
      '<div class="lightbox-inner">' +
      '<img class="lightbox-image" alt="">' +
      '<div class="lightbox-bar">' +
      '<button class="lightbox-prev" type="button"></button>' +
      '<span class="lightbox-counter"></span>' +
      '<button class="lightbox-next" type="button"></button>' +
      '<button class="lightbox-close" type="button"></button>' +
      '</div></div>';
    document.body.appendChild(lightbox);

    var boxImage = lightbox.querySelector('.lightbox-image');
    var counter = lightbox.querySelector('.lightbox-counter');
    var prevBtn = lightbox.querySelector('.lightbox-prev');
    var nextBtn = lightbox.querySelector('.lightbox-next');
    var closeBtn = lightbox.querySelector('.lightbox-close');
    var backdrop = lightbox.querySelector('.lightbox-backdrop');
    var active = -1;
    var lastFocus = null;

    function visibleShots() {
      return shots.filter(function (img) {
        if (img.closest('[hidden]') || img.hidden) return false;
        // CSS 用 display:none 切换明暗图；只取仍占据布局的那一半。
        return img.getClientRects().length > 0;
      });
    }

    function show(index) {
      var list = visibleShots();
      if (!list.length) return;
      active = (index + list.length) % list.length;
      var img = list[active];
      boxImage.src = img.src;
      boxImage.alt = img.alt || '';
      counter.textContent = (t('ui.lightboxCounter') || '{1} / {2}')
        .replace('{1}', String(active + 1)).replace('{2}', String(list.length));
      prevBtn.setAttribute('aria-label', t('ui.lightboxPrev') || '上一张');
      nextBtn.setAttribute('aria-label', t('ui.lightboxNext') || '下一张');
      closeBtn.setAttribute('aria-label', t('ui.lightboxClose') || '关闭');
      closeBtn.title = closeBtn.getAttribute('aria-label');
    }

    function open(img) {
      var list = visibleShots();
      var index = list.indexOf(img);
      if (index < 0) return;
      lastFocus = document.activeElement;
      lightbox.hidden = false;
      show(index);
      document.body.style.overflow = 'hidden';
      closeBtn.focus();
    }

    function close() {
      if (lightbox.hidden) return;
      lightbox.hidden = true;
      boxImage.removeAttribute('src');
      document.body.style.overflow = '';
      if (lastFocus && lastFocus.focus) lastFocus.focus();
    }

    function labelShots() {
      var label = t('ui.lightboxOpen') || '点击放大查看';
      shots.forEach(function (img) {
        // 有 data-i18n-alt 的图，以当前语言的 alt 为准重新取一次。
        var alt = img.alt || '';
        img.setAttribute('aria-label', alt ? alt + '（' + label + '）' : label);
      });
    }
    labelShots();
    shots.forEach(function (img) {
      img.classList.add('is-zoomable');
      img.setAttribute('tabindex', '0');
      img.setAttribute('role', 'button');
      img.addEventListener('click', function () { open(img); });
      img.addEventListener('keydown', function (event) {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          open(img);
        }
      });
    });

    prevBtn.addEventListener('click', function () { show(active - 1); });
    nextBtn.addEventListener('click', function () { show(active + 1); });
    closeBtn.addEventListener('click', close);
    backdrop.addEventListener('click', close);
    document.addEventListener('keydown', function (event) {
      if (lightbox.hidden) return;
      if (event.key === 'Escape') close();
      else if (event.key === 'ArrowLeft') show(active - 1);
      else if (event.key === 'ArrowRight') show(active + 1);
      else if (event.key === 'Tab') {
        // 把焦点留在灯箱内，避免背景页面被键盘操作。
        event.preventDefault();
        closeBtn.focus();
      }
    });
    document.addEventListener('site:themechange', function () {
      if (!lightbox.hidden) close();
    });
    document.addEventListener('site:langchange', function () {
      lightbox.setAttribute('aria-label', t('ui.lightboxOpen') || '查看大图');
      labelShots();
      if (!lightbox.hidden) show(active);
    });
  }

  /* ---------- 滚动入场 ---------- */

  var targets = Array.prototype.slice.call(document.querySelectorAll('.reveal'));
  if (!targets.length) return;

  if (reduceMotion || !('IntersectionObserver' in window)) {
    targets.forEach(function (el) { el.classList.add('is-in'); });
    return;
  }

  var observer = new IntersectionObserver(function (entries) {
    entries.forEach(function (entry) {
      if (!entry.isIntersecting) return;
      entry.target.classList.add('is-in');
      observer.unobserve(entry.target);
    });
  }, { rootMargin: '0px 0px -8% 0px', threshold: 0.08 });

  targets.forEach(function (el) { observer.observe(el); });
})();
