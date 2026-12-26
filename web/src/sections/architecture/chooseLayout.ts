// Lays out the architecture map. A map of LARGE_CARDS cards or fewer is one
// ELK run. A large map (large.ts) tries a few ELK options and text sizes
// and keeps the one whose names read largest in the canvas; the choice is
// remembered per graph and canvas size, so the next visit runs ELK once.

import type { ElkNode } from "elkjs/lib/elk-api";

import { CANDIDATES, DEFAULT_TEXT, mapText, score, TEXT_SIZES, type MapText } from "@/sections/architecture/large";
import { elkGraph, overlaps, readLayout, type Box, type Placed } from "@/sections/architecture/layout";
import type { MapEdge, MapModel } from "@/sections/architecture/model";

/** The part of the layout client the map uses; tests pass their own. */
export interface LayoutRunner {
  layout(graph: ElkNode): Promise<ElkNode>;
}

/** The canvas left for the map: its size without the room for the notes
 * above and the legend below. */
export interface View {
  width: number;
  height: number;
}

const KEY = "graphvein.map-layouts.v1";
const KEPT = 24;

interface Choice {
  key: string;
  name: number;
  options: number;
}

function choices(): Choice[] {
  try {
    const v: unknown = JSON.parse(window.localStorage.getItem(KEY) ?? "[]");
    return Array.isArray(v) ? v.filter((c): c is Choice => typeof c === "object" && c !== null && typeof (c as Choice).key === "string" && typeof (c as Choice).name === "number" && typeof (c as Choice).options === "number") : [];
  } catch {
    return [];
  }
}

function remember(c: Choice) {
  try {
    window.localStorage.setItem(KEY, JSON.stringify([c, ...choices().filter((x) => x.key !== c.key)].slice(0, KEPT)));
  } catch {
    // Without storage the next visit chooses again.
  }
}

/** hash is a short name for a graph (FNV-1a, 32 bits, twice). */
function hash(s: string): string {
  let a = 0x811c9dc5;
  let b = 0x1000193;
  for (let i = 0; i < s.length; i++) {
    a = Math.imul(a ^ s.charCodeAt(i), 0x1000193);
    b = Math.imul(b ^ s.charCodeAt(i), 0x85ebca6b);
  }
  return `${(a >>> 0).toString(36)}${(b >>> 0).toString(36)}`;
}

/** mapBounds is the box around the cards, the lines and their chips. */
export function mapBounds(placed: Placed): Box {
  const boxes = [
    ...placed.boxes.values(),
    ...[...placed.routes.values()].flatMap((r) => [...r.points.map((p) => ({ ...p, width: 0, height: 0 })), ...(r.chip === null ? [] : [r.chip])]),
  ];
  const x = Math.min(...boxes.map((b) => b.x));
  const y = Math.min(...boxes.map((b) => b.y));
  return { x, y, width: Math.max(...boxes.map((b) => b.x + b.width)) - x, height: Math.max(...boxes.map((b) => b.y + b.height)) - y };
}

/** clashes counts the line chips that cover a card or another chip. */
function clashes(m: MapModel, placed: Placed): number {
  const chips = [...placed.routes.values()].flatMap((r) => (r.chip === null ? [] : [r.chip]));
  const cards = m.nodes.filter((n) => n.type !== "loose" && n.type !== "band" && n.type !== "library" && n.type !== "more").flatMap((n) => placed.boxes.get(n.id) ?? []);
  return chips.reduce((n, c, i) => n + [...chips.slice(i + 1), ...cards].filter((o) => overlaps(c, o)).length, 0);
}

/** chooseLayout lays a model out. */
export async function chooseLayout(m: MapModel, runner: LayoutRunner, view: View, expandedRows: number | null, familyText: (f: string) => string, chainText: (e: MapEdge) => string): Promise<Placed> {
  if (m.large !== true) return readLayout(m, await runner.layout(elkGraph(m, expandedRows, familyText)), chainText);

  const lay = async (text: MapText, options: number): Promise<Placed> => {
    const graph = elkGraph(m, expandedRows, familyText, { text, options: CANDIDATES[options] ?? {} });
    return readLayout(m, await runner.layout(graph), chainText, { text, view });
  };
  // A chain drawn in place or an opened card is fitted itself, not the map.
  if (m.nodes.some((n) => n.type === "container" || (n.type === "component" && n.expanded))) return lay(DEFAULT_TEXT, 0);

  // The band is placed below the cards, so it is no part of the choice:
  // opening it moves no card.
  const cards: MapModel = { ...m, nodes: m.nodes.filter((n) => n.type !== "band" && n.type !== "library" && n.type !== "more"), edges: m.edges.filter((e) => e.band === undefined) };
  const key = `${hash(JSON.stringify(elkGraph(cards, expandedRows, familyText, { text: DEFAULT_TEXT, options: {} })))}:${String(view.width)}x${String(view.height)}`;
  const known = choices().find((c) => c.key === key);
  if (known !== undefined && known.options < CANDIDATES.length) return lay(mapText(known.name), known.options);

  let best: { placed: Placed | null; name: number; options: number; score: number } = { placed: null, name: DEFAULT_TEXT.name, options: 0, score: -Infinity };
  const attempt = async (name: number, options: number) => {
    const text = mapText(name);
    const graph = elkGraph(cards, expandedRows, familyText, { text, options: CANDIDATES[options] ?? {} });
    const placed = readLayout(cards, await runner.layout(graph), chainText, { text, view });
    const b = mapBounds(placed);
    const s = score(Math.min(1, view.width / b.width, view.height / b.height), text, clashes(cards, placed));
    if (s > best.score) best = { placed, name, options, score: s };
  };
  // First the options at the middle size, then the other sizes with the
  // best of them.
  for (let i = 0; i < CANDIDATES.length; i++) await attempt(TEXT_SIZES[0], i);
  const { options } = best;
  for (const name of TEXT_SIZES.slice(1)) await attempt(name, options);
  remember({ key, name: best.name, options: best.options });
  return best.placed !== null && cards.nodes.length === m.nodes.length ? best.placed : lay(mapText(best.name), best.options);
}
