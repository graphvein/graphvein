// Films the hero clip: the first screen's picture (content/home.json,
// trace), three close-ups of the app on the same route, and the picture
// again, so that it loops. Used by pictures.cjs; not run on its own.
//
// Every frame is drawn from two things: the trace of the built home page,
// so that the clip starts on exactly what the page shows, and screenshots
// of the running app at the size the clip needs. A close-up is a part of
// one screenshot; where it moves, a camera moves over the screenshot. No
// pointer, no waiting and no empty view can get into the clip.
//
// Six variants: light and dark, each for the first screen's wide and narrow
// layout (WebM and MP4) and for the README (animated WebP, the trace lying).
'use strict';
const cp = require('child_process');
const fs = require('fs');
const path = require('path');

const FPS = 30;
const FADE = 0.35; // seconds between two scenes
// How long each scene stands, without the fades.
const HOLD = { trace: 2.8, callers: 3.3, handler: 3.3, impact: 3.3 };

// The layouts. w is the width of the picture in CSS pixels; the clip has
// twice as many. page is the width of the page around it, which decides
// the trace's layout.
const LAYOUTS = {
  wide: { w: 640, page: 1440 },
  narrow: { w: 358, page: 390 },
  readme: { w: 860, page: 1000, lying: true },
};

// The README's trace, lying: names only, from left to right.
const LYING = `
.trace.lying { border: 1px solid var(--line); }
.lying figcaption { height: 42px; padding: 0 20px; }
.lying ol { padding: 40px 0 20px; display: flex; gap: 28px; align-items: center; justify-content: center; }
.lying .stop { display: block; flex: none; }
.lying .stop .k { position: absolute; bottom: 100%; left: 0; margin: 0 0 6px; }
.lying .box { padding: 9px 13px; }
.lying .box b { font-size: 16px; white-space: nowrap; }
.lying .box small { display: none; }
.lying .stop:not(:last-child)::after { left: 100%; top: calc(50% - 1px); width: 28px; height: 2px; }
.lying .stop:nth-last-child(2)::after { width: 14px; }
.lying .stop .mark { left: calc(100% - 36px); top: calc(100% + 6px); height: auto; width: 100px; justify-content: center; }
.lying .tables { grid-template-columns: 1fr; gap: 10px; }
.lying .tables::before { left: -14px; top: 25%; bottom: 25%; height: auto; width: 14px; border-width: 2px 0 2px 2px; }
`;

const STAGE = `
html, body { margin: 0; background: var(--bg); }
#stage { position: relative; overflow: hidden; }
#stage .trace { border-radius: 0; box-shadow: none; position: absolute; inset: 0; }
#stage .window { position: relative; overflow: hidden; }
#stage .window img { max-width: none; height: auto; position: absolute; left: 0; top: 0; transform-origin: 0 0; display: block; }
`;

// check compares the trace of home.json with the index: every name, line
// and mark must be what the app says about the route.
async function check(json, trace) {
  const [, call, route, handler] = trace.stops;
  const problems = [];
  const want = (ok, what) => { if (!ok) problems.push(what); };
  const at = (n) => `${n.file}:${n.span.start_line}`;
  const list = await json('/api/v0/api/endpoints');
  const e = list.transports.flatMap((t) => t.endpoints).find((x) => `${x.method} ${x.path}` === `${route.verb} ${route.name}`);
  if (!e) throw new Error(`the index has no route ${route.verb} ${route.name}`);
  const d = await json(`/api/v0/api/endpoint?id=${encodeURIComponent(e.id)}`);
  const c = d.callers.find((x) => at(x.node).endsWith(call.at));
  want(c, `no caller at ${call.at}`);
  const text = JSON.stringify(c || {});
  want(text.includes(call.name), `the caller is not in ${call.name}`);
  const confidence = c && (c.edge || c.edges[0]).confidence;
  want(call.mark === `Inferred · ${confidence}`, `the call's link has ${confidence}, the trace says ${call.mark}`);
  want(d.handler.node && d.handler.node.name === handler.name && at(d.handler.node).endsWith(handler.at), `the handler is ${d.handler.node && `${d.handler.node.name} ${at(d.handler.node)}`}`);
  return { line: call.at.split(':').pop(), handlerLine: handler.at.split(':').pop(), route: e.id, handler: d.handler.node.identity, problems };
}

// easeInOut keeps a camera move calm.
const ease = (x) => (x < 0.5 ? 2 * x * x : 1 - ((-2 * x + 2) ** 2) / 2);

