// The parts of the layered map (ADR 0156): every card and entry with its
// name, role and counts, and every link between two of them, from one
// /api/v0/architecture answer (of a repository, of its folders or of a whole
// project) and the Show switches. Pure, so the rules are tested without a
// canvas.
//
// Precision:
// - a link is one stored link of the answer in one direction, or a dependency
//   a file declares (its own kind, without a number); nothing here adds one;
// - what is not drawn is counted: calls without a link stand on the
//   component, hidden components in `hidden`;
// - an inferred role, link or join keeps its assumptions.

import { shortNames } from "@/lib/componentNames";
import type { ArchitectureResponse, Component, Database, Declared, ExternalCaller, ExternalSystem, Ghost, Link, LinkAssumption, RemoteMember, ServiceCard } from "@/api/architecture";
import { declaredAddress } from "@/components/DeclaredLink";
import { formatCount } from "@/lib/count";
import { databaseTitle, type ShowOptions } from "@/sections/architecture/model";

/** LineKind is the kind of a line, by colour and dash. */
export type LineKind = "code" | "net" | "ipc" | "sql" | "dep";

/** Chip is a count on a card, with its tooltip. */
export interface Chip {
  text: string;
  tip: string;
}

export type MarkKind = "gateway" | "unlinked" | "unmatched" | "deploy" | "across" | "unread" | "tls" | "packages" | "sdk" | "tests" | "out" | "in" | "subfolders";

/** Mark is a muted icon on a card. rest: it changes how the card reads and
 * shows at every zoom; the others are plain counts and show from 100 % on. */
export interface Mark {
  kind: MarkKind;
  count: number | null;
  tip: string;
  rest: boolean;
}

export type PartOf =
  | { type: "component"; component: Component }
  | { type: "folder"; component: Component }
  | { type: "database"; database: Database; services: ServiceCard[] }
  | { type: "service"; service: ServiceCard }
  | { type: "external"; external: ExternalSystem }
  | { type: "repository"; member: RemoteMember };

/** Part is one component, folder, database, queue, external system or other
 * repository of the map. */
export interface Part {
  /** The map's node id, as the page address names it. */
  id: string;
  /** The end the answer's links name. */
  end: string;
  of: PartOf;
  layer: string;
  role: string;
  roleLabel: string;
  /** True when the role holds only under an assumption. */
  roleAssumed: boolean;
  name: string;
  /** The name with the repository when another repository has the same one. */
  label: string;
  repository: string | null;
  /** The place as the panel shows it, and as the card's second line does
   * ("" when the name says it already). */
  place: string;
  where: string;
  technology: string;
  files: number;
  tests: number;
  chips: Chip[];
  marks: Mark[];
  inside: { name: string; count: number }[];
  /** The tooltip of the name: what the card has no room for. */
  tip: string;
}

/** MapLink is one direction of a stored link, a call to an external system,
 * or a declared dependency. */
export interface MapLink {
  id: string;
  source: string;
  target: string;
  kind: LineKind;
  count: number;
  /** The calls the other way of the same stored link. */
  back: number;
  link: Link | null;
  external: { system: ExternalSystem; caller: ExternalCaller } | null;
  declared: Declared | null;
  /** Lowest confidence as text ("0.7"), null for a fact. */
  inferred: string | null;
  /** The calls rest on an address the user gave. */
  yours: boolean;
  login: boolean;
  tls: boolean;
  stale: boolean;
}

export interface PartsModel {
  /** folders: the repository's one component is opened into its folders;
   * project: every repository of a project. */
  view: "components" | "folders" | "project";
  title: string;
  parts: Part[];
  links: MapLink[];
  /** The layers' titles by id, in order. */
  layers: { id: string; title: string }[];
  /** The start that all names of a layer share and leave out, by layer. */
  prefixes: Map<string, string>;
  /** Components a switch hides. */
  hidden: { docs: number; configured: number };
  byId: Map<string, Part>;
}

