// The map of a repository with more than LARGE_CARDS cards (T145): the
// whole map is readable at first sight. Cards say their name, their kind
// and one fact in text sized for the screen; everything else comes with
// zooming in and in the inspector. External systems stand in blocks, one
// per set of components that call them; cards without a line stand
// together under a heading; the libraries band is closed to one line
// (LibrariesLine) until the reader opens it. Smaller maps are unchanged.
//
// Pure: the sizes here are map units, MapView picks the text size and the
// layout options whose names read largest in the canvas.

import type { ArchitectureResponse, Component, ExternalSystem } from "@/api/architecture";
import { formatCount } from "@/lib/count";
import { callChips } from "@/sections/architecture/countWords";
import type { Band, MapEdge, MapModel, MapNode } from "@/sections/architecture/model";

/** Above this many cards the map is a large map. */
export const LARGE_CARDS = 14;

/** MapText is the text size of a large map, in map units: names, and the
 * kind, the fact, hosts and line chips. */
export interface MapText {
  name: number;
  small: number;
}

export const mapText = (name: number): MapText => ({ name, small: Math.round(name * 0.9) });
/** The size used when the layout is not chosen by trying (a chain drawn in
 * place, an expanded card). */
export const DEFAULT_TEXT = mapText(27.5);
/** The sizes tried. */
export const TEXT_SIZES = [27.5, 24.5, 30] as const;

/** The smallest text drawn on a large map, in screen pixels. */
export const MIN_TEXT_PX = 10;
/** Names larger than this on the screen are no better. */
const ENOUGH_PX = 12.5;
/** From this zoom on the cards show their full content (their 11 px text
 * reads at least MIN_TEXT_PX). */
export const DETAIL_ZOOM = 0.92;

/** Detail is what a zoom shows on a large map: names only, the name, kind
 * and fact, or the full cards. */
export type Detail = "names" | "small" | "full";

export function detailAt(zoom: number, text: MapText): Detail {
  if (zoom >= DETAIL_ZOOM) return "full";
  return zoom * text.small >= MIN_TEXT_PX - 0.1 ? "small" : "names";
}

/** ExtBlock is a block of the external systems one set of components
 * calls; callers is empty when only hidden components call them. */
export interface ExtBlock {
  type: "extblock";
  id: string;
  callers: string[];
  members: ExternalSystem[];
  cols: number;
}

/** Loose is a group of cards the map draws no line to, with its heading. */
export interface Loose {
  type: "loose";
  id: string;
  title: string;
  members: string[];
}

/** cardName is the name a card has room for: the last part of a Maven or
 * Gradle "group:artifact", an npm "@scope/name" or a Go module path, whose
 * first parts are long and often the same on every card; the tooltip has
 * the whole name. */
export function cardName(name: string): string {
  return /^(?:[\w.-]+:|@[^/]+\/|[\w-]+\.[\w.-]+\/(?:.*\/)?)([\w.-]+)$/.exec(name.replace(/\/v\d+$/, ""))?.[1] ?? name;
}

const plural = (n: number, one: string, many: string) => `${formatCount(n)} ${n === 1 ? one : many}`;

/** mainFact is the one count a card of a large map shows. */
export function mainFact(c: Component): string {
  const k = c.counts;
  if (k.routes > 0) return plural(k.routes, "route", "routes");
  if (k.ipc_commands > 0) return plural(k.ipc_commands, "IPC command", "IPC commands");
  if (k.rpc_procedures > 0) return plural(k.rpc_procedures, "procedure", "procedures");
  const calls = callChips(k)[0];
  if (calls !== undefined) return calls.text;
  if (k.tables > 0) return plural(k.tables, "table", "tables");
  return plural(k.files, "file", "files");
}

const NAME_CH = 0.61;
const SMALL_CH = 0.53;
const PAD = 12;
const MIN_W = 160;
const MAX_W = 270;

/** nameLines breaks a name after "-", "_", "." or "/" into lines that fit
 * the width. */
export function nameLines(name: string, width: number, text: MapText): string[] {
  const max = Math.max(1, Math.floor((width - 2 * PAD) / (text.name * NAME_CH)));
  if (name.length <= max) return [name];
  const out = [""];
  for (const part of name.split(/(?<=[-_./])/)) {
    const last = out[out.length - 1] ?? "";
    if (last === "" || (last + part).length <= max) out[out.length - 1] = last + part;
    else out.push(part);
  }
  return out;
}

