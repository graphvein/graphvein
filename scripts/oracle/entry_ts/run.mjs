// run.mjs: the TypeScript entry oracle's driver (README.md next to this
// file). For every probe of a round-0 manifest it copies the probe's
// fixture directory to OUT/work, links the library release under test into
// its node_modules, and runs the probe's programs as real processes:
//
//   - commander and yargs programs: `node PROGRAM WORDS...` once per command
//     path the manifest names (served, absent, implicit commands, the empty
//     path) and `--help` at each parent of a hidden command, with the real
//     `parse`/`parseAsync`/`.argv` the program calls (nothing is stubbed);
//     the fixture handlers print `ran <name>`, so a run records which
//     handler the library dispatched, its exit status and its first error
//     line; `--help` runs at the parent of every path with a `hidden`
//     attribute (true or false);
//   - MCP programs: `node --import mcp-preload.mjs PROGRAM`: the preload
//     swaps each connected server's transport for the SDK's in-memory one
//     and lists and calls the tools through a real client; a truth entry's
//     `stdin` is written to the program's standard input (the first
//     message a client sends: a server v2 `serveStdio` program builds its
//     server from its factory only then); its `argv` are the words after
//     the program (a command whose handler starts the server);
//   - a truth entry with `script` runs the program through that script of
//     the probe's package.json (`sh -c "<script> words..."`, the tools'
//     node_modules/.bin first on PATH, as `npm run` does), so the runner
//     the script names (ts-node, tsx, babel-node, node, also with -r or
//     --import preloads or through a symbolic link) runs it; a probe with `build` runs
//     that script once per release before its programs (tsup, tsc,
//     esbuild writing the compiled output the programs import). Such
//     probes get a node_modules holding the release under test and the
//     tools (LIBS/tools: run.sh installs them).
//
// Each probe runs at the release its package.json pins and, unless the
// probe pins a release of an older line on purpose (`"oracle": "pinned"` in
// the manifest's oracle_runs), at every representative release of the
// library's behaviour lines (LINES below). Output: OUT/truth.jsonl, one row
// per probe, truth entry and release.
//
// Usage: node run.mjs OUT LIBS MANIFEST [FIXTURE_ROOT]
// LIBS holds one directory per release (`commander-15.1.0/node_modules`,
// ...; run.sh makes them). Fixture code only, never corpus code.
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const [out, libs, manifestPath, fixtureRoot = path.resolve(here, "../../..")] = process.argv.slice(2);
const timeout = Number(process.env.ENTRY_ORACLE_TIMEOUT || 20) * 1000;

// Representative releases of the behaviour lines (the audit's line table).
export const LINES = {
  commander: ["8.3.0", "9.5.0", "11.1.0", "12.1.0", "13.1.0", "14.0.3", "15.0.0", "15.1.0"],
  "@commander-js/extra-typings": ["14.0.0", "15.1.0"],
  yargs: ["17.7.2", "18.2.0"],
  "@modelcontextprotocol/sdk": ["1.24.3", "1.27.1", "1.32.1", "1.32.2"],
  "@modelcontextprotocol/server": ["2.0.0", "2.4.0"],
};
const SLUG = { commander: "commander", "@commander-js/extra-typings": "extra", yargs: "yargs", "@modelcontextprotocol/sdk": "sdk", "@modelcontextprotocol/server": "server" };

function family(pkg) {
  const deps = { ...(pkg.dependencies || {}) };
  for (const lib of ["@commander-js/extra-typings", "@modelcontextprotocol/server", "@modelcontextprotocol/sdk", "commander", "yargs"]) {
    if (deps[lib]) return { lib, pin: deps[lib] };
  }
  return null;
}

function copyDir(src, dst) {
  fs.rmSync(dst, { recursive: true, force: true });
  fs.cpSync(src, dst, { recursive: true });
}

