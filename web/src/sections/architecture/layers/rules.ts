// Where every part stands on the layered map (ADR 0156): what is a card, what
// an entry, what folds into a group, and the rows inside a layer. Pure.
//
// The rules, in words:
// - Apps: the apps with the most links are cards, four at most (websites only
//   when there is no other app); the others are entries.
// - Client packages: cards, four at most.
// - Backend: rows by call order, a caller above what it calls, cycles cut at
//   one link; three rows at most. One row when all cards fit it and at most
//   one call joins them. A gateway is always a card, then the parts
//   with the most links, then with the most routes; twelve cards at most, five
//   a row above eight, else four. A worker or service without a route, a
//   procedure and a stored link (code it shares does not count) is an entry
//   while the layer has another card.
// - Packages: entries, except a package with a stored link to a database, one
//   used from another repository (four at most), and up to three packages when
//   there are no more than three.
//   When calls are stored and no line between two cards would show any, the
//   packages with the most calls from cards become cards, three at most.
// - Databases and queues: cards when there are at most four and one has a
//   dependent, else those with two dependents or more, four at most.
// - Everything else: entries. Three entries or more whose names start alike
//   are one group with their number.
// - Folders: the folders in the most links are cards, eight at most, in layers
//   by call order, four at most; every other folder is an entry in the layer it belongs to.

import type { MapLink, Part, PartsModel } from "@/sections/architecture/layers/parts";

/** Row is one row of cards with their columns. */
export type Row = { id: string; col: number }[];

/** LayerPlan is one layer as it is drawn. */
export interface LayerPlan {
  id: string;
  title: string;
  tip: string;
  rows: Row[];
  /** Entries beside the last row of cards. */
  aside: string[];
  /** Entries below the cards, in groups. */
  below: string[];
  /** Entries show the icon of their role: the layer mixes roles. */
  icons: boolean;
  /** The external systems beside the databases, when both fit one line. */
  pair: { title: string; ids: string[] } | null;
}

export interface Plan {
  layers: LayerPlan[];
  /** Columns of the widest row. */
  columns: number;
}

export const CARD_CAP = 12;
export const FOLDER_CAP = 8;
/** Layers of a repository opened into its folders. */
export const FOLDER_LAYERS = 4;
const ROWS = 3;

/** ranked orders parts by the number of links, then of routes, then by name. */
function ranked(parts: readonly Part[], links: readonly MapLink[]): Part[] {
  const deg = new Map<string, number>();
  for (const l of links) {
    if (l.kind === "dep" || l.kind === "code") continue;
    deg.set(l.source, (deg.get(l.source) ?? 0) + 1);
    deg.set(l.target, (deg.get(l.target) ?? 0) + 1);
  }
  const code = new Map<string, number>();
  for (const l of links) if (l.kind === "code") code.set(l.source, (code.get(l.source) ?? 0) + l.count);
  const routes = (p: Part) => (p.of.type === "component" ? p.of.component.counts.routes + p.of.component.counts.rpc_procedures : 0);
  const gateway = (p: Part) => (p.role === "gateway" || p.marks.some((m) => m.kind === "gateway") ? 1 : 0);
  return [...parts].sort((a, b) => gateway(b) - gateway(a) || (deg.get(b.id) ?? 0) - (deg.get(a.id) ?? 0) || routes(b) - routes(a) || (code.get(b.id) ?? 0) - (code.get(a.id) ?? 0) || a.name.localeCompare(b.name));
}

/** callOrder is the row of every part by who calls whom: 0 calls the others.
 * The link that closes a cycle is left out. */
export function callOrder(ids: readonly string[], links: readonly { source: string; target: string }[]): Map<string, number> {
  const inside = new Set(ids);
  const out = new Map<string, string[]>();
  for (const l of links) if (inside.has(l.source) && inside.has(l.target) && l.source !== l.target) out.set(l.source, [...(out.get(l.source) ?? []), l.target]);
  const callers = new Map<string, string[]>();
  const state = new Map<string, "open" | "done">();
  const walk = (id: string) => {
    state.set(id, "open");
    for (const t of out.get(id) ?? []) {
      if (state.get(t) === "open") continue;
      callers.set(t, [...(callers.get(t) ?? []), id]);
      if (!state.has(t)) walk(t);
    }
    state.set(id, "done");
  };
  for (const id of ids) if (!state.has(id)) walk(id);
  const depth = new Map<string, number>();
  const low = (id: string): number => {
    const known = depth.get(id);
    if (known !== undefined) return known;
    const d = Math.max(-1, ...(callers.get(id) ?? []).map(low)) + 1;
    depth.set(id, d);
    return d;
  };
  for (const id of ids) low(id);
  return depth;
}

