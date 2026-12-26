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
//   information); the others take the text colour;
// - lists: where the marker is used (the Help page's last column).
//
// Absent is a text dash ("—") and unknown a "?" icon: they never look
// alike (ABSENT_GLYPH, the "unknown" entry).

import {
  Archive,
  Asterisk,
  BadgeCheck,
  Binary,
  BookOpen,
  Braces,
  Check,
  CircleDashed,
  CircleOff,
  CircleQuestionMark,
  CodeXml,
  createLucideIcon,
  EyeOff,
  FlaskConical,
  FolderMinus,
  GitBranch,
  GitMerge,
  Globe,
  Info,
  Layers,
  ListTodo,
  Lock,
  Route,
  Server,
  Settings2,
  ShieldCheck,
  ShieldQuestionMark,
  SquareArrowOutUpRight,
  SquareFunction,
  SquareTerminal,
  TestTube,
  TriangleAlert,
  Unplug,
  UserPen,
  UserX,
  Variable,
  type LucideIcon,
} from "lucide-react";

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

export type MarkerTone = "inferred" | "neutral";

export interface MarkerDef {
  Icon: LucideIcon;
  /** The Lucide icon's name (the Help page). */
  lucide: string;
  plain: string;
  term: string;
  full: string;
  tone: MarkerTone;
  lists: string;
  /** chip is a Help question kind's colour (developer decision
   * 2026-12-14): the classes of its chip, light and dark, text contrast at
   * least 4.5:1 on the chip; amber stays reserved for inferred. word is
   * the kind's word on the chip. Only the Help kinds carry them. */
  chip?: string;
  word?: string;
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
    full: "Path withheld: the route's path is not stored because a rule refuses to compose it.",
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
    full: "Test scope: the registration or some composed paths are in test code.",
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
    lists: "CLI and MCP Inferred, Shares code with, Callers in other repositories",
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
  built_at_runtime: {
    Icon: Variable,
    lucide: "variable",
    plain: "built at run time",
    term: "dynamic",
    full: "Built at run time: the code builds it from values Graphvein does not read.",
    tone: "neutral",
    lists: "Couldn't read",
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
  security_not_read: {
    Icon: ShieldQuestionMark,
    lucide: "shield-question-mark",
    plain: "security not read",
    term: "security",
    full: "Security section not read: what the route requires to be called is not known.",
    tone: "neutral",
    lists: "Couldn't read",
  },
  binary: {
    Icon: Binary,
    lucide: "binary",
    plain: "binary file, no record stored",
    term: "file_binary",
    full: "Binary file: not read, and no record of it is stored.",
    tone: "neutral",
    lists: "Couldn't read",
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
    full: "Declared by you: graphvein.yaml or .graphveinignore states it (Help Graphvein read more); Graphvein did not read it from the code. Change or remove it in the panel.",
    tone: "inferred",
    lists: "Help Graphvein read more",
  },
  declared_unused: {
    Icon: UserX,
    lucide: "user-x",
    plain: "declared by you, not used",
    term: "declaration not used",
    full: "Declared by you, not used: the declaration applies to nothing in the latest index (the reason is shown with it).",
    tone: "neutral",
    lists: "Help Graphvein read more",
  },
  help_route_prefix: {
    Icon: Route,
    lucide: "route",
    plain: "route prefix",
    term: "route_prefix",
    full: "Route prefix: the code adds a path in front of these routes that Graphvein cannot read; the answer places them.",
    tone: "neutral",
    lists: "Help Graphvein read more",
    chip: "border-violet-200 bg-violet-50 text-violet-800 dark:border-violet-800 dark:bg-violet-950 dark:text-violet-200",
    word: "Route prefix",
  },
  help_client_wrapper: {
    Icon: SquareFunction,
    lucide: "square-function",
    plain: "client wrapper",
    term: "client_wrapper",
    full: "Client wrapper: a function that may send the request for the URL it is given; the answer adds its calls.",
    tone: "neutral",
    lists: "Help Graphvein read more",
    chip: "border-teal-200 bg-teal-50 text-teal-800 dark:border-teal-800 dark:bg-teal-950 dark:text-teal-200",
    word: "Client wrapper",
  },
  help_env_base: {
    Icon: Server,
    lucide: "server",
    plain: "environment base",
    term: "env_base",
    full: "Environment base: the value the calls build their URL on, set where the program runs; the answer makes their links exact or gives Try it a server.",
    tone: "neutral",
    lists: "Help Graphvein read more",
    chip: "border-sky-200 bg-sky-50 text-sky-800 dark:border-sky-800 dark:bg-sky-950 dark:text-sky-200",
    word: "Environment base",
  },
  help_unplaced_outbound: {
    Icon: Globe,
    lucide: "globe",
    plain: "outside service",
    term: "unplaced_outbound",
    full: "Outside service: calls to an address Graphvein cannot place; the answer says which service it stands for.",
    tone: "neutral",
    lists: "Help Graphvein read more",
    chip: "border-slate-200 bg-slate-50 text-slate-800 dark:border-slate-800 dark:bg-slate-950 dark:text-slate-200",
    word: "Outside service",
  },
  help_ignore_folder: {
    Icon: FolderMinus,
    lucide: "folder-minus",
    plain: "leave out folder",
    term: "ignore_folder",
    full: "Leave out folder: build output or a copy; the answer leaves its records out of the map.",
    tone: "neutral",
    lists: "Help Graphvein read more",
    chip: "border-rose-200 bg-rose-50 text-rose-800 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-200",
    word: "Leave out folder",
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
  return `${String(n)} of ${String(of)}`;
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
