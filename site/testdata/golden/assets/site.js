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

// 3. Hero clip. The home hero shows its poster image at once; this adds
// the clip's sources (WebM first, then MP4) and plays it over the poster
// only when the reader has not asked for reduced motion, the browser does
// not ask to save data, and the connection is not slow (2g or 3g). A clip
// that fails to load leaves the poster. Without this script, or when any
// of these says no, the poster is all that loads.
(function () {
  function allowed() {
    if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return false;
    var c = navigator.connection;
    if (c && (c.saveData || /(^|-)2g$|^3g$/.test(c.effectiveType || ''))) return false;
    return true;
  }

  function setup() {
    var video = document.querySelector('.hero-clip video[data-webm]');
    if (!video || !allowed()) return;
    var types = [['data-webm', 'video/webm'], ['data-mp4', 'video/mp4']];
    for (var i = 0; i < types.length; i++) {
      var src = video.getAttribute(types[i][0]);
      if (!/^\/(?!\/)[A-Za-z0-9._\/-]+\.(?:webm|mp4)$/.test(src || '')) continue;
      var source = document.createElement('source');
      source.src = src;
      source.type = types[i][1];
      video.appendChild(source);
    }
    video.addEventListener('playing', function () {
      video.hidden = false;
      video.closest('figure').classList.add('playing');
    });
    video.preload = 'auto';
    video.load();
    var p = video.play();
    if (p && p.catch) p.catch(function () {});
    // A reader who later asks for reduced motion gets the poster back.
    if (window.matchMedia) {
      var q = window.matchMedia('(prefers-reduced-motion: reduce)');
      var stop = function () {
        if (!q.matches) return;
        video.pause();
        video.hidden = true;
        video.closest('figure').classList.remove('playing');
      };
      if (q.addEventListener) q.addEventListener('change', stop);
    }
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', setup);
  else setup();
})();
