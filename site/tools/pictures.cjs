// Takes every picture, transcript and clip of the website and the README
// from one graphvein binary and the pinned repositories of scenes.cjs, so
// that a retake for a release is one command:
//
//   node site/tools/pictures.cjs --binary bin/graphvein --work /tmp/pictures
//
// It checks out each repository at its pin (or copies it from --repos DIR,
// which is only read), indexes it with the binary, serves it on a free
// loopback port, opens each scene in Chromium in light and dark at
// 1440 x 900, and writes into WORK/media:
//   <name>-light.png, <name>-dark.png   the whole window at scale 2
//   crops/<name>-light.png              what a page shows (its crop box)
//   <name>.txt                          the terminal transcripts
//   hero-*.webm, .mp4, -poster.png      the clip of the first screen (clip.cjs)
//   graphvein-hero-*.webp               the same for the README
//   tour.webm, .mp4, -poster.png        the tour (scripts/hero)
//   readme/                             the README's pictures
//   text/<name>.txt                     the words inside the crop box
//   report.json                         every file with its crop box, the
//                                       words its texts need and any missing
//
// Each scene names the words its caption and alt text rely on (`expect`).
// One that is not on the picture is an error: the file is still written,
// the texts in scenes.cjs need another look, and the exit status is 1.
//
// Nothing in the website changes until --apply, which copies the files into
// site/media and docs/images, writes scenes.cjs' texts, the commit and the
// extractor version into content/media.json, puts new pictures into their
// feature page, empties content/stale-media.json, and writes the WebP copies
// and the social image. It refuses an incomplete or failed run.
//
//   --only a,b         only these scenes (a scene's name, a repository's
//                      name, "hero", "tour")
//   --repos DIR        look for checkouts in DIR/<name> first (repeatable)
//   --index-with CMD   put CMD before each index run and each encoding of a
//                      clip, for example "flock /tmp/big.lock"
//   --ports A-B        serve on these ports instead of any free one
//   --keep-index       reuse the indexes of an earlier run with this binary
//   --index            check out and index only; the pictures come from a later
//                      run with --keep-index
//   --apply            see above; --apply-to DIR applies to another copy of
//                      the repository instead of this one
//
// Needs Node, git, python3 with Pillow, ffmpeg for the clips, and the
// playwright package with Chromium (set NODE_PATH when it is installed
// outside a node_modules on the search path). No code of the repositories
// is run.
'use strict';
const cp = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const net = require('net');
const path = require('path');
const { chromium } = require('playwright');
const { repositories, scenes, transcripts, tour, hero } = require('./scenes.cjs');
const { heroClip } = require('./clip.cjs');

const ROOT = path.resolve(__dirname, '..', '..');
const VIEW = { width: 1440, height: 900 };
const SCALE = 2;

function arguments_() {
  const a = { repos: [], only: null, indexWith: [], ports: null, keepIndex: false, index: false, apply: null };
  const v = process.argv.slice(2);
  const usage = (m) => { console.error(`pictures: ${m}\nusage: node site/tools/pictures.cjs --binary FILE --work DIR [--only a,b] [--repos DIR] [--index-with CMD] [--ports A-B] [--keep-index] [--index] [--apply | --apply-to DIR]`); process.exit(2); };
  for (let i = 0; i < v.length; i++) {
    const next = () => { if (i + 1 >= v.length) usage(`${v[i]} needs a value`); return v[++i]; };
    if (v[i] === '--binary') a.binary = path.resolve(next());
    else if (v[i] === '--work') a.work = path.resolve(next());
    else if (v[i] === '--repos') a.repos.push(path.resolve(next()));
    else if (v[i] === '--only') a.only = next().split(',');
    else if (v[i] === '--index-with') a.indexWith = next().split(' ');
    else if (v[i] === '--ports') a.ports = next().split('-').map(Number);
    else if (v[i] === '--keep-index') a.keepIndex = true;
    else if (v[i] === '--index') a.index = true;
    else if (v[i] === '--apply') a.apply = ROOT;
    else if (v[i] === '--apply-to') a.apply = path.resolve(next());
    else usage(`unknown argument ${v[i]}`);
  }
  if (!a.work || !a.binary) usage('--binary and --work are required');
  const known = new Set([...Object.keys(repositories), ...scenes.map((s) => s.name), ...transcripts.map((t) => t.name), 'tour', 'hero']);
  for (const o of a.only || []) if (!known.has(o)) usage(`--only: no scene or repository ${o}`);
  return a;
}

