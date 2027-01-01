// The marker table (T117, variant A'): every icon a list row carries to
// say something about the row, in one place. The rows of a list draw a
// marker as a small muted icon in a fixed column (one slot per kind, in
// this table's order); the group header names each icon once, in plain
// words with its count (the legend); the Help page's icon table is drawn
// from this table too, so a list and the Help page never disagree.
//
// Each entry has:
// - plain: the plain words of the legend and of the column header's
//   tooltip ("only registered on some code paths");
// - term: the short term the store and the docs use ("conditional"),
//   shown only in tooltips, in the Help page and in the technical label
//   style (ADR 0078);
// - full: the full sentence of the tooltip and the accessible name, when a
//   row gives no text of its own;
// - tone: "inferred" markers take the warning tone when the row is
//   hovered, focused or selected (amber is used only for inferred
//   information); "absent" is a missing login check, in its own colour at
//   rest too; the others take the text colour;
// - lists: where the marker is used (the Help page's last column).
//
// Absent is a text dash ("—") and unknown a "?" icon: they never look
// alike (ABSENT_GLYPH, the "unknown" entry).

import {
  Archive,
  ArrowLeftRight,
  Asterisk,
  BadgeCheck,
  BookOpen,
  Braces,
  Check,
  CircleDashed,
  CircleOff,
  CircleQuestionMark,
  Clock,
  CodeXml,
  createLucideIcon,
  EyeOff,
  FileJson2,
  FlaskConical,
  GitBranch,
  GitMerge,
  Globe,
  Info,
  KeyRound,
  Layers,
  ListTodo,
  Lock,
  Network,
  RectangleEllipsis,
  Settings2,
  ShieldCheck,
  SquareArrowOutUpRight,
  SquareFunction,
  SquareTerminal,
  TestTube,
  TestTubes,
  TriangleAlert,
  Unlink,
  Unplug,
  UserPen,
  UserX,
  type LucideIcon,
  Scale,
} from "lucide-react";
import { formatCount } from "@/lib/count";

/** LinkQuestion is "handler not confirmed": Lucide's link-2 at two
 * thirds of its size in the upper left, with a question mark (Lucide's
 * circle-question-mark glyph, enlarged) at the lower right, so the "?"
 * stays legible at 14 px (developer review of 2026-12-13; no Lucide icon
 * has both). */
export const LinkQuestion: LucideIcon = createLucideIcon("link-question", [
  ["path", { d: "M5.85 10.05H4.55A3.25 3.25 0 0 1 4.55 3.55h1.3", key: "l" }],
  ["path", { d: "M9.75 3.55h1.3a3.25 3.25 0 1 1 0 6.5h-1.3", key: "r" }],
  ["path", { d: "M5.2 6.8h5.2", key: "m" }],
  ["path", { d: "M14.2 13.25a3.3 2.75 0 0 1 6.6 0c0 2.2-2.2 2.2-3.3 3.85", key: "q" }],
  ["path", { d: "M17.5 21.5h.01", key: "d" }],
]);

/** AgentBubble marks text a model wrote: a speech bubble with two dots
 * (Lucide's message-square with two larger dots). */
export const AgentBubble: LucideIcon = createLucideIcon("agent-bubble", [
  ["path", { d: "M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z", key: "b" }],
  ["path", { d: "M9 10h.01M15 10h.01", strokeWidth: "2.8", key: "d" }],
]);

/** NoLoginCheck is "no login check seen": a filled disc with a bar in the
 * colour of the card, the only filled marker, so that it is found at a
 * glance. */
export const NoLoginCheck: LucideIcon = createLucideIcon("no-login-check", [
  ["circle", { cx: "12", cy: "12", r: "9.5", fill: "currentColor", key: "d" }],
  ["path", { d: "M7.5 12h9", stroke: "hsl(var(--card))", strokeWidth: "3.4", key: "b" }],
]);