// shotOf opens a view of the app and returns a screenshot with the camera's
// boxes in CSS pixels of that page.
async function shotOf(browser, base, theme, view, open, boxes) {
  const context = await browser.newContext({ viewport: { width: view.width, height: view.height }, deviceScaleFactor: view.scale, colorScheme: theme, reducedMotion: 'reduce' });
  try {
    await context.addInitScript(`try {
      localStorage.setItem('graphvein.theme.v1', ${JSON.stringify(theme)});
      localStorage.setItem('graphvein.labels.v1', 'plain');
      localStorage.setItem('graphvein.labels-banner.v1', 'dismissed');
    } catch (e) { /* storage blocked: the app's defaults */ }`);
    const page = await context.newPage();
    const settle = async (ms = 600) => {
      await page.waitForLoadState('networkidle').catch(() => {});
      await page.waitForFunction(() => document.querySelectorAll('.animate-pulse, [aria-busy="true"]').length === 0, null, { timeout: 60000 });
      await page.waitForTimeout(ms);
    };
    await page.goto(base + open.hash, { waitUntil: 'load' });
    await settle();
    if (open.steps) await open.steps(page, settle);
    await page.mouse.move(1, 1);
    await settle();
    const at = await boxes(page);
    // Only what the camera passes is kept, in its own coordinates.
    const h = view.ratio;
    const x = Math.max(0, Math.floor(Math.min(at.from.x, at.to.x))), y = Math.max(0, Math.floor(Math.min(at.from.y, at.to.y)));
    const clip = { x, y, width: Math.min(view.width, Math.ceil(Math.max(at.from.x + at.from.w, at.to.x + at.to.w))) - x, height: Math.min(view.height, Math.ceil(Math.max(at.from.y + at.from.w * h, at.to.y + at.to.w * h))) - y };
    const move = (c) => ({ x: c.x - x, y: c.y - y, w: c.w });
    return { png: await page.screenshot({ clip }), width: clip.width, from: move(at.from), to: move(at.to) };
  } finally {
    await context.close();
  }
}

const boxOf = async (locator) => {
  const b = await locator.first().boundingBox();
  if (!b) throw new Error(`clip: nothing to film at ${locator}`);
  return b;
};

// scenesOf takes the three close-ups for one layout and theme. ratio is
// the window's height over its width.
async function scenesOf(browser, bases, theme, layout, ids, ratio) {
  const sel = encodeURIComponent(ids.route);
  // The windows are as narrow as the app allows for the text to stay
  // readable at the clip's size: 13 px and more.
  const V = {
    wide: { callers: [704, 1000], overview: [704, 1200], impact: [900, 1000] },
    narrow: { callers: [480, 1400], overview: [480, 1600], impact: [760, 1300] },
    readme: { callers: [1560, 700], overview: [1560, 860], impact: [1720, 1000] },
  }[layout.name];
  const view = ([width, height], camera) => ({ width, height, ratio, scale: Math.min(4, (2 * layout.w) / camera) });

  // The two views with the code open: from its heading (or the row above
  // it) down to the line the scene is about.
  const code = (tab, start) => shotOf(browser, bases.app, theme, view(V[tab], layout.w * 0.86), {
    hash: `/#/api?sel=${sel}&tab=${tab}`,
    steps: async (page, settle) => { await page.getByTestId('peek-button').first().click(); await settle(); },
  }, async (page) => {
    const pane = await boxOf(page.getByTestId('endpoint-detail'));
    const peek = page.getByTestId('split-bottom');
    const x = pane.x + 3, w = pane.width - 6, h = w * ratio;
    const { top, line, after } = await start(page, peek);
    const at = await boxOf(peek.getByText(line, { exact: true })), end = await boxOf(peek);
    const last = end.y + end.height - h;
    if (last < top) throw new Error(`clip: the code panel is ${Math.ceil(top - last)} px shorter than the picture (${layout.name}, ${tab}); film a higher window`);
    return { from: { x, y: top, w }, to: { x, y: Math.min(last, Math.max(top, at.y + at.height * after - h)), w } };
  });
  // On a phone the caller's row is cut short, so the code's heading starts.
  const callers = await code('callers', async (page, peek) => ({
    top: (await boxOf(layout.name === 'narrow' ? peek.getByText('Client call', { exact: true }) : page.getByText('peeking', { exact: true }))).y - 13,
    line: ids.line, after: 3.6,
  }));
  const handler = await code('overview', async (page, peek) => ({
    top: (await boxOf(peek.getByText('Function', { exact: true }))).y - 13, line: ids.handlerLine, after: layout.name === 'narrow' ? 3 : 6,
  }));

  const impact = await shotOf(browser, bases.edit, theme, view(V.impact, layout.w * 0.8), {
    hash: '/#/changes?tab=impact&depth=5',
    steps: async (page, settle) => { await page.getByRole('tab', { name: 'Impact' }).click(); await settle(); },
  }, async (page) => {
    const pane = await boxOf(page.getByTestId('item-pane'));
    // From the row of the sign-up page on, then the route. The tests above it
    // and their group's heading, which counts them, stay outside.
    const first = await boxOf(page.getByText('SignUp', { exact: true }));
    const x = pane.x + 4, w = pane.width - 8, y = first.y - 9;
    return { from: { x, y, w }, to: { x, y, w } };
  });
  return { callers, handler, impact };
}

