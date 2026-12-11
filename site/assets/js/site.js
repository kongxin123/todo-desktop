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

  /* ---------- 明暗主题 ---------- */

  function readSavedTheme() {
    try {
      var saved = localStorage.getItem(themeStorageKey);
      if (saved === 'light' || saved === 'dark') return saved;
    } catch (e) {}
    return null;
  }

  function applyTheme(theme, persist) {
    var dark = theme === 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    if (themeMeta) themeMeta.setAttribute('content', themeColors[dark ? 'dark' : 'light']);

    var toggle = document.querySelector('[data-theme-toggle]');
    if (toggle) {
      var label = dark ? t('ui.themeToLight') || '切换到浅色配色' : t('ui.themeToDark') || '切换到夜间配色';
      toggle.setAttribute('aria-pressed', dark ? 'true' : 'false');
      toggle.setAttribute('aria-label', label);
      toggle.setAttribute('title', label);
    }

    if (persist) {
      try { localStorage.setItem(themeStorageKey, dark ? 'dark' : 'light'); } catch (e) {}
    }

    document.dispatchEvent(new CustomEvent('site:themechange', { detail: { theme: dark ? 'dark' : 'light' } }));
  }

  applyTheme(document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light', false);

  // 没有手动选择时，跟随系统设置变化。
  if (typeof darkQuery.addEventListener === 'function') {
    darkQuery.addEventListener('change', function (event) {
      if (readSavedTheme()) return;
      applyTheme(event.matches ? 'dark' : 'light', false);
    });
  }

  var themeToggle = document.querySelector('[data-theme-toggle]');
  if (themeToggle) {
    themeToggle.addEventListener('click', function () {
      applyTheme(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark', true);
    });
  }

  // 切换语言后，主题按钮的提示文字也要跟着换。
  document.addEventListener('site:langchange', function () {
    applyTheme(document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light', false);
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

  /* ---------- 应用外观对比（截图），与站点主题相互独立 ---------- */

  var compare = document.querySelector('[data-theme-compare]');
  if (compare) {
    var buttons = Array.prototype.slice.call(compare.querySelectorAll('[data-theme]'));
    var light = compare.querySelector('.theme-light');
    var dark = compare.querySelector('.theme-dark');
    var darkAlt = compare.querySelector('.theme-dark-alt');
    var caption = compare.querySelector('[data-theme-caption]');
    var preview = 'light';

    var syncCaption = function () {
      if (!caption) return;
      caption.textContent = t(preview === 'dark' ? 'appearance.captionDark' : 'appearance.captionLight');
    };

    // 站点为夜间时，浅色预览改用页面上的暗色截图，避免在暗色页面里出现刺眼的白色预览。
    var syncPreview = function () {
      var siteDark = document.documentElement.dataset.theme === 'dark';
      var showLight = preview === 'light';
      if (light) light.hidden = !showLight || siteDark;
      if (dark) dark.hidden = showLight;
      if (darkAlt) darkAlt.hidden = !showLight || !siteDark;
      syncCaption();
    };

    buttons.forEach(function (button) {
      button.addEventListener('click', function () {
        preview = button.dataset.theme === 'dark' ? 'dark' : 'light';
        buttons.forEach(function (other) {
          other.setAttribute('aria-pressed', other === button ? 'true' : 'false');
        });
        syncPreview();
      });
    });

    document.addEventListener('site:langchange', syncCaption);
    document.addEventListener('site:themechange', syncPreview);
    syncPreview();
  }

    /* ---------- 更新日志 ---------- */

  var changelogRoot = document.querySelector('[data-changelog]');
  if (changelogRoot) {
    var changelogFallback = document.querySelector('.changelog-fallback');
    var changelogEntries = null;

    function renderChangelog(entries) {
      changelogRoot.innerHTML = '';
      if (!entries || !entries.length) {
        if (changelogFallback) changelogFallback.hidden = false;
        return;
      }
      if (changelogFallback) changelogFallback.hidden = true;

      entries.forEach(function (entry) {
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
          title.textContent = t('changelog.' + (section.kind || 'added')) || section.title || '';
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
        changelogRoot.appendChild(item);
      });
    }

    fetch('changelog.json')
      .then(function (response) {
        if (!response.ok) throw new Error('changelog.json ' + response.status);
        return response.json();
      })
      .then(function (entries) {
        changelogEntries = entries;
        renderChangelog(entries);
      })
      .catch(function () {
        if (changelogFallback) changelogFallback.hidden = false;
      });

    document.addEventListener('site:langchange', function () {
      if (changelogEntries) renderChangelog(changelogEntries);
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