/** columnsOf puts each part of a row under the parts that call it. */
function columnsOf(row: readonly string[], columns: number, links: readonly MapLink[], at: Map<string, number>): Row {
  const want = row.map((id) => {
    const cols = links.filter((l) => l.target === id && at.has(l.source)).map((l) => at.get(l.source) ?? 0);
    return { id, at: cols.length > 0 ? cols.reduce((a, b) => a + b, 0) / cols.length : null };
  });
  const free = want.every((w) => w.at === null);
  const order = want.map((w, i) => ({ id: w.id, at: w.at ?? (free ? i : columns) })).sort((a, b) => a.at - b.at);
  let min = 0;
  const out: Row = [];
  order.forEach((w, i) => {
    const col = Math.min(Math.max(min, Math.round(w.at)), columns - (order.length - i));
    at.set(w.id, col);
    min = col + 1;
    out.push({ id: w.id, col });
  });
  return out;
}

function backendRows(cards: readonly Part[], columns: number, links: readonly MapLink[]): string[][] {
  const net = links.filter((l) => l.kind === "net");
  const ids = cards.map((p) => p.id);
  if (ids.length <= columns && net.filter((l) => ids.includes(l.source) && ids.includes(l.target)).length <= 1) return [ids];
  const depth = callOrder(ids, net);
  const deepest = Math.max(0, ...depth.values());
  const calls = new Set(net.flatMap((l) => [l.source, l.target]));
  // A part without a stored call has no place in the order: the last row.
  for (const id of ids) if (!calls.has(id)) depth.set(id, deepest);
  const count = Math.min(ROWS, deepest + 1);
  const rows: string[][] = [[], [], []];
  for (const id of [...ids].sort((a, b) => (depth.get(a) ?? 0) - (depth.get(b) ?? 0))) {
    let k = Math.floor(((depth.get(id) ?? 0) * count) / (deepest + 1));
    while (k < ROWS - 1 && (rows[k]?.length ?? 0) >= columns) k++;
    rows[k]?.push(id);
  }
  for (let k = ROWS - 1; k > 0; k--) {
    const row = rows[k] ?? [];
    while (row.length > columns) rows[k - 1]?.push(row.shift() ?? "");
  }
  return rows.filter((r) => r.length > 0);
}

const dataTitle = (parts: readonly Part[]) => {
  const queue = parts.some((p) => p.role === "queue");
  const base = parts.some((p) => p.role !== "queue");
  return queue ? (base ? "Databases and queues" : "Queues") : "Databases";
};

/** planLayers places every part of a model. packages false leaves the layer
 * of packages out (the Packages switch). */