// film draws one variant into dir/frames and returns its timeline.
async function film(browser, o, name, theme) {
  const layout = { name, ...LAYOUTS[name] };
  const dir = path.join(o.work, `${name}-${theme}`);
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(path.join(dir, 'frames'), { recursive: true });
  const css = fs.readFileSync(path.join(o.dist, 'assets/style.css'), 'utf8');
  const figure = /<figure class="trace">[\s\S]*?<\/figure>/.exec(fs.readFileSync(path.join(o.dist, 'index.html'), 'utf8'))[0];
  const context = await browser.newContext({ viewport: { width: layout.page, height: 900 }, deviceScaleFactor: 2, colorScheme: theme, reducedMotion: 'reduce' });
  const page = await context.newPage();
  const lying = layout.lying ? figure.replace('class="trace"', 'class="trace lying"') : figure;
  await page.setContent(`<!doctype html><html data-theme="${theme}"><head><style>${css}${STAGE}${layout.lying ? LYING : ''}</style></head><body><div id="stage"></div></body></html>`);
  // The height is the trace's own.
  const size = await page.evaluate(([html, w]) => {
    const s = document.getElementById('stage');
    s.style.width = `${w}px`;
    s.innerHTML = html;
    const f = s.firstElementChild;
    f.style.position = 'static';
    const h = Math.ceil(f.getBoundingClientRect().height / 2) * 2;
    const head = f.querySelector('figcaption').getBoundingClientRect().height;
    f.style.position = '';
    s.style.height = `${h}px`;
    return { h, head };
  }, [lying, layout.w]);
  const shots = await scenesOf(browser, o.bases, theme, layout, o.ids, (size.h - size.head) / layout.w);
  const scenes = [
    { name: 'trace', caption: '', hold: HOLD.trace },
    ...['callers', 'handler', 'impact'].map((k) => ({ name: k, caption: o.captions[k], hold: HOLD[k], shot: shots[k] })),
  ];
  await page.evaluate(([list, size_]) => {
    const s = document.getElementById('stage');
    for (const c of list) {
      const f = document.createElement('figure');
      f.className = s.firstElementChild.className;
      f.innerHTML = '<figcaption><b></b></figcaption><div class="window"><img alt=""></div>';
      f.querySelector('b').textContent = c.caption;
      f.querySelector('.window').style.height = `${size_.h - size_.head}px`;
      const img = f.querySelector('img');
      img.src = c.src;
      img.style.width = `${c.width}px`;
      f.style.opacity = 0;
      f.style.background = 'var(--bg)';
      s.appendChild(f);
    }
    return Promise.all([...document.images].map((i) => i.decode()));
  }, [scenes.slice(1).map((c) => ({ caption: c.caption, src: `data:image/png;base64,${c.shot.png.toString('base64')}`, width: c.shot.width })), size]);

  // The times: every scene stands, then fades into the next; the last one
  // fades into the first frame.
  let t = 0;
  for (const c of scenes) { c.at = t; t += c.hold + FADE; }
  const total = t;
  const state = (time) => {
    const i = scenes.findLastIndex((c) => time >= c.at - 1e-6);
    const c = scenes[i], next = (i + 1) % scenes.length;
    const fade = Math.max(0, Math.min(1, (time - c.at - c.hold) / FADE));
    const camera = (s, local) => {
      if (!s.shot) return null;
      // The camera rests, moves, and rests again.
      const m = ease(Math.max(0, Math.min(1, (local - s.hold * 0.28) / (s.hold * 0.42))));
      const a = s.shot.from, b = s.shot.to;
      return { x: a.x + (b.x - a.x) * m, y: a.y + (b.y - a.y) * m, w: a.w + (b.w - a.w) * m };
    };
    return { i, next, fade: Number(fade.toFixed(3)), cam: camera(c, time - c.at), camNext: camera(scenes[next], 0) };
  };
  const box = page.locator('#stage');
  let concat = 'ffconcat version 1.0\n', last = '', key = '', n = 0;
  const frames = Math.round(total * FPS);
  for (let f = 0; f < frames; f++) {
    const s = state(f / FPS);
    const k = JSON.stringify(s);
    if (k !== key) {
      key = k;
      await page.evaluate(([v, w]) => {
        const figs = [...document.getElementById('stage').children];
        const put = (el, c) => { if (c) el.querySelector('img').style.transform = `scale(${w / c.w}) translate(${-c.x}px, ${-c.y}px)`; };
        figs.forEach((el, i) => { el.style.opacity = i === v.i ? 1 : i === v.next && v.fade > 0 ? v.fade : 0; el.style.zIndex = i === v.next ? 2 : 1; });
        put(figs[v.i], v.cam);
        if (v.fade > 0) put(figs[v.next], v.camNext);
      }, [s, layout.w]);
      last = `f${String(n++).padStart(4, '0')}.png`;
      await box.screenshot({ path: path.join(dir, 'frames', last) });
    }
    concat += `file 'frames/${last}'\nduration ${(1 / FPS).toFixed(6)}\n`;
  }
  fs.writeFileSync(path.join(dir, 'frames.ffconcat'), `${concat}file 'frames/${last}'\n`);
  await context.close();
  return { dir, seconds: Number(total.toFixed(2)), scenes: scenes.map((c) => ({ name: c.name, at: Number(c.at.toFixed(2)), caption: c.caption })), size: [layout.w * 2, size.h * 2] };
}