export const componentNode = (id: string) => `c:${id}`;

/** nodeOfEnd is the map node id of a link's end. */
export function nodeOfEnd(end: string): string {
  if (/^(?:[^:]+:)?(?:database|service):/.test(end) || end.startsWith("external:") || end.startsWith("repository:")) return end;
  return componentNode(end);
}

export const plural = (n: number, one: string, many = `${one}s`): string => `${formatCount(n)} ${n === 1 ? one : many}`;

/** compact is a count in four characters ("1.7K"). */
export function compact(n: number): string {
  if (n < 1000) return String(n);
  return n < 9950 ? `${(n / 1000).toFixed(1)}K` : `${String(Math.round(n / 1000))}K`;
}

const GHOST: Record<string, string> = {
  dynamic: "with an address built at run time",
  unmatched: "without a matching route",
  possible_route: "with a possible route",
  unplaced: "with an unknown base address",
  ambiguous: "that fit several routes",
  test_only: "that only fit a route of the tests",
};
const FAMILY_CALL: Record<string, [string, string, string]> = {
  http: ["HTTP call", "HTTP calls", "a route"],
  tauri_ipc: ["IPC call", "IPC calls", "a command"],
  rpc: ["RPC call", "RPC calls", "a procedure"],
};

/** What the statuses of an Electron message say (ADR 0155). */
const GHOST_MESSAGE: Record<string, string> = {
  dynamic: "with a channel built at run time",
  unmatched: "for which no handler was found",
  handler_unread: "whose handler may stand in code that isn't followed",
  other_method: "handled for the other way to send",
  ambiguous: "that fit several handlers",
  page_handler: "with a handler of one page",
  bridge_unread: "through a preload script that isn't read in full",
  not_let_through: "that a condition doesn't let through",
  several_channels: "to several channels",
  app_unknown: "in code of no known app",
  test_only: "that only test code handles",
};
/** ghostWords are the words of a ghost: for Electron those of messages. */
function ghostWords(g: Ghost, electron: boolean): { call: [string, string, string]; status: Record<string, string> } {
  if (electron && g.family === "tauri_ipc") return { call: ["IPC message", "IPC messages", "a channel"], status: GHOST_MESSAGE };
  return { call: FAMILY_CALL[g.family] ?? ["call", "calls", "a target"], status: GHOST };
}

/** ghostRows are a component's calls without a link: the count and why. */
export function ghostRows(ghosts: readonly Ghost[], electron = false): { count: number; text: string }[] {
  const several = ghosts.length > 1;
  return ghosts.flatMap((g) => Object.entries(g.by_status).map(([k, n]) => ({ count: n, text: `${several ? `${ghostWords(g, electron).call[n === 1 ? 0 : 1]} ` : ""}${ghostWords(g, electron).status[k] ?? k.replaceAll("_", " ")}` })));
}

function ghostTip(ghosts: readonly Ghost[], electron: boolean): string {
  return ghosts
    .map((g) => {
      // One reason holds for all of them: the count is said once.
      const { call: [one, many], status } = ghostWords(g, electron);
      const why = Object.entries(g.by_status).map(([k, n]) => ({ n, text: status[k] ?? k.replaceAll("_", " ") }));
      const calls = plural(g.total, one, many);
      return why.length === 1 ? `${calls} ${why[0]?.text ?? ""}` : `${calls}: ${why.map((w) => `${formatCount(w.n)} ${w.text}`).join(", ")}`;
    })
    .join("\n");
}

export { shortNames };

/** A layer leaves out a shared start of its names from this many parts on. */
const SHARED_FROM = 6;

/** sharedStart is the start all names share, up to a dash, dot, slash or
 * underscore; "" when there is none or a name is nothing else. */
export function sharedStart(names: readonly string[]): string {
  let start = names[0] ?? "";
  for (const n of names) while (!n.startsWith(start)) start = start.slice(0, -1);
  start = /^.*[-_./]/.exec(start)?.[0] ?? "";
  return names.every((n) => n.length > start.length) ? start : "";
}

