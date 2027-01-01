// A route's composed path as it is served (T025 revision). The stored
// template is normalized without a trailing "/" (docs/extract/routes.md);
// FastAPI paths record the real trailing slash as `trailing_slash: true`
// (ADR 0019), and two entries with the same template and different flags
// are distinct paths. Every view that shows a route's full path reads it
// through servedPath so the slash is never dropped.

import { assumption, SPRING_SHORT, type Assumption } from "@/lib/assumptions";

/** servedPath is a stored `paths` entry's template with its trailing slash
 * restored, or null when the entry has no template. */
export function servedPath(entry: unknown): string | null {
  if (typeof entry !== "object" || entry === null) return null;
  const o = entry as Record<string, unknown>;
  if (typeof o.template !== "string") return null;
  return o.trailing_slash === true && o.template !== "/" ? `${o.template}/` : o.template;
}

// Paths whose prefix the code does not fix (T033, ADR 0084, rows UP-29 and
// UP-33): a route below a configured or unproven prefix stores the proven
// part in `unresolved_prefix_paths`; a Next.js route whose basePath is not
// read keeps a `paths` entry with `resolution: "unresolved"` that holds the
// template without the base (row NX-R4). Neither is a full path: every view
// shows them with "…" for the unknown prefix and never sorts, places or
// tries them as one.

/** PrefixUnknownPath is one path whose prefix is unknown, as shown. */
export interface PrefixUnknownPath {
  /** The display form: above + "…" + template ("…/api/x", "/v1/…/x"). */
  path: string;
  /** The stored reason code (route_prefix_unresolved,
   * route_mount_unresolved, nextjs_base_path_unresolved). */
  reason: string;
  /** The unresolved mount the entry comes from, or null. */
  hop: string | null;
  scope: "test" | "production";
  /** The route's own words for the reason (Spring MVC), or the value in front
   * of the path (prefixSettingText), when it stores one. */
  text?: string;
  /** What the part below the prefix rests on (NX-V4). */
  assumptions?: Assumption[];
}

/** PREFIX_REASON_TEXT words each reason, as the server does. */
export const PREFIX_REASON_TEXT: Record<string, string> = {
  route_prefix_unresolved: "the code puts a path in front of this route that Graphvein can't read, for example one from configuration",
  route_mount_unresolved: "Graphvein can't follow how the router of this route is mounted",
  nextjs_base_path_unresolved: "Graphvein can't read the basePath in the Next.js configuration",
};

/** prefixReasonText is "prefix unknown: <why>" for a reason code. */
export function prefixReasonText(reason: string, own?: string): string {
  if (own !== undefined) return `prefix unknown: ${own}`;
  const t = PREFIX_REASON_TEXT[reason];
  return t === undefined ? "prefix unknown" : `prefix unknown: ${t}`;
}

/** prefixSentence says to a reader why the front of a path is not known, and
 * what stands in its place. */
export function prefixSentence(reason: string, own?: string): string {
  const why = own ?? PREFIX_REASON_TEXT[reason] ?? "Graphvein can't read what stands in front of this path";
  return `${why.charAt(0).toUpperCase()}${why.slice(1).replaceAll("`", "")}. "…" stands for it.`;
}

/** prefixSettingText names the one value the code puts in front of a path, as
 * the server's routes.PrefixSettingText does. */
export function prefixSettingText(setting: string): string {
  return `the code puts \`${setting}\` in front of this path, and Graphvein can't read its value`;
}

/** isFullPathEntry reports a stored `paths` entry that is a full composed
 * path (not a Next.js entry whose basePath is unresolved). */
export function isFullPathEntry(entry: unknown): boolean {
  return typeof entry !== "object" || entry === null || (entry as Record<string, unknown>).resolution !== "unresolved";
}

/** prefixDisplay is the display form of an unknown-prefix path. */
export function prefixDisplay(above: string, template: string, trailingSlash: boolean): string {
  const t = trailingSlash && template !== "/" ? `${template}/` : template;
  return above === "" ? `…${t}` : `${above.replace(/\/$/, "")}/…${t}`;
}

