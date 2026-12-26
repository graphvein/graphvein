// The site's one first-party script (no inline scripts: the content
// security policy allows only 'self').
//
// 1. Theme. The page follows the system theme unless the reader picks
//    Light or Dark in the header; the choice is kept per browser in
//    localStorage and read back here. This file is loaded in <head>
//    without defer, so data-theme is set before the body is drawn and the
//    page does not flash in the wrong theme. Without the script, or
//    without storage, the page follows the system.
(function () {
  var KEY = 'graphvein-theme';
  var root = document.documentElement;

  function stored() {
    try {
      var v = window.localStorage.getItem(KEY);
      return v === 'light' || v === 'dark' ? v : 'system';
    } catch (e) {
      return 'system';
    }
  }

  function save(choice) {
    try {
      if (choice === 'system') window.localStorage.removeItem(KEY);
      else window.localStorage.setItem(KEY, choice);
    } catch (e) {
      // Storage refused (private mode, blocked site data): the choice
      // holds for this page only.
    }
  }

  function apply(choice) {
    if (choice === 'light' || choice === 'dark') root.setAttribute('data-theme', choice);
    else root.removeAttribute('data-theme');
    var buttons = document.querySelectorAll('[data-theme-choice]');
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute('aria-pressed', String(buttons[i].getAttribute('data-theme-choice') === choice));
    }
  }

  apply(stored());

  function setup() {
    var group = document.querySelector('.theme');
    if (!group) return;
    apply(stored());
    group.hidden = false;
    group.addEventListener('click', function (e) {
      var button = e.target.closest && e.target.closest('[data-theme-choice]');
      if (!button) return;
      var choice = button.getAttribute('data-theme-choice');
      save(choice);
      apply(choice);
    });
    // Another tab of the site changed the choice.
    window.addEventListener('storage', function (e) {
      if (e.key === KEY || e.key === null) apply(stored());
    });
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', setup);
  else setup();
})();

// 2. Screenshot lightbox. Opens a feature screenshot in a lightbox: the
// whole image over a dark backdrop, in the same theme variant as the
// thumbnail that was clicked. It shows the largest WebP copy at once (the
// link's data-preview) and swaps in the full-resolution PNG when that has
// loaded. Closes on Esc, the close
// button or a click outside the image, and returns focus to the link that
// opened it. Without this script each screenshot is a plain link to the
// image.
(function () {
  if (typeof HTMLDialogElement !== 'function') return;
  var dialog = null;
  var opener = null;

  function build() {
    dialog = document.createElement('dialog');
    dialog.className = 'lightbox';
    dialog.setAttribute('aria-modal', 'true');
    dialog.setAttribute('aria-label', 'Screenshot');
    var close = document.createElement('button');
    close.type = 'button';
    close.className = 'lb-close';
    close.textContent = 'Close';
    close.addEventListener('click', function () { dialog.close(); });
    var fig = document.createElement('figure');
    var img = document.createElement('img');
    var cap = document.createElement('figcaption');
    fig.appendChild(img);
    fig.appendChild(cap);
    var state = document.createElement('p');
    state.className = 'lb-state';
    state.setAttribute('aria-live', 'polite');
    dialog.appendChild(close);
    dialog.appendChild(state);
    dialog.appendChild(fig);
    dialog.addEventListener('click', function (e) {
      if (e.target === dialog || e.target === fig) dialog.close();
    });
    dialog.addEventListener('close', function () {
      if (opener) opener.focus();
    });
    document.body.appendChild(dialog);
  }

  // imageURL returns a link's image address if it is one of the site's
  // own images (a path on this site ending in .png or .webp, made only of
  // letters, digits, '.', '_', '-' and '/'), else ''. The lightbox never
  // loads an address read from the page that could name a script, another
  // site or markup; such a link opens as a plain link.
  function imageURL(value) {
    if (!value || !/^\/(?!\/)[A-Za-z0-9._\/-]+\.(?:png|webp)$/.test(value)) return '';
    return encodeURI(value);
  }

  document.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var link = e.target.closest && e.target.closest('a.zoom');
    if (!link) return;
    var full = imageURL(link.getAttribute('href'));
    if (!full) return;
    var preview = imageURL(link.getAttribute('data-preview'));
    e.preventDefault();
    if (!dialog) build();
    opener = link;
    var thumb = link.querySelector('img');
    var img = dialog.querySelector('img');
    var state = dialog.querySelector('.lb-state');
    img.src = preview || full;
    state.textContent = '';
    if (preview) {
      state.textContent = 'Loading full quality…';
      var hi = new Image();
      hi.onload = function () {
        // Unless the lightbox was closed or opened on another screenshot.
        if (opener === link && dialog.open) {
          img.src = full;
          state.textContent = '';
        }
      };
      hi.src = full;
    }
    img.alt = thumb ? thumb.alt : '';
    var fig = link.closest('figure');
    var caption = fig && fig.querySelector('figcaption');
    dialog.querySelector('figcaption').textContent = caption ? caption.textContent : '';
    dialog.showModal();
    dialog.querySelector('.lb-close').focus();
  });
})();