// scriptCommand returns the argv that runs a package script with words
// appended (npm run semantics: sh -c, node_modules/.bin on PATH).
function scriptCommand(work, name, words) {
  const pkg = JSON.parse(fs.readFileSync(path.join(work, "package.json"), "utf8"));
  const script = (pkg.scripts || {})[name];
  if (!script) throw new Error(`no script ${name}`);
  return ["/bin/sh", ["-c", `${script} "$@"`, "sh", ...words]];
}

function runNode(cwd, args, env, input, script) {
  const bin = path.join(cwd, "node_modules", ".bin");
  const PATH = `${bin}:${path.dirname(process.execPath)}:${process.env.PATH}`;
  const [cmd, argv] = script ? scriptCommand(cwd, script, args.slice(1)) : [process.execPath, args];
  const r = spawnSync(cmd, argv, { cwd, env: { PATH, HOME: process.env.HOME, ...env }, encoding: "utf8", timeout, input });
  const stdout = r.stdout || "", stderr = r.stderr || "";
  const ran = stdout.split("\n").filter((l) => l.startsWith("ran ")).map((l) => l.slice(4).trim());
  // The error a run ends with: the `Error: ...` line Node prints for an
  // uncaught exception (or the library's own `error: ...` line), else the
  // start of standard error.
  const lines = stderr.split("\n");
  const errLine = lines.find((l) => /^(\w*Error|error)( \[\w+\])?: /.test(l)) || lines.find((l) => l.trim()) || "";
  // The work copy's absolute path is the oracle's scratch, not the probe's:
  // an error naming a file shows it relative to the probe.
  const err = errLine.split(cwd + "/").join("./");
  return { exit: r.status === null ? (r.signal || "timeout") : r.status, ran, stdout: stdout.slice(0, 4000), err: err.slice(0, 300) };
}

function words(p) {
  return p === "" ? [] : p.split(" ");
}