const args = arguments_();
const MEDIA = path.join(args.work, 'media');
const env = { ...process.env, XDG_DATA_HOME: path.join(args.work, 'state/data'), XDG_CONFIG_HOME: path.join(args.work, 'state/config'), GRAPHVEIN_POSTGRES_URL: '' };
delete env.GRAPHVEIN_SQLITE_PATH;
const say = (...m) => console.log(new Date().toISOString().slice(11, 19), ...m);

function run(cmd, argv, opts = {}) {
  const r = cp.spawnSync(cmd, argv, { encoding: 'utf8', maxBuffer: 1 << 28, env, ...opts });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`${cmd} ${argv.slice(0, 4).join(' ')}: exit ${r.status}\n${(r.stderr || '').slice(-2000)}`);
  return r.stdout;
}
// envOf keeps one list of folders per repository entry: the app's sidebar
// shows only the folder the picture is about.
const envOf = (key) => ({ ...env, GRAPHVEIN_WORKSPACE_FILE: path.join(args.work, 'state', `${key}.workspace.yaml`) });
const git = (dir, ...argv) => run('git', ['-C', dir, ...argv]).trim();

// checkout gives a member of a repository entry its own clean copy at the
// pin. A checkout found in --repos is only read.
function checkout(dir, m) {
  if (fs.existsSync(path.join(dir, '.git'))) {
    git(dir, 'checkout', '-q', '--force', m.commit);
    git(dir, 'clean', '-fdxq');
    return;
  }
  fs.mkdirSync(dir, { recursive: true });
  git(dir, 'init', '-q');
  git(dir, 'remote', 'add', 'origin', m.url);
  const local = args.repos.map((r) => path.join(r, m.name)).find((r) => fs.existsSync(path.join(r, '.git')) && cp.spawnSync('git', ['-C', r, 'cat-file', '-e', `${m.commit}^{commit}`]).status === 0);
  git(dir, 'fetch', '-q', '--depth', '1', ...(local ? ['--upload-pack', 'git -c uploadpack.allowAnySHA1InWant=true upload-pack', `file://${local}`] : ['origin']), m.commit);
  git(dir, 'checkout', '-q', '--detach', 'FETCH_HEAD');
}

const binaryDigest = crypto.createHash('sha256').update(fs.readFileSync(args.binary)).digest('hex');

// prepare checks a repository entry out, applies its edits and indexes it.
// A demo edit is indexed as a second run, so that Changes can compare.
function prepare(key) {
  const r = repositories[key];
  const dir = path.join(args.work, 'src', key);
  const mark = path.join(args.work, 'state', `${key}.done`);
  const target = r.project ? ['--project', dir] : [path.join(dir, r.members[0].name)];
  const repository = r.project ? [] : ['--repository', r.members[0].name];
  const want = binaryDigest + JSON.stringify(r, (k, v) => (typeof v === 'function' ? String(v) : v));
  if (args.keepIndex && fs.existsSync(mark) && fs.readFileSync(mark, 'utf8') === want) return { dir, target, repository };
  fs.rmSync(mark, { force: true });
  for (const m of r.members) checkout(path.join(dir, m.name), m);
  if (r.project) {
    fs.rmSync(path.join(dir, 'graphvein-project.yaml'), { force: true });
    run(args.binary, ['project', 'init', '--name', r.project, '--dir', dir, ...r.members.map((m) => `${m.name}=${path.join(dir, m.name)}`)]);
  }
  const index = () => {
    const argv = [...args.indexWith, args.binary, 'index', ...repository, ...target];
    return run(argv[0], argv.slice(1), { env: envOf(key) });
  };
  const edit = (f) => { if (f) f({ dir: path.join(dir, r.members[0].name), read: (p) => fs.readFileSync(path.join(dir, r.members[0].name, p), 'utf8'), write: (p, t) => fs.writeFileSync(path.join(dir, r.members[0].name, p), t) }); };
  say(`index ${key}`);
  edit(r.before);
  let out = index();
  if (r.demoEdit) { edit(r.demoEdit); out = index(); }
  const dropped = /dropped: (\d+)/.exec(out);
  if (dropped && dropped[1] !== '0') throw new Error(`${key}: the index dropped ${dropped[1]} records`);
  if (r.overview) overview(r, target, envOf(key));
  fs.writeFileSync(mark, want);
  return { dir, target, repository };
}