/** LoginCheckUnknown is "login check not known": a question mark alone, as
 * tall as the slot allows, without the circle that NoLoginCheck has. */
export const LoginCheckUnknown: LucideIcon = createLucideIcon("login-check-unknown", [
  ["path", { d: "M7 8.2a5 5 0 0 1 9.8 1.4c0 3.4-4.8 4.4-4.8 6.9", key: "q" }],
  ["path", { d: "M12 21h.01", key: "d", strokeWidth: "3" }],
]);

/** inferred markers take the warning tone and absent ones the colour of a
 * missing login check; an absent marker keeps it at rest too. */
export type MarkerTone = "inferred" | "neutral" | "absent";

export interface MarkerDef {
  Icon: LucideIcon;
  /** The Lucide icon's name (the Help page). */
  lucide: string;
  plain: string;
  term: string;
  full: string;
  tone: MarkerTone;
  lists: string;
  /** colour is the text colour class of an icon that has one of its own. */
  colour?: string;
}

/** MARKERS is the table, in column order: a list's marker columns follow
 * it, so every list draws its columns in the same order. */
export const MARKERS = {
  conditional: {
    Icon: GitBranch,
    lucide: "git-branch",
    plain: "only registered on some code paths",
    term: "conditional",
    full: "Conditional: registered only on some code paths; a branch decides whether it exists.",
    tone: "neutral",
    lists: "CLI, MCP, API route list",
  },
  hidden: {
    Icon: EyeOff,
    lucide: "eye-off",
    plain: "hidden from --help",
    term: "hidden",
    full: "Hidden: registered but left out of the program's help.",
    tone: "neutral",
    lists: "CLI",
  },
  deprecated: {
    Icon: Archive,
    lucide: "archive",
    plain: "marked deprecated",
    term: "deprecated",
    full: "Deprecated: the code marks it deprecated.",
    tone: "neutral",
    lists: "CLI",
  },
  not_runnable: {
    Icon: TriangleAlert,
    lucide: "triangle-alert",
    plain: "registered but cannot run",
    term: "not runnable",
    full: "Not runnable: registered, but it has nothing to run.",
    tone: "neutral",
    lists: "CLI",
  },
  shadowed: {
    Icon: TriangleAlert,
    lucide: "triangle-alert",
    plain: "another registration takes its name",
    term: "shadowed",
    full: "Shadowed: another registration of the same name takes it first.",
    tone: "neutral",
    lists: "CLI, MCP",
  },
  runtime_changed: {
    Icon: TriangleAlert,
    lucide: "triangle-alert",
    plain: "changed at run time",
    term: "changed at run time",
    full: "Changed at run time: the code changes it after registration.",
    tone: "neutral",
    lists: "CLI",
  },
  not_served: {
    Icon: TriangleAlert,
    lucide: "triangle-alert",
    plain: "registered but not served",
    term: "not served",
    full: "Not served: registered, but no server the code starts serves it.",
    tone: "neutral",
    lists: "MCP",
  },
  version_unknown: {
    Icon: CircleQuestionMark,
    lucide: "circle-question-mark",
    plain: "library version not known",
    term: "version not known",
    full: "Version not known: the library release was not read, so what it registers by default is not known.",
    tone: "neutral",
    lists: "CLI, MCP",
  },
  served_names_unknown: {
    Icon: CircleQuestionMark,
    lucide: "circle-question-mark",
    plain: "served names not known",
    term: "served names not known",
    full: "Served names not known: the names the server answers to were not read.",
    tone: "neutral",
    lists: "MCP",
  },
  task: {
    Icon: ListTodo,
    lucide: "list-todo",
    plain: "registered as a task",
    term: "task",
    full: "Task: registered as a task of the framework, not as a plain command.",
    tone: "neutral",
    lists: "CLI",
  },
  read_only: {
    Icon: Lock,
    lucide: "lock",
    plain: "the server says it changes nothing",
    term: "read-only hint",
    full: "Read-only hint: the server declares that the tool does not change its environment (an annotation, not proven behaviour).",
    tone: "neutral",
    lists: "MCP",
  },
  destructive: {
    Icon: TriangleAlert,
    lucide: "triangle-alert",
    plain: "the server says it may delete or overwrite",
    term: "destructive hint",
    full: "Destructive hint: the server declares that the tool may delete or overwrite (an annotation, not proven behaviour).",
    tone: "neutral",
    lists: "MCP",
  },
  not_destructive: {
    Icon: ShieldCheck,
    lucide: "shield-check",
    plain: "the server says it only adds",
    term: "not destructive hint",
    full: "Not destructive hint: the server declares that the tool only adds (an annotation, not proven behaviour).",
    tone: "neutral",
    lists: "MCP",
  },
  mount_shadowed: {
    Icon: Layers,
    lucide: "layers",
    plain: "a mount added before it takes its paths first",
    term: "shadowed",
    full: "Shadowed: a mount added before the route takes every composed path first; the route is mounted, no path is stored.",
    tone: "neutral",
    lists: "API route list",
  },
  path_withheld: {
    Icon: EyeOff,
    lucide: "eye-off",
    plain: "path withheld",
    term: "path withheld",
    full: "Path withheld: Graphvein found the route, but requests to its path may be answered elsewhere.",
    tone: "neutral",
    lists: "API route list, Couldn't read",
  },
  path_assumed: {
    Icon: FlaskConical,
    lucide: "flask-conical",
    plain: "path rests on an assumption",
    term: "path assumption",
    full: "Path assumption: a composed path rests on an assumption (a mount at an unknown prefix or a mounted app's catch-all may answer first, or a wrapper); the endpoint names it.",
    tone: "inferred",
    lists: "API route list",
  },
  cfg_gated: {
    Icon: Settings2,
    lucide: "settings-2",
    plain: "registered only in some build configurations",
    term: "cfg-gated",
    full: "cfg-gated: registered only in some build configurations.",
    tone: "neutral",
    lists: "API route list",
  },
  test_scope: {
    Icon: TestTube,
    lucide: "test-tube",
    plain: "in test code",
    term: "test scope",
    full: "In test code: the route is registered or the call is made in test code.",
    tone: "neutral",
    lists: "API route list, Callers",
  },
  test_mount: {
    Icon: TestTubes,
    lucide: "test-tubes",
    plain: "also mounted in tests",
    term: "test paths",
    full: "Also mounted in tests: the route belongs to the program, and tests mount it at a path of their own too.",
    tone: "neutral",
    lists: "API route list",
  },
  docs_only: {
    Icon: BookOpen,
    lucide: "book-open",
    plain: "only called from documentation examples",
    term: "documentation callers only",
    full: "Only called from documentation examples: every stored caller is a code example in the documentation, none is production code.",
    tone: "neutral",
    lists: "API route list",
  },
  unreachable: {
    Icon: Unplug,
    lucide: "unplug",
    plain: "registration never reached",
    term: "unreachable",
    full: "Unreachable registration: the code that registers it never runs.",
    tone: "neutral",
    lists: "API route list",
  },
  refined: {
    Icon: CircleDashed,
    lucide: "circle-dashed",
    plain: "more known if an assumption holds",
    term: "inferred details",
    full: "Inferred details: more is known about this record if an assumption holds; the fact shown here is unchanged.",
    tone: "inferred",
    lists: "CLI, MCP",
  },
  inferred_link: {
    Icon: CircleDashed,
    lucide: "circle-dashed",
    plain: "inferred link",
    term: "inferred",
    full: "Inferred: the link holds only if its assumption holds.",
    tone: "inferred",
    lists: "Callers in other repositories",
  },
  assumption: {
    Icon: FlaskConical,
    lucide: "flask-conical",
    plain: "holds only if its assumptions hold",
    term: "assumption",
    full: "Holds only if the assumptions named hold.",
    tone: "inferred",
    lists: "CLI and MCP Inferred, Shares code with, Callers in other repositories, Security",
  },
  wrapper: {
    Icon: SquareFunction,
    lucide: "square-function",
    plain: "through a wrapper function",
    term: "via wrapper",
    full: "Through a wrapper function: the request is written in a function this caller calls.",
    tone: "neutral",
    lists: "Callers",
  },
  shares: {
    Icon: GitMerge,
    lucide: "git-merge",
    plain: "shares code, every step a stored fact",
    term: "shares",
    full: "Shares code: every step to the first shared function is a stored fact.",
    tone: "neutral",
    lists: "Shares code with",
  },
  may_share: {
    Icon: GitMerge,
    lucide: "git-merge",
    plain: "may share code, through an inferred step or record",
    term: "may share",
    full: "May share code: the pair rests on an inferred step or record.",
    tone: "inferred",
    lists: "Shares code with",
  },
  shared_detail: {
    Icon: Info,
    lucide: "info",
    plain: "same first shared function and steps",
    term: "shared detail",
    full: "The first shared function and the steps, the same for every entry of the list.",
    tone: "neutral",
    lists: "Shares code with",
  },
  request_shape: {
    Icon: ArrowLeftRight,
    lucide: "arrow-left-right",
    plain: "request and response",
    term: "shape",
    full: "Request and response: what the route reads of a request and what it answers.",
    tone: "neutral",
    lists: "The page of a route",
  },
  documented: {
    Icon: FileJson2,
    lucide: "file-json-2",
    plain: "described in an OpenAPI file",
    term: "documented",
    full: "Documented: an OpenAPI file of the repository describes this route.",
    tone: "neutral",
    lists: "The page of a route",
  },
  query_checked: {
    Icon: BadgeCheck,
    lucide: "badge-check",
    plain: "this form of query was compared with the library or PostgreSQL",
    term: "verified",
    full: "Checked: Graphvein compared this kind of query with what the library or PostgreSQL makes of it. The query itself wasn't run.",
    tone: "neutral",
    lists: "Changes, Impact tab",
  },
  query_read: {
    Icon: CodeXml,
    lucide: "code-xml",
    plain: "read from the code, not fully compared",
    term: "mapped",
    full: "Read from the code. Graphvein hasn't compared every query of this kind with what the library or PostgreSQL makes of it.",
    tone: "neutral",
    lists: "Changes, Impact tab",
  },
  wildcard: {
    Icon: Asterisk,
    lucide: "asterisk",
    plain: "wildcard path part OpenAPI cannot express",
    term: "wildcard",
    full: "Wildcard: the path ends in a part that matches any rest of the path; OpenAPI 3.1 has no way to write it.",
    tone: "neutral",
    lists: "Explorer",
  },
  external: {
    Icon: SquareArrowOutUpRight,
    lucide: "square-arrow-out-up-right",
    plain: "outside the repository or migration set",
    term: "external",
    full: "External: the target is outside the repository or the migration set.",
    tone: "neutral",
    lists: "Schema references",
  },
  complete: {
    Icon: Check,
    lucide: "check",
    plain: "complete",
    term: "complete",
    full: "Complete: every column and key of the table is read.",
    tone: "neutral",
    lists: "Schema table list",
  },
  declared: {
    Icon: UserPen,
    lucide: "user-pen",
    plain: "declared by you",
    term: "declared",
    full: "Declared by you: graphvein.yaml or .graphveinignore states it; Graphvein did not read it from the code. Change or remove it on the Couldn't read page.",
    tone: "inferred",
    lists: "Couldn't read",
  },
  declared_unused: {
    Icon: UserX,
    lucide: "user-x",
    plain: "declared by you, not used",
    term: "declaration not used",
    full: "Declared by you, not used: the declaration applies to nothing in the latest index (the reason is shown with it).",
    tone: "neutral",
    lists: "Couldn't read",
  },
  agent_text: {
    Icon: AgentBubble,
    lucide: "message-square with two dots (composed)",
    plain: "written by your agent",
    term: "agent",
    full: "Written by your agent: a model wrote this text from facts and documents that Graphvein gave it. Graphvein checked that the code it names exists.",
    tone: "neutral",
    lists: "Overview, Written by your agent",
    colour: "text-agent",
  },
  agent_text_changed: {
    Icon: Clock,
    lucide: "clock",
    plain: "refers to code that has changed since",
    term: "changed since",
    full: "Changed since: code this statement refers to has changed since your agent wrote it.",
    tone: "neutral",
    lists: "Overview, Written by your agent",
  },
  names_code: {
    Icon: Braces,
    lucide: "braces",
    plain: "names code",
    term: "names code",
    full: "Names code: the number of files, routes and services the decision record names.",
    tone: "neutral",
    lists: "Decisions",
  },
  named_in_decision: {
    Icon: Scale,
    lucide: "scale",
    plain: "named in decisions",
    term: "named in decisions",
    full: "Named in decisions: decision records of this repository name this file, route or service.",
    tone: "neutral",
    lists: "The page of a route",
  },
  handler_unproven: {
    Icon: LinkQuestion,
    lucide: "link-2 with a question mark (composed from link-2 and circle-question-mark)",
    plain: "handler function not confirmed",
    term: "handler not proven",
    full: "Handler not proven: a handler is registered, but Graphvein could not confirm which function it is.",
    tone: "neutral",
    lists: "CLI, MCP",
  },
  handler_inline: {
    Icon: Braces,
    lucide: "braces",
    plain: "handler written in place",
    term: "inline handler",
    full: "Inline handler: written in place, with no named function to point at.",
    tone: "neutral",
    lists: "CLI, MCP",
  },
  handler_none: {
    Icon: CircleOff,
    lucide: "circle-off",
    plain: "nothing runs for it",
    term: "no handler",
    full: "No handler: the framework runs nothing for it (a group of commands, for example).",
    tone: "neutral",
    lists: "CLI, MCP",
  },
  handler_executable: {
    Icon: SquareTerminal,
    lucide: "square-terminal",
    plain: "a separate program runs it",
    term: "separate program",
    full: "Separate program: another executable runs it.",
    tone: "neutral",
    lists: "CLI",
  },
  login_assumed: {
    Icon: FlaskConical,
    lucide: "flask-conical",
    plain: "login check rests on an assumption",
    term: "login check assumption",
    full: "Login check assumption: the check refuses requests without a login only if something holds that the code doesn't show; the line above the list says what.",
    tone: "inferred",
    lists: "API route list, Security",
  },
  login_none: {
    Icon: NoLoginCheck,
    lucide: "a filled disc with a bar (composed)",
    plain: "no login check seen",
    term: "none seen",
    full: "No login check seen: Graphvein read everything that runs for the route and found no code that refuses a request without a login.",
    tone: "absent",
    lists: "API route list, Security",
  },
  login_unknown: {
    Icon: LoginCheckUnknown,
    lucide: "a question mark (composed from circle-question-mark)",
    plain: "login check not known",
    term: "not known",
    full: "Login check not known: Graphvein couldn't read or decide something that runs for the route; the route's page says what.",
    tone: "neutral",
    lists: "API route list, Security",
  },
  login_seen: {
    Icon: KeyRound,
    lucide: "key-round",
    plain: "login check seen",
    term: "seen",
    full: "Login check seen: code that runs before the route does its work refuses a request without a login.",
    tone: "neutral",
    lists: "API route list, Security",
  },
  password_place: {
    Icon: RectangleEllipsis,
    lucide: "rectangle-ellipsis",
    plain: "password or token written in a file",
    term: "password place",
    full: "Password or token written in a file: Graphvein shows its name and place, never its value.",
    tone: "neutral",
    lists: "Security",
  },
  published_port: {
    Icon: Network,
    lucide: "network",
    plain: "published port",
    term: "published port",
    full: "Published port: a Compose file opens a port of a container on the machine.",
    tone: "neutral",
    lists: "Security",
  },
  outside_system: {
    Icon: Globe,
    lucide: "globe",
    plain: "outside system",
    term: "outside system",
    full: "Outside system: a public address that the code calls, with or without encryption.",
    tone: "neutral",
    lists: "Security",
  },
  uncalled_route: {
    Icon: Unlink,
    lucide: "unlink",
    plain: "route without a caller",
    term: "no linked caller",
    full: "Route without a caller: Graphvein found no call to it in the code it reads. Other programs may call it.",
    tone: "neutral",
    lists: "Security",
  },
  login_declared: {
    Icon: UserPen,
    lucide: "user-pen",
    plain: "login check declared by you",
    term: "declared",
    full: "Login check declared by you: graphvein.yaml names the function that checks the login. Graphvein doesn't test it.",
    tone: "inferred",
    lists: "API route list, Security",
  },
  unknown: {
    Icon: CircleQuestionMark,
    lucide: "circle-question-mark",
    plain: "not known",
    term: "unknown",
    full: "Unknown: not proven either way.",
    tone: "neutral",
    lists: "CLI, MCP (handler not known), Schema columns",
  },
} as const satisfies Record<string, MarkerDef>;

