// Layout check of the generated site (not run in CI): serves the output
// folder on 127.0.0.1, opens the pages at 1440, 1100, 900 and 390 px wide in
// light and dark, and fails on horizontal overflow or when the primary
// call to action is not in the first screen at 1440 x 900, or when the
// screenshot lightbox does not open, close on Esc and return focus
// (1440 and 390). It also checks that screenshots show in the theme
// opposite to the page's, that the lightbox opens the variant that was
// clicked, and that the header theme switch (System / Light / Dark) sets
// the theme before the body is drawn, is remembered across a reload and
// returns to the system theme. On the home page the hero must load at
// once as WebP, the map's cards must be of equal width in every row and
// on one grid of columns (groups side by side further apart than their
// cards, each header over its own cards), and the "What it reads" table
// must sit in the map's column;
// on a feature page the lightbox must show the WebP preview first and
// then the full PNG. Screenshots go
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
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.png': 'image/png', '.txt': 'text/plain', '.webp': 'image/webp' };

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
const pages = [['home', '/'], ...features, ['docs', '/docs/evidence/link-precision/'], ['adr', '/docs/adr/0091-project-website/'], ['download', '/download/']];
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

// The theme variant of the visible hero screenshot; "clip" for a hero
// clip, whose poster and video have one theme.
const heroVariant = () => {
  const imgs = [...document.querySelectorAll('.hero img')].filter((i) => i.offsetParent !== null);
  if (imgs.length !== 1) return 'visible: ' + imgs.length;
  if (document.querySelector('.hero .hero-clip')) return 'clip';
  return imgs[0].getAttribute('src').includes('-dark') ? 'dark' : 'light';
};
// The hero clip's state: the sources site.js added and what the video
// element loaded.
const heroClip = () => {
  const v = document.querySelector('.hero-clip video');
  if (!v) return null;
  return { sources: [...v.querySelectorAll('source')].map((x) => x.type), src: (v.currentSrc || '').split('/').pop(), hidden: v.hidden };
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
          const cta = document.getElementById('cta-primary');
          const r = cta && cta.getBoundingClientRect();
          return { sw: el.scrollWidth, iw: window.innerWidth, cta: r ? { top: r.top, bottom: r.bottom } : null };
        });
        const tag = `${name}-${w}-${scheme}`;
        const status = [];
        if (m.sw > m.iw) {
          failures.push(`${tag}: horizontal overflow (${m.sw} > ${m.iw})`);
          status.push('OVERFLOW');
        }
        if (name === 'home' && w === 1440) {
          if (!m.cta || m.cta.bottom > h) failures.push(`${tag}: primary call to action below the fold`);
          status.push(`cta bottom ${m.cta ? Math.round(m.cta.bottom) : 'none'} of ${h}`);
        }
        if (name === 'home') {
          const t = await page.evaluate(pageTheme);
          const v = await page.evaluate(heroVariant);
          const want = scheme === 'light' ? 'dark' : 'light';
          if (t !== scheme) failures.push(`${tag}: page drawn ${t}, system ${scheme}`);
          if (v !== want && v !== 'clip') failures.push(`${tag}: hero screenshot ${v}, want ${want} on a ${scheme} page`);
          if (v === 'clip') {
            // Motion, data and connection allow it here: WebM, then MP4,
            // and the video plays over the poster.
            await page.waitForFunction(() => { const x = document.querySelector('.hero-clip video'); return x && !x.hidden; }, null, { timeout: 15000 }).catch(() => {});
            const c = await page.evaluate(heroClip);
            if (!c || c.sources.join(',') !== 'video/webm,video/mp4' || !c.src.endsWith('.webm') || c.hidden) failures.push(`${tag}: hero clip ${JSON.stringify(c)}`);
            status.push(`clip ${c ? c.src : 'none'}`);
          }
          status.push(`page ${t}, hero ${v}`);
        }
        if (name === 'home') {
          // The hero loads at once, as WebP; the map's cards have one width.
          await page.waitForFunction(() => [...document.querySelectorAll('.hero img')].some((i) => i.offsetParent && i.complete && i.naturalWidth > 0));
          const hero = await page.evaluate(() => {
            const i = [...document.querySelectorAll('.hero img')].find((x) => x.offsetParent);
            return { loading: i.loading, src: i.currentSrc.split('/').pop() };
          });
          if (hero.loading === 'lazy' || !hero.src.endsWith('.webp')) failures.push(`${tag}: hero ${JSON.stringify(hero)}`);
          const cards = await page.evaluate(() => [...document.querySelectorAll('#answers .acard')].map((c) => Math.round(c.getBoundingClientRect().width)));
          if (!cards.length || cards.some((c) => Math.abs(c - cards[0]) > 1)) failures.push(`${tag}: map cards of unequal width ${cards}`);
          status.push(`hero ${hero.src}, ${cards.length} cards ${cards[0]} px`);
          // Every card lines up with a card column of the first group; two
          // groups side by side keep a wider gap between them than between
          // their cards, and each header starts over its own first card.
          // The reads table sits in the same column as the map.
          const g = await page.evaluate(() => {
            const box = (e) => e.getBoundingClientRect();
            const groups = [...document.querySelectorAll('#answers .agroup')].map((a) => ({
              title: Math.round(box(a.querySelector('.agroup-t')).left),
              cards: [...a.querySelectorAll('.acard')].map((c) => ({ l: Math.round(box(c).left), r: Math.round(box(c).right), t: Math.round(box(c).top) })),
            }));
            const map = box(document.querySelector('#answers .agroups'));
            const table = box(document.querySelector('.rmatrix'));
            return { groups, map: [Math.round(map.left), Math.round(map.width)], table: [Math.round(table.left), Math.round(table.width)] };
          });
          const cols = g.groups[0].cards.map((c) => c.l);
          for (const gr of g.groups) {
            for (const c of gr.cards) if (!cols.some((x) => Math.abs(x - c.l) <= 1)) failures.push(`${tag}: map card at x ${c.l} off the grid ${cols}`);
            if (gr.cards.length && Math.abs(gr.title - gr.cards[0].l) > 1) failures.push(`${tag}: map header at x ${gr.title}, its first card at ${gr.cards[0].l}`);
          }
          let sideBySide = 0;
          for (let i = 1; i < g.groups.length; i++) {
            const a = g.groups[i - 1].cards, b = g.groups[i].cards;
            if (!a.length || !b.length || Math.abs(a[0].t - b[0].t) > 1) continue;
            sideBySide++;
            const pair = b[0].l - a[a.length - 1].r;
            const inner = a.length > 1 ? a[1].l - a[0].r : 0;
            if (pair <= inner) failures.push(`${tag}: groups side by side ${pair} px apart, cards ${inner} px`);
          }
          if (Math.abs(g.table[0] - g.map[0]) > 1 || Math.abs(g.table[1] - g.map[1]) > 1) failures.push(`${tag}: reads table at ${g.table}, map at ${g.map}`);
          status.push(`map on ${new Set(cols).size} columns, ${sideBySide} groups side by side, table ${g.table[1]} px as the map`);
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
        if (name === 'home') {
          await page.locator('#answers').screenshot({ path: path.join(shots, `${tag}-map.png`) });
          await page.locator('.reads').screenshot({ path: path.join(shots, `${tag}-reads.png`) });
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
        r.hero = await page.evaluate(heroVariant);
        if (r.attr !== other || r.page !== other || (r.hero !== scheme && r.hero !== 'clip')) failures.push(`${tag}: after ${other}: ${JSON.stringify(r)}`);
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
  // data, gets the poster only: no video source is added or fetched.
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
    console.log(`home-${label}: ${c ? `poster only=${!c.sources.length && c.hidden && !fetched.length}` : 'no clip'}`);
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