// overview hands in a page an agent wrote earlier, for the package of this
// index. Its places are found again by their keys, never by their numbers.
function overview(r, target, env_) {
  const page = JSON.parse(fs.readFileSync(path.join(__dirname, r.overview), 'utf8'));
  const text = run(args.binary, ['task', 'show', 'overview', ...target], { env: env_ });
  const number = /, package ([0-9a-f]{8})\n/.exec(text)[1];
  const stores = path.join(env.XDG_DATA_HOME, 'graphvein/stores');
  const handed = fs.readdirSync(stores).map((d) => path.join(stores, d, 'overview-page.json')).filter((f) => fs.existsSync(f))
    .flatMap((f) => JSON.parse(fs.readFileSync(f, 'utf8')).handed_out).find((h) => h.package === number);
  const now = new Map(Object.entries(handed.places).map(([n, p]) => [p.key, n]));
  const ref = (n) => { const at = now.get(page.places[n]); if (!at) throw new Error(`${r.overview}: ${page.places[n]} is not in the package`); return at; };
  const sections = page.sections.map((s) => ({ id: s.id, statements: s.statements.map((t) => ({ text: t.text, refs: t.refs.map(ref) })) }));
  const moved = Object.keys(page.places).filter((n) => ref(n) !== n);
  say(`overview: ${Object.keys(page.places).length} places, ${moved.length} with another number`);
  const file = path.join(args.work, 'state', r.overview);
  fs.writeFileSync(file, JSON.stringify({ form: 1, package: number, sections }));
  run(args.binary, ['task', 'submit', 'overview', ...target, '--file', file, '--agent', 'Codex'], { env: env_ });
}

const tryPort = (n) => new Promise((ok, fail) => { const s = net.createServer(); s.once('error', fail); s.listen(n, '127.0.0.1', () => { const { port } = s.address(); s.close(() => ok(port)); }); });
async function freePort() {
  if (!args.ports) return tryPort(0);
  for (let n = args.ports[0]; n <= args.ports[1]; n++) { const port = await tryPort(n).catch(() => 0); if (port) return port; }
  throw new Error(`no free port in ${args.ports.join('-')}`);
}

async function serve(key, p) {
  const port = await freePort();
  const child = cp.spawn(args.binary, ['serve', '--addr', `127.0.0.1:${port}`, ...p.repository, ...p.target], { env: envOf(key), stdio: ['ignore', 'pipe', 'pipe'] });
  let log = '';
  child.stdout.on('data', (d) => { log += d; });
  child.stderr.on('data', (d) => { log += d; });
  const base = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 240; i++) {
    if (child.exitCode !== null) throw new Error(`serve ended: ${log.slice(-1500)}`);
    const ok = await fetch(`${base}/`).then((r) => r.ok, () => false);
    if (ok) return { base, stop: () => new Promise((done) => { child.once('exit', done); child.kill(); }) };
    await new Promise((r) => setTimeout(r, 250));
  }
  child.kill();
  throw new Error(`serve did not answer: ${log.slice(-1500)}`);
}

// View is what a scene works with: the page, and the few steps scenes share.
class View {
  constructor(page, base, theme) { Object.assign(this, { page, base, theme }); }

  async json(p) {
    const r = await fetch(this.base + p);
    if (!r.ok) throw new Error(`${p}: ${r.status}`);
    return r.json();
  }

  // route is the identity of a route by method and path.
  async route(name, repository = '') {
    const d = await this.json(`/api/v0/api/endpoints${repository ? `?repository=${repository}` : ''}`);
    const e = d.transports.flatMap((t) => t.endpoints).find((x) => `${x.method} ${x.path}` === name);
    if (!e) throw new Error(`no route ${name}`);
    return e.id;
  }

  async open(hash, query = '') {
    await this.page.goto(`${this.base}/${query}${hash}`, { waitUntil: 'load' });
    await this.settle();
  }

  // settle waits until the page's requests are done and its placeholders gone.
  async settle(ms = 500) {
    await this.page.waitForLoadState('networkidle').catch(() => {});
    await this.page.waitForFunction(() => document.querySelectorAll('.animate-pulse, [aria-busy="true"]').length === 0, null, { timeout: 60000 });
    await this.page.waitForTimeout(ms);
  }

  id(testid) { return this.page.getByTestId(testid); }

  async click(what) {
    await (typeof what === 'string' ? this.id(what) : what).first().click();
    await this.settle(300);
  }

  // around is a crop box in source pixels of w by h CSS pixels, from a
  // point beside an element.
  async around(selector, dx, dy, w, h) {
    const b = await this.page.locator(selector).first().boundingBox();
    if (!b) throw new Error(`nothing at ${selector} for the crop box`);
    return { x: Math.round((b.x + dx) * SCALE), y: Math.round((b.y + dy) * SCALE), w: w * SCALE, h: h * SCALE };
  }

