// 任务日程官网 — 少量交互：视图切换、外观对比、滚动入场与顶栏状态

(function () {
  'use strict';

  var reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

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

  /* ---------- 浅色 / 夜间对比 ---------- */
  var compare = document.querySelector('[data-theme-compare]');
  if (compare) {
    var buttons = Array.prototype.slice.call(compare.querySelectorAll('[data-theme]'));
    var light = compare.querySelector('.theme-light');
    var dark = compare.querySelector('.theme-dark');
    var caption = compare.querySelector('[data-theme-caption]');
    var labels = { light: '浅色主题 · Theme Chalk 默认配色', dark: '夜间主题 · 低亮度画布与更亮的强调色' };
    buttons.forEach(function (button) {
      button.addEventListener('click', function () {
        var wantDark = button.dataset.theme === 'dark';
        buttons.forEach(function (other) {
          other.setAttribute('aria-pressed', other === button ? 'true' : 'false');
        });
        if (light) light.hidden = wantDark;
        if (dark) dark.hidden = !wantDark;
        if (caption) caption.textContent = labels[wantDark ? 'dark' : 'light'];
      });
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