const sum = (list: readonly number[]) => list.reduce((a, b) => a + b, 0);

function componentChips(c: Component, dependents: number, project: boolean): Chip[] {
  const k = c.counts;
  const out: Chip[] = [];
  const calls = () => {
    if (k.client_calls > 0) out.push({ text: plural(k.client_calls, "client call"), tip: `HTTP requests${k.client_wrapper_calls > 0 ? `. ${plural(k.client_wrapper_calls, "more goes", "more go")} through a wrapper function` : ""}` });
    else if (k.client_wrapper_calls > 0) out.push({ text: plural(k.client_wrapper_calls, "client call"), tip: "HTTP requests inside a wrapper function" });
  };
  const app = c.layer === "apps" && k.client_calls > k.routes && k.rpc_procedures === 0;
  if (k.rpc_calls > 0 && app) out.push({ text: plural(k.rpc_calls, "RPC call"), tip: "Calls to remote procedures" });
  if (app) calls();
  if (dependents > 0 && project && c.role.id === "package") out.push({ text: plural(dependents, "dependent"), tip: "Components that use this package" });
  if (dependents > 0 && (c.role.id === "database" || c.role.id === "queue")) out.push({ text: plural(dependents, "dependent"), tip: "From depends_on in the Compose file" });
  if (k.routes > 0) out.push({ text: plural(k.routes, "route"), tip: c.technology.join(", ") });
  if (k.rpc_procedures > 0) out.push({ text: plural(k.rpc_procedures, "procedure"), tip: c.technology.join(", ") });
  if (k.ipc_commands > 0) out.push({ text: k.ipc_framework === "electron" ? plural(k.ipc_commands, "IPC channel") : k.ipc_framework === "mixed" ? `${formatCount(k.ipc_commands)} IPC commands and channels` : plural(k.ipc_commands, "IPC command"), tip: k.ipc_framework === "electron" ? "Handlers and listeners of the messages between its windows and its main process" : "Commands the page calls in its own app" });
  if (k.rpc_calls > 0 && !app) out.push({ text: plural(k.rpc_calls, "RPC call"), tip: "Calls to remote procedures" });
  if (!app) calls();
  if (k.ipc_calls > 0) out.push({ text: plural(k.ipc_calls, k.ipc_framework === "electron" ? "IPC message" : "IPC call"), tip: k.ipc_wrapper_calls > 0 ? `${plural(k.ipc_wrapper_calls, "more goes", "more go")} through a wrapper function` : "" });
  if (k.tables > 0) out.push({ text: plural(k.tables, "table"), tip: "" });
  for (const i of c.inferred_kinds) out.push({ text: i.text.replace(", all inferred", ""), tip: `Inferred: ${i.assumptions.map((a) => a.text).join(" ")}` });
  if (k.files > 0) out.push({ text: plural(k.files, "file"), tip: "" });
  return out;
}

const deployText = (label: string) => label.replace(/^Dockerfile /, "").replace(/^compose service /, "Compose service ");