function encode(v, out, name, theme, prefix = []) {
  const ff = (...a) => {
    const r = cp.spawnSync(prefix[0] || 'ffmpeg', [...(prefix.length ? [...prefix.slice(1), 'ffmpeg'] : []), '-nostdin', '-hide_banner', '-loglevel', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', 'frames.ffconcat', ...a], { cwd: v.dir, encoding: 'utf8' });
    if (r.error || r.status !== 0) throw new Error(`ffmpeg: ${r.error || r.stderr}`);
  };
  const yuv = `fps=${FPS},scale=out_color_matrix=bt709:out_range=tv,format=yuv420p`;
  const color = ['-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-color_range', 'tv'];
  const files = [];
  if (name === 'readme') {
    const f = path.join(out, `graphvein-hero-${theme}.webp`);
    ff('-vf', 'fps=12,scale=1290:-2:flags=lanczos', '-c:v', 'libwebp_anim', '-lossless', '0', '-quality', '82', '-compression_level', '6', '-loop', '0', '-an', f);
    // The still for readers who ask for reduced motion.
    const still = path.join(out, `graphvein-hero-still-${theme}.png`);
    fs.copyFileSync(path.join(v.dir, 'frames/f0000.png'), still);
    files.push(f, still);
  } else {
    const base = path.join(out, `hero-${theme}${name === 'narrow' ? '-narrow' : ''}`);
    ff('-vf', yuv, '-c:v', 'libvpx-vp9', '-crf', '38', '-b:v', '0', '-row-mt', '1', '-deadline', 'good', '-cpu-used', '1', ...color, '-an', `${base}.webm`);
    ff('-vf', yuv, '-c:v', 'libx264', '-preset', 'slow', '-crf', '20', '-tune', 'animation', ...color, '-movflags', '+faststart', '-an', `${base}.mp4`);
    files.push(`${base}.webm`, `${base}.mp4`);
  }
  if (name === 'wide' && theme === 'light') fs.copyFileSync(path.join(v.dir, 'frames/f0000.png'), path.join(out, 'hero-poster.png'));
  return files;
}

// heroClip films and encodes every variant. o: { browser, bases: { app,
// edit }, dist, work, out, trace, captions, only, encodeWith }.
async function heroClip(o) {
  const json = async (p) => {
    const r = await fetch(o.bases.app + p);
    if (!r.ok) throw new Error(`${p}: ${r.status}`);
    return r.json();
  };
  o.ids = await check(json, o.trace);
  if (o.ids.problems.length) throw new Error(`the trace differs from the index: ${o.ids.problems.join('; ')}`);
  const result = {};
  for (const name of Object.keys(LAYOUTS)) {
    for (const theme of ['light', 'dark']) {
      if (o.only && !o.only.includes(`${name}-${theme}`)) continue;
      const v = await film(o.browser, o, name, theme);
      v.files = encode(v, o.out, name, theme, o.encodeWith).map((f) => ({ file: path.basename(f), kb: Math.round(fs.statSync(f).size / 1024) }));
      result[`${name}-${theme}`] = v;
    }
  }
  return result;
}

module.exports = { heroClip };