export function planLayers(m: PartsModel, packages: boolean): Plan {
  if (m.view === "folders") return planFolders(m);
  const { parts, links } = m;
  const at = new Map<string, number>();
  const of = (layer: string) => parts.filter((p) => p.layer === layer);
  const linked = new Set(links.filter((l) => l.kind !== "code").flatMap((l) => [l.source, l.target]));
  const users = (id: string) => new Set(links.filter((l) => l.target === id).map((l) => l.source)).size;

  const backend = ranked(of("backend"), links);
  const quiet = (p: Part) => (p.role === "worker" || p.role === "service") && !linked.has(p.id) && p.of.type === "component" && p.of.component.counts.routes + p.of.component.counts.rpc_procedures === 0;
  const loud = backend.filter((p) => !quiet(p));
  const crowd = loud.length > CARD_CAP;
  const cards = (loud.length > 0 ? loud : backend).slice(0, crowd || loud.length > 0 ? CARD_CAP : 4);
  const columns = cards.length > 8 ? 5 : 4;
  const rest = backend.filter((p) => !cards.includes(p));

  const layers: LayerPlan[] = [];
  const add = (id: string, title: string, l: Partial<LayerPlan>, all: readonly Part[]) => {
    const roles = new Set(all.map((p) => p.role));
    const start = m.prefixes.get(id);
    layers.push({ id, title, rows: [], aside: [], below: [], icons: roles.size > 1, pair: null, ...l, tip: [l.tip ?? "", start === undefined ? "" : `Every name starts with "${start}".`].filter((t) => t !== "").join("\n") });
  };
  const title = (id: string) => m.layers.find((l) => l.id === id)?.title ?? id;

  const apps = ranked(of("apps"), links);
  const first = apps.some((p) => p.role !== "website") ? apps.filter((p) => p.role !== "website") : apps;
  if (apps.length > 0) add("apps", title("apps"), { rows: [columnsOf(first.slice(0, columns).map((p) => p.id), columns, [], at)], aside: [...first.slice(columns), ...apps.filter((p) => !first.includes(p))].map((p) => p.id), icons: true }, apps);
  const clients = ranked(of("client_packages"), links);
  if (clients.length > 0) add("client_packages", title("client_packages"), { rows: [columnsOf(clients.slice(0, 4).map((p) => p.id), columns, links, at)], aside: clients.slice(4).map((p) => p.id) }, clients);
  if (backend.length > 0) add("backend", title("backend"), { tip: "Rows follow the call order, gateway first.", rows: backendRows(cards, columns, links).map((row) => columnsOf(row, columns, links, at)), ...(rest.length > 4 ? { below: rest.map((p) => p.id) } : { aside: rest.map((p) => p.id) }) }, backend);
  const remotes = of("repositories");
  if (remotes.length > 0) add("repositories", title("repositories"), { rows: [columnsOf(remotes.slice(0, columns).map((p) => p.id), columns, links, at)], aside: remotes.slice(columns).map((p) => p.id) }, remotes);

  const data = [...of("data")].sort((a, b) => users(b.id) - users(a.id) || a.name.localeCompare(b.name));
  const dataCards = data.length <= 4 && data.some((p) => users(p.id) > 0) ? data : data.filter((p) => users(p.id) > 1).slice(0, 4);

  const packs = ranked(of("packages"), links).sort((a, b) => users(b.id) - users(a.id));
  if (packs.length > 0 && packages) {
    const across = packs.filter((p) => p.repository !== null && links.some((l) => l.target === p.id && m.byId.get(l.source)?.repository !== p.repository)).slice(0, 4);
    const base = packs.filter((p) => links.some((l) => l.source === p.id && l.kind === "sql"));
    const few = packs.length <= 3 ? packs.filter((p) => users(p.id) > 0) : [];
    const chosen = [...new Set([...base, ...across, ...few])].slice(0, 4);
    const above = new Set(layers.flatMap((l) => l.rows.flat().map((c) => c.id)));
    const shown = new Set([...above, ...[...chosen, ...dataCards].map((p) => p.id)]);
    const drawn = links.some((l) => l.kind !== "dep" && shown.has(l.source) && shown.has(l.target));
    const calls = (p: Part) => links.filter((l) => l.target === p.id && l.kind !== "dep" && above.has(l.source)).reduce((n, l) => n + l.count, 0);
    const called = drawn ? [] : packs.filter((p) => calls(p) > 0).sort((a, b) => calls(b) - calls(a)).slice(0, 3);
    const top = [...new Set([...chosen, ...called])].slice(0, 4);
    const others = packs.filter((p) => !top.includes(p)).map((p) => p.id);
    add("packages", title("packages"), top.length > 0 ? { rows: [columnsOf(top.map((p) => p.id), columns, links, at)], aside: others.length <= 12 ? others : [], below: others.length <= 12 ? [] : others } : { below: others }, packs);
  }

  const externals = [...of("external")].sort((a, b) => sumOf(links, b.id) - sumOf(links, a.id) || a.name.localeCompare(b.name));
  let paired = false;
  if (data.length > 0) {
    const cardsHere = dataCards;
    const small = data.filter((p) => !cardsHere.includes(p)).map((p) => p.id);
    if (cardsHere.length > 0) {
      const row = columnsOf(cardsHere.map((p) => p.id), small.length > 0 ? cardsHere.length : columns, links, at);
      paired = small.length === 0 && externals.length > 0 && externals.length <= 2 && Math.max(...row.map((c) => c.col)) + 1 + externals.length <= columns + 1;
      add("data", dataTitle(data), { rows: [row], aside: small, pair: paired ? { title: title("external"), ids: externals.map((p) => p.id) } : null }, data);
    } else add("data", dataTitle(data), { below: data.map((p) => p.id), icons: true }, data);
  }
  if (externals.length > 0 && !paired) add("external", title("external"), { below: externals.map((p) => p.id), icons: true }, externals);
  for (const id of ["cli_infrastructure", "native_modules", "tooling", "other"]) {
    const list = [...of(id)].sort((a, b) => users(b.id) - users(a.id));
    if (list.length > 0) add(id, title(id), { below: list.map((p) => p.id), icons: id === "cli_infrastructure" }, list);
  }
  return { layers, columns: Math.max(columns, 1) };
}

