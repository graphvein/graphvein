// The lines of the layered map: down from a card to the channel between two
// rows, along it, and down to the next card. A line over several rows takes a
// free lane beside the cards. Pure; positions are in map units.

import { CARD_H, GUTTER, type Box, type Line, type RowBox } from "@/sections/architecture/layers/scene";
import type { MapLink } from "@/sections/architecture/layers/parts";

type Point = [number, number];

/** Run is a line between two rows while it is routed. */
interface Run {
  link: MapLink;
  from: Box;
  to: Box;
  rowFrom: number;
  rowTo: number;
  /** Against the main direction (upward). */
  back: boolean;
  lo: number;
  hi: number;
  upper: Box;
  lower: Box;
  lane: number | null;
  /** The x at the upper and at the lower card. */
  px: number;
  qx: number;
  /** The heights of its two crossings. */
  t1: number | null;
  t2: number | null;
}

/** A part that more cards than this call in the same process is a hub. */
const HUB_FROM = 6;

/** laneKeys names the way of every link between cards: the declared
 * dependencies on one part share one line and one arrow, and so do the calls
 * into a hub; every other link has its own. */
export function laneKeys(links: readonly MapLink[]): (l: MapLink) => string {
  const callers = new Map<string, number>();
  for (const l of links) if (l.kind === "code") callers.set(l.target, (callers.get(l.target) ?? 0) + 1);
  return (l) => (l.kind === "dep" ? `dep ${l.target}` : l.kind === "code" && (callers.get(l.target) ?? 0) > HUB_FROM ? `code ${l.target}` : l.id);
}

/** Bundle is the links that share one line and one arrow. */
interface Bundle {
  runs: Run[];
  lower: Box;
  lo: number;
  hi: number;
  lane: number | null;
  qx: number;
  at: Map<number, number | null>;
}

interface Segment {
  a: number;
  b: number;
  set: (y: number) => void;
  track: number;
}

/** Taken are the lanes in use, shared by the lines at rest and those that
 * appear on a selection. */
export interface Lanes {
  x: number;
  lo: number;
  hi: number;
}

/** routeLines routes links between cards. all are every box a lane must
 * leave free. */
