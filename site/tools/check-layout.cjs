// Layout check of the generated site (not run in CI): serves the output
// folder on 127.0.0.1, opens the pages at 1440, 1100, 900 and 390 px wide in
// light and dark, and fails on horizontal overflow. The home page's first
// screen must hold the main button, the trace and the result under it at
// 1440 x 900 and at 390 x 844; the hero clip must play over the trace in the
// page's theme and for its width, cover it exactly, and pause with its
// button; with reduced motion, Save-Data or a slow connection nothing of it
// is loaded. On /features/ the map's cards must be of equal width in every
// row and on one grid of columns. The screenshot lightbox must open the
// variant that was clicked, first as the WebP preview, then as the full PNG,
// close on Esc and return focus (1440 and 390). The header theme switch
// (System / Light / Dark) must set the theme before the body is drawn, be
// remembered across a reload and return to the system theme. Screenshots go
// to the folder given as the second argument (keep it out of Git).
//
//   node tools/check-layout.cjs DIST_DIR SHOTS_DIR
'use strict';
const fs = require('fs');
const http = require('http');
const path = require('path');
const { chromium } = require('playwright');

const [dist, shots] = process.argv.slice(2);
if (!dist || !shots) {
  console.error('usage: node tools/check-layout.cjs DIST_DIR SHOTS_DIR');
  process.exit(2);
}
fs.mkdirSync(shots, { recursive: true });
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.png': 'image/png', '.txt': 'text/plain', '.webp': 'image/webp', '.webm': 'video/webm', '.mp4': 'video/mp4' };

const server = http.createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  if (p.endsWith('/')) p += 'index.html';
  const file = path.join(dist, path.normalize(p));
  if (!file.startsWith(path.resolve(dist)) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
    res.writeHead(404, { 'content-type': 'text/html' });
    res.end(fs.readFileSync(path.join(dist, '404.html')));
    return;
  }
  res.writeHead(200, { 'content-type': types[path.extname(file)] || 'application/octet-stream' });
  res.end(fs.readFileSync(file));
});

const features = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'content', 'features.json'), 'utf8')).pages
  .map((p) => ['feature-' + p.url.split('/').filter(Boolean).pop(), p.url]);
const pages = [['home', '/'], ['features', '/features/'], ...features, ['status', '/status/'], ['docs', '/docs/evidence/link-precision/'], ['adr', '/docs/adr/0091-project-website/'], ['download', '/download/'],
  ...(fs.existsSync(path.join(dist, 'how-we-measured', 'index.html')) ? [['measured', '/how-we-measured/']] : [])];
// The page whose first screenshot the lightbox check opens.
const lightboxPage = 'feature-cli-and-mcp';

// Records data-theme when <body> first appears, before anything is drawn:
// a stored choice must already be applied then (no flash).
const recordThemeAtBody = () => {
  new MutationObserver((_, o) => {
    if (document.body) {
      window.__themeAtBody = document.documentElement.getAttribute('data-theme');
      o.disconnect();
    }
  }).observe(document, { childList: true, subtree: true });
};

// The theme of the page as drawn: the body's background luminance.
const pageTheme = () => {
  const m = getComputedStyle(document.body).backgroundColor.match(/\d+/g).map(Number);
  return (0.299 * m[0] + 0.587 * m[1] + 0.114 * m[2]) > 128 ? 'light' : 'dark';
};

// The hero clip's state: what the video element loaded, whether it shows,
// and whether it covers the trace.
const heroClip = () => {
  const v = document.querySelector('.clip video');
  if (!v) return null;
  const t = document.querySelector('.trace').getBoundingClientRect(), r = v.getBoundingClientRect();
  return { sources: [...v.querySelectorAll('source')].map((x) => x.type), src: (v.currentSrc || '').split('/').pop(), hidden: v.hidden, paused: v.paused, ratio: v.videoWidth ? v.videoWidth / v.videoHeight : 0, trace: t.width / t.height, covers: Math.abs(t.width - r.width) < 2 && Math.abs(t.height - r.height) < 2 };
};
const widths = [[1440, 900], [1100, 900], [900, 900], [390, 844]];

