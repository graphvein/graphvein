// How every page writes an assumption (developer decision 2026-12-23): a
// list says once, in one line above it, on how many assumptions its items
// rest; each item keeps the assumption marker with the whole sentence. The
// server sends the texts; the few that are not written as a clause after
// "assumes that" are brought into that form here, by their id.

import { DECLARED_ADDRESS, declaredIn } from "@/components/DeclaredLink";
import { counted, namesText, plainText, type Noun } from "@/lib/words";
import { explorerNamedHash } from "@/sections/explorer/params";
import { formatCount } from "@/lib/count";

/** Place is a position an assumption rests on; name is what is there (a
 * middleware), empty when only the position counts. */
export interface Place {
  file: string;
  line: number;
  name: string;
}

/** Assumption is one assumption as the pages show it. */
export interface Assumption {
  id: string;
  /** The short clause, read after "assume that", without a full stop. */
  clause: string;
  /** The whole text for the tooltip, of the same form. */
  full: string;
  /** False for a text that is a sentence of its own, such as what a
   * declaration of the reader says: never put after "assumes that". */
  isClause: boolean;
  /** The part of clause that opens the places ("16 places"). */
  lead: string | null;
  places: Place[];
  /** The clause as it reads when it is the list's only one, for n items
   * ("... don't change them"); clause when absent. */
  only?: (n: number) => string;
  /** The clause starts with a name of the code that isn't quoted. */
  named?: boolean;
  /** Declared by the reader in graphvein.yaml. */
  declared: boolean;
  /** Where a declaration is changed or removed. */
  change?: string;
}

/** changeHash is where a declaration is changed or removed: the service's
 * panel for its address, the Explorer for the code of a service, else the
 * cause of the Couldn't read page its question stands in (rows HR-36 and
 * HR-54). */
export function changeHash(rule: string, text: string): string {
  if (rule === "user_declared_service_folder") return "#/explorer";
  const address = rule === DECLARED_ADDRESS ? declaredIn(text) : null;
  if (address !== null) return explorerNamedHash(address);
  return rule.startsWith("user_declared_route_prefix") ? "#/unread?cause=route_paths" : rule.startsWith("user_declared_") ? "#/unread?cause=client_calls" : "#/unread";
}

/** SHORT is the longest sentence that stands in place of the closed line. */
export const SHORT = 90;

/** The path assumptions (routes.PathAssumptionText) as clauses about
 * "this route"; RO-V2 as approved on 2026-12-23. */
const PATH_CLAUSE: Record<string, string> = {
  "GR-V5": "the wrapper function around this route passes requests on with their path unchanged",
  "RO-V1": "the router mounted before this route, whose prefix Graphvein couldn't read, doesn't take this path",
  "RO-V2": "the routers registered before this route let the request through",
};

/** SPRING_SHORT are the short forms of the Spring MVC assumptions whose
 * whole text names a file, a profile or an import (ADR 0118; the server's
 * general texts in routes.PathAssumptionText). */
export const SPRING_SHORT = {
  "SM-V1": "no profile or environment variable changes the path prefix set in the application's configuration file",
  "SM-V7": "the app doesn't run with a profile that would put another prefix in front of every path",
  "SM-V8": "the configuration server the app uses doesn't add a path prefix",
  "SM-V9": "the settings the app loads from outside the repository don't add a path prefix",
};

/** CALL_SHORT are the short forms of the assumptions about a call's address,
 * for a text longer than SHORT (docs/extract/clients.md, rows PB-1, PB-2 and
 * AB-1). */
const CALL_SHORT: Record<string, string> = {
  "PB-V1": "neither the build nor the server changes the base address set in the page",
  "PB-V2": "the page that makes this call is served where this address needs it",
  "AB-V2": "the base address in front of this call is this application itself",
  "AB-V1": "the base address in front of this call adds no other path",
};

/** Ids whose text is a sentence of its own. */
const SENTENCE = /^(user_declared_|versioned_docs$|project_link$|EA-|TA-|SB-)/;