  // zoom enlarges the map around a card until the card is that wide.
  async zoom(card, width) {
    const at = async () => this.page.locator(card).first().boundingBox();
    const b = await at();
    await this.page.mouse.move(b.x + b.width / 2, b.y + b.height / 2);
    for (let i = 0; i < 60 && (await at()).width < width; i++) { await this.page.mouse.wheel(0, -40); await this.page.waitForTimeout(40); }
    await this.settle(300);
  }

  // top scrolls an element to the upper edge of its scroller, less a margin.
  async top(locator, margin = 12) {
    await locator.first().evaluate((el, m) => {
      el.scrollIntoView({ block: 'start' });
      let p = el.parentElement;
      while (p && !(p.scrollHeight > p.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(p).overflowY))) p = p.parentElement;
      if (p) p.scrollTop -= m;
    }, margin);
    await this.page.waitForTimeout(250);
  }
}

// boxOf is the crop box in source pixels: the union of the elements the
// scene names, with a margin, inside the window; or the numbers it gives.
async function boxOf(page, crop, view, margin = 10) {
  if (!crop) return null;
  if (!Array.isArray(crop)) return crop;
  const b = await page.evaluate(([sel, w, h, m]) => {
    const rs = sel.map((s) => { const e = document.querySelector(s); if (!e) throw new Error(`no element ${s} for the crop box`); return e.getBoundingClientRect(); });
    // The margin stops at the page's edge: no strip of the sidebar or the top bar.
    const page_ = document.querySelector('main').getBoundingClientRect();
    const inside = rs.every((r) => r.left >= page_.left - 1 && r.top >= page_.top - 1);
    const x0 = inside ? Math.ceil(page_.left) : 0, y0 = inside ? Math.ceil(page_.top) : 0;
    const l = Math.max(x0, Math.min(...rs.map((r) => r.left)) - m), t = Math.max(y0, Math.min(...rs.map((r) => r.top)) - m);
    const r = Math.min(w, Math.max(...rs.map((x) => x.right)) + m), d = Math.min(h, Math.max(...rs.map((x) => x.bottom)) + m);
    return { l, t, r, d };
  }, [crop, view.width, view.height, margin]);
  const x = Math.round(b.l * SCALE), y = Math.round(b.t * SCALE);
  return { x, y, w: Math.round(b.r * SCALE) - x, h: Math.round(b.d * SCALE) - y };
}

// words is the text a reader sees inside the crop box: text nodes whose box
// lies in it and that nothing hides by scrolling.
const words = (page, box) => page.evaluate(([b, k]) => {
  const inside = (r) => r.width > 0 && r.height > 0 && r.left >= b.x / k - 2 && r.top >= b.y / k - 2 && r.right <= (b.x + b.w) / k + 2 && r.bottom <= (b.y + b.h) / k + 2;
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let out = '', last = null;
  for (let n = walk.nextNode(); n; n = walk.nextNode()) {
    const text = n.data.replace(/\s+/g, ' ');
    if (!text.trim()) { if (text && last) out += ' '; continue; }
    const range = document.createRange();
    range.selectNodeContents(n);
    const r = range.getBoundingClientRect();
    if (!inside(r)) continue;
    const at = document.elementFromPoint(Math.min(r.left + 2, innerWidth - 1), r.top + r.height / 2);
    if (at && !(at === n.parentElement || at.contains(n) || n.parentElement.contains(at))) continue;
    const block = n.parentElement.closest('div,li,p,td,th,h1,h2,h3,button,a,dt,dd,section,header');
    if (last && block !== last) out += '\n';
    out += text;
    last = block;
  }
  return out.replace(/ +/g, ' ').replace(/ ?\n ?/g, '\n').trim();
}, [box, SCALE]);

const overlay = (theme, labels) => `try {
  localStorage.setItem('graphvein.theme.v1', ${JSON.stringify(theme)});
  localStorage.setItem('graphvein.labels.v1', ${JSON.stringify(labels)});
  localStorage.setItem('graphvein.labels-banner.v1', 'dismissed');
} catch (e) { /* storage blocked: the app's defaults */ }`;

// has compares words without their spaces: the page's text nodes do not
// say where a reader sees one.
const has = (text, words_) => text.replace(/\s+/g, '').includes(words_.replace(/\s+/g, ''));

