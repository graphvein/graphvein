// checkmanifest compares the oracle's observations (OUT/truth.jsonl of
// run.mjs) with a round-0 manifest's truth, at the release each probe
// selects, and lists for the other behaviour lines' releases every probe
// whose observations differ from that truth (to be explained by the
// audit's behaviour lines). Exit status 1 when a probe disagrees at its
// selected release.
//
// Usage: node checkmanifest.mjs MANIFEST OUT/truth.jsonl
//
// Truth entries (manifest `truth`, one per program and environment):
//   CLI (`commander`, `yargs`): `served` {path: handler}: running the path
//   prints exactly `ran <handler>` ("" = no handler runs, a list = these
//   handlers in order, "executable:<name>" = commander tries to start the
//   executable `<program>-<name>`); `absent`
//   [path]: the path runs no handler its parent path does not run;
//   `defaults` [path]: an implicit command (help, completion) answers with
//   output and runs no handler; `attributes` {path: {hidden: true}}: the
//   parent's --help does not list the word (`hidden: false`: it lists it); `throws` "text": every run
//   exits non-zero with that text and runs no handler.
//   MCP (`mcp`): `tools` {name: {handler, title?, read_only?,
//   destructive?}}: exactly these tools are listed, each call prints
//   `ran <handler>`; `absent` [name]; `throws` "text": the program dies
//   with it (or every server it connects fails the client's initialize
//   with it) and lists nothing.
import fs from "node:fs";

const [manifestPath, truthPath] = process.argv.slice(2);
const manifest = fs.readFileSync(manifestPath, "utf8").trim().split("\n").map((l) => JSON.parse(l));
const obs = fs.readFileSync(truthPath, "utf8").trim().split("\n").map((l) => JSON.parse(l));

const eq = (a, b) => JSON.stringify(a) === JSON.stringify(b);
function parentOf(p) {
  const w = p === "" ? [] : p.split(" ");
  return w.slice(0, -1).join(" ");
}