/** buildParts reads an answer into the parts and links of its map. */
export function buildParts(r: ArchitectureResponse, show: ShowOptions, single = false): PartsModel {
  const folders = r.whole === null && !single ? r.folders : null;
  const whole = r.whole;
  const repoName = (repo: string) => whole?.repositories.find((x) => x.repository === repo)?.name ?? repo;
  const components = folders?.components ?? r.components;
  const databases = folders?.databases ?? r.databases;
  const externals = folders?.external_systems ?? r.external_systems ?? [];
  const ghosts = folders?.ghosts ?? r.ghosts;
  const stored = folders?.links ?? r.links;
  const hidden = { docs: 0, configured: 0 };
  const visible = components.filter((c) => {
    if (c.visibility !== "hidden" || c.hidden_by === "tests") return true;
    if (c.hidden_by === "docs") {
      if (!show.docs) hidden.docs++;
      return show.docs;
    }
    if (!show.configured) hidden.configured++;
    return show.configured;
  });
  // The component that is opened into its folders stands for a declared
  // dependency of the repository no longer: its folders do.
  const ends = new Set<string>();
  for (const c of visible) ends.add(c.id);
  for (const d of databases) ends.add(d.id);
  const services = r.services.filter((s) => s.database === null || !ends.has(s.database));
  for (const s of services) ends.add(s.id);
  for (const x of externals) ends.add(x.id);
  const remotes = whole === null ? (r.project?.members ?? []) : [];
  for (const m of remotes) ends.add(m.id);

  const links: MapLink[] = [];
  const has = (a: string, b: string) => a !== b && ends.has(a) && ends.has(b);
  for (const l of stored) {
    if (!has(l.source, l.target)) continue;
    const kind: LineKind = l.family === "in_process" ? "code" : l.family === "sql" ? "sql" : l.family === "tauri_ipc" ? "ipc" : "net";
    const tier = l.weakest !== null && l.weakest !== "fact" ? l.weakest.replace(/^inferred /, "") : null;
    const base = { kind, link: l, external: null, declared: null, inferred: tier, yours: l.members.some((m) => declaredAddress(m.assumptions) !== null), login: loginSeen(l), tls: l.cells.tls.state === "as_configured" || l.cells.tls.state === "proven", stale: l.stale_reasons.length > 0 };
    // The tiers of a link count both ways: the facts of one direction are
    // told apart only when they are exactly its number.
    const facts = l.tiers.fact ?? 0;
    const factOnly = (n: number, other: number) => l.back_count > 0 && l.count > 0 && facts === n && facts !== other;
    if (l.count > 0) links.push({ ...base, id: l.id, source: nodeOfEnd(l.source), target: nodeOfEnd(l.target), count: l.count, back: l.back_count, inferred: factOnly(l.count, l.back_count) ? null : tier });
    if (l.back_count > 0) links.push({ ...base, id: `${l.id}~back`, source: nodeOfEnd(l.target), target: nodeOfEnd(l.source), count: l.back_count, back: l.count, inferred: factOnly(l.back_count, l.count) ? null : tier });
  }
  for (const x of externals) {
    for (const c of x.callers) {
      if (!has(c.component, x.id)) continue;
      links.push({ id: `external:${c.component}->${x.host}`, source: nodeOfEnd(c.component), target: x.id, kind: "net", count: c.calls, back: 0, link: null, external: { system: x, caller: c }, declared: null, inferred: c.inferred > 0 ? String(c.weakest) : null, yours: x.declared > 0, login: false, tls: false, stale: false });
    }
  }
  if (folders === null) {
    for (const d of r.declared) {
      if (!has(d.source, d.target)) continue;
      links.push({ id: d.id, source: nodeOfEnd(d.source), target: nodeOfEnd(d.target), kind: "dep", count: d.imports, back: 0, link: null, external: null, declared: d, inferred: d.assumptions.length > 0 ? "" : null, yours: false, login: false, tls: false, stale: false });
    }
  }

  const layerOf = new Map(visible.map((c) => [componentNode(c.id), c.layer]));
  const dependents = new Map<string, Set<string>>();
  const packagesOf = new Map<string, MapLink[]>();
  for (const l of links) {
    dependents.set(l.target, (dependents.get(l.target) ?? new Set<string>()).add(l.source));
    if (layerOf.get(l.target) === "packages") packagesOf.set(l.source, [...(packagesOf.get(l.source) ?? []), l]);
  }
  const names = shortNames(visible, r.repository, repoName);
  const parts: Part[] = [];
  // In a project the start all repositories share is left out of the names.
  const short = (name: string) => {
    const prefix = whole?.prefix ?? "";
    const rest = prefix !== "" && name.startsWith(prefix) ? name.slice(prefix.length) : name;
    return /[-_./]/.test(rest) || whole?.repositories.some((x) => x.name === rest) === true ? rest : name;
  };
  const own = (repo: string | null, path: string) => (repo !== null ? (path === "." ? repo : `${repo}/${path}`) : path === "." ? "./" : path);
  for (const c of visible) {
    const id = componentNode(c.id);
    const mine = ghosts.filter((g) => g.component === c.id);
    const name = folders !== null ? c.name : short(names.get(c.id) ?? c.name);
    // What holds for the one component is no fact of one of its folders.
    const stub = folders !== null ? undefined : r.stubs.find((s) => s.component === c.id);
    const across = folders !== null ? undefined : r.project?.across.find((a) => a.component === c.id);
    const uses = packagesOf.get(id) ?? [];
    const marks: Mark[] = [];
    if (folders !== null) {
      const out = links.filter((l) => l.source === id && l.kind === "code");
      const into = links.filter((l) => l.target === id && l.kind === "code");
      if (out.length > 0) marks.push({ kind: "out", count: sum(out.map((l) => l.count)), tip: `${plural(sum(out.map((l) => l.count)), "call or import", "calls and imports")} to ${plural(out.length, "folder")}`, rest: false });
      if (into.length > 0) marks.push({ kind: "in", count: sum(into.map((l) => l.count)), tip: `${plural(sum(into.map((l) => l.count)), "call or import", "calls and imports")} from ${plural(into.length, "folder")}`, rest: false });
      const subs = c.subfolders.filter((s) => s.name !== ".");
      if (subs.length > 0) marks.push({ kind: "subfolders", count: subs.length, tip: plural(subs.length, "subfolder"), rest: false });
    } else {
      if (c.state === "unread") marks.push({ kind: "unread", count: null, tip: `Manifest not read: ${c.manifests.map((m) => (m.unread !== null ? `${m.file}: ${m.unread}` : m.file)).join(", ")}`, rest: true });
      if (c.gateway !== null) marks.push({ kind: "gateway", count: null, tip: `Gateway: ${c.gateway.program}, ${c.gateway.files.join(", ")}`, rest: true });
      if (across !== undefined && across.linked_across > 0) marks.push({ kind: "across", count: across.linked_across, tip: `${plural(across.linked_across, "call")} linked to ${across.repositories.join(", ")}`, rest: true });
    }
    const unlinked = sum(mine.map((g) => g.total));
    if (unlinked > 0) marks.splice(folders !== null ? 0 : marks.length, 0, { kind: "unlinked", count: unlinked, tip: ghostTip(mine, c.counts.ipc_framework === "electron"), rest: true });
    const may = sum(databases.flatMap((d) => d.accessors.filter((a) => a.component === c.id).map((a) => a.may_also_use)));
    if (may > 0) marks.push({ kind: "unmatched", count: may, tip: `${plural(may, "query", "queries")} not matched to a table`, rest: true });
    if (folders === null) {
      if (c.markers.length > 0) marks.push({ kind: "deploy", count: null, tip: c.markers.map((m) => deployText(m.label)).join("\n"), rest: true });
      if (c.ingress.length > 0) marks.push({ kind: "tls", count: null, tip: c.ingress.map((g) => g.text).join("\n"), rest: true });
      if (uses.length > 0) marks.push({ kind: "packages", count: uses.length, tip: `Uses ${plural(uses.length, "package")}: ${formatCount(sum(uses.map((l) => l.count)))} calls and imports`, rest: false });
      if (stub !== undefined && show.sdk) marks.push({ kind: "sdk", count: stub.packages, tip: `SDK imports: ${plural(stub.packages, "external package")}`, rest: false });
    }
    if (c.counts.test_files > 0) marks.push({ kind: "tests", count: c.counts.test_files, tip: plural(c.counts.test_files, "test file"), rest: false });
    const folder = folders !== null;
    const place = own(c.repository, c.directory);
    parts.push({
      id,
      end: c.id,
      of: { type: folder ? "folder" : "component", component: c },
      layer: c.layer,
      role: c.role.id,
      roleLabel: c.role.label,
      roleAssumed: c.role.assumptions.length > 0,
      name,
      label: name,
      repository: c.repository,
      place,
      where: folder ? plural(c.counts.files - c.counts.test_files, "file") : whole !== null ? (c.directory === "." ? "" : repoName(c.repository ?? "")) : c.directory === "." || c.directory === name ? "" : c.directory,
      technology: folder ? "" : c.technology.join(", "),
      files: c.counts.files,
      tests: c.counts.test_files,
      chips: folder ? (c.functions > 0 ? [{ text: plural(c.functions, "function"), tip: "Functions and methods, without test files" }] : []).concat(c.counts.routes > 0 ? [{ text: plural(c.counts.routes, "route"), tip: "" }] : []) : componentChips(c, dependents.get(id)?.size ?? 0, whole !== null),
      marks,
      inside: folder ? c.subfolders.filter((s) => s.name !== ".").map((s) => ({ name: s.name, count: s.functions })) : (c.inside?.items ?? []),
      tip: "",
    });
  }
  for (const d of databases) {
    const tied = r.services.filter((s) => s.database === d.id);
    const n = dependents.get(d.id)?.size ?? 0;
    const engine = d.engine.state !== "unknown" ? d.engine.value : "";
    const chips: Chip[] = [{ text: plural(d.tables, "table"), tip: "" }];
    if (d.functions > 0) chips.push({ text: plural(d.functions, "function"), tip: "" });
    if (d.buckets > 0) chips.push({ text: plural(d.buckets, "storage bucket"), tip: "" });
    if (n > 0) chips.push({ text: plural(n, "dependent"), tip: "" });
    const name = databaseTitle(d);
    parts.push({ id: d.id, end: d.id, of: { type: "database", database: d, services: tied }, layer: "data", role: "database", roleLabel: "Database", roleAssumed: false, name, label: name, repository: d.repository, place: own(d.repository, d.set), where: d.repository !== null ? repoName(d.repository) : d.set.replace(/^models\/[^/]+\//, "").replace(/^\.$/, ""), technology: engine, files: 0, tests: 0, chips, marks: tied.length > 0 ? [{ kind: "deploy", count: null, tip: tied.flatMap((s) => s.files.map((f) => `Compose service ${s.name} (${f})`)).join("\n"), rest: true }] : [], inside: [], tip: "" });
  }
  for (const s of services) {
    const n = dependents.get(s.id)?.size ?? 0;
    parts.push({ id: s.id, end: s.id, of: { type: "service", service: s }, layer: s.layer, role: s.role.id, roleLabel: s.role.label, roleAssumed: s.role.assumptions.length > 0, name: short(s.label), label: short(s.label), repository: s.repository, place: s.images.join(", "), where: (s.images[0] ?? "").replace(/@.*$/, "").split("/").pop() ?? "", technology: "", files: 0, tests: 0, chips: n > 0 ? [{ text: plural(n, "dependent"), tip: "From depends_on in the Compose file" }] : [], marks: [], inside: [], tip: "" });
  }
  for (const x of externals) {
    parts.push({ id: x.id, end: x.id, of: { type: "external", external: x }, layer: "external", role: "external_system", roleLabel: "External system", roleAssumed: false, name: x.host, label: x.host, repository: null, place: "", where: "", technology: "", files: 0, tests: 0, chips: [{ text: plural(x.calls, "client call"), tip: "HTTP requests to this host" }], marks: [], inside: [], tip: "" });
  }
  for (const m of remotes) {
    const chips: Chip[] = [];
    if (m.calls_in > 0) chips.push({ text: `${plural(m.calls_in, "call")} from it`, tip: "" });
    if (m.calls_out > 0) chips.push({ text: `${plural(m.calls_out, "call")} to it`, tip: "" });
    if (m.operations_in + m.operations_out > 0) chips.push({ text: plural(m.operations_in + m.operations_out, "documented operation"), tip: "OpenAPI operations of one repository that describe routes of the other" });
    parts.push({ id: m.id, end: m.id, of: { type: "repository", member: m }, layer: "repositories", role: "repository", roleLabel: "Other repository", roleAssumed: false, name: m.repository, label: m.repository, repository: m.repository, place: m.repository, where: "", technology: "", files: 0, tests: 0, chips, marks: [], inside: [], tip: "" });
  }

  // A start that every name of a layer shares names nothing: it is said once,
  // at the layer.
  const prefixes = new Map<string, string>();
  if (folders === null) {
    for (const layer of new Set(parts.map((p) => p.layer))) {
      const inLayer = parts.filter((p) => p.layer === layer && (p.of.type === "component" || p.of.type === "service"));
      if (inLayer.length < SHARED_FROM || inLayer.length < parts.filter((p) => p.layer === layer).length) continue;
      const start = sharedStart(inLayer.map((p) => p.name));
      if (start === "") continue;
      prefixes.set(layer, start);
      for (const p of inLayer) p.name = p.label = p.name.slice(start.length);
    }
  }

  // The same name in two repositories stays two parts.
  const twins = new Map<string, Part[]>();
  for (const p of parts) twins.set(`${p.role}\n${p.name}`, [...(twins.get(`${p.role}\n${p.name}`) ?? []), p]);
  for (const p of parts) {
    const others = (twins.get(`${p.role}\n${p.name}`) ?? []).filter((x) => x !== p && x.repository !== p.repository);
    if (others.length > 0 && p.repository !== null) p.label = `${p.name} · ${repoName(p.repository)}`;
    const role = p.of.type === "component" ? p.of.component.role : null;
    p.tip = [
      `${prefixes.get(p.layer) ?? ""}${p.label}`,
      p.place !== p.label ? p.place : "",
      role !== null ? [role.label, ...role.evidence].map(sentence).join(" ") : p.role === "folder" ? "" : p.roleLabel,
      role?.assumptions.map((a) => `Inferred: ${a.text}`).join("\n") ?? "",
      others.length > 0 ? `Also in ${others.map((x) => x.repository ?? "").join(", ")}. No stored fact says that they are one.` : "",
      ...p.marks.filter((m) => !m.rest).map((m) => m.tip),
    ]
      .filter((t) => t !== "")
      .join("\n");
  }
  const layers = r.layers.map((l) => ({ ...l }));
  if (remotes.length > 0) layers.splice(layers.findIndex((l) => l.id === "backend") + 1, 0, { id: "repositories", title: "Other repositories" });
  return { view: folders !== null ? "folders" : whole !== null ? "project" : "components", title: whole?.project ?? r.repository, parts, links, layers, prefixes, hidden, byId: new Map(parts.map((p) => [p.id, p])) };
}

/** sentence ends a text with a full stop. */
export const sentence = (t: string) => (/[.!?]$/.test(t) ? t : `${t}.`);

function loginSeen(l: Link): boolean {
  return l.cells.auth.middleware?.items.some((i) => i.login) === true || (l.cells.auth.state !== "unknown" && l.cells.auth.state !== "not_applicable" && /^(?:declares|documented)/.test(l.cells.auth.value));
}

/** linkAssumptions are the distinct assumptions behind a link. */
export function linkAssumptions(l: MapLink): LinkAssumption[] {
  const list: LinkAssumption[] = [...(l.declared?.assumptions ?? []), ...(l.link?.members.flatMap((m) => m.assumptions) ?? []), ...(l.link?.assumptions.map((text) => ({ id: "project", text })) ?? [])];
  const seen = new Set<string>();
  return list.filter((a) => {
    if (seen.has(a.text)) return false;
    seen.add(a.text);
    return true;
  });
}