const sumOf = (links: readonly MapLink[], id: string) => links.filter((l) => l.target === id || l.source === id).reduce((n, l) => n + l.count, 0);

function planFolders(m: PartsModel): Plan {
  const { parts, links } = m;
  const folders = parts.filter((p) => p.layer === "folders");
  const inFolders = new Set(folders.map((p) => p.id));
  const code = links.filter((l) => l.kind === "code" && inFolders.has(l.source) && inFolders.has(l.target));
  const total = code.reduce((n, l) => n + l.count, 0);
  const weight = (id: string) => sumOf(code, id);
  const cards = [...folders].sort((a, b) => weight(b.id) - weight(a.id) || a.name.localeCompare(b.name)).filter((p, i) => i < FOLDER_CAP && (i < 3 || weight(p.id) * 25 >= total));
  const ids = new Set(cards.map((p) => p.id));
  // The heavier direction between two folders is the main one.
  const net = new Map<string, number>();
  for (const l of code) if (ids.has(l.source) && ids.has(l.target)) net.set(`${l.source}\n${l.target}`, l.count);
  const main = [...net].filter(([k, n]) => {
    const [a = "", b = ""] = k.split("\n");
    const other = net.get(`${b}\n${a}`) ?? 0;
    return n > other || (n === other && a < b);
  });
  const ordered = main.sort((a, b) => b[1] - a[1]).map(([k]) => ({ source: k.split("\n")[0] ?? "", target: k.split("\n")[1] ?? "" }));
  const depth = callOrder([...cards].sort((a, b) => out(code, b.id) - out(code, a.id)).map((p) => p.id), ordered);
  const at = new Map<string, number>();
  // Neighbouring steps of the call order share a layer above four.
  const steps = Math.max(0, ...depth.values()) + 1;
  const deepest = Math.min(steps, FOLDER_LAYERS) - 1;
  for (const [id, d] of depth) depth.set(id, Math.floor((d * (deepest + 1)) / steps));
  const levels = Array.from({ length: deepest + 1 }, (_, k) => cards.filter((p) => depth.get(p.id) === k).sort((a, b) => weight(b.id) - weight(a.id)));
  const columns = Math.max(3, Math.min(4, ...[Math.max(...levels.map((l) => l.length))]));
  const levelOf = (p: Part) => {
    // Below the folders that call it, else beside the first layer.
    const callers = code.filter((l) => l.target === p.id && ids.has(l.source));
    if (callers.length === 0) return 0;
    const top = callers.reduce((a, b) => (b.count > a.count ? b : a));
    const calls = code.filter((l) => l.source === p.id && ids.has(l.target)).reduce((n, l) => n + l.count, 0);
    return calls > top.count ? (depth.get(top.source) ?? 0) : Math.min(deepest, (depth.get(top.source) ?? 0) + 1);
  };
  const rest = folders.filter((p) => !ids.has(p.id));
  const layers: LayerPlan[] = levels.map((list, k) => {
    const rows: Row[] = [];
    for (let i = 0; i < list.length; i += columns) rows.push(columnsOf(list.slice(i, i + columns).map((p) => p.id), columns, code, at));
    return { id: `folders-${String(k)}`, title: `Layer ${String(k + 1)}`, tip: "Each layer calls the layers below it.", rows, aside: rest.filter((p) => levelOf(p) === k).map((p) => p.id), below: [], icons: false, pair: null };
  });
  const flat = (id: string, title: string, list: readonly Part[], rows: Row[] = [], icons = false) => {
    if (list.length > 0) layers.push({ id, title, tip: "", rows, aside: [], below: rows.length > 0 ? [] : list.map((p) => p.id), icons, pair: null });
  };
  flat("repositories", "Other repositories", parts.filter((p) => p.layer === "repositories"), parts.some((p) => p.layer === "repositories") ? [columnsOf(parts.filter((p) => p.layer === "repositories").slice(0, columns).map((p) => p.id), columns, links, at)] : []);
  flat("backend", "Gateways", parts.filter((p) => p.layer === "backend"));
  const data = parts.filter((p) => p.layer === "data");
  flat("data", dataTitle(data), data, data.length > 0 && data.length <= 4 ? [columnsOf(data.map((p) => p.id), columns, links, at)] : []);
  flat("external", "External systems", parts.filter((p) => p.layer === "external"), [], true);
  flat("other_folders", "Other folders", parts.filter((p) => p.layer === "other_folders"));
  flat("tooling", "Tooling and tests", parts.filter((p) => p.layer === "tooling"));
  return { layers, columns };
}