const manifest = fs.readFileSync(manifestPath, "utf8").trim().split("\n").map((l) => JSON.parse(l));
fs.mkdirSync(path.join(out, "work"), { recursive: true });
const rows = [];
for (const probe of manifest) {
  const fx = path.join(fixtureRoot, probe.fixture);
  const pkg = JSON.parse(fs.readFileSync(path.join(fx, "package.json"), "utf8"));
  const fam = family(pkg);
  if (!fam) { rows.push({ id: probe.id, error: "no library dependency in package.json" }); continue; }
  // The release under test: the package.json pin, or (a range) the
  // manifest's `oracle_runs.selected`. `pinned`: that release only (a probe
  // written for one release of an older line).
  const runs = probe.oracle_runs || {};
  const selected = runs.selected || fam.pin;
  const versions = [selected, ...(runs.pinned ? [] : LINES[fam.lib].filter((v) => v !== selected))];
  for (const ver of versions) {
    const lib = path.join(libs, `${SLUG[fam.lib]}-${ver}`, "node_modules");
    if (!fs.existsSync(lib)) { rows.push({ id: probe.id, release: `${fam.lib}@${ver}`, error: `release not prepared: ${lib}` }); continue; }
    const work = path.join(out, "work", probe.id.replace(/[^A-Za-z0-9]+/g, "-"), ver);
    copyDir(fx, work);
    // Inert names of the fixture (README): restore the real ones.
    // A probe with a committed node_modules (stored as `_node_modules`)
    // runs with it; any other gets the release under test linked in.
    fs.rmSync(path.join(work, "node_modules"), { recursive: true, force: true });
    const tools = probe.build || probe.truth.some((t) => t.script);
    if (fs.existsSync(path.join(work, "_node_modules"))) fs.renameSync(path.join(work, "_node_modules"), path.join(work, "node_modules"));
    else if (tools) {
      // The release under test and the tools, side by side.
      const nm = path.join(work, "node_modules");
      fs.mkdirSync(path.join(nm, ".bin"), { recursive: true });
      for (const src of [path.join(libs, "tools", "node_modules"), lib]) {
        for (const name of fs.readdirSync(src)) {
          if (name === ".bin" || name.startsWith(".")) continue;
          if (name.startsWith("@")) {
            fs.mkdirSync(path.join(nm, name), { recursive: true });
            for (const sub of fs.readdirSync(path.join(src, name))) {
              fs.rmSync(path.join(nm, name, sub), { force: true, recursive: true });
              fs.symlinkSync(path.join(src, name, sub), path.join(nm, name, sub));
            }
            continue;
          }
          fs.rmSync(path.join(nm, name), { force: true, recursive: true });
          fs.symlinkSync(path.join(src, name), path.join(nm, name));
        }
        if (fs.existsSync(path.join(src, ".bin"))) {
          for (const b of fs.readdirSync(path.join(src, ".bin"))) {
            fs.rmSync(path.join(nm, ".bin", b), { force: true });
            fs.symlinkSync(fs.realpathSync(path.join(src, ".bin", b)), path.join(nm, ".bin", b));
          }
        }
      }
    } else fs.symlinkSync(lib, path.join(work, "node_modules"));
    if (probe.build) {
      const b = runNode(work, ["", ...(probe.build_args || [])], {}, undefined, probe.build);
      if (b.exit !== 0) rows.push({ id: probe.id, release: `${fam.lib}@${ver}`, error: `build failed: ${b.err}` });
    }
    probe.truth.forEach((t, ti) => {
      const env = { ...(t.env || {}) };
      const obs = { id: probe.id, entry: ti, release: `${fam.lib}@${ver}`, selected: ver === selected, kind: t.kind, runs: {} };
      if (t.kind === "mcp") {
        const sdk = fam.lib === "@modelcontextprotocol/server"
          ? path.join(lib, "@modelcontextprotocol/sdk") : path.join(lib, "@modelcontextprotocol/sdk");
        const r = runNode(work, ["--import", path.join(here, "mcp-preload.mjs"), t.program, ...(t.argv || [])], {
          ...env, ORACLE_MCP_SDK: sdk, ORACLE_MCP_FLAVOUR: fam.lib === "@modelcontextprotocol/server" ? "v2" : "v1",
          ORACLE_MCP_SERVER: path.join(lib, "@modelcontextprotocol/server"),
        }, t.stdin);
        const line = r.stdout.split("\n").find((l) => l.startsWith("@@oracle "));
        obs.runs[""] = { exit: r.exit, err: r.err, ran: r.ran, servers: line ? JSON.parse(line.slice(9)).servers : null };
      } else {
        const paths = new Set([""]);
        for (const p of Object.keys(t.served || {})) paths.add(p);
        for (const p of t.absent || []) paths.add(p);
        for (const d of t.defaults || []) paths.add(d.includes(" ") ? d : d);
        for (const p of paths) {
          const r = runNode(work, [t.program, ...words(p)], env, undefined, t.script);
          delete r.stdout;
          obs.runs[p] = r;
        }
        for (const [p, a] of Object.entries(t.attributes || {})) {
          if (a.hidden === undefined) continue;
          const parent = words(p).slice(0, -1).join(" ");
          const r = runNode(work, [t.program, ...words(parent), "--help"], env, undefined, t.script);
          obs.runs[`${parent}${parent ? " " : ""}--help`] = { exit: r.exit, ran: r.ran, err: r.err, help: r.stdout };
        }
        for (const d of t.defaults || []) {
          const r = runNode(work, [t.program, ...words(d)], env, undefined, t.script);
          obs.runs[d] = { exit: r.exit, ran: r.ran, err: r.err, output: r.stdout.length > 0 };
        }
      }
      rows.push(obs);
    });
  }
}
fs.writeFileSync(path.join(out, "truth.jsonl"), rows.map((r) => JSON.stringify(r)).join("\n") + "\n");
console.log(`entry_ts oracle: ${rows.length} rows in ${path.join(out, "truth.jsonl")}`);