export type MarkerKind = keyof typeof MARKERS;

/** MARKER_ORDER is the column order. */
export const MARKER_ORDER = Object.keys(MARKERS) as MarkerKind[];

/** markerDef reads one entry. */
export function markerDef(kind: MarkerKind): MarkerDef {
  return MARKERS[kind];
}

/** ABSENT_GLYPH is a value the source states as none (Schema Default):
 * a text dash, never the unknown icon. */
export const ABSENT_GLYPH = "—";

/** NOT_STATED is the tooltip of an empty slot: the row does not state the
 * column's marker. It is no "not" fact (T117 open question 1). */
export const NOT_STATED = "not stated for this row";

/** MarkerHit is one marker on one row; text replaces the entry's full
 * text in the tooltip and the accessible name (a row's own words). */
export interface MarkerHit {
  kind: MarkerKind;
  text?: string;
  /** A last, muted line of the tooltip, such as a query's form and rule. */
  note?: string;
}

/** hitText is a hit's tooltip and accessible name. */
export function hitText(h: MarkerHit): string {
  return h.text ?? MARKERS[h.kind].full;
}

/** markerColumns lists the kinds any row carries, in table order: the
 * list's columns. */
export function markerColumns(rows: readonly (readonly MarkerHit[])[]): MarkerKind[] {
  const seen = new Set<MarkerKind>();
  for (const r of rows) for (const h of r) seen.add(h.kind);
  return MARKER_ORDER.filter((k) => seen.has(k));
}

/** markerCounts counts the rows carrying each kind (a row counts once). */
export function markerCounts(rows: readonly (readonly MarkerHit[])[]): Map<MarkerKind, number> {
  const out = new Map<MarkerKind, number>();
  for (const r of rows) for (const k of new Set(r.map((h) => h.kind))) out.set(k, (out.get(k) ?? 0) + 1);
  return out;
}

/** countWords is a legend count: "all" when every row of the group
 * carries the marker (all), the number when every counted row does, else
 * "n of N". */
export function countWords(n: number, of: number, all = false): string {
  if (all) return "all";
  if (n === of) return String(n);
  return `${formatCount(n)} of ${formatCount(of)}`;
}

/** legendText is one legend entry: the plain words (or, in the technical
 * style, the term) and the count after a middle dot ("hidden from --help ·
 * 7 of 109"). */
export function legendText(kind: MarkerKind, count: string, technical = false): string {
  const d = MARKERS[kind];
  return `${technical ? d.term : d.plain} · ${count}`;
}

/** legendTitle is a legend entry's tooltip: the full text, which names
 * the term. */
export function legendTitle(kind: MarkerKind): string {
  return MARKERS[kind].full;
}