async function shoot(browser, base, s, report) {
  let light = null;
  for (const theme of s.themes || ['light', 'dark']) {
    const view = s.view || VIEW;
    const context = await browser.newContext({ viewport: view, deviceScaleFactor: SCALE, colorScheme: theme, reducedMotion: 'reduce' });
    try {
      await context.addInitScript(overlay(theme, s.labels || 'plain'));
      const page = await context.newPage();
      const errors = [];
      page.on('pageerror', (e) => errors.push(String(e).slice(0, 200)));
      const v = new View(page, base, theme);
      await s.take(v);
      await page.mouse.move(2, 2);
      await v.settle(400);
      const box = await boxOf(page, typeof s.crop === 'function' ? await s.crop(v) : s.crop, view, s.margin);
      const whole = { x: 0, y: 0, w: view.width * SCALE, h: view.height * SCALE };
      const text = await words(page, box || whole);
      const file = s.readme ? path.join('readme', `${s.name}.png`) : `${s.name}-${theme}.png`;
      await page.screenshot({ path: path.join(MEDIA, file) });
      const missing = (s.expect || []).filter((w) => !has(text, w));
      if (light && JSON.stringify(light) !== JSON.stringify(box)) missing.push(`the crop box differs from the light picture's: ${JSON.stringify(box)}, ${JSON.stringify(light)}`);
      if (theme === 'light') light = box;
      fs.writeFileSync(path.join(MEDIA, 'text', `${s.name}-${theme}.txt`), text + '\n');
      report.files[file] = { scene: s.name, theme, crop: box, missing: [...missing, ...errors.map((e) => `page error: ${e}`)] };
      say(`${missing.length || errors.length ? 'LOOK' : 'ok  '} ${file}${missing.length ? ` missing ${JSON.stringify(missing)}` : ''}${errors.length ? ` ${errors[0]}` : ''}`);
    } finally {
      await context.close();
    }
  }
}

// mcp runs one session over stdio and returns the answers of its calls.
function mcp(p, calls) {
  return new Promise((ok, fail) => {
    const child = cp.spawn(args.binary, ['mcp', '--structured-only', ...p.repository, ...p.target], { env, stdio: ['pipe', 'pipe', 'pipe'] });
    const answers = new Map();
    let buf = '', err = '';
    const send = (m) => child.stdin.write(JSON.stringify({ jsonrpc: '2.0', ...m }) + '\n');
    const timer = setTimeout(() => { child.kill(); fail(new Error(`mcp did not answer: ${err.slice(-800)}`)); }, 120000);
    child.stderr.on('data', (d) => { err += d; });
    child.stdout.on('data', (d) => {
      buf += d;
      for (let i = buf.indexOf('\n'); i >= 0; i = buf.indexOf('\n')) {
        const m = JSON.parse(buf.slice(0, i));
        buf = buf.slice(i + 1);
        if (m.id === 0) { send({ method: 'notifications/initialized' }); calls.forEach((c, k) => send({ id: k + 1, method: 'tools/call', params: c })); } else if (m.id) answers.set(m.id, m.result || m.error);
        if (answers.size === calls.length) { clearTimeout(timer); child.stdin.end(); child.once('exit', () => ok(calls.map((_, k) => answers.get(k + 1)))); }
      }
    });
    send({ id: 0, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'pictures', version: '1' } } });
  });
}

// terminal runs a command in a terminal and answers its question. The home
// folder is one of the work folder; the text names it by a made-up path.
function terminal(p, t) {
  const home = path.join(args.work, 'home');
  fs.rmSync(home, { recursive: true, force: true });
  for (const d of t.terminal.folders) fs.mkdirSync(path.join(home, d), { recursive: true });
  for (const [f, text] of Object.entries(t.terminal.files || {})) fs.writeFileSync(path.join(home, f), text);
  // Without these, the program looks for its index in the home folder.
  const plain = { ...env, HOME: home };
  delete plain.XDG_DATA_HOME;
  delete plain.XDG_CONFIG_HOME;
  fs.mkdirSync(path.join(home, '.local'));
  fs.symlinkSync(env.XDG_DATA_HOME, path.join(home, '.local/share'));
  const out = run('python3', ['-c', `import os,pty,sys
seen = b''
answered = False
pid, fd = pty.fork()
if pid == 0:
    os.execv(sys.argv[2], sys.argv[2:])
while True:
    try:
        b = os.read(fd, 4096)
    except OSError:
        break
    if not b:
        break
    seen += b
    if not answered and seen.rstrip().endswith(b'[y/N]'):
        answered = True
        os.write(fd, sys.argv[1].encode() + b'\\n')
sys.stdout.write(seen.decode().replace('\\r\\n', '\\n'))`, t.terminal.answer, args.binary, ...t.args], { cwd: p.target[0], env: plain });
  const text = out.split(p.target[0]).join(`${t.terminal.home}/${path.basename(p.target[0])}`).split(args.binary).join('/usr/local/bin/graphvein').split(home).join(t.terminal.home);
  if (text.includes(args.work)) throw new Error('the text names the work folder');
  return text;
}