/** prefixUnknownPaths reads a route's paths whose prefix is unknown from
 * its stored attributes, in stored order, without repeats. */
export function prefixUnknownPaths(attrs: Record<string, unknown>): PrefixUnknownPath[] {
  const out: PrefixUnknownPath[] = [];
  const seen = new Set<string>();
  const own = typeof attrs.prefix_unknown_reason === "string" ? attrs.prefix_unknown_reason : undefined;
  const add = (entry: PrefixUnknownPath) => {
    const p = own === undefined ? entry : { ...entry, text: own };
    const key = `${p.path}\u0000${p.reason}\u0000${p.text ?? ""}\u0000${p.scope}`;
    if (!seen.has(key)) {
      seen.add(key);
      out.push(p);
    }
  };
  const restingOn = (e: Record<string, unknown>) => {
    const assumptions = entryAssumptions(e);
    return assumptions.length > 0 ? { assumptions } : {};
  };
  const entries = (v: unknown): Record<string, unknown>[] =>
    Array.isArray(v) ? v.filter((e): e is Record<string, unknown> => typeof e === "object" && e !== null) : [];
  for (const e of entries(attrs.unresolved_prefix_paths)) {
    if (typeof e.template !== "string") continue;
    const above = typeof e.above === "string" ? e.above : "";
    add({
      path: prefixDisplay(above, e.template, e.trailing_slash === true),
      reason: typeof e.prefix_reason === "string" ? e.prefix_reason : "",
      hop: typeof e.hop === "string" ? e.hop : null,
      scope: e.scope === "test" ? "test" : "production",
      ...(typeof e.prefix_setting === "string" && e.prefix_setting !== "" ? { text: prefixSettingText(e.prefix_setting) } : {}),
      ...restingOn(e),
    });
  }
  for (const e of entries(attrs.paths)) {
    if (typeof e.template !== "string" || isFullPathEntry(e)) continue;
    add({ path: prefixDisplay("", e.template, e.trailing_slash === true), reason: "nextjs_base_path_unresolved", hop: null, scope: e.scope === "test" ? "test" : "production", ...restingOn(e) });
  }
  return out;
}

/** ShownPath is the one path a view shows for a route: a full path, or
 * one whose prefix the code does not fix. */
export type ShownPath = { kind: "full"; path: string; test: boolean } | { kind: "prefix"; path: string; prefix: PrefixUnknownPath };

/** chosenPath picks the one path every view shows for a route, as the
 * server does (routePath and prefixPath of internal/server/apidata.go): in
 * the tests-only scope ("test") the first path of test code, in every
 * other scope the first that is not, else the first. A path only a test
 * mounts is never shown in place of a production path whose prefix the
 * code does not fix. null when no path is stored. */
export function chosenPath(attrs: Record<string, unknown>, scope = "production"): ShownPath | null {
  const inScope = (test: boolean) => test === (scope === "test");
  const full: { kind: "full"; path: string; test: boolean }[] = [];
  for (const p of Array.isArray(attrs.paths) ? (attrs.paths as unknown[]) : []) {
    const path = isFullPathEntry(p) ? servedPath(p) : null;
    if (path !== null) full.push({ kind: "full", path, test: (p as Record<string, unknown>).scope === "test" });
  }
  const prefixed = prefixUnknownPaths(attrs);
  const production = scope !== "test" && full.every((p) => p.test) && prefixed.some((p) => p.scope !== "test");
  const [first] = full;
  if (first !== undefined && !production) return full.find((p) => inScope(p.test)) ?? first;
  const prefix = prefixed.find((p) => inScope(p.scope === "test")) ?? prefixed[0];
  return prefix === undefined ? null : { kind: "prefix", path: prefix.path, prefix };
}

/** shownRoutePath is chosenPath's text ("…" for an unknown prefix). */
export function shownRoutePath(attrs: Record<string, unknown>, scope?: string): string | null {
  return chosenPath(attrs, scope)?.path ?? null;
}

