// How the map looks at a zoom: where the text of a card stands, how much of it
// has room, and where the number of a line finds a free place. The boxes and
// lines keep their place in map units; text is sized for the screen, from 11.5
// to 16.5 px. Pure.

import { CARD_H, GUTTER, type Line, type Scene } from "@/sections/architecture/layers/scene";
import { textWidth } from "@/sections/architecture/layers/text";

export interface View {
  x: number;
  y: number;
  zoom: number;
}

export const clamp = (low: number, v: number, high: number): number => Math.min(high, Math.max(low, v));

/** textSize is the size of text on the map at a zoom. */
export const textSize = (zoom: number): number => clamp(11.5, 12.6 * Math.sqrt(zoom), 14);

/** Contents of a card appear from this zoom on, plain counts from 100 %. */
export const INSIDE_FROM = 1.3;
export const COUNTS_FROM = 0.98;

export interface CardLook {
  pad: number;
  name: number;
  /** Top and height of the name, the second line, the counts and the marks. */
  rows: [number, number][];
  /** The marks have room. */
  marks: boolean;
  /** The contents: first line, height of a line, columns. */
  inside: { top: number; line: number; width: number } | null;
}

/** fitName is a name with the room it has: whole, in a little smaller text,
 * or the last part of its path. A last part that is still too long is cut by
 * the page. */
export function fitName(name: string, room: number, size: number): { text: string; size: number } {
  const small = Math.max(11, size * 0.86);
  const fit = (text: string) => {
    const w = textWidth(text, size, 600) + 1;
    return w <= room ? size : (size * room) / w;
  };
  const whole = fit(name);
  if (whole >= small) return { text: name, size: whole };
  const end = name.slice(name.lastIndexOf("/") + 1);
  return { text: end, size: Math.max(small, fit(end)) };
}

/** cardLook places a card's lines at a zoom. It is continuous in the zoom, so
 * nothing jumps. */
export function cardLook(zoom: number, width: number): CardLook {
  const t = textSize(zoom);
  const k = clamp(0, (zoom - 0.56) / 0.44, 1);
  const mix = (a: number, b: number) => a + (b - a) * k;
  const pad = clamp(5, 10.5 * zoom, 15);
  const h = CARD_H * zoom;
  const heights = [t * mix(1.5, 1.95), t * mix(1.24, 1.4), t * mix(1.42, 1.72), t * mix(1.2, 1.4)] as const;
  const gap = clamp(0, (h - 2 * pad - heights[0] - heights[1] - heights[2] - heights[3]) / 3, 5);
  const y2 = pad + heights[0] + gap * 0.5;
  const y3 = y2 + heights[1] + gap;
  const y4 = y3 + heights[2] + gap;
  return {
    pad,
    name: Math.min(16.5, t * 1.16),
    rows: [[pad, heights[0]], [y2, heights[1]], [y3, heights[2]], [y4, heights[3]]],
    marks: y4 + heights[3] <= h - 2,
    inside: zoom >= INSIDE_FROM ? { top: y4 + heights[3] + gap, line: t * 1.5, width: (width * zoom - 2 * pad - 14) / 2 } : null,
  };
}

/** screenPath is a line on the screen, with round corners. */
export function screenPath(points: readonly [number, number][], v: View): { d: string; end: [number, number]; before: [number, number] } {
  const at = points.map(([a, b]): [number, number] => [Math.round((a * v.zoom + v.x) * 2) / 2, Math.round((b * v.zoom + v.y) * 2) / 2]);
  const first = at[0] ?? [0, 0];
  let d = `M${String(first[0])},${String(first[1])}`;
  for (let i = 1; i < at.length; i++) {
    const [px, py] = at[i - 1] ?? [0, 0];
    const [cx, cy] = at[i] ?? [0, 0];
    const next = at[i + 1];
    if (next === undefined) {
      d += `L${String(cx)},${String(cy)}`;
      break;
    }
    const r = Math.min(6, Math.hypot(cx - px, cy - py) / 2, Math.hypot(next[0] - cx, next[1] - cy) / 2);
    d += `L${String(cx - Math.sign(cx - px) * r)},${String(cy - Math.sign(cy - py) * r)}Q${String(cx)},${String(cy)} ${String(cx + Math.sign(next[0] - cx) * r)},${String(cy + Math.sign(next[1] - cy) * r)}`;
  }
  return { d, end: at[at.length - 1] ?? first, before: at[at.length - 2] ?? first };
}