function clauseOf(rule: string, text: string): string {
  const known = PATH_CLAUSE[rule];
  if (known !== undefined) return known;
  const t = text.replace(/\.$/, "");
  if (rule === "origin") return t.replace(" assumed to be ", " is ");
  return SENTENCE.test(rule) ? t : t.replace(/^(The|A|An|This|No|Neither) /, (w) => w.toLowerCase());
}

/** PROJECT_DEFAULT is the stored text of a link between repositories made
 * without a declaration (projectlink.DefaultAssumption). */
const PROJECT_DEFAULT = "matched across project repositories; base URL not proven";

/** OPEN_BASE is AB-V1 as a link between repositories stores it: the base
 * address left out in front of the call's address. */
const OPEN_BASE = /^[^;]+ (?:holds no path|is empty or ends in \S+)$/;

/** projectAssumption is the assumption of a link between repositories: the
 * default as a clause, else the declaration it follows. Its id is its
 * text, which is all a link stores of it. */
export function projectAssumption(text: string): Assumption {
  const base = text.startsWith(`${PROJECT_DEFAULT}; `) ? text.slice(PROJECT_DEFAULT.length + 2) : "";
  if (text !== PROJECT_DEFAULT && !OPEN_BASE.test(base)) return assumption({ id: text, rule: "project_link", text });
  const clause = "the base URL leads to the matched repository";
  const full = `${clause}, which the code doesn't show${base === "" ? "" : `, and ${base}`}`;
  return { ...assumption({ id: text, text: full }), clause: base === "" ? clause : `the base URL leads to that repository and adds no ${base.endsWith("holds no path") ? "" : "other "}path` };
}

/** parsePlace reads "file:line". */
export function parsePlace(at: string): Place {
  const i = at.lastIndexOf(":");
  const line = Number(at.slice(i + 1));
  return i > 0 && Number.isInteger(line) ? { file: at.slice(0, i), line, name: "" } : { file: at, line: 0, name: "" };
}

/** assumption is one assumption of the server. rule is its claim row (the
 * id when the answer sends no other), short the server's short clause. */
export function assumption(a: { id: string; rule?: string; text: string; short?: string | null; places?: readonly Place[] }): Assumption {
  const rule = a.rule ?? a.id;
  const full = clauseOf(rule, a.text);
  const short = a.short !== undefined && a.short !== null && a.short !== "" ? a.short : (SPRING_SHORT as Record<string, string>)[rule] ?? (full.length > SHORT ? CALL_SHORT[rule] : undefined);
  const clause = short !== undefined ? clauseOf(rule, short) : full;
  const places = [...(a.places ?? [])];
  const lead = counted(places.length, PLACE);
  return { id: a.id, clause, full, isClause: !SENTENCE.test(rule), lead: places.length > 1 && clause.startsWith(`${lead} `) ? lead : null, places, ...(rule.startsWith("user_declared_") ? { declared: true, change: changeHash(rule, a.text) } : { declared: false }) };
}

export const PLACE: Noun = { one: "place", many: "places" };

/** middlewareNames is who an assumption is about: up to three names, else
 * how many. */
export function middlewareNames(names: readonly string[]): string {
  return names.length > 3 ? `${String(names.length)} middleware functions` : namesText(names);
}

/** middlewareAssumption is SH-V1: middleware doesn't change what a route
 * sends. Its places are where each is registered. */
export function middlewareAssumption(id: string, middleware: readonly Place[]): Assumption {
  const names = [...new Set(middleware.map((m) => m.name))];
  const who = middlewareNames(names);
  const verb = names.length === 1 ? "doesn't" : "don't";
  return {
    id,
    clause: `${who} ${verb} change what this route sends`,
    full: `${namesText(names)} ${verb} change what this route sends`,
    isClause: true,
    named: true,
    lead: who,
    places: [...middleware],
    only: (n) => `${who} ${verb} change ${n === 1 ? "it" : "them"}`,
    declared: false,
  };
}

