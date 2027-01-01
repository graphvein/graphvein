// The layout of the layered map, in map units: the boxes of every layer, the
// room for the lines between two rows, and the width at which the whole map
// is largest on the screen. The same answer gives the same picture. Pure.

import { compact, type MapLink, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import { copiesUnder, groupEntries, planLayers, quietAtRest, type LayerPlan, type Plan } from "@/sections/architecture/layers/rules";
import { laneKeys, routeLines, type Lanes } from "@/sections/architecture/layers/route";
import { textWidth } from "@/sections/architecture/layers/text";

export const CARD_H = 122;
export const ENTRY_H = 34;
/** GUTTER is the room at the left of a layer for its title. */
export const GUTTER = 146;
export const DRAWER_H = 430;
const ENTRY_GAP = 11;
/** Text is readable from here on: a map that fits only below it starts at its
 * top left instead. */
export const LEAST_FIT = 0.56;


/** Box is one thing on the map with its place. */
export interface Box {
  id: string;
  type: "card" | "entry" | "group" | "drawer";
  x: number;
  y: number;
  w: number;
  h: number;
  part: Part | null;
  /** A group's parts and whether it is open. */
  members: Part[];
  open: boolean;
  /** An entry's text at rest ("" for none) and whether it shows its icon. */
  name: string;
  icon: boolean;
  /** The layer holds parts of several roles. */
  mixed: boolean;
  /** No stored link touches it. */
  alone: boolean;
  /** Its role is inferred and its layer does not say so for all. */
  guessed: boolean;
}

export interface Band {
  id: string;
  title: string;
  count: number;
  tip: string;
  /** Every role of the layer is inferred: marked once, here. */
  inferred: boolean;
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface Line {
  id: string;
  link: MapLink;
  back: boolean;
  points: [number, number][];
}

/** RowBox is one row of cards: their top and lower edge, and the lower edge of
 * everything in the row. */
export interface RowBox {
  top: number;
  cards: number;
  bottom: number;
}

export interface Scene {
  boxes: Box[];
  bands: Band[];
  /** Lines at rest, and those that appear on hover and selection. */
  lines: Line[];
  quiet: Line[];
  width: number;
  height: number;
  byId: Map<string, Box>;
}

export interface SceneOptions {
  packages: boolean;
  /** The part opened in place. */
  expanded: string | null;
  /** The groups that are open. */
  open: ReadonlySet<string>;
  /** The zoom at which a layer's title has its room. */
  zoom: number;
}

const cardSize = (m: PartsModel) => (m.view === "project" ? { w: 320, gap: 46 } : { w: 240, gap: 76 });

/** marksText is what an entry shows for a selection: the calls it gets from
 * the selection and those it sends to it. */
export const marksText = (from: number, to: number): string => [from > 0 ? `↓${compact(from)}` : "", to > 0 ? `↑${compact(to)}` : ""].filter((t) => t !== "").join(" ");

/** The room of the mark of inferred roles beside a title. */
const MARK_W = 18;

/** titleLines is the number of lines a layer's title takes beside its number
 * at a zoom. */
function titleLines(title: string, count: number, marked: boolean, zoom: number): number {
  const room = (GUTTER - 6) * zoom - 11;
  let lines = 1;
  let at = 0;
  for (const w of [...`${title} ${String(count)}`.split(" ").map((word) => textWidth(word, 11.5, 600)), ...(marked ? [MARK_W] : [])]) {
    if (at > 0 && at + 3.5 + w > room) {
      lines++;
      at = w;
    } else at += (at > 0 ? 3.5 : 0) + w;
  }
  return lines;
}

/** drawerHeight is the height of an opened part: enough for its longest list,
 * between a third and the whole of the largest one. The numbers are known
 * before its content is, so it never changes. */
function drawerHeight(p: Part): number {
  if (p.of.type === "folder") return Math.min(DRAWER_H, Math.max(180, 120 + 34 * p.of.component.subfolders.length));
  if (p.of.type === "database") return Math.min(DRAWER_H, Math.max(180, 130 + 12 * p.of.database.tables));
  if (p.of.type !== "component") return DRAWER_H;
  const k = p.of.component.counts;
  const longest = Math.max(k.routes, k.rpc_procedures, k.ipc_commands, k.tables, k.client_calls * 2, k.rpc_calls * 2, k.ipc_calls * 2, p.of.component.inside?.total ?? 0);
  return Math.min(DRAWER_H, Math.max(180, 130 + 12 * longest));
}

/** entryWidth keeps room for the longest numbers any selection can give the
 * entry, so it never changes its width. */
function entryWidth(name: string, members: readonly string[], links: readonly MapLink[], rest: string, icon: boolean, mark: boolean): number {
  const ids = new Set(members);
  const pairs = new Map<string, [number, number]>();
  for (const l of links) {
    if (ids.has(l.target)) {
      const e = pairs.get(l.source) ?? [0, 0];
      e[0] += l.count;
      pairs.set(l.source, e);
    }
    if (ids.has(l.source)) {
      const e = pairs.get(l.target) ?? [0, 0];
      e[1] += l.count;
      pairs.set(l.target, e);
    }
  }
  const number = Math.max(textWidth(rest, 11.5), ...[...pairs.values()].map(([a, b]) => textWidth(marksText(a, b), 11.5, 600)));
  return Math.ceil((textWidth(name, 11.5, 500) + (number > 0 ? number + 7 : 0) + (icon ? 17 : 0) + (mark ? 16 : 0) + 15) / 0.56);
}

/** buildScene lays a plan out at a width for the cards and entries. lines
 * false leaves the lines out (the search for the best width). */
export function buildScene(m: PartsModel, plan: Plan, options: SceneOptions, wide: number, lines = true): Scene {
  const { w: cardW, gap: cardGap } = cardSize(m);
  const boxes: Box[] = [];
  const bands: Band[] = [];
  const rows: RowBox[] = [];
  const x0 = GUTTER;
  const span = Math.max(wide, ...plan.layers.flatMap((l) => l.rows.flat().map((c) => (c.col + 1) * (cardW + cardGap) - cardGap + 4)));
  // Entries beside the cards start at one line in every layer with four
  // columns.
  const asideAt = (l: LayerPlan) => {
    const right = Math.max(x0 - 26, ...(l.rows[l.rows.length - 1] ?? []).map((c) => x0 + c.col * (cardW + cardGap) + cardW));
    const column = x0 + plan.columns * (cardW + cardGap) - 18;
    const left = m.view === "components" && plan.columns === 4 && x0 + span - column > 180 && right < column ? column : right + 26;
    return { left, room: x0 + span - left };
  };
  // Where every role of a layer is inferred, its title says so for all.
  const assumed = (id: string) => m.byId.get(id)?.roleAssumed === true;
  const allGuessed = new Set(plan.layers.filter((l) => {
    const ids = [...l.rows.flat().map((c) => c.id), ...l.aside, ...l.below];
    return ids.length > 0 && ids.every(assumed);
  }).map((l) => l.id));
  const guessed = (l: LayerPlan, id: string) => assumed(id) && !allGuessed.has(l.id);
  // Where the room beside the cards is too narrow, they stand below.
  const layers = plan.layers.map((l) => {
    const widest = Math.max(0, ...l.aside.map((id) => entryWidth(m.byId.get(id)?.label ?? "", [id], m.links, "", l.icons, guessed(l, id))));
    return l.aside.length === 0 || asideAt(l).room >= widest ? l : { ...l, aside: [], below: [...l.aside, ...l.below] };
  });
  const cardIds = new Set(layers.flatMap((l) => [...l.rows.flat().map((c) => c.id), ...(l.pair?.ids ?? [])]));
  // Lines from a card above entries to a card below them pass at the left of
  // the entries, each on a lane of its own.
  const lane = laneKeys(m.links.filter((l) => plan.layers.some((x) => x.rows.flat().some((c) => c.id === l.source)) && plan.layers.some((x) => x.rows.flat().some((c) => c.id === l.target))));
  const layerOf = new Map(layers.flatMap((l, i) => [...l.rows.flat().map((c) => c.id), ...(l.pair?.ids ?? [])].map((id): [string, number] => [id, i])));
  const passing = layers.map((l, i) => {
    if (l.below.length === 0) return 0;
    const own = l.rows.length > 0;
    const lanes = new Set<string>();
    for (const x of m.links) {
      const [a, b] = [layerOf.get(x.source), layerOf.get(x.target)];
      if (a !== undefined && b !== undefined && (Math.min(a, b) < i || own && Math.min(a, b) === i) && Math.max(a, b) > i) lanes.add(lane(x));
    }
    return lanes.size;
  });
  const rowOf = new Map<string, number>();
  let n = 0;
  for (const [i, l] of layers.entries()) {
    if (l.rows.length === 0 && (passing[i] ?? 0) > 0) n++;
    l.rows.forEach((row, i) => {
      for (const c of row) rowOf.set(c.id, n);
      if (i === l.rows.length - 1) for (const id of l.pair?.ids ?? []) rowOf.set(id, n);
      n++;
    });
    if (l.rows.length > 0 && (passing[i] ?? 0) > 0) n++;
  }
  const between = m.links.filter((l) => cardIds.has(l.source) && cardIds.has(l.target));
  const quiet = quietAtRest(m.view, between);
  const shown = between.filter((l) => !quiet.has(l.id));
  /** The lines that cross the channel below row i: their number gives its height. */
  const channel = (i: number): number => {
    const crossing = new Set<string>();
    for (const l of shown) {
      const a = rowOf.get(l.source) ?? 0;
      const b = rowOf.get(l.target) ?? 0;
      const [lo, hi] = [Math.min(a, b), Math.max(a, b)];
      if (lo === hi ? lo === i : lo === i || hi === i + 1) crossing.add(lane(l));
    }
    return Math.max(34, 26 + 11 * crossing.size);
  };
  const touched = new Set(m.links.flatMap((l) => [l.source, l.target]));
  const users = (id: string) => new Set(m.links.filter((l) => l.target === id).map((l) => l.source)).size;
  const part = (id: string) => m.byId.get(id);
  const base = { members: [] as Part[], open: false, name: "", icon: false, mixed: false, alone: false, guessed: false };

  const entry = (l: LayerPlan, p: Part): Box => ({ ...base, id: p.id, type: "entry", x: 0, y: 0, w: entryWidth(p.label, [p.id], m.links, "", l.icons, guessed(l, p.id)), h: ENTRY_H, part: p, name: p.label, icon: l.icons, guessed: guessed(l, p.id), alone: !touched.has(p.id) });
  const entries = (l: LayerPlan, ids: readonly string[], fold: boolean): Box[] => {
    const list = ids.flatMap((id) => part(id) ?? []);
    if (!fold) return list.map((p) => entry(l, p));
    const apps = m.parts.filter((p) => p.role === "mobile_app").sort((a, b) => b.place.length - a.place.length);
    const under = (p: Part) => (l.id === "native_modules" ? apps.find((a) => p.place.startsWith(`${a.place}/`))?.place : p.role === "example" ? copiesUnder(p.place, m.parts) : undefined);
    const out: Box[] = [];
    for (const g of groupEntries(list.map((p) => ({ id: p.id, name: p.name, under: under(p) === undefined ? undefined : `${under(p) ?? ""}/` })))) {
      if (typeof g === "string") {
        const p = part(g);
        if (p !== undefined) out.push(entry(l, p));
        continue;
      }
      const members = g.ids.flatMap((id) => part(id) ?? []);
      const id = `group:${l.id}:${g.key}`;
      const on = options.open.has(id);
      out.push({ ...base, id, type: "group", x: 0, y: 0, w: entryWidth(`${g.key}*`, g.ids, m.links, String(g.ids.length), true, g.ids.some((x) => guessed(l, x))), h: ENTRY_H, part: null, members, open: on, name: `${g.key}*`, icon: true, guessed: g.ids.some((x) => guessed(l, x)) });
      if (on) for (const p of members) out.push(entry(l, p));
    }
    // Groups after single entries; the most used first.
    const weight = (b: Box) => (b.part !== null ? users(b.part.id) : Math.max(...b.members.map((p) => users(p.id))));
    if (options.open.size === 0) out.sort((a, b) => Number(a.type === "group") - Number(b.type === "group") || weight(b) - weight(a));
    return out;
  };
  const flow = (list: Box[], left: number, top: number, room: number): number => {
    let x = left;
    let y = top;
    for (const b of list) {
      if (x > left && x + b.w > left + room) {
        x = left;
        y += ENTRY_H + ENTRY_GAP;
      }
      b.x = x;
      b.y = y;
      x += b.w + ENTRY_GAP;
      boxes.push(b);
    }
    return list.length > 0 ? y + ENTRY_H : y;
  };
  const card = (l: LayerPlan, id: string, x: number, y: number, mixed = false) => {
    const p = part(id);
    if (p !== undefined) boxes.push({ ...base, id, type: "card", x, y, w: cardW, h: CARD_H, part: p, name: p.label, mixed, guessed: guessed(l, id), alone: !touched.has(id) });
  };

  let y = 0;
  layers.forEach((l, li) => {
    const top = y;
    y += 11;
    let bottom = y;
    const pair = { x: 0, w: 0 };
    let bandW = x0 + span + 12;
    l.rows.forEach((row, ri) => {
      if (ri > 0) y = bottom + channel(rows.length - 1);
      let right = x0 - 26;
      for (const c of row) {
        const x = x0 + c.col * (cardW + cardGap);
        card(l, c.id, x, y, l.icons);
        right = Math.max(right, x + cardW);
      }
      const final = ri === l.rows.length - 1;
      if (final && l.pair !== null) {
        const px = right + 34;
        bandW = right + 12;
        let cx = px + GUTTER;
        for (const id of l.pair.ids) {
          card(l, id, cx, y);
          cx += cardW + cardGap;
        }
        pair.x = px;
        pair.w = Math.max(x0 + span + 12, cx - cardGap + 12) - px;
      }
      const beside = final ? entries(l, l.aside, false) : [];
      const { left, room } = asideAt(l);
      bottom = beside.length > 0 ? Math.max(y + CARD_H, flow(beside, left, y, room)) : y + CARD_H;
      rows.push({ top: y, cards: y + CARD_H, bottom });
      const opened = options.expanded !== null && (row.some((c) => c.id === options.expanded) || (final && l.aside.includes(options.expanded))) ? part(options.expanded) : undefined;
      if (opened !== undefined) {
        boxes.push({ ...base, id: "drawer", type: "drawer", x: x0, y: bottom + 12, w: span, h: drawerHeight(opened), part: opened, name: opened.name });
        bottom += 12 + drawerHeight(opened);
        const r = rows[rows.length - 1];
        if (r !== undefined) r.bottom = bottom;
      }
    });
    const lanes = passing[li] ?? 0;
    if (l.below.length > 0) {
      const aside = lanes > 0 ? 24 + 14 * lanes : 0;
      const at = l.rows.length === 0 ? y : lanes > 0 ? bottom + channel(rows.length - 1) : bottom + 14;
      if (lanes > 0) rows.push({ top: at, cards: at, bottom: at });
      bottom = flow(entries(l, l.below, true), x0 + aside, at, span - aside);
      const opened = options.expanded !== null && l.below.includes(options.expanded) ? part(options.expanded) : undefined;
      if (opened !== undefined) {
        boxes.push({ ...base, id: "drawer", type: "drawer", x: x0, y: bottom + 12, w: span, h: drawerHeight(opened), part: opened, name: opened.name });
        bottom += 12 + drawerHeight(opened);
      }
      const r = rows[rows.length - 1];
      if ((l.rows.length > 0 || lanes > 0) && r !== undefined) r.bottom = bottom;
    }
    const all = allGuessed.has(l.id);
    y = Math.max(bottom + 11, top + (17 + 15 * titleLines(l.title, l.rows.flat().length + l.aside.length + l.below.length, all, options.zoom)) / options.zoom);
    const count = l.rows.flat().length + l.aside.length + l.below.length;
    const tip = [l.tip, all ? "Every role here is inferred" : ""].filter((t) => t !== "").join("\n");
    bands.push({ id: l.id, title: l.title, count, tip, inferred: all, x: 0, y: top, w: bandW, h: y - top });
    if (l.pair !== null && pair.w > 0) bands.push({ id: "external", title: l.pair.title, count: l.pair.ids.length, tip: "", inferred: false, x: pair.x, y: top, w: pair.w, h: y - top });
    const next = layers[li + 1];
    y += (l.rows.length > 0 || lanes > 0) && ((next?.rows.length ?? 0) > 0 || (passing[li + 1] ?? 0) > 0) ? channel(rows.length - 1) : 7;
  });
  const width = Math.max(x0 + span + 12, ...bands.map((b) => b.x + b.w));
  for (const b of bands) if (!layers.some((l) => l.id === b.id && l.pair !== null)) b.w = width - b.x;
  const byId = new Map(boxes.map((b) => [b.id, b]));
  const scene: Scene = { boxes, bands, lines: [], quiet: [], width, height: Math.max(1, y - 7), byId };
  if (lines) {
    const cards = new Map(boxes.filter((b) => b.type === "card").map((b) => [b.id, b]));
    const lanes: Lanes[] = [];
    scene.lines = routeLines(shown, cards, rows, boxes, width, lanes);
    scene.quiet = routeLines(between.filter((l) => quiet.has(l.id)), cards, rows, boxes, width, lanes);
  }
  return scene;
}

export const MIN_ZOOM = 0.5;
export const MAX_ZOOM = 3;

export interface Fit {
  wide: number;
  zoom: number;
  x: number;
  y: number;
}

/** fitScene finds the width of the layers at which the whole map is largest
 * in a view. Opened parts and groups are left out: opening one never changes
 * the width. */
export function fitScene(m: PartsModel, plan: Plan, packages: boolean, view: { width: number; height: number }): Fit {
  const margin = 14;
  const narrow = Math.min(1130, plan.columns * (cardSize(m).w + cardSize(m).gap) + 60);
  let best: { wide: number; zoom: number; scene: Scene } | null = null;
  // Titles need less room on a larger map: the second round counts with the
  // zoom of the first.
  for (let round = 0, at = LEAST_FIT; round < 2; round++) {
    best = null;
    for (let wide = narrow; wide <= 2300; wide += 40) {
      const scene = buildScene(m, plan, { packages, expanded: null, open: new Set(), zoom: at }, wide, false);
      const zoom = Math.min(1.1, (view.width - 2 * margin) / scene.width, (view.height - 2 * margin) / scene.height);
      if (best === null || zoom > best.zoom + 0.004) best = { wide, zoom, scene };
    }
    at = Math.max(LEAST_FIT, best?.zoom ?? LEAST_FIT);
  }
  if (best === null) return { wide: 1130, zoom: 1, x: margin, y: margin };
  const zoom = Math.max(LEAST_FIT, best.zoom);
  return { wide: best.wide, zoom, x: Math.max(margin, (view.width - best.scene.width * zoom) / 2), y: Math.max(margin, (view.height - best.scene.height * zoom) / 2) };
}

export { planLayers };
