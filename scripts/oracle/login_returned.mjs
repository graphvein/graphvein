// Serves five Next.js fixtures and compares each route's answer to a request
// without a login with its state in the golden. See login_returned.sh.
import { spawn } from "node:child_process";
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { join } from "node:path";

const [scratch, fixture] = process.argv.slice(2);
const golden = JSON.parse(readFileSync(`${fixture}.golden.json`, "utf8"));
// nextapp's route that writes to a database and the one that posts to another
// host are not served.
const apps = [
  { name: "nextreturn", leave: [] },
  { name: "nextglobal", leave: [] },
  { name: "nextlate", leave: [] },
  { name: "nextpages", leave: [] },
  { name: "nextapp", leave: ["unknown/late", "unknown/posted", "unknown/some"] },
];

// The routes of app/api or pages/api, each with its file.
const routes = (dir, at = "") =>
  readdirSync(join(dir, at), { withFileTypes: true }).flatMap((e) => {
    if (e.isDirectory()) return routes(dir, join(at, e.name));
    if (e.name === "route.ts") return [{ route: at, file: join(dir, at, e.name) }];
    return dir.endsWith("pages/api") ? [{ route: join(at, e.name.replace(/\.ts$/, "")), file: join(dir, at, e.name) }] : [];
  });

async function ask(url, method, headers = {}) {
  const init = { method, headers, redirect: "manual" };
  if (method === "POST") init.body = "{}";
  for (let i = 0; ; i++) {
    try {
      return (await fetch(url, init)).status;
    } catch (error) {
      if (i > 60) throw error;
      await new Promise((done) => setTimeout(done, 500));
    }
  }
}

// free is the first port from 48270 to 48279 that nobody listens on.
async function free() {
  for (let port = 48270; port < 48280; port++) {
    const ok = await new Promise((done) => {
      const probe = createServer();
      probe.once("error", () => done(false));
      probe.listen(port, "127.0.0.1", () => probe.close(() => done(true)));
    });
    if (ok) return port;
  }
  throw new Error("no free port from 48270 to 48279");
}

let served = 0;
const wrong = [];
for (const app of apps) {
  const dir = join(scratch, app.name);
  rmSync(dir, { recursive: true, force: true });
  cpSync(join(fixture, app.name), dir, { recursive: true });
  // What the code asks at run time: it lets a visitor through.
  writeFileSync(join(dir, "settings.json"), JSON.stringify({ allowed: true }));
  writeFileSync(join(dir, "users.json"), JSON.stringify({ nobody: { guest: true } }));
  const port = await free();
  const server = spawn(process.execPath, [join(scratch, "node_modules/next/dist/bin/next"), "dev", "-H", "127.0.0.1", "-p", String(port)], {
    cwd: dir, stdio: "ignore", env: { ...process.env, APP_SECRET: "secret", AUTH_SECRET: "a-secret-of-32-letters-for-a-test", BETTER_AUTH_URL: "http://127.0.0.1", NEXTAUTH_SECRET: "secret", NEXT_TELEMETRY_DISABLED: "1" },
  });
  try {
    const pages = app.name === "nextpages";
    for (const { route, file } of routes(join(dir, pages ? "pages/api" : "app/api")).sort((a, b) => (a.route < b.route ? -1 : 1))) {
      if (app.leave.includes(route)) continue;
      const method = /function POST/.test(readFileSync(file, "utf8")) ? "POST" : "GET";
      const state = golden[pages ? `nextjs_pages ANY /api/${route}` : `nextjs ${method} /api/${route}`]?.state;
      const status = await ask(`http://127.0.0.1:${port}/api/${route}`, method);
      const refused = status === 401 || status === 403;
      served++;
      if (state === undefined || (state === "seen" && !refused) || (state === "none_seen" && (refused || status >= 500))) {
        wrong.push(`${method} /api/${route}: ${state}, answered ${status}`);
      }
      console.log(`${state}\t${status}\t${method} /api/${route}`);
    }
    if (app.name === "nextreturn") {
      const status = await ask(`http://127.0.0.1:${port}/api/seen/sealed?bad=1`, "GET");
      console.log(`a wrong query\t${status}\tGET /api/seen/sealed`);
      if (status !== 400) wrong.push(`a wrong query: ${status}, not 400`);
    }
  } finally {
    server.kill();
  }
}
// The procedures behind a step that signs visitors in as guests.
const guests = join(scratch, "node_modules/company-guests");
mkdirSync(guests, { recursive: true });
writeFileSync(join(guests, "package.json"), JSON.stringify({ name: "company-guests", type: "module", main: "index.js" }));
writeFileSync(join(guests, "index.js"), "export const guests = () => (req, res, next) => { req.user = { guest: true }; next(); };\n");
const front = join(scratch, "trpcfront");
rmSync(front, { recursive: true, force: true });
cpSync(join(fixture, "trpcfront"), front, { recursive: true });
const server = spawn(process.execPath, ["server.ts"], { cwd: front, stdio: "inherit" });
try {
  for (const [name, want] of [["seen.header", 401], ["unknown.behind", 200], ["unknown.inside", 200]]) {
    const status = await ask(`http://127.0.0.1:4003/trpc/${name}`, "GET");
    const state = golden[`trpc trpcfront/server.ts ${name}`]?.state;
    served++;
    if (status !== want || (state === "seen") !== (want === 401)) wrong.push(`${name}: ${state}, answered ${status}`);
    console.log(`${state}\t${status}\t${name}`);
  }
} finally {
  server.kill();
}
console.log(`${served} routes served, ${wrong.length} disagreements`);
for (const w of wrong) console.log(w);
process.exit(wrong.length === 0 ? 0 : 1);
