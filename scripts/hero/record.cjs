// Records the tour of the website's features page: a scripted walk through a
// running `graphvein serve`, captured frame by frame from Chromium.
//
// Usage (from the repository root, with a server already running):
//   node scripts/hero/record.cjs SCENARIO BASE_URL OUT_DIR
//   node scripts/hero/record.cjs langflow http://127.0.0.1:7420 /tmp/hero/langflow
//
// SCENARIO names an entry of scenes.cjs. OUT_DIR receives frames/ (PNG, one
// per screen change, at 1440 x 900), frames.ffconcat (each frame with its
// duration, for ffmpeg), timeline.json (scene names, captions and their
// start times) and keyframes.txt (one time per scene, for the review
// strip). scripts/hero/encode.sh turns OUT_DIR into WebM, MP4, an animated
// WebP and the key frames.
//
// Needs Node and the playwright package with Chromium (set NODE_PATH when
// playwright is installed outside a node_modules on the search path). The
// page is the app as it is, in the light theme; the script only adds a
// caption overlay and a pointer, and hides the version footer.
'use strict';
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const scenes = require('./scenes.cjs');

const WIDTH = 1440;
const HEIGHT = 900;
// DRAWN is the time a view gets to draw after its placeholders are gone,
// in milliseconds. It is cut from the clip with the wait before it (settle),
// so that the clip shows no loading state and its pace does not depend on
// the machine or the size of the index.
const DRAWN = 150;

// overlay runs in the page before the app: light theme, plain labels, no
// first-run banner, and the caption and pointer elements.
function overlay() {
  try {
    localStorage.setItem('graphvein.theme.v1', 'light');
    localStorage.setItem('graphvein.labels.v1', 'plain');
    localStorage.setItem('graphvein.labels-banner.v1', 'dismissed');
  } catch (e) {
    // Storage blocked: the app falls back to its defaults.
  }
  const css = `
    [data-testid="sidebar-versions"] > span { visibility: hidden; }
    #hero-caption { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%);
      z-index: 2147483646; pointer-events: none; padding: 10px 22px; border-radius: 10px;
      background: rgba(23, 18, 58, 0.88); color: #fff; font: 600 24px/1.25 system-ui, -apple-system, "Segoe UI", Roboto, Arial, sans-serif;
      letter-spacing: -0.01em; white-space: nowrap; opacity: 0; transition: opacity 250ms ease; box-shadow: 0 6px 24px rgba(0,0,0,.25); }
    #hero-caption.on { opacity: 1; }
    #hero-pointer { position: fixed; left: 0; top: 0; z-index: 2147483647; pointer-events: none;
      width: 22px; height: 22px; transform: translate(720px, 450px); opacity: 0;
      transition: transform 420ms cubic-bezier(.3,.7,.3,1), opacity 200ms ease; }
    #hero-pointer.on { opacity: 1; }
    #hero-pointer.down svg { transform: scale(.85); }
  `;
  const add = () => {
    if (document.getElementById('hero-caption')) return;
    const style = document.createElement('style');
    style.textContent = css;
    document.head.appendChild(style);
    const cap = document.createElement('div');
    cap.id = 'hero-caption';
    document.body.appendChild(cap);
    const ptr = document.createElement('div');
    ptr.id = 'hero-pointer';
    ptr.innerHTML = '<svg width="22" height="22" viewBox="0 0 22 22"><path d="M3 2 L3 18 L7.5 13.8 L10.6 20.5 L13.4 19.2 L10.3 12.6 L16.5 12.4 Z" fill="#111" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>';
    document.body.appendChild(ptr);
  };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', add);
  else add();
}

// Recorder wraps the page with the few actions a scenario uses.
class Recorder {
  constructor(page, base) {
    this.page = page;
    this.base = base.replace(/\/$/, '');
    this.timeline = [];
    this.waits = [];
    this.t0 = null;
  }

