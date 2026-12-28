// The runs behind login_procedures.sh.
import { spawn, spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { createRequire } from "node:module";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [scratch, fixture, goldenFile] = process.argv.slice(2);
const golden = JSON.parse(readFileSync(goldenFile, "utf8"));
const refused = (status) => status === 401 || status === 403;
let compared = 0;
const wrong = [];

/** states are the golden's decided entries whose name starts with prefix. */
function states(prefix) {
  return Object.entries(golden)
    .filter(([name, v]) => name.startsWith(prefix) && v.state !== "not_known")
    .map(([name, v]) => ({ name: name.slice(name.lastIndexOf(" ") + 1), state: v.state }));
}

function compare(what, state, stopped, detail) {
  compared++;
  const agrees = (state === "seen") === stopped;
  console.log(`${agrees ? "ok  " : "DIFF"} ${what}: ${state}, ${detail}`);
  if (!agrees) wrong.push(what);
}

const { build } = createRequire(path.join(scratch, "trpc/package.json"))("esbuild");

/** bundle builds one entry of a fixture app; stubs stand for the made-up
 * packages and for the session library. */
async function bundle(app, entry, modules, stubs = {}) {
  const out = path.join(scratch, `${app}.mjs`);
  await build({
    entryPoints: [path.join(fixture, app, entry)],
    outfile: out,
    bundle: true,
    platform: "node",
    format: "esm",
    logLevel: "error",
    nodePaths: [path.join(scratch, modules, "node_modules"), path.join(scratch, "trpc/node_modules")],
    banner: { js: 'import { createRequire } from "node:module"; const require = createRequire(import.meta.url);' },
    plugins: [
      {
        name: "stubs",
        setup(b) {
          b.onResolve({ filter: /^(company-|next-auth$)/ }, (a) => ({ path: a.path, namespace: "stub" }));
          b.onLoad({ filter: /.*/, namespace: "stub" }, (a) => ({ contents: stubs[a.path] ?? "export {}" }));
        },
      },
    ],
  });
  return pathToFileURL(out).href;
}

/** ask sends a query, or a mutation when the query is refused as one. */
async function ask(send, procedure, headers) {
  const get = await send(`${procedure}`, { headers });
  if (get.status !== 405 && get.status !== 404) return get.status; // tRPC 11 and 10
  return (await send(`${procedure}`, { method: "POST", headers: { ...headers, "content-type": "application/json" }, body: "{}" })).status;
}

async function procedures(app, send, login) {
  for (const { name, state } of states(`trpc ${app}/`)) {
    const without = await ask(send, name, {});
    const withLogin = await ask(send, name, login);
    compare(`${app} ${name}`, state, refused(without), `without a login ${without}, with one ${withLogin}`);
    // A login opens it, or a role is asked for beside it.
    if (state === "seen" && withLogin === 401) wrong.push(`${app} ${name}: a login does not open it`);
  }
}

// A Next.js route handler is a function of a Request.
{
  const url = await bundle("trpcapp", "app/api/trpc/[trpc]/route.ts", "trpc", { "company-audit": "export const audit = ({ next }) => next();" });
  const { GET, POST } = await import(url);
  await procedures("trpcapp", (p, init) => (init.method === "POST" ? POST : GET)(new Request(`http://127.0.0.1/api/trpc/${p}`, init)), { authorization: "Bearer token-ana" });
}

// An API route of the Pages Router gets Node's request with the query.
{
  const url = await bundle("trpcpages", "pages/api/trpc/[trpc].ts", "trpc10", {
    "next-auth": 'export const getServerSession = async (req) => (req.headers.cookie ? { user: { id: "ana", plan: "team" } } : null);',
  });
  const { default: handler } = await import(url);
  const server = createServer((req, res) => {
    req.query = { trpc: new URL(req.url, "http://x").pathname.split("/").pop() };
    handler(req, res);
  });
  await new Promise((done) => server.listen(48280, "127.0.0.1", done));
  await procedures("trpcpages", (p, init) => fetch(`http://127.0.0.1:48280/api/trpc/${p}`, init), { cookie: "session=1" });
  server.close();
  server.closeAllConnections();
}

// The standalone server listens on its own port, 4001 in the fixture.
{
  await bundle("trpcserver", "server.ts", "trpc");
  const file = path.join(scratch, "trpcserver.mjs");
  writeFileSync(file, readFileSync(file, "utf8").replace("listen(4001)", 'listen(48281, "127.0.0.1")'));
  const child = spawn(process.execPath, [file], { stdio: "inherit" });
  try {
    for (let i = 0; i < 50; i++) {
      if (await fetch("http://127.0.0.1:48281/none.ping").then(() => true, () => false)) break;
      await new Promise((done) => setTimeout(done, 100));
    }
    await procedures("trpcserver", (p, init) => fetch(`http://127.0.0.1:48281/${p}`, init), { "x-api-key": "key-1" });
  } finally {
    child.kill();
  }
}

// Server actions: each form of the page is sent as a browser without
// JavaScript sends it. The store writes a line per access, so that data that
// was read or written is seen.
{
  const app = path.join(scratch, "actions");
  const log = path.join(scratch, "store.log");
  for (const d of ["app", "lib", ".next"]) rmSync(path.join(app, d), { recursive: true, force: true });
  for (const d of ["app", "lib"]) cpSync(path.join(fixture, "actionsapp", d), path.join(app, d), { recursive: true });
  cpSync(path.join(fixture, "actionsapp/tsconfig.json"), path.join(app, "tsconfig.json"));
  mkdirSync(path.join(app, "app/login"), { recursive: true });
  writeFileSync(path.join(app, "app/login/page.tsx"), "export default function Login() { return <p>login</p>; }\n");
  writeFileSync(path.join(app, "app/layout.tsx"), "export default function Layout({ children }: { children: any }) { return <html><body>{children}</body></html>; }\n");
  writeFileSync(path.join(app, "next.config.mjs"), "export default { typescript: { ignoreBuildErrors: true }, eslint: { ignoreDuringBuilds: true } };\n");
  // The made-up package has no code to install.
  rmSync(path.join(app, "app/orders/unknown.ts"));
  const store = path.join(app, "lib/store.ts");
  writeFileSync(
    store,
    'import { appendFileSync } from "node:fs";\n' +
      readFileSync(store, "utf8").replace(/(async \w+\([^)]*\) \{\n)/g, `$1    appendFileSync(${JSON.stringify(log)}, "touched\\n");\n`),
  );
  const next = path.join(app, "node_modules/next/dist/bin/next");
  const env = { ...process.env, NEXT_TELEMETRY_DISABLED: "1" };
  const built = spawnSync(process.execPath, [next, "build"], { cwd: app, env, encoding: "utf8" });
  if (built.status !== 0) throw new Error(`next build failed\n${built.stdout}\n${built.stderr}`);
  const child = spawn(process.execPath, [next, "start", "-p", "48282", "-H", "127.0.0.1"], { cwd: app, env, stdio: "ignore" });
  const at = "http://127.0.0.1:48282/orders";
  const lines = () => (existsSync(log) ? readFileSync(log, "utf8").split("\n").length - 1 : 0);
  try {
    let html = "";
    for (let i = 0; i < 100 && html === ""; i++) {
      html = await fetch(at).then((r) => (r.ok ? r.text() : ""), () => "");
      if (html === "") await new Promise((done) => setTimeout(done, 100));
    }
    const send = async (name, headers) => {
      const form = new RegExp(`<form[^>]*id="${name}"[^>]*>(.*?)</form>`, "s").exec(html)?.[1];
      if (form === undefined) throw new Error(`no form ${name}`);
      const body = new FormData();
      for (const m of form.matchAll(/<input[^>]*>/g)) {
        const field = /name="([^"]*)"/.exec(m[0])?.[1];
        if (field !== undefined) body.append(field.replaceAll("&amp;", "&"), /value="([^"]*)"/.exec(m[0])?.[1]?.replaceAll("&quot;", '"') ?? "");
      }
      const before = lines();
      const answer = await fetch(at, { method: "POST", body, headers: { ...headers, origin: "http://127.0.0.1:48282" }, redirect: "manual" });
      await answer.arrayBuffer();
      return { status: answer.status, to: answer.headers.get("location"), touched: lines() - before };
    };
    for (const { name, state } of states("server action ACTION ")) {
      const without = await send(name, {});
      const signedIn = await send(name, { cookie: "session=session-ana" });
      const say = (r) => `${r.status}${r.to === null ? "" : ` to ${r.to}`} and ${r.touched} accesses`;
      const detail = `without a login ${say(without)}, with one ${say(signedIn)}`;
      // Seen: data is reached with a login only. whoami reaches none at all.
      compare(`action ${name}`, state, without.touched === 0 && signedIn.touched > 0, detail);
    }
  } finally {
    child.kill();
  }
}

console.log(`${compared} compared, ${wrong.length} disagreements${wrong.length > 0 ? `: ${wrong.join(", ")}` : ""}`);
process.exit(wrong.length > 0 ? 1 : 0);