// Path assumptions: a full composed path may rest on an
// assumption the extractor states on its entry: GR-V5 (a Go wrapper),
// RO-V1 (a FastAPI mount at an unknown prefix added earlier) or RO-V2 (an
// Express app or router mounted earlier whose middleware runs first). The
// texts mirror the server's routes.PathAssumptionText.

/** PATH_ASSUMPTION_TEXT words each path assumption, as the server does. */
export const PATH_ASSUMPTION_TEXT: Record<string, string> = {
  "GR-V5": "the wrapper function around this route passes requests on with their path unchanged",
  "GR-V11": "the value in front of this path is only a path, without a method or a host",
  "GR-V12": "another route of the same router, which Graphvein can't compare with this one, doesn't take this path",
  "NX-V4": "no unread Next.js setting changes pageExtensions",
  "RO-V1": "a mount at an unknown prefix may answer first: assumes the mount added before the route, whose prefix the code does not read, does not take this path",
  "RO-V2": "a mounted app's catch-all may answer first: assumes the app or router mounted earlier below this path's prefix passes the request on",
  "RO-V3": "this route is added before the mount that would otherwise take its path",
  "RO-V4": "the app runs without the mount that is made only under a condition and would take this path",
  // Spring MVC (ADR 0118).
  ...SPRING_SHORT,
  "SM-V2": "the app uses a Spring version before 6, which also accepts a trailing slash",
  "SM-V3": "the value sent matches the pattern the route asks for",
  "SM-V4": "the parent class of this controller, which isn't in the repository, adds no path prefix",
  "SM-V5": "the app registers this controller and serves it from its root",
  "SM-V6": "the call sends the parameters or headers the route asks for",
  // Declared route prefixes (ADR 0108): the server's routes.PathAssumptionText.
  user_declared_route_prefix: "declared by you in graphvein.yaml (routes.prefixes): the hop above this route adds the declared prefix; Graphvein did not read it from the code",
  user_declared_route_prefix_shadowing: "another pattern beside the declared hop may answer this path first: Graphvein could not check the routers beside the hop without its prefix",
};

/** declaredPath reports a path entry placed by a declared route prefix. */
export function declaredPath(a: PathAssumptions): boolean {
  return a.ids.includes("user_declared_route_prefix");
}

/** PathAssumptions are the assumptions one stored full path rests on, with
 * what they name (wrappers, earlier mounts). */
export interface PathAssumptions {
  ids: string[];
  names: string[];
  /** The texts that name something of this path (SM-V1, SM-V7, SM-V8, SM-V9), by id. */
  texts: Record<string, string>;
}

/** pathAssumptions reads a stored `paths` entry's assumptions, or null when
 * it rests on none. */
export function pathAssumptions(entry: unknown): PathAssumptions | null {
  if (typeof entry !== "object" || entry === null) return null;
  const o = entry as Record<string, unknown>;
  const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : []);
  const ids = strings(o.assumptions);
  if (ids.length === 0) return null;
  return { ids, names: [...strings(o.served_through), ...strings(o.may_answer_first)], texts: ownTexts(o.assumption_texts) };
}

function ownTexts(v: unknown): Record<string, string> {
  if (typeof v !== "object" || v === null) return {};
  return Object.fromEntries(Object.entries(v).filter((e): e is [string, string] => typeof e[1] === "string"));
}

/** assumptionText is the shown text of one of a path's assumptions. */
export function assumptionText(a: PathAssumptions, id: string): string {
  return a.texts[id] ?? PATH_ASSUMPTION_TEXT[id] ?? "an assumption of the route extraction";
}

/** pathAssumption is one assumption of a path as the pages write it.
 * text is the server's own, where it sends one; names are the wrappers or
 * mounts it is about, for the tooltip. */
