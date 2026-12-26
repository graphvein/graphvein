// The controls of the chart on /how-we-measured/ (theme/templates/compare.tmpl).
// Each .col carries its tool's outcomes as one string, a letter per
// question (r right, p partly right, d didn't know, n no answer, w wrong),
// five letters per kind in the order of data-kinds. Sizes are set through
// classes and the CSSOM. Without this script the finished chart of all
// questions shows, and the table has every number.
document.addEventListener('DOMContentLoaded', function () {
  'use strict';
  var PER_KIND = 5;
  var ORDER = 'rpdnw';
  var WORD = { r: 'right', p: 'partly right', d: 'didn’t know', n: 'no answer', w: 'wrong' };

  function all(root, sel) { return [].slice.call(root.querySelectorAll(sel)); }
  function count(s) { return ORDER.split('').map(function (c) { return s.split(c).length - 1; }); }
  function part(col, kind) {
    var s = col.dataset.o;
    return kind < 0 ? s : s.slice(kind * PER_KIND, (kind + 1) * PER_KIND);
  }
  function label(col, s) {
    var words = [];
    count(s).forEach(function (n, i) { if (n || ORDER[i] !== 'n') words.push(n + ' ' + WORD[ORDER[i]]); });
    col.setAttribute('aria-label', col.dataset.tool + ': ' + words.join(', ') + ', of ' + s.length);
  }
  function marks(root) {
    var cols = all(root, '.col'), kinds = root.dataset.kinds.split('|'), texts = root.dataset.q.split('|');
    var grid = cols.map(function (c) { return all(c, '.m'); });
    var wrong = all(root, '.wr b'), right = all(root, '.ri b');
    var plot = root.querySelector('.plot'), rows = root.querySelector('.rows'), out = root.querySelector('.say');
    var hint = root.querySelector('.hint'), live = root.querySelector('.cmp-live');
    var total = texts.length, kind = -1, by = false, hot = -1;
    root.querySelector('.top').hidden = false;
    hint.hidden = false;

    function place() {
      cols.forEach(function (c, t) {
        var s = c.dataset.o, seq = [];
        for (var i = 0; i < total; i++) seq.push(i);
        seq.sort(function (a, b) {
          return (by ? Math.floor(a / PER_KIND) - Math.floor(b / PER_KIND) : 0) || ORDER.indexOf(s[a]) - ORDER.indexOf(s[b]) || a - b;
        });
        seq.forEach(function (q, p) {
          var m = grid[t][q], r = Math.floor(p / PER_KIND);
          m.style.setProperty('--r', by ? kinds.length - 1 - r : r);
          m.style.setProperty('--k', p % PER_KIND);
          m.classList.toggle('off', kind >= 0 && Math.floor(q / PER_KIND) !== kind);
        });
        var n = count(part(c, kind));
        right[t].textContent = n[0];
        wrong[t].textContent = n[n.length - 1];
        label(c, part(c, kind));
      });
      root.classList.toggle('bykind', by);
      rows.classList.toggle('has', kind >= 0);
      all(rows, 'button').forEach(function (b, i) { b.setAttribute('aria-pressed', String(i === kind)); });
    }
    function show(q) {
      if (q === hot) return;
      grid.forEach(function (a) {
        if (hot >= 0) a[hot].classList.remove('hot');
        if (q >= 0) a[q].classList.add('hot');
      });
      hot = q;
      out.textContent = '';
      if (q < 0) { out.appendChild(hint); return; }
      var name = kinds[Math.floor(q / PER_KIND)] + ', question ' + (q % PER_KIND + 1);
      var b = document.createElement('b');
      b.textContent = name;
      out.appendChild(b);
      out.appendChild(document.createTextNode(texts[q]));
      plot.setAttribute('aria-valuenow', q + 1);
      plot.setAttribute('aria-valuetext', name + '. ' + texts[q] + ' ' + cols.map(function (c) { return c.dataset.tool + ': ' + WORD[c.dataset.o[q]]; }).join(', '));
    }
    root.querySelector('.arr').addEventListener('change', function (e) {
      by = e.target.value === 'kind';
      kind = -1;
      show(-1);
      place();
      live.textContent = by ? 'Grouped by kind of question' : 'Stacked by result';
    });
    rows.addEventListener('click', function (e) {
      var b = e.target.closest('button');
      if (!b) return;
      var k = Number(b.value);
      kind = k === kind ? -1 : k;
      place();
      live.textContent = kind < 0 ? 'Showing all questions' : 'Showing ' + kinds[kind];
    });
    function pick(e) { var m = e.target.closest('.m'); if (m) show(Number(m.dataset.i)); }
    plot.addEventListener('pointerover', pick);
    plot.addEventListener('click', pick);
    plot.addEventListener('pointerleave', function (e) { if (e.pointerType === 'mouse' && document.activeElement !== plot) show(-1); });
    plot.setAttribute('tabindex', '0');
    plot.setAttribute('role', 'slider');
    plot.setAttribute('aria-label', 'Questions, use the arrow keys');
    plot.setAttribute('aria-valuemin', '1');
    plot.setAttribute('aria-valuemax', String(total));
    plot.setAttribute('aria-valuenow', '1');
    plot.addEventListener('focus', function () { if (hot < 0 && plot.matches(':focus-visible')) show(0); });
    plot.addEventListener('blur', function () { show(-1); });
    plot.addEventListener('keydown', function (e) {
      var step = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1, PageUp: PER_KIND, PageDown: -PER_KIND }[e.key];
      var q = e.key === 'Home' ? 0 : e.key === 'End' ? total - 1 : step ? Math.max(0, Math.min(total - 1, Math.max(hot, 0) + step)) : -1;
      if (e.key === 'Escape') show(-1);
      if (q >= 0) { e.preventDefault(); show(q); }
    });
    var by0 = root.querySelector('.arr input:checked');
    by = !!by0 && by0.value === 'kind';
    place();
  }

  all(document, '.cmp').forEach(function (root) {
    marks(root);
    if (!('IntersectionObserver' in window) || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    root.classList.add('wait');
    var seen = new IntersectionObserver(function (entries) {
      if (!entries.some(function (e) { return e.isIntersecting; })) return;
      seen.disconnect();
      root.classList.add('go');
      root.classList.remove('wait');
      setTimeout(function () { root.classList.remove('go'); }, 1400);
    }, { threshold: 0.3 });
    seen.observe(root.querySelector('.plot'));
  });
});