const out = (links: readonly MapLink[], id: string) => links.filter((l) => l.source === id).reduce((n, l) => n + l.count, 0) - links.filter((l) => l.target === id).reduce((n, l) => n + l.count, 0);

/** quietAtRest are the links between two cards that appear only when one of
 * them is hovered or selected: declared dependencies when there are more than
 * ten, and in a repository opened into its folders the links with less than
 * one percent of the calls and fewer than a hundred. */
export function quietAtRest(view: PartsModel["view"], links: readonly MapLink[]): Set<string> {
  const quiet = new Set<string>();
  if (links.filter((l) => l.kind === "dep").length > DECLARED_AT_REST) for (const l of links) if (l.kind === "dep") quiet.add(l.id);
  if (view === "folders") {
    const total = links.filter((l) => l.kind === "code").reduce((n, l) => n + l.count, 0);
    for (const l of links) if (l.kind === "code" && l.count < 100 && l.count * 100 < total) quiet.add(l.id);
  }
  return quiet;
}

export const DECLARED_AT_REST = 10;

/** copiesUnder is the topmost folder of an example that holds nothing but
 * examples ("templates"), at most three folders deep: a longer one is no name. */
export function copiesUnder(place: string, parts: readonly { place: string; role: string }[]): string | undefined {
  for (let i = place.indexOf("/"), depth = 1; i > 0 && depth <= 3; i = place.indexOf("/", i + 1), depth++) {
    const folder = place.slice(0, i + 1);
    if (parts.every((p) => p.role === "example" || !`${p.place}/`.startsWith(folder))) return place.slice(0, i);
  }
  return undefined;
}

/** groupKey is the start of a name that other entries may share. */
export interface Group {
  key: string;
  ids: string[];
}

/** groupEntries folds three entries or more whose names start alike: with
 * the longest start, up to its last dash or slash, that at least three share
 * ("provider-*"); or by the folder they are part of ("apps/mobile/*",
 * "templates/*"). The
 * others stay single. */
export function groupEntries(list: readonly { id: string; name: string; under?: string | undefined }[]): (Group | string)[] {
  const above = new Map<string, string[]>();
  for (const e of list) if (e.under !== undefined) above.set(e.under, [...(above.get(e.under) ?? []), e.id]);
  const folders = [...above].filter(([, ids]) => ids.length >= 3).map(([key, ids]) => ({ key, ids }));
  if (folders.length > 0) {
    // Parts of an app and copies for others are grouped by their folder, the
    // others by their names.
    const taken = new Set(folders.flatMap((f) => f.ids));
    return [...groupEntries(list.filter((e) => !taken.has(e.id)).map(({ id, name }) => ({ id, name }))), ...folders];
  }
  if (list.length < 6) return list.map((e) => e.id);
  const starts = (name: string) => {
    const out: string[] = [];
    for (let i = 1; i < name.length; i++) if (name[i] === "-" || name[i] === "_" || name[i] === "/") out.push(name.slice(0, i + 1));
    return out;
  };
  const count = new Map<string, number>();
  for (const e of list) for (const s of starts(e.name)) count.set(s, (count.get(s) ?? 0) + 1);
  const keyOf = (name: string): string | null => {
    // A start that every entry shares groups nothing.
    const shared = starts(name).filter((s) => (count.get(s) ?? 0) >= 3 && (count.get(s) ?? 0) < list.length);
    const widest = shared[0];
    if (widest === undefined) return null;
    // A longer start is taken only when every entry of the short one has it.
    return shared.filter((s) => count.get(s) === count.get(widest)).pop() ?? widest;
  };
  const groups = new Map<string, string[]>();
  const out: (Group | string)[] = [];
  for (const e of list) {
    const key = keyOf(e.name);
    if (key === null) out.push(e.id);
    else groups.set(key, [...(groups.get(key) ?? []), e.id]);
  }
  for (const [key, ids] of groups) out.push({ key, ids });
  return out;
}