  // go opens a hash route of the app and waits until it has settled.
  async go(hash) {
    const url = `${this.base}/${hash}`;
    if (this.page.url().startsWith(this.base + '/')) {
      await this.page.evaluate((h) => { window.location.hash = h; }, hash.replace(/^#/, ''));
    } else {
      await this.page.goto(url);
    }
    await this.settle();
  }

  // settle waits for the app's requests to finish and its placeholders to go.
  // That wait is cut from the clip; `extra` milliseconds of the drawn view
  // stay. `until` is an element to wait for as well, for a view that says
  // in words that it is loading.
  async settle(extra = 400, until = null) {
    const from = Date.now() / 1000;
    await this.page.waitForLoadState('networkidle').catch(() => {});
    await this.page
      .waitForFunction(() => document.querySelectorAll('.animate-pulse, [aria-busy="true"]').length === 0, null, { timeout: 15000 })
      .catch(() => {});
    if (until) await this.page.locator(until).first().waitFor({ timeout: 60000 });
    await this.page.waitForTimeout(DRAWN);
    const ready = Date.now() / 1000;
    await this.page.waitForTimeout(extra);
    this.waits.push([from, ready]);
  }

  // scene starts a named scene with its caption; the first scene starts the clip.
  async scene(name, caption) {
    if (this.t0 === null) this.t0 = Date.now();
    this.timeline.push({ name, caption, at: (Date.now() - this.t0) / 1000 });
    await this.page.evaluate((text) => {
      const el = document.getElementById('hero-caption');
      if (!el) return;
      el.classList.remove('on');
      setTimeout(() => {
        el.textContent = text;
        if (text) el.classList.add('on');
      }, 180);
    }, caption);
  }

  // hold keeps the screen as it is for ms, in the clip too.
  async hold(ms) {
    await this.page.waitForTimeout(ms);
  }

  // pointTo moves the drawn pointer to a locator's centre (or x, y).
  async pointTo(target, dx = 0, dy = 0) {
    let x;
    let y;
    if (typeof target === 'object' && 'x' in target) {
      ({ x, y } = target);
    } else {
      const loc = typeof target === 'string' ? this.page.locator(target).first() : target;
      await loc.scrollIntoViewIfNeeded();
      const b = await loc.boundingBox();
      if (!b) throw new Error(`pointTo: no box for ${String(target)}`);
      x = b.x + Math.min(b.width / 2, 80) + dx;
      y = b.y + b.height / 2 + dy;
    }
    await this.page.evaluate(([px, py]) => {
      const p = document.getElementById('hero-pointer');
      if (!p) return;
      p.classList.add('on');
      p.style.transform = `translate(${px}px, ${py}px)`;
    }, [x, y]);
    await this.page.mouse.move(x, y);
    await this.page.waitForTimeout(450);
    return { x, y };
  }

  // click points at a target, then clicks there and waits for the result.
  async click(target, opts = {}) {
    const { x, y } = await this.pointTo(target, opts.dx || 0, opts.dy || 0);
    await this.page.evaluate(() => document.getElementById('hero-pointer')?.classList.add('down'));
    await this.page.mouse.click(x, y);
    await this.page.evaluate(() => document.getElementById('hero-pointer')?.classList.remove('down'));
    await this.settle(opts.settle ?? 300, opts.until);
  }

  // type writes text into a field, one key at a time.
  async type(target, text) {
    await this.click(target);
    await this.page.keyboard.type(text, { delay: 70 });
    await this.settle(300);
  }

  // zoomMap zooms the React Flow canvas around a point in small wheel steps
  // until a node of the map is drawn at the wanted width (CSS pixels).
  async zoomMap(nodeId, width, at) {
    const node = this.page.locator(`.react-flow__node[data-id="${nodeId}"]`);
    const point = at || (await node.boundingBox());
    const x = at ? at.x : point.x + point.width / 2;
    const y = at ? at.y : point.y + point.height / 2;
    await this.pointTo({ x, y });
    for (let i = 0; i < 60; i++) {
      const b = await node.boundingBox();
      if (!b || b.width >= width) break;
      await this.page.mouse.wheel(0, -60);
      await this.page.waitForTimeout(30);
    }
    await this.page.waitForTimeout(300);
  }

  // dragMap pans the canvas by dx, dy from a point on the empty pane.
  async dragMap(from, dx, dy) {
    await this.pointTo(from);
    await this.page.mouse.down();
    await this.page.mouse.move(from.x + dx, from.y + dy, { steps: 16 });
    await this.page.mouse.up();
    await this.page.evaluate(([px, py]) => {
      const p = document.getElementById('hero-pointer');
      if (p) p.style.transform = `translate(${px}px, ${py}px)`;
    }, [from.x + dx, from.y + dy]);
    await this.page.waitForTimeout(300);
  }

  async hidePointer() {
    await this.page.evaluate(() => document.getElementById('hero-pointer')?.classList.remove('on'));
  }
}

async function main() {
  const [name, base, outDir] = process.argv.slice(2);
  if (!name || !base || !outDir || !scenes[name]) {
    console.error(`usage: node scripts/hero/record.cjs SCENARIO BASE_URL OUT_DIR (scenarios: ${Object.keys(scenes).join(', ')})`);
    process.exit(2);
  }
  const framesDir = path.join(outDir, 'frames');
  fs.rmSync(framesDir, { recursive: true, force: true });
  fs.mkdirSync(framesDir, { recursive: true });

  const browser = await chromium.launch();
  const context = await browser.newContext({
    viewport: { width: WIDTH, height: HEIGHT },
    deviceScaleFactor: 1,
    colorScheme: 'light',
    reducedMotion: 'no-preference',
    // The app's CSP allows no inline script or style; the overlay needs both.
    bypassCSP: true,
  });
  await context.addInitScript(overlay);
  const page = await context.newPage();
  const rec = new Recorder(page, base);
  if (process.env.HERO_DEBUG) {
    for (const m of ['go', 'settle', 'pointTo', 'click', 'type', 'zoomMap', 'dragMap', 'hold']) {
      const f = rec[m].bind(rec);
      rec[m] = async (...a) => {
        const t = Date.now();
        const r = await f(...a);
        console.error(`${m} ${String(a[0]).slice(0, 40)} ${Date.now() - t} ms`);
        return r;
      };
    }
  }

  // Warm up: load the first view before capturing, so the clip starts on a
  // drawn page rather than a blank one.
  await rec.go(scenes[name].start);

  // Capture: the screencast sends a frame whenever the page changes, with
  // its time; each frame lasts until the next one.
  const cdp = await context.newCDPSession(page);
  const frames = [];
  let capturing = true;
  const pending = [];
  cdp.on('Page.screencastFrame', (f) => {
    pending.push(cdp.send('Page.screencastFrameAck', { sessionId: f.sessionId }).catch(() => {}));
    if (!capturing) return;
    const file = `f${String(frames.length).padStart(5, '0')}.png`;
    fs.writeFileSync(path.join(framesDir, file), Buffer.from(f.data, 'base64'));
    frames.push({ file, t: f.metadata.timestamp });
  });
  await cdp.send('Page.startScreencast', { format: 'png', maxWidth: WIDTH, maxHeight: HEIGHT, everyNthFrame: 1 });

  await scenes[name].run(rec);
  await rec.hidePointer();
  await page.waitForTimeout(200);
  const end = Date.now() / 1000;
  capturing = false;
  await cdp.send('Page.stopScreencast');
  await Promise.all(pending);
  await browser.close();

  if (frames.length === 0) throw new Error('no frames captured');
  // Frame times are wall-clock seconds; the clip starts at the first scene.
  const clipStart = rec.t0 / 1000;
  const kept = frames.filter((f, i) => i === frames.length - 1 || frames[i + 1].t > clipStart);
  // Each frame lasts until the next one, less the waits cut from the clip.
  const spans = kept.map((f, i) => [Math.max(f.t, clipStart), i + 1 < kept.length ? kept[i + 1].t : end]);
  const cut = (a, b) => rec.waits.reduce((sum, [w0, w1]) => sum + Math.max(0, Math.min(b, w1) - Math.max(a, w0)), 0);
  const outLen = (a, b) => (b <= a ? 0 : b - a - cut(a, b));
  // A frame cut whole is left out (duration 0 would still show it).
  const durations = spans.map(([a, b]) => outLen(a, b));
  // mapTime turns a wall-clock time into a time in the clip.
  const mapTime = (t) => {
    let out = 0;
    for (let i = 0; i < spans.length; i++) {
      const [a, b] = spans[i];
      if (t >= b) out += durations[i];
      else {
        if (t > a) out += Math.min(outLen(a, t), durations[i]);
        break;
      }
    }
    return Number(out.toFixed(3));
  };
  let concat = 'ffconcat version 1.0\n';
  let last = null;
  kept.forEach((f, i) => {
    if (durations[i] < 0.0005) return;
    concat += `file 'frames/${f.file}'\nduration ${durations[i].toFixed(4)}\n`;
    last = f.file;
  });
  // The concat demuxer drops the last frame's duration unless it is repeated.
  concat += `file 'frames/${last}'\n`;
  fs.writeFileSync(path.join(outDir, 'frames.ffconcat'), concat);
  const total = durations.reduce((a, b) => a + b, 0);
  const scenesOut = rec.timeline.map((s) => ({ name: s.name, caption: s.caption, at: mapTime(clipStart + s.at) }));
  // Key frames: one per scene, just before the next scene starts (the
  // scene's end state), for the review strip.
  const keys = scenesOut.map((s, i) => Math.max(s.at, (i + 1 < scenesOut.length ? scenesOut[i + 1].at : total) - 0.5).toFixed(2));
  fs.writeFileSync(path.join(outDir, 'keyframes.txt'), keys.join('\n') + '\n');
  fs.writeFileSync(path.join(outDir, 'timeline.json'), JSON.stringify({ scenario: name, width: WIDTH, height: HEIGHT, seconds: Number(total.toFixed(2)), frames: kept.length, scenes: scenesOut }, null, 2) + '\n');
  console.log(`${name}: ${kept.length} frames, ${total.toFixed(1)} s, ${rec.timeline.length} scenes -> ${outDir}`);
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