const wanted = (repo, name) => !args.only || args.only.includes(repo) || args.only.includes(name);

async function main() {
  fs.mkdirSync(path.join(args.work, 'state'), { recursive: true });
  const version = run(args.binary, ['version']);
  const commit = /commit: (\S+)/.exec(version)[1];
  for (const d of ['text', 'crops', 'readme']) fs.mkdirSync(path.join(MEDIA, d), { recursive: true });
  const reportPath = path.join(MEDIA, 'report.json');
  let report = { binary: binaryDigest, version: version.split('\n')[0], commit, extractor: null, files: {} };
  if (fs.existsSync(reportPath)) {
    const old = JSON.parse(fs.readFileSync(reportPath, 'utf8'));
    if (old.binary === binaryDigest) report = old; // pictures of the same binary add up
  }
  const save = () => fs.writeFileSync(reportPath, JSON.stringify(report, null, 2) + '\n');
  const failed = [];
  for (const s of scenes) if (!s.readme && wanted(s.repository, s.name) && !(s.alt && s.caption && s.expect)) { failed.push(s.name); say(`FAIL ${s.name}: no caption, alt text or expected words in scenes.cjs yet`); }
  if (args.index) {
    for (const key of Object.keys(repositories)) if (wanted(key, key)) prepare(key);
    return;
  }
  const browser = await chromium.launch();
  for (const key of Object.keys(repositories)) {
    const mine = scenes.filter((s) => s.repository === key && wanted(key, s.name));
    const texts = transcripts.filter((t) => t.repository === key && wanted(key, t.name));
    const withTour = tour.repository === key && wanted(key, 'tour');
    if (mine.length + texts.length === 0 && !withTour) continue;
    let server = null;
    try {
      const p = prepare(key);
      server = await serve(key, p);
      const status = await (await fetch(`${server.base}/api/v0/status?repository=${repositories[key].members[0].name}`)).json();
      const extractor = JSON.stringify(status).match(/extractors-\d+/);
      if (extractor) report.extractor = extractor[0];
      for (const s of mine) {
        try { await shoot(browser, server.base, s, report); } catch (e) {
          failed.push(s.name);
          report.files[`${s.name}-light.png`] = { scene: s.name, missing: [`not taken: ${String(e.message).split('\n')[0]}`] };
          say(`FAIL ${s.name}: ${String(e.message).split('\n').slice(0, 3).join(' ')}`);
        }
        save();
      }
      for (const t of texts) {
        try {
          const out = t.terminal ? terminal(p, t) : t.mcp ? t.text(await mcp(p, t.mcp)) : run(args.binary, t.args, { cwd: p.target[0] });
          fs.writeFileSync(path.join(MEDIA, `${t.name}.txt`), out.trimEnd() + '\n');
          const missing = t.expect.filter((w) => !has(out, w));
          report.files[`${t.name}.txt`] = { scene: t.name, missing };
          say(`${missing.length ? 'LOOK' : 'ok  '} ${t.name}.txt${missing.length ? ` missing ${JSON.stringify(missing)}` : ''}`);
        } catch (e) { failed.push(t.name); say(`FAIL ${t.name}: ${e.message}`); }
        save();
      }
      if (withTour) {
        try {
          const rec = path.join(args.work, 'tour');
          say(`tour ${tour.scenario}`);
          run('node', [path.join(ROOT, 'scripts/hero/record.cjs'), tour.scenario, server.base, rec], { env: process.env });
          const encode = [...args.indexWith, 'bash', path.join(ROOT, 'scripts/hero/encode.sh'), rec];
          run(encode[0], encode.slice(1), { env: process.env });
          for (const [from, to] of Object.entries(tour.files)) fs.copyFileSync(path.join(rec, from), path.join(MEDIA, to));
          for (const to of Object.values(tour.files)) report.files[to] = { scene: 'tour', missing: [], seconds: JSON.parse(fs.readFileSync(path.join(rec, 'timeline.json'), 'utf8')).seconds };
          say('ok   tour');
        } catch (e) { failed.push('tour'); say(`FAIL tour: ${e.message}`); }
        save();
      }
    } catch (e) {
      failed.push(key);
      say(`FAIL ${key}: ${e.message}`);
    } finally {
      if (server) await server.stop();
    }
  }
  if (wanted('', 'hero')) {
    const servers = [];
    try {
      say('hero clip');
      const dist = path.join(args.work, 'dist');
      run('go', ['run', '.', '-preview', '-out', dist], { cwd: path.join(ROOT, 'site'), env: process.env });
      for (const key of [hero.repository, hero.edited]) servers.push(await serve(key, prepare(key)));
      const trace = JSON.parse(fs.readFileSync(path.join(ROOT, 'site/content/home.json'), 'utf8')).trace;
      const made = await heroClip({ browser, bases: { app: servers[0].base, edit: servers[1].base }, dist, work: path.join(args.work, 'hero'), out: MEDIA, trace, captions: hero.captions, encodeWith: args.indexWith });
      for (const v of Object.values(made)) for (const f of v.files) report.files[f.file] = { scene: 'hero', missing: [], seconds: v.seconds, size: v.size };
      report.files['hero-poster.png'] = { scene: 'hero', missing: [], size: made['wide-light'].size };
      say('ok   hero');
    } catch (e) { failed.push('hero'); say(`FAIL hero: ${e.message}`); }
    for (const s of servers) await s.stop();
    save();
  }
  await browser.close();
  // What a page shows of each picture, for the look at the result.
  run('python3', ['-c', `import json,sys
from PIL import Image
m=sys.argv[1]; r=json.load(open(m+'/report.json'))
for f,e in r['files'].items():
    b=e.get('crop')
    if b: Image.open(m+'/'+f).convert('RGB').crop((b['x'],b['y'],b['x']+b['w'],b['y']+b['h'])).save(m+'/crops/'+f.split('/')[-1])`, MEDIA]);
  const look = Object.entries(report.files).filter(([, f]) => f.missing.length > 0);
  say(`${Object.keys(report.files).length} files in ${MEDIA}; ${look.length} need a look${failed.length ? `; not taken: ${failed.join(', ')}` : ''}`);
  if (failed.length || look.length) { process.exitCode = 1; if (args.apply) say('nothing applied'); return; }
  if (args.apply) apply(report);
}

