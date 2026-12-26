// The rows of the operation page, without rendering: which items come from
// the handler and which from middleware, one row per response status, and
// how many a header counts.

import { createContext } from "react";

import type { ShapeAssumption } from "@/api/routeShape";
import { assumption, middlewareAssumption, type Assumption } from "@/lib/assumptions";
import type { Noun } from "@/lib/words";
import type { ItemView, SectionKey } from "@/sections/explorer/model";

export const NOUN: Record<SectionKey, Noun> = {
  path: { one: "path parameter", many: "path parameters" },
  query: { one: "query parameter", many: "query parameters" },
  header: { one: "header", many: "headers" },
  cookie: { one: "cookie", many: "cookies" },
  body: { one: "body field", many: "body fields" },
  responses: { one: "response", many: "responses" },
  security: { one: "security requirement", many: "security requirements" },
};

/** ItemContext gives the items below it the assumptions they rest on;
 * slot keeps the marker's place on the rows without one, so the sources
 * line up. */
export const ItemContext = createContext<{ of: (i: ItemView) => Assumption[]; slot: boolean }>({ of: () => [], slot: false });

/** unread says whether a type's words mean that it was not read. */
export function unread(type: string): boolean {
  return /^(type|schema|body) not (read|claimed)|^unknown\b/.test(type);
}

/** shapeAssumptions are a shape's assumptions as the page writes them. */
export function shapeAssumptions(list: readonly ShapeAssumption[]): Assumption[] {
  return list.map((a) => {
    const at = (s: { file: string; line: number; function: string }) => ({ file: s.file, line: s.line, name: s.function });
    return a.middleware.length > 0 ? middlewareAssumption(a.id, a.middleware.map(at)) : assumption({ id: a.id, rule: a.rule, text: a.text, short: a.short, places: a.places.map(at) });
  });
}

/** Row is one response status with everything sent under it. */
export interface Row {
  name: string;
  items: ItemView[];
}

/** rowsOf groups responses by status, in their order. */
export function rowsOf(items: readonly ItemView[]): Row[] {
  const rows = new Map<string, ItemView[]>();
  for (const i of items) rows.set(i.name, [...(rows.get(i.name) ?? []), i]);
  return [...rows.entries()].map(([name, list]) => ({ name, items: list }));
}

/** MiddlewareSource is one registered middleware with its items. */
export interface MiddlewareSource {
  id: string;
  name: string;
  file: string;
  line: number;
  condition: string | null;
  items: ItemView[];
}

/** split separates the handler's items from those of each middleware (the
 * first step of an item's chain, where it is registered; SM-30). */
export function split(items: readonly ItemView[]): { own: ItemView[]; middleware: MiddlewareSource[] } {
  const own: ItemView[] = [];
  const by = new Map<string, MiddlewareSource>();
  for (const i of items) {
    const from = i.provenance.kind === "read_in_middleware" ? i.provenance.chain[0] : undefined;
    if (from === undefined) {
      own.push(i);
      continue;
    }
    const id = `${from.function}@${from.file}:${String(from.line)}`;
    const s = by.get(id) ?? { id, name: from.function, file: from.file, line: from.line, condition: i.provenance.condition ?? null, items: [] };
    s.items.push(i);
    by.set(id, s);
  }
  return { own, middleware: [...by.values()] };
}

/** size counts what a reader sees: a body's fields, else the items. */
export function size(items: readonly ItemView[], section: SectionKey, fieldsOf: (i: ItemView) => readonly { name: string }[] | null): number {
  if (section !== "body") return items.length;
  const names = new Set<string>();
  let whole = 0;
  for (const i of items) {
    const fields = fieldsOf(i);
    if (fields === null || fields.length === 0) whole++;
    else for (const f of fields) names.add(f.name);
  }
  return names.size + whole;
}
