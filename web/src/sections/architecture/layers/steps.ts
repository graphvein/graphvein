// The steps of a selected part: which parts reach it and which it reaches,
// link by link, numbered from the furthest upstream one. The same walk as the
// server's chain of a component (rows CH9 and CH10), over the links the map
// already holds, so a selection needs no request and works for a folder and
// for a whole project too. Pure.

import type { ChainDirection } from "@/api/architecture";
import type { MapLink } from "@/sections/architecture/layers/parts";

export interface PartStep {
  number: number;
  side: "up" | "start" | "down";
  /** The parts of the step, the most calls first. */
  ids: string[];
  /** The links into this step from the one nearer the start. */
  links: MapLink[];
}

export interface PartSteps {
  steps: PartStep[];
  /** The step numbers of every part (a part can stand on both sides). */
  numbers: Map<string, number[]>;
  /** Every link of the walk. */
  links: Set<string>;
}

export function stepsOf(id: string, links: readonly MapLink[], direction: ChainDirection, depth: number): PartSteps {
  const byEnd = { up: new Map<string, MapLink[]>(), down: new Map<string, MapLink[]>() };
  for (const l of links) {
    byEnd.up.set(l.target, [...(byEnd.up.get(l.target) ?? []), l]);
    byEnd.down.set(l.source, [...(byEnd.down.get(l.source) ?? []), l]);
  }
  const walk = (side: "up" | "down"): Omit<PartStep, "number">[] => {
    const seen = new Set([id]);
    const out: Omit<PartStep, "number">[] = [];
    let at = [id];
    for (let d = 0; d < depth && at.length > 0; d++) {
      const next = new Map<string, MapLink[]>();
      for (const from of at) {
        for (const l of byEnd[side].get(from) ?? []) {
          const to = side === "up" ? l.source : l.target;
          if (!seen.has(to)) next.set(to, [...(next.get(to) ?? []), l]);
        }
      }
      if (next.size === 0) break;
      const count = (k: string) => (next.get(k) ?? []).reduce((n, l) => n + l.count, 0);
      at = [...next.keys()].sort((a, b) => count(b) - count(a) || a.localeCompare(b));
      for (const k of at) seen.add(k);
      out.push({ side, ids: at, links: [...next.values()].flat() });
    }
    return out;
  };
  const up = direction === "down" ? [] : walk("up").reverse();
  const down = direction === "up" ? [] : walk("down");
  const steps = [...up, { side: "start" as const, ids: [id], links: [] }, ...down].map((s, i) => ({ ...s, number: i + 1 }));
  const numbers = new Map<string, number[]>();
  for (const s of steps) for (const k of s.ids) numbers.set(k, [...(numbers.get(k) ?? []), s.number]);
  return { steps, numbers, links: new Set(steps.flatMap((s) => s.links.map((l) => l.id))) };
}