/** sentence starts a clause that stands alone with a capital letter; one
 * that starts with a name of the code (`quoted`, "user:8080", "fetchData")
 * keeps it. */
export function sentence(clause: string): string {
  return clause.replace(/^[a-z]+(?=[ ,])/, (w) => w.charAt(0).toUpperCase() + w.slice(1));
}

/** assumptionTitle is the marker's text for one item: every assumption it
 * rests on, whole. */
export function assumptionTitle(list: readonly Assumption[]): string {
  const clauses = list.filter((a) => a.isClause).map((a) => a.full);
  const own = list.filter((a) => !a.isClause).map((a) => `${sentence(a.full)}.`);
  return plainText([...(clauses.length > 0 ? [`Assumes that ${clauses.join(",\nand that ")}.`] : []), ...own].join("\n"));
}

/** who is the subject of the line: "All 3 callers", "1 of 2 callers",
 * "This path"; verb agrees with it. */
export function who(n: number, total: number, noun: Noun): { text: string; one: boolean } {
  if (total === 1) return { text: `This ${noun.one}`, one: true };
  if (n === total) return { text: total === 2 ? `Both ${noun.many}` : `All ${String(total)} ${noun.many}`, one: false };
  return { text: `${formatCount(n)} of ${formatCount(total)} ${noun.many}`, one: n === 1 };
}

/** SharedLine is what a list says once above its items. */
export interface SharedLine {
  /** "All 3 callers rest on 3 assumptions". */
  text: string;
  /** The whole sentence, split around the part that opens the places, when
   * it stands in place of the closed line. */
  only: { before: string; lead: string | null; after: string; places: Place[] } | null;
  /** The assumptions with the number of items resting on each. */
  list: { assumption: Assumption; n: number }[];
  /** How many items rest on any. */
  resting: number;
}

/** SharedWords are a list's own words for the line, for n items that rest on
 * something: before stands in front of the only clause, several in front of
 * "3 assumptions". */
export interface SharedWords {
  before: (n: number) => string;
  several: (n: number) => string;
  /** The longest sentence that stands in place of the closed line. */
  longest: number;
}

/** sharedLine reads a list's items, each with the ids it rests on. */
export function sharedLine(items: readonly (readonly string[])[], all: readonly Assumption[], noun: Noun, words?: SharedWords): SharedLine | null {
  const list = all.map((a) => ({ assumption: a, n: items.filter((ids) => ids.includes(a.id)).length })).filter((x) => x.n > 0);
  const resting = items.filter((ids) => list.some((x) => ids.includes(x.assumption.id))).length;
  // Two that read the same in short, such as one row for two files, are
  // told apart by their whole texts.
  for (const x of list) {
    if (list.some((y) => y !== x && y.assumption.clause === x.assumption.clause && y.assumption.full !== x.assumption.full)) x.assumption = { ...x.assumption, clause: x.assumption.full, lead: null };
  }
  const [first] = list;
  if (first === undefined) return null;
  const subject = who(resting, items.length, noun);
  const text = `${words !== undefined ? words.several(resting) : `${subject.text} ${subject.one ? "rests" : "rest"} on`} ${counted(list.length, { one: "assumption", many: "assumptions" })}`;
  let only: SharedLine["only"] = null;
  const a = first.assumption;
  if (list.length === 1 && a.isClause && !a.declared) {
    const clause = a.only?.(items.length === 1 ? 1 : resting) ?? a.clause;
    const before = words !== undefined ? words.before(resting) : `${subject.text} ${subject.one ? "assumes" : "assume"} that `;
    if (before.length + clause.length + 1 <= (words?.longest ?? SHORT)) {
      const lead = a.lead !== null && clause.startsWith(a.lead) ? a.lead : null;
      only = { before, lead, after: `${lead !== null ? clause.slice(lead.length) : clause}.`, places: a.places };
    }
  }
  return { text, only, list, resting };
}