/** arrowPath is the arrowhead at the end of a line. */
export function arrowPath(end: readonly [number, number], before: readonly [number, number]): string {
  const ux = Math.sign(end[0] - before[0]);
  const uy = Math.sign(end[1] - before[1]);
  return `M${String(end[0])},${String(end[1])}l${String(-7 * ux - 4 * uy)},${String(-7 * uy - 4 * ux)}l${String(8 * uy)},${String(8 * ux)}z`;
}

export type Rect = [number, number, number, number];

/** Where along a stretch a number may stand, the middle first. */
const STEPS = [0.5, 0.42, 0.58, 0.34, 0.66, 0.26, 0.74, 0.18, 0.82, 0.1, 0.9];

export interface CountLabel {
  line: Line;
  text: string;
  /** The room its icons need, in text sizes. */
  icons: number;
  /** A lit line finds its place first. */
  first: boolean;
}

/** placeCounts finds the place of every number on its own line: not on a box,
 * another number, another line or an arrowhead. A number without a free place
 * stands in the line's tooltip only. kept are the places of the numbers at
 * rest: they stay, and those of a selection take the room that is left. */
export function placeCounts(scene: Scene, labels: readonly CountLabel[], lines: readonly Line[], v: View, kept: ReadonlyMap<string, Rect> = new Map()): Map<string, Rect> {
  const { zoom: z, x, y } = v;
  const t = Math.max(11.5, textSize(z) * 0.98);
  const h = t * 1.5 + 2;
  const boxes: Rect[] = scene.boxes.map((b) => [b.x * z + x, b.y * z + y, b.w * z, b.h * z]);
  for (const b of scene.bands) boxes.push([b.x * z + x, b.y * z + y, (GUTTER - 4) * z, Math.min(b.h * z, 44)]);
  const used: Rect[] = [...kept.values()];
  const hits = (a: Rect, list: readonly Rect[], m: number) => list.some((b) => a[0] < b[0] + b[2] + m && a[0] + a[2] + m > b[0] && a[1] < b[1] + b[3] + m && a[1] + a[3] + m > b[1]);
  const segments = lines.flatMap((l) => l.points.slice(1).map((p, i) => ({ line: l, a: l.points[i] ?? p, b: p })));
  const tips: Rect[] = lines.map((l) => {
    const [a, b] = l.points[l.points.length - 1] ?? [0, 0];
    return [a * z + x - 8, b * z + y - 11, 16, 16];
  });
  const out = new Map<string, Rect>(kept);
  for (const c of labels.filter((l) => !kept.has(l.line.id)).sort((a, b) => Number(b.first) - Number(a.first) || Number(b.line.back) - Number(a.line.back) || b.line.link.count - a.line.link.count)) {
    const w = textWidth(c.text, t, 500) + 13 + c.icons * (t + 4.5);
    let best: { box: Rect; cost: number } | null = null;
    for (let i = 1; i < c.line.points.length; i++) {
      const [ax, ay] = c.line.points[i - 1] ?? [0, 0];
      const [bx, by] = c.line.points[i] ?? [0, 0];
      const upright = ax === bx;
      const length = (upright ? Math.abs(by - ay) : Math.abs(bx - ax)) * z;
      if (upright ? length < h + 4 : length < w + 8) continue;
      for (const f of STEPS) {
        const cx = (ax + (bx - ax) * f) * z + x;
        const cy = (ay + (by - ay) * f) * z + y;
        const box: Rect = [cx - w / 2, cy - h / 2, w, h];
        if (hits(box, boxes, 3) || hits(box, used, 4) || hits(box, tips, 0)) continue;
        const crossed = segments.some((s) => s.line !== c.line && Math.min(s.a[0], s.b[0]) * z + x < box[0] + w + 2 && Math.max(s.a[0], s.b[0]) * z + x > box[0] - 2 && Math.min(s.a[1], s.b[1]) * z + y < box[1] + h + 2 && Math.max(s.a[1], s.b[1]) * z + y > box[1] - 2);
        if (crossed) continue;
        const cost = Math.abs(f - 0.5) * 20 - Math.min(60, length / 6);
        if (best === null || cost < best.cost) best = { box, cost };
      }
    }
    if (best === null) continue;
    used.push(best.box);
    out.set(c.line.id, best.box);
  }
  return out;
}