/** largeCard is a card's size and the lines of its name for its texts. */
export function largeCard(name: string, small: readonly string[], text: MapText): { width: number; height: number; lines: string[] } {
  const longest = Math.max(...name.split(/(?<=[-_./])/).map((p) => p.length));
  const want = Math.max(longest * text.name * NAME_CH, ...small.map((s) => s.length * text.small * SMALL_CH)) + 2 * PAD + 8;
  const width = Math.round(Math.min(MAX_W, Math.max(MIN_W, want)));
  const lines = nameLines(name, width, text);
  return { width, height: Math.round(lines.length * (text.name + 3) + small.length * (text.small + 6) + 20), lines };
}

/** The sizes of an external system's row and its block. */
export const extRowHeight = (text: MapText) => text.small + 14;
const blockHead = (text: MapText) => text.small + 18;
const BLOCK_PAD = 10;
const BLOCK_GAP = 6;
const MAX_ROW_W = 500;

/** blockLayout places a block's rows, column by column. A block of one is
 * the row itself. */
export function blockLayout(b: ExtBlock, text: MapText): { width: number; height: number; row: number; at: Map<string, { x: number; y: number }> } {
  const at = new Map<string, { x: number; y: number }>();
  const chars = Math.max(...b.members.map((m) => m.host.length));
  const row = Math.round(Math.max(150, Math.min(MAX_ROW_W, chars * text.small * 0.58 + 28)));
  const h = extRowHeight(text);
  if (b.members.length === 1) {
    const width = row + Math.round(text.small) + 8;
    at.set(`ext:${b.members[0]?.host ?? ""}`, { x: 0, y: 0 });
    return { width, height: h + 4, row: width, at };
  }
  const lines = Math.ceil(b.members.length / b.cols);
  b.members.forEach((m, i) => {
    at.set(`ext:${m.host}`, { x: BLOCK_PAD + Math.floor(i / lines) * (row + BLOCK_GAP), y: blockHead(text) + (i % lines) * (h + BLOCK_GAP) });
  });
  const title = `External systems · ${String(b.members.length)}`.length * text.small * SMALL_CH + text.small + 34;
  return { width: Math.round(Math.max(title, 2 * BLOCK_PAD + b.cols * row + (b.cols - 1) * BLOCK_GAP)), height: blockHead(text) + lines * (h + BLOCK_GAP) + 4, row, at };
}

const columns = (n: number) => (n <= 5 ? 1 : n <= 12 ? 2 : 3);

/** isLarge says whether a model is drawn as a large map. */
export const isLarge = (m: MapModel) => m.cards > LARGE_CARDS;

/** largeMap turns the overview's model into a large map's: external
 * systems in blocks, unlinked cards in groups, and the libraries band only
 * while it is open. A model of LARGE_CARDS cards or fewer is returned as it
 * is. */