server.listen(0, '127.0.0.1', async () => {
  const base = `http://127.0.0.1:${server.address().port}`;
  const browser = await chromium.launch();
  const failures = [];
  for (const scheme of ['light', 'dark']) {
    for (const [w, h] of widths) {
      const ctx = await browser.newContext({ viewport: { width: w, height: h }, deviceScaleFactor: 2, colorScheme: scheme });
      await ctx.addInitScript(recordThemeAtBody);
      const page = await ctx.newPage();
      for (const [name, url] of pages) {
        await page.goto(base + url, { waitUntil: 'load' });
        const m = await page.evaluate(() => {
          const el = document.scrollingElement;
          return { sw: el.scrollWidth, iw: window.innerWidth };
        });
        const tag = `${name}-${w}-${scheme}`;
        const status = [];
        if (m.sw > m.iw) {
          failures.push(`${tag}: horizontal overflow (${m.sw} > ${m.iw})`);
          status.push('OVERFLOW');
        }
        if (name === 'home') {
          const t = await page.evaluate(pageTheme);
          if (t !== scheme) failures.push(`${tag}: page drawn ${t}, system ${scheme}`);
          // The first screen, without the band of a preview build.
          const f = await page.evaluate(() => {
            const note = document.querySelector('.preview-note');
            const up = note ? note.getBoundingClientRect().height : 0;
            const end = (q) => { const e = document.querySelector(q); return e ? Math.round(e.getBoundingClientRect().bottom - up) : 0; };
            return { button: end('#cta-primary'), trace: end('.trace'), result: end('.duel') };
          });
          if ((w === 1440 || w === 390) && Object.values(f).some((y) => !y || y > h)) failures.push(`${tag}: below the first screen of ${h} px: ${JSON.stringify(f)}`);
          status.push(`ends ${JSON.stringify(f)} of ${h}`);
          if (await page.evaluate(() => !!document.querySelector('.clip video'))) {
            await page.waitForFunction(() => !document.querySelector('.clip video').hidden, null, { timeout: 15000 }).catch(() => {});
            let c = await page.evaluate(heroClip);
            const file = `hero-${scheme}${w <= 760 ? '-narrow' : ''}.webm`;
            if (c.sources.join(',') !== 'video/webm,video/mp4' || c.src !== file || c.hidden || c.paused || !c.covers) failures.push(`${tag}: hero clip ${JSON.stringify(c)}, want ${file}`);
            await page.locator('.clip-btn').focus();
            await page.keyboard.press('Enter');
            c = await page.evaluate(heroClip);
            if (!c.paused || c.hidden) failures.push(`${tag}: the button does not pause the clip ${JSON.stringify(c)}`);
            status.push(`clip ${c.src}, ratio ${c.ratio.toFixed(3)} on ${c.trace.toFixed(3)}`);
          }
        }
        if (name === 'features') {
          const cards = await page.evaluate(() => [...document.querySelectorAll('.acard')].map((c) => Math.round(c.getBoundingClientRect().width)));
          if (!cards.length || cards.some((c) => Math.abs(c - cards[0]) > 1)) failures.push(`${tag}: map cards of unequal width ${cards}`);
          // Every card lines up with a card column of the first group; two
          // groups side by side keep a wider gap between them than between
          // their cards, and each header starts over its own first card.
          const g = await page.evaluate(() => {
            const box = (e) => e.getBoundingClientRect();
            return [...document.querySelectorAll('.agroup')].map((a) => ({
              title: Math.round(box(a.querySelector('.agroup-t')).left),
              cards: [...a.querySelectorAll('.acard')].map((c) => ({ l: Math.round(box(c).left), r: Math.round(box(c).right), t: Math.round(box(c).top) })),
            }));
          });
          const cols = g[0].cards.map((c) => c.l);
          for (const gr of g) {
            for (const c of gr.cards) if (!cols.some((x) => Math.abs(x - c.l) <= 1)) failures.push(`${tag}: map card at x ${c.l} off the grid ${cols}`);
            if (gr.cards.length && Math.abs(gr.title - gr.cards[0].l) > 1) failures.push(`${tag}: map header at x ${gr.title}, its first card at ${gr.cards[0].l}`);
          }
          for (let i = 1; i < g.length; i++) {
            const a = g[i - 1].cards, b = g[i].cards;
            if (!a.length || !b.length || Math.abs(a[0].t - b[0].t) > 1) continue;
            const pair = b[0].l - a[a.length - 1].r;
            const inner = a.length > 1 ? a[1].l - a[0].r : 0;
            if (pair <= inner) failures.push(`${tag}: groups side by side ${pair} px apart, cards ${inner} px`);
          }
          status.push(`${cards.length} cards of ${cards[0]} px`);
        }
        if (name === lightboxPage && (w === 1440 || w === 390)) {
          // The lightbox: opens on a feature screenshot, in the variant
          // that was clicked, first as the WebP preview, then as the full
          // PNG; Esc closes it and focus returns to the link.
          const zoom = page.locator('a.zoom:visible').first();
          await zoom.scrollIntoViewIfNeeded();
          const href = await zoom.getAttribute('href');
          const preview = await zoom.getAttribute('data-preview');
          // Hold the full PNGs back a moment, as a slow network would, so
          // the preview step can be seen.
          const slow = async (route) => { await new Promise((r) => setTimeout(r, 1500)); await route.continue(); };
          await page.route('**/media/*.png', slow);
          await zoom.click();
          await page.waitForSelector('dialog.lightbox[open]');
          const first = await page.evaluate(() => document.querySelector('dialog.lightbox img').getAttribute('src'));
          if (first !== preview || !first.endsWith('-1800w.webp')) failures.push(`${tag}: lightbox opened on ${first}, want the preview ${preview}`);
          await page.waitForFunction((h) => { const i = document.querySelector('dialog.lightbox img'); return i && i.getAttribute('src') === h && i.complete && i.naturalWidth > 0; }, href);
          await page.unroute('**/media/*.png', slow);
          const shown = await page.evaluate(() => document.querySelector('dialog.lightbox img').getAttribute('src'));
          const want = scheme === 'light' ? '-dark' : '-light';
          if (shown !== href || !shown.includes(want)) failures.push(`${tag}: lightbox shows ${shown} for the thumbnail ${href}`);
          status.push(`lightbox ${path.basename(first)} then ${path.basename(shown)}`);
          await page.screenshot({ path: path.join(shots, `${tag}-lightbox.png`) });
          await page.keyboard.press('Escape');
          const lb = await page.evaluate(() => ({
            open: !!document.querySelector('dialog.lightbox[open]'),
            focus: document.activeElement && document.activeElement.classList.contains('zoom'),
          }));
          if (lb.open) failures.push(`${tag}: Esc did not close the lightbox`);
          if (!lb.focus) failures.push(`${tag}: focus did not return to the screenshot link`);
          status.push(`lightbox open/Esc ${lb.open ? 'FAILED' : 'ok'}, focus ${lb.focus ? 'returned' : 'LOST'}`);
          await page.evaluate(() => window.scrollTo(0, 0));
        }
        await page.screenshot({ path: path.join(shots, `${tag}-fold.png`) });
        await page.screenshot({ path: path.join(shots, `${tag}-full.png`), fullPage: true });
        console.log(`${tag}: scrollWidth ${m.sw} / ${m.iw}${status.length ? '; ' + status.join('; ') : ''}`);
      }
      if (w === 1440 || w === 390) {
        // The theme switch: pick the theme opposite to the system's, check
        // the page and the screenshots follow it, that it is applied before
        // the body after a reload, then go back to System.
        const tag = `switch-${w}-${scheme}`;
        const other = scheme === 'light' ? 'dark' : 'light';
        await page.goto(base + '/', { waitUntil: 'load' });
        const sw = page.locator('.theme');
        if (!(await sw.isVisible())) failures.push(`${tag}: the theme switch is not visible`);
        await page.click(`[data-theme-choice="${other}"]`);
        let r = await page.evaluate(() => ({ attr: document.documentElement.getAttribute('data-theme') }));
        r.page = await page.evaluate(pageTheme);
        if (r.attr !== other || r.page !== other) failures.push(`${tag}: after ${other}: ${JSON.stringify(r)}`);
        await page.screenshot({ path: path.join(shots, `${tag}-${other}.png`) });
        await page.reload({ waitUntil: 'load' });
        const atBody = await page.evaluate(() => window.__themeAtBody);
        const pressed = await page.getAttribute(`[data-theme-choice="${other}"]`, 'aria-pressed');
        if (atBody !== other) failures.push(`${tag}: after a reload data-theme was ${atBody} when the body appeared`);
        if (pressed !== 'true') failures.push(`${tag}: the ${other} button is not pressed after a reload`);
        await page.click('[data-theme-choice="system"]');
        const back = await page.evaluate(() => ({ attr: document.documentElement.getAttribute('data-theme'), stored: localStorage.getItem('graphvein-theme') }));
        const backPage = await page.evaluate(pageTheme);
        if (back.attr !== null || back.stored !== null || backPage !== scheme) failures.push(`${tag}: System did not restore the system theme: ${JSON.stringify(back)} ${backPage}`);
        console.log(`${tag}: ${other} ok=${r.attr === other}, reload at body ${atBody}, back to system ${backPage}`);
      }
      await ctx.close();
    }
  }
  // A reader who asks for reduced motion, or whose browser asks to save
  // data, gets the trace only: no video source is added or fetched.
  for (const [label, opts, init] of [
    ['reduced-motion', { reducedMotion: 'reduce' }, null],
    ['save-data', {}, () => Object.defineProperty(navigator, 'connection', { value: { saveData: true, effectiveType: '4g' } })],
    ['slow-3g', {}, () => Object.defineProperty(navigator, 'connection', { value: { saveData: false, effectiveType: '3g' } })],
  ]) {
    const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: 'light', ...opts });
    if (init) await ctx.addInitScript(init);
    const page = await ctx.newPage();
    const fetched = [];
    page.on('request', (q) => { if (/\.(webm|mp4)$/.test(q.url())) fetched.push(q.url()); });
    await page.goto(base + '/', { waitUntil: 'load' });
    await page.waitForTimeout(500);
    const c = await page.evaluate(heroClip);
    if (c && (c.sources.length || !c.hidden || fetched.length)) failures.push(`home-${label}: hero clip loaded ${JSON.stringify(c)} ${fetched}`);
    console.log(`home-${label}: ${c ? `trace only=${!c.sources.length && c.hidden && !fetched.length}` : 'no clip'}`);
    await ctx.close();
  }
  await browser.close();
  server.close();
  if (failures.length) {
    console.error('FAIL\n' + failures.join('\n'));
    process.exit(1);
  }
  console.log('layout check passed');
});