// apply puts a complete run into the website of the repository at args.apply.
function apply(report) {
  const site = path.join(args.apply, 'site');
  const read = (f) => JSON.parse(fs.readFileSync(path.join(site, 'content', f), 'utf8'));
  const write = (f, v) => fs.writeFileSync(path.join(site, 'content', f), JSON.stringify(v, null, 2) + '\n');
  const media = read('media.json');
  const features = read('features.json');
  const entry = (file) => {
    let e = media.files.find((f) => f.file === file);
    if (!e) { e = { file }; media.files.push(e); }
    return e;
  };
  const release = report.version.replace(/^graphvein /, '');
  const fill = (t) => t.replace(/\{version\}/g, release).replace(/\{seconds\}/g, String(Math.round(report.files['tour.webm'].seconds)));
  const origin = (r) => ({
    main_commit: report.commit, extractor_version: report.extractor, corpus: r.label,
    corpus_repository: r.members.map((m) => m.url.replace(/\.git$/, '')).join('; '),
    corpus_pin: r.members.length === 1 ? r.members[0].commit : r.members.map((m) => `${m.name} ${m.commit}`).join('; '),
  });
  const used = scenes.filter((s) => !s.spare);
  const want = [];
  for (const s of used) want.push(...(s.readme ? [`readme/${s.name}.png`] : (s.themes || ['light', 'dark']).map((t) => `${s.name}-${t}.png`)));
  const heroFiles = ['light', 'dark'].flatMap((t) => ['', '-narrow'].flatMap((n) => ['webm', 'mp4'].map((x) => ({ file: `hero-${t}${n}.${x}`, theme: t, narrow: n !== '', type: x }))));
  const readme = ['light', 'dark'].flatMap((t) => [`graphvein-hero-${t}.webp`, `graphvein-hero-still-${t}.png`]);
  want.push(...transcripts.map((t) => `${t.name}.txt`), ...Object.values(tour.files), ...heroFiles.map((f) => f.file), 'hero-poster.png', ...readme);
  const gone = want.filter((f) => !report.files[f]);
  if (gone.length) { say(`not applied, missing: ${gone.join(', ')}`); process.exitCode = 1; return; }
  const copy = (from, to) => fs.copyFileSync(path.join(MEDIA, from), to);
  for (const s of used) {
    if (s.readme) { copy(`readme/${s.name}.png`, path.join(args.apply, 'docs/images', `${s.name}.png`)); continue; }
    for (const theme of ['light', 'dark']) {
      const file = `${s.name}-${theme}.png`;
      copy(file, path.join(site, 'media', file));
      const e = entry(file);
      Object.assign(e, { kind: 'screenshot', ...origin(repositories[s.repository]), viewport: s.view || VIEW, device_scale_factor: SCALE, theme, shown: s.shown, alt: s.alt, caption: s.caption });
      const crop = report.files[file].crop;
      if (crop) e.crop = crop; else delete e.crop;
      if (s.demo) e.demo_edit = true;
      if (theme === 'light') e.dark = `${s.name}-dark.png`;
    }
    if (s.group !== undefined) features.groups[s.group].shot = `${s.name}-light.png`;
    if (s.page) {
      const section = features.pages.find((p) => p.url === s.page).sections.find((x) => x.heading === s.section);
      if (!section) throw new Error(`features.json ${s.page}: no section ${s.section}`);
      section.shots = section.shots || [];
      if (!section.shots.includes(`${s.name}-light.png`)) section.shots.push(`${s.name}-light.png`);
    }
  }
  for (const t of transcripts) {
    copy(`${t.name}.txt`, path.join(site, 'media', `${t.name}.txt`));
    Object.assign(entry(`${t.name}.txt`), { kind: 'terminal', ...origin(repositories[t.repository]), command: t.command, shown: t.shown, caption: fill(t.caption) });
  }
  const clipOrigin = origin(repositories[tour.repository]);
  for (const [from, to] of Object.entries(tour.files)) {
    copy(to, path.join(site, 'media', to));
    const poster = from.endsWith('.png');
    const e = entry(to);
    Object.assign(e, { kind: poster ? 'screenshot' : 'video', ...clipOrigin, viewport: VIEW, device_scale_factor: 1, theme: 'light', shown: tour.shown, alt: poster ? tour.posterAlt : fill(tour.alt) });
    if (poster) e.caption = tour.caption;
  }
  for (const f of heroFiles) {
    copy(f.file, path.join(site, 'media', f.file));
    const [w, h] = report.files[f.file].size;
    Object.assign(entry(f.file), { kind: 'video', ...clipOrigin, viewport: { width: w / 2, height: h / 2 }, device_scale_factor: 2, theme: f.theme, shown: hero.shown, alt: hero.alt });
  }
  const [pw, ph] = report.files['hero-poster.png'].size;
  copy('hero-poster.png', path.join(site, 'media/hero-poster.png'));
  Object.assign(entry('hero-poster.png'), { kind: 'screenshot', ...clipOrigin, viewport: { width: pw / 2, height: ph / 2 }, device_scale_factor: 2, theme: 'light', shown: 'The first frame of the hero clip: the trace of the home page.', alt: hero.posterAlt, caption: hero.caption });
  for (const f of readme) copy(f, path.join(args.apply, 'docs/images', f));
  media.hero = 'hero-poster.png';
  media.hero_video = heroFiles.filter((f) => f.type === 'webm').map((f) => ({ theme: f.theme, narrow: f.narrow, webm: f.file, mp4: f.file.replace('.webm', '.mp4') }));
  media.tour = { ...media.tour, webm: 'tour.webm', mp4: 'tour.mp4', poster: 'tour-poster.png' };
  Object.assign(entry(media.social), { derived_from: 'hero-poster.png' });
  // Files that no entry names any more, of an earlier set of pictures.
  const kept = new Set(want.map((f) => path.basename(f)).concat(media.social));
  media.files = media.files.filter((f) => kept.has(f.file));
  for (const f of fs.readdirSync(path.join(site, 'media'))) if (!kept.has(f.replace(/(-crop)?-\d+w\.webp$/, '.png'))) fs.rmSync(path.join(site, 'media', f));
  Object.assign(entry(media.social), { main_commit: report.commit, extractor_version: report.extractor });
  write('media.json', media);
  write('features.json', features);
  write('stale-media.json', { about: 'Media kept from an earlier release until they are retaken (ADR 0091 Revision 1). Empty: every file is from the current extractor version.', files: [] });
  run('python3', [path.join(site, 'tools/webp.py')]);
  run('node', [path.join(site, 'tools/social.cjs')], { env: process.env });
  say(`applied to ${args.apply}: review the diff, then run go test ./... in site/`);
}

main().catch((e) => { console.error(e); process.exit(1); });