export function check(t, o) {
  const bad = [];
  if (t.kind === "mcp") {
    const run = o.runs[""];
    if (t.throws) {
      // The program dies with the text, or the server it connected fails
      // to answer the client's initialize with it (a server info getter
      // that throws: no tool is listed).
      const initFails = run.servers && run.servers.length > 0 && run.servers.every((s) => !s.tools && String(s.error).includes(t.throws));
      if (run.exit === 0 && run.servers && run.servers.some((s) => s.tools)) bad.push(`expected a throw (${t.throws}); tools listed`);
      else if (!String(run.err).includes(t.throws) && !initFails) bad.push(`throw text: got ${JSON.stringify(run.err)}`);
      return bad;
    }
    if (!run.servers || run.servers.length === 0) { bad.push(`no server connected (exit ${run.exit}: ${run.err})`); return bad; }
    const s = run.servers[t.server || 0];
    if (!s || !s.tools) { bad.push(`server ${t.server || 0}: no listing (${s && s.error})`); return bad; }
    const names = s.tools.map((x) => x.name).sort();
    const want = Object.keys(t.tools || {}).sort();
    if (!eq(names, want)) bad.push(`tools ${JSON.stringify(names)}, want ${JSON.stringify(want)}`);
    for (const [name, w] of Object.entries(t.tools || {})) {
      const got = s.tools.find((x) => x.name === name);
      if (!got) continue;
      if (w.handler !== undefined && !eq(s.calls[name], w.handler === "" ? [] : [w.handler])) bad.push(`${name}: ran ${JSON.stringify(s.calls[name])}, want ${w.handler}`);
      if (w.title !== undefined && got.title !== w.title && !(got.annotations && got.annotations.title === w.title)) bad.push(`${name}: title ${got.title}`);
      if (w.read_only !== undefined && (got.annotations || {}).readOnlyHint !== w.read_only) bad.push(`${name}: readOnlyHint ${JSON.stringify((got.annotations || {}).readOnlyHint)}`);
      if (w.destructive !== undefined && (got.annotations || {}).destructiveHint !== w.destructive) bad.push(`${name}: destructiveHint ${JSON.stringify((got.annotations || {}).destructiveHint)}`);
    }
    for (const name of t.absent || []) if (names.includes(name)) bad.push(`${name} listed, want absent`);
    return bad;
  }
  const runs = o.runs;
  if (t.throws) {
    for (const [p, r] of Object.entries(runs)) {
      if (r.exit === 0 || r.ran.length || !String(r.err).includes(t.throws)) bad.push(`'${p}': expected throw ${JSON.stringify(t.throws)}, got exit ${r.exit} ran ${JSON.stringify(r.ran)} err ${JSON.stringify(r.err)}`);
    }
    return bad;
  }
  for (const [p, h] of Object.entries(t.served || {})) {
    const r = runs[p];
    if (typeof h === "string" && h.startsWith("executable:")) {
      // An executable subcommand: commander spawns `<program>-<name>`; the
      // fixture has none, so the run fails naming it and runs no handler.
      const name = h.slice("executable:".length);
      if (!r || r.ran.length || !String(r.err).includes("-" + name)) bad.push(`'${p}': want executable ${name}, got exit ${r && r.exit} ran ${JSON.stringify(r && r.ran)} err ${JSON.stringify(r && r.err)}`);
      continue;
    }
    const want = Array.isArray(h) ? h : h === "" ? [] : [h];
    if (!r || !eq(r.ran, want)) bad.push(`'${p}': ran ${JSON.stringify(r && r.ran)} (exit ${r && r.exit} ${r && r.err}), want ${JSON.stringify(want)}`);
  }
  for (const p of t.absent || []) {
    const r = runs[p], par = runs[parentOf(p)];
    if (!r) { bad.push(`'${p}': not run`); continue; }
    const extra = r.ran.filter((x) => !(par && par.ran.includes(x)));
    if (extra.length) bad.push(`'${p}': ran ${JSON.stringify(r.ran)}, want nothing of its own`);
  }
  for (const d of t.defaults || []) {
    const r = runs[d];
    if (!r || r.ran.length || !r.output) bad.push(`implicit '${d}': ran ${JSON.stringify(r && r.ran)}, output ${r && r.output}, exit ${r && r.exit}`);
  }
  for (const [p, a] of Object.entries(t.attributes || {})) {
    if (a.hidden === undefined) continue;
    const parent = parentOf(p);
    const r = runs[`${parent}${parent ? " " : ""}--help`];
    const word = p.split(" ").pop();
    // commander lists `  word ...`; yargs `  <program> word ...`.
    const listed = r && new RegExp(`^\\s+(\\S+ )?${word}(\\s|\\||$)`, "m").test(r.help || "");
    if (a.hidden && (!r || listed)) bad.push(`'${p}': listed by --help, want hidden`);
    if (!a.hidden && !listed) bad.push(`'${p}': not listed by --help, want listed`);
  }
  return bad;
}

if (process.argv[1] && process.argv[1].endsWith("checkmanifest.mjs")) {
  let fail = 0, confirmed = 0;
  const differs = [];
  for (const probe of manifest) {
    const mine = obs.filter((o) => o.id === probe.id);
    const sel = mine.filter((o) => o.selected);
    if (sel.length === 0) { console.log(`MISSING ${probe.id}: no run at the selected release`); fail++; continue; }
    let ok = true;
    for (const o of sel) {
      const bad = check(probe.truth[o.entry], o);
      if (bad.length) { ok = false; console.log(`DISAGREE ${probe.id} [${o.entry}] ${o.release}: ${bad.join("; ")}`); }
    }
    if (ok) confirmed++; else fail++;
    for (const o of mine.filter((x) => !x.selected)) {
      const bad = o.runs ? check(probe.truth[o.entry], o) : [o.error];
      if (bad.length) differs.push(`${probe.id} [${o.entry}] ${o.release}: ${bad.join("; ")}`);
    }
  }
  console.log(`confirmed ${confirmed} of ${manifest.length} probes at their selected releases`);
  if (differs.length) {
    console.log("other lines differing from the selected release's truth:");
    for (const d of differs) console.log("  " + d);
  }
  process.exit(fail ? 1 : 0);
}