export function largeMap(m: MapModel, libraries: boolean): MapModel {
  if (!isLarge(m)) return m;
  const inBand = (n: MapNode) => n.type === "band" || n.type === "library" || n.type === "more";
  const externalLines = m.edges.filter((e) => e.type === "external");

  const callers = new Map<string, string[]>();
  for (const e of externalLines) callers.set(e.target, [...(callers.get(e.target) ?? []), e.source]);
  const blocks = new Map<string, ExtBlock>();
  const blockOf = new Map<string, string>();
  for (const n of m.nodes) {
    if (n.type !== "external") continue;
    const from = (callers.get(n.id) ?? []).slice().sort();
    const key = from.join("|");
    const b = blocks.get(key) ?? { type: "extblock" as const, id: `xb:${key}`, callers: from, members: [], cols: 1 };
    b.members.push(n.system);
    blocks.set(key, b);
    blockOf.set(n.id, b.id);
  }
  for (const b of blocks.values()) {
    b.members.sort((x, y) => y.calls - x.calls || (x.host < y.host ? -1 : 1));
    b.cols = columns(b.members.length);
  }

  // One line per component and block: it sums the calls it bundles.
  const bundled = new Map<string, MapEdge>();
  for (const e of externalLines) {
    const target = blockOf.get(e.target);
    if (target === undefined || e.external === undefined) continue;
    const id = `x:${e.source}|${target}`;
    const had = bundled.get(id);
    if (had?.external === undefined) {
      bundled.set(id, { ...e, id, target, external: { ...e.external }, hosts: [e.target] });
      continue;
    }
    had.count += e.count;
    had.hosts?.push(e.target);
    had.external.calls += e.external.calls;
    had.external.facts += e.external.facts;
    had.external.inferred += e.external.inferred;
    had.external.weakest = Math.min(had.external.weakest, e.external.weakest);
  }

  const names = new Map<string, number>();
  for (const n of m.nodes) if (n.type === "component") names.set(cardName(n.component.name), (names.get(cardName(n.component.name)) ?? 0) + 1);

  const nodes: MapNode[] = m.nodes
    .filter((n) => libraries || !inBand(n))
    .map((n): MapNode => {
      // The line into the band leaves the card itself: opening the band
      // moves no card.
      if (n.type === "component") return { ...n, fan: null, narrow: true, twin: (names.get(cardName(n.component.name)) ?? 0) > 1 };
      if (n.type === "external") {
        const block = [...blocks.values()].find((b) => b.id === blockOf.get(n.id));
        return { ...n, block: block?.id ?? "", alone: block?.members.length === 1 };
      }
      return n;
    });
  nodes.push(...blocks.values());

  // Cards no line reaches, by what is known about them.
  const cardLinked = new Set(m.edges.filter((e) => e.band === undefined).flatMap((e) => [e.source, e.target]));
  const bandLinked = new Set(m.edges.filter((e) => e.band === "card").map((e) => e.source));
  const alone: string[] = [];
  const onlyLibraries: string[] = [];
  for (const n of nodes) {
    if (n.type !== "component" && n.type !== "database" && n.type !== "repository") continue;
    if (cardLinked.has(n.id)) continue;
    if (n.type === "component" && n.expanded) continue;
    (bandLinked.has(n.id) ? onlyLibraries : alone).push(n.id);
  }
  const hiddenCallers = [...blocks.values()].filter((b) => b.callers.length === 0).map((b) => b.id);
  const loose: Loose[] = [
    { type: "loose", id: "loose:none", title: "Not linked to other parts", members: alone },
    { type: "loose", id: "loose:libraries", title: "Linked to libraries only", members: onlyLibraries },
    { type: "loose", id: "loose:hidden", title: "Called by hidden parts only", members: hiddenCallers },
  ];
  nodes.push(...loose.filter((g) => g.members.length > 0));

  const edges = [...m.edges.filter((e) => e.type !== "external" && (libraries || e.band === undefined)), ...bundled.values()];
  return { ...m, nodes, edges, large: true };
}

/** libraryBand is the band of a model, or null. */
export function libraryBand(m: MapModel): Band | null {
  const n = m.nodes.find((x) => x.type === "band");
  return n?.type === "band" ? n.band : null;
}

/** librariesUsed counts the libraries a stored link from a component that
 * is no library reaches. */
export function librariesUsed(r: ArchitectureResponse): number {
  const libs = new Set(r.components.filter((c) => c.visibility === "folded").map((c) => c.id));
  return new Set(r.links.filter((l) => libs.has(l.target) && !libs.has(l.source)).map((l) => l.target)).size;
}

const SPACING: Record<string, string> = {
  "elk.spacing.nodeNode": "28",
  "elk.spacing.edgeNode": "18",
  "elk.spacing.edgeEdge": "10",
  "elk.spacing.edgeLabel": "3",
  "elk.layered.spacing.nodeNodeBetweenLayers": "36",
  "elk.layered.spacing.edgeNodeBetweenLayers": "16",
  "elk.layered.spacing.edgeEdgeBetweenLayers": "9",
  "elk.aspectRatio": "1.3",
  "elk.edgeLabels.inline": "true",
  "elk.layered.layering.coffmanGraham.layerBound": "4",
  "elk.layered.compaction.postCompaction.strategy": "EDGE_LENGTH",
};
const candidate = (layering: string, order: string, seed: string): Record<string, string> => ({
  ...SPACING,
  "elk.layered.layering.strategy": layering,
  "elk.layered.considerModelOrder.strategy": order,
  "elk.randomSeed": seed,
});

/** CANDIDATES are the ELK options tried. Which one gives the most compact
 * map depends on the graph; these won most often among 48 combinations on
 * the repositories of T145. */
export const CANDIDATES: readonly Record<string, string>[] = [
  candidate("LONGEST_PATH", "NONE", "1"),
  candidate("STRETCH_WIDTH", "NONE", "2"),
  candidate("STRETCH_WIDTH", "NONE", "1"),
  candidate("MIN_WIDTH", "NONE", "2"),
  candidate("STRETCH_WIDTH", "NODES_AND_EDGES", "1"),
];

/** score ranks a layout: the size its names read in on the screen, then
 * the zoom; every line chip that covers something costs. */
export function score(zoom: number, text: MapText, clashes: number): number {
  return Math.min(ENOUGH_PX, zoom * text.name) + zoom - 1.5 * clashes;
}