export function pathAssumption(id: string, text: string | null = null, names: readonly string[] = []): Assumption {
  const a = assumption({ id, text: text ?? PATH_ASSUMPTION_TEXT[id] ?? `Graphvein has no text for the assumption ${id}` });
  const about = (clause: string, what: string) => clause.replace("registered before this route", `registered before ${what}`);
  return {
    ...a,
    full: `${about(a.full, "it")}${names.length > 0 && /^(GR|RO)-/.test(id) ? ` (${names.join(", ")})` : ""}`,
    only: (n) => about(a.clause, n === 1 ? "it" : "them"),
  };
}

/** entryAssumptions are the assumptions of one stored path entry; none for
 * a path a declaration places, which carries its own mark. The entry's own
 * texts (assumption_texts) come before the general ones. */
export function entryAssumptions(entry: unknown): Assumption[] {
  const a = pathAssumptions(entry);
  if (a === null || declaredPath(a)) return [];
  return a.ids.map((id) => {
    const x = pathAssumption(id, a.texts[id] ?? null, a.names);
    // Two paths can rest on one row for different files.
    return { ...x, id: `${id}|${a.texts[id] ?? ""}` };
  });
}

/** pathAssumptionTitle is the tooltip of a path's assumptions. */
export function pathAssumptionTitle(a: PathAssumptions): string {
  const texts = a.ids.map((id) => `${id}: ${assumptionText(a, id)}`);
  return a.names.length > 0 ? `${texts.join("; ")} (${a.names.join(", ")})` : texts.join("; ");
}

/** shadowedPaths reads a route's withheld paths (route attribute
 * shadowed_paths): each path with the earlier mount that takes it. */
export function shadowedPaths(attrs: Record<string, unknown>): { path: string; by: string }[] {
  if (!Array.isArray(attrs.shadowed_paths)) return [];
  const out: { path: string; by: string }[] = [];
  for (const e of attrs.shadowed_paths as unknown[]) {
    if (typeof e !== "object" || e === null) continue;
    const o = e as Record<string, unknown>;
    if (typeof o.path === "string" && typeof o.by === "string") out.push({ path: o.path, by: o.by });
  }
  return out;
}

/** PATH_NOT_KNOWN marks a route shown by its pattern as written because no
 * path of any kind is stored for it (neither a full path nor an
 * unknown-prefix path); the server's search labels carry the same marker
 * (JS-4, ADR 0089 Revision 4). */
export const PATH_NOT_KNOWN = "(path not known)";

/** The words for a route with no composed path (ADR 0089 Revision 5), one
 * set for every view, from what the server knows: "shadowed" (an earlier
 * mount takes every composed path), "path withheld" (couldn't-read row
 * CR-44: the Go linker found the registration but another pattern or route
 * may answer its path), else "path not known". "Not mounted" is never
 * said: no stored fact proves a route unreachable from every app. */
export const NO_PATH_WORDS = {
  shadowed: "shadowed",
  withheld: "path withheld",
  unknown: "path not known",
} as const;

/** NO_PATH_TITLE explains each of NO_PATH_WORDS in a tooltip. */
export const NO_PATH_TITLE = {
  shadowed: "every composed path is taken first by a mount added before the route; the route is mounted, no path is stored",
  withheld: "the route is found, but another pattern of the ServeMux, its redirect, a forwarding closure or a route of the router it is mounted on may answer its path, so no path is claimed (Couldn't read: route paths withheld)",
  unknown: "no composed path is stored: the route may not be mounted, or a mount or prefix above it is not resolved; this is not proof that it is unreachable",
} as const;

/** NoPathKind is which of NO_PATH_WORDS applies to a route. */
export type NoPathKind = keyof typeof NO_PATH_WORDS;

/** noPathKind picks the words for a route with no composed path from the
 * server's facts: shadowed first (stored on the route), then withheld
 * (the server's path_withheld flag), else not known. */
export function noPathKind(shadowed: boolean, withheld: boolean): NoPathKind {
  if (shadowed) return "shadowed";
  return withheld ? "withheld" : "unknown";
}