export function routeLines(links: readonly MapLink[], cards: ReadonlyMap<string, Box>, rows: readonly RowBox[], all: readonly Box[], width: number, taken: Lanes[]): Line[] {
  const out: Line[] = [];
  const rowAt = (c: Box) => rows.findIndex((r) => r.top === c.y);
  const boxes = all.filter((b) => b.type !== "drawer");
  const middle = (c: Box) => c.x + c.w / 2;
  const runs: Run[] = [];
  const loops: Run[] = [];
  // The lines between two neighbours of one row, or of two rows upward, by
  // pair: each kind has a place of its own.
  const beside = new Map<string, number>();
  const nth = (a: string, b: string) => {
    const key = a < b ? `${a}\n${b}` : `${b}\n${a}`;
    const n = beside.get(key) ?? 0;
    beside.set(key, n + 1);
    return Math.min(n, 3);
  };
  for (const link of links) {
    const from = cards.get(link.source);
    const to = cards.get(link.target);
    if (from === undefined || to === undefined) continue;
    const rowFrom = rowAt(from);
    const rowTo = rowAt(to);
    const back = rowTo < rowFrom;
    const run: Run = { link, from, to, rowFrom, rowTo, back, lo: Math.min(rowFrom, rowTo), hi: Math.max(rowFrom, rowTo), upper: back ? to : from, lower: back ? from : to, lane: null, px: 0, qx: 0, t1: null, t2: null };
    if (rowFrom === rowTo) {
      const between = [...cards.values()].some((c) => c.y === from.y && c.x > Math.min(from.x, to.x) && c.x < Math.max(from.x, to.x));
      if (between) loops.push(run);
      else {
        // Side by side: straight across, one below the other.
        const y = from.y + CARD_H * (0.24 + 0.23 * nth(from.id, to.id));
        out.push({ id: link.id, link, back: false, points: to.x > from.x ? [[from.x + from.w, y], [to.x, y]] : [[from.x, y], [to.x + to.w, y]] });
      }
    } else if (back && rowFrom - rowTo === 1) {
      const n = nth(from.id, to.id);
      const gx = Math.max(from.x, to.x) + from.w + 26 + 13 * n;
      const [y1, y2] = [from.y + CARD_H * (0.42 + 0.13 * n), to.y + CARD_H * (0.58 - 0.13 * n)];
      out.push({ id: link.id, link, back: true, points: [[from.x + from.w, y1], [gx, y1], [gx, y2], [to.x + to.w, y2]] });
    } else runs.push(run);
  }
  const key = laneKeys(runs.map((r) => r.link));
  const single = runs.filter((r) => key(r.link) === r.link.id || r.back);
  const bundles = new Map<string, Bundle>();
  for (const r of runs) {
    if (single.includes(r)) continue;
    const g = bundles.get(key(r.link)) ?? { runs: [], lower: r.to, lo: r.rowFrom, hi: r.rowTo, lane: null, qx: 0, at: new Map<number, number | null>() };
    g.runs.push(r);
    g.lo = Math.min(g.lo, r.rowFrom);
    bundles.set(key(r.link), g);
  }

  // The end points on a card's upper and lower edge, in the order of where
  // their lines go.
  const ends = new Map<string, { towards: number; set: (x: number) => void }[]>();
  const end = (c: Box, side: "top" | "bottom", towards: number, set: (x: number) => void) => {
    const key = `${side}\n${c.id}`;
    ends.set(key, [...(ends.get(key) ?? []), { towards, set }]);
  };
  const freeLane = (lo: number, hi: number, middleX: number, want: number): number => {
    const y1 = (rows[lo + 1]?.top ?? 0) - 8;
    const y2 = (rows[hi - 1]?.bottom ?? 0) + 8;
    let best: { x: number; cost: number } | null = null;
    // A lane close to another one is worth a detour, but not one around the
    // whole layer.
    for (const [gap, near] of [[84, 0], [40, 150], [14, 300]] as const) {
      for (let x = GUTTER + 4; x < width - 8; x += 2) {
        if (boxes.some((b) => b.x - 16 < x && b.x + b.w + 16 > x && b.y < y2 && b.y + b.h > y1)) continue;
        if (taken.some((t) => Math.abs(t.x - x) < gap && t.lo < hi && t.hi > lo)) continue;
        const cost = Math.abs(x - middleX) + (Math.sign(x - middleX) === want ? 0 : 120) + near;
        if (best === null || cost < best.cost) best = { x, cost };
      }
    }
    const x = best?.x ?? width - 8;
    taken.push({ x, lo, hi });
    return x;
  };
  for (const r of [...single].sort((p, q) => p.hi - p.lo - (q.hi - q.lo))) {
    if (r.hi - r.lo > 1) r.lane = freeLane(r.lo, r.hi, (middle(r.upper) + middle(r.lower)) / 2, Math.sign(r.upper.x - r.lower.x) || -1);
    end(r.upper, "bottom", r.lane ?? middle(r.lower), (x) => { r.px = x; });
    end(r.lower, "top", r.lane ?? middle(r.upper), (x) => { r.qx = x; });
  }
  for (const g of bundles.values()) {
    const mean = g.runs.reduce((n, r) => n + middle(r.from), 0) / g.runs.length;
    g.lane = g.hi - g.lo > 1 ? freeLane(g.lo, g.hi, (mean + middle(g.lower)) / 2, Math.sign(mean - middle(g.lower)) || -1) : null;
    end(g.lower, "top", g.lane ?? mean, (x) => { g.qx = x; });
    for (const r of g.runs) end(r.from, "bottom", r.rowFrom < g.hi - 1 ? (g.lane ?? middle(g.lower)) : middle(g.lower), (x) => { r.px = x; });
  }
  for (const r of loops) {
    end(r.from, "bottom", middle(r.to), (x) => { r.px = x; });
    end(r.to, "bottom", middle(r.from), (x) => { r.qx = x; });
  }
  for (const [key, list] of ends) {
    const c = cards.get(key.split("\n")[1] ?? "");
    if (c === undefined) continue;
    list.sort((p, q) => p.towards - q.towards);
    list.forEach((e, i) => { e.set(c.x + (c.w * (i + 1)) / (list.length + 1)); });
  }
  // A line that leaves a card doesn't run into the arrow of another one below.
  for (const g of bundles.values()) for (const r of g.runs) for (const o of bundles.values()) if (o !== g && o.hi === r.rowFrom + 1 && Math.abs(o.qx - r.px) < 14) r.px += 18;
  for (const r of single) {
    if (r.lane !== null) continue;
    if (single.some((o) => o !== r && o.lo === r.lo && Math.abs(o.px - r.qx) < 10)) r.qx += r.qx < r.lower.x + r.lower.w - 40 ? 18 : -18;
  }

  // The crossings of every channel, each on a track of its own.
  const channels: Segment[][] = rows.map(() => []);
  const cross = (row: number, a: number, b: number, set: (y: number) => void) => {
    channels[row]?.push({ a, b, set, track: 0 });
  };
  for (const r of single) {
    if (r.lane === null) {
      if (Math.abs(r.px - r.qx) < 26 && r.qx > r.upper.x + 12 && r.qx < r.upper.x + r.upper.w - 12) r.px = r.qx;
      if (r.px !== r.qx) cross(r.lo, r.px, r.qx, (y) => { r.t1 = y; });
    } else {
      if (Math.abs(r.px - r.lane) < 26) r.px = r.lane;
      if (r.px !== r.lane) cross(r.lo, r.px, r.lane, (y) => { r.t1 = y; });
      cross(r.hi - 1, r.lane, r.qx, (y) => { r.t2 = y; });
    }
  }
  for (const g of bundles.values()) {
    for (let i = g.lo; i < g.hi; i++) {
      const xs = g.runs.filter((r) => r.rowFrom === i).map((r) => r.px);
      const final = i === g.hi - 1;
      if (xs.length === 0 && !final) continue;
      if (final) xs.push(g.qx);
      if (g.lane !== null && !(final && g.lo === i)) xs.push(g.lane);
      const [a, b] = [Math.min(...xs), Math.max(...xs)];
      if (a === b) g.at.set(i, null);
      else cross(i, a, b, (y) => { g.at.set(i, y); });
    }
  }
  for (const r of loops) cross(r.rowFrom, r.px, r.qx, (y) => { r.t1 = y; });
  channels.forEach((segments, i) => {
    const row = rows[i];
    if (segments.length === 0 || row === undefined) return;
    const top = row.bottom + 6;
    const bottom = (rows[i + 1]?.top ?? row.bottom + 60) - 14;
    // One segment above another where its end would cross it.
    const above = (u: Segment, v: Segment) => u.b > Math.min(v.a, v.b) && u.b < Math.max(v.a, v.b);
    segments.sort((p, q) => {
      const x = above(p, q);
      const y = above(q, p);
      return x !== y ? (x ? 1 : -1) : Math.abs(p.a - p.b) - Math.abs(q.a - q.b);
    });
    const tracks: Segment[][] = [];
    for (const s of segments) {
      let t = tracks.findIndex((list) => list.every((o) => Math.max(s.a, s.b) + 12 < Math.min(o.a, o.b) || Math.min(s.a, s.b) - 12 > Math.max(o.a, o.b)));
      if (t < 0) {
        t = tracks.length;
        tracks.push([]);
      }
      tracks[t]?.push(s);
      s.track = t;
    }
    const room = bottom - top - (tracks.length > 2 ? 12 : 0);
    for (const s of segments) s.set(top + (room * (s.track + 1)) / (tracks.length + 1));
  });

  const bottomOf = (row: number) => rows[row]?.cards ?? 0;
  const topOf = (row: number) => rows[row]?.top ?? 0;
  for (const r of loops) {
    const y = bottomOf(r.rowFrom);
    out.push({ id: r.link.id, link: r.link, back: false, points: [[r.px, y], [r.px, r.t1 ?? y], [r.qx, r.t1 ?? y], [r.qx, y]] });
  }
  for (const g of bundles.values()) {
    for (const r of g.runs) {
      const points: Point[] = [[r.px, bottomOf(r.rowFrom)]];
      const to = (x: number, y: number) => {
        const p = points[points.length - 1];
        if (p === undefined || p[0] !== x || p[1] !== y) points.push([x, y]);
      };
      const t1 = g.at.get(r.rowFrom) ?? null;
      const t2 = g.at.get(g.hi - 1) ?? null;
      if (r.rowFrom < g.hi - 1 && g.lane !== null) {
        if (t1 !== null) {
          to(r.px, t1);
          to(g.lane, t1);
        }
        if (t2 !== null) {
          to(g.lane, t2);
          to(g.qx, t2);
        }
      } else if (t2 !== null) {
        to(r.px, t2);
        to(g.qx, t2);
      }
      to(g.qx, topOf(g.hi));
      out.push({ id: r.link.id, link: r.link, back: false, points });
    }
  }
  for (const r of single) {
    const y1 = bottomOf(r.lo);
    const y2 = topOf(r.hi);
    let points: Point[];
    if (r.lane !== null) points = [[r.px, y1], ...(r.t1 === null ? [] : ([[r.px, r.t1], [r.lane, r.t1]] as Point[])), [r.lane, r.t2 ?? y2], [r.qx, r.t2 ?? y2], [r.qx, y2]];
    else if (r.px === r.qx) points = [[r.px, y1], [r.qx, y2]];
    else points = [[r.px, y1], [r.px, r.t1 ?? y1], [r.qx, r.t1 ?? y1], [r.qx, y2]];
    if (r.back) points.reverse();
    out.push({ id: r.link.id, link: r.link, back: r.back, points });
  }
  return out;
}