// 3. Hero clip. The first screen shows the clip's first frame as part of
// the page. When the page has loaded, this plays the clip over it, in the
// page's theme and for its width (data-light-webm, data-darknarrow-mp4 and
// so on; WebM first, then MP4), unless the reader asked for reduced motion,
// the browser asks to save data, or the connection is slow (2g or 3g). A
// button pauses it. A clip that fails to load leaves the picture.
(function () {
  function query(q) { return window.matchMedia ? window.matchMedia(q) : { matches: false }; }
  var reduced = query('(prefers-reduced-motion: reduce)');
  var dark = query('(prefers-color-scheme: dark)');
  var narrow = query('(max-width: 760px)');

  function allowed() {
    if (reduced.matches) return false;
    var c = navigator.connection;
    return !(c && (c.saveData || /(^|-)2g$|^3g$/.test(c.effectiveType || '')));
  }

  function setup() {
    var video = document.querySelector('.clip video');
    if (!video) return;
    var box = video.parentNode;
    var button = box.querySelector('.clip-btn');
    var name = button.querySelector('span');
    var shown = '';
    var paused = false;

    function hide() {
      video.pause();
      video.hidden = true;
      button.hidden = true;
      box.classList.remove('playing');
    }

    function choose() {
      if (!allowed()) { hide(); shown = ''; return; }
      var set = document.documentElement.getAttribute('data-theme') || (dark.matches ? 'dark' : 'light');
      if (narrow.matches) set += 'narrow';
      if (set === shown) return;
      shown = set;
      hide();
      while (video.firstChild) video.removeChild(video.firstChild);
      ['webm', 'mp4'].forEach(function (type) {
        var src = video.getAttribute('data-' + set + '-' + type);
        if (!/^\/(?!\/)[A-Za-z0-9._\/-]+\.(?:webm|mp4)$/.test(src || '')) return;
        var source = document.createElement('source');
        source.src = src;
        source.type = 'video/' + type;
        video.appendChild(source);
      });
      video.preload = 'auto';
      video.load();
      play();
    }

    function play() {
      if (paused) { button.hidden = false; return; }
      var p = video.play();
      if (p && p.catch) p.catch(function () {});
    }

    function label() {
      box.classList.toggle('paused', paused);
      name.textContent = paused ? 'Play the clip' : 'Pause the clip';
    }

    video.addEventListener('playing', function () {
      video.hidden = false;
      button.hidden = false;
      box.classList.add('playing');
    });
    button.addEventListener('click', function () {
      paused = !paused;
      if (paused) video.pause(); else play();
      label();
    });
    [reduced, dark, narrow].forEach(function (q) { if (q.addEventListener) q.addEventListener('change', choose); });
    if (window.MutationObserver) new MutationObserver(choose).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    choose();
  }

  if (document.readyState === 'complete') setup();
  else window.addEventListener('load', setup);
})();
