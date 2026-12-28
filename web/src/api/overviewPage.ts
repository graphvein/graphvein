// Types, the guard and the request of the overview page the user's own agent
// wrote (docs/cli/serve.md "GET /api/v0/pages/overview"). Its texts come from
// a model that read the repository: they are strings here and are shown as
// text, never as markup. Kinds, states and sections this UI does not know are
// kept as sent.

import { array, bool, count, getJSON, intOrNull, object, parseIde, parseIdeStatus, parseIndex, str, strOrNull, version, type IdeLink, type IdeStatus, type IndexRun, type Signal } from "@/api/endpoints";

/** PageRef is one thing of the repository a statement refers to. */
export interface PageRef {
  kind: string;
  /** What kind of code it is ("function"), where it is code. */
  word: string | null;
  name: string;
  /** The identity the source view takes; null where there is no code. */
  node: string | null;
  file: string | null;
  line: number | null;
  /** What Graphvein reads about it: "reads item" for a route. */
  facts: string[];
  ide: IdeLink | null;
  /** The position in documents; null without lines to show. */
  document: number | null;
  state: string;
  reason: string | null;
}

export interface PageStatement {
  text: string;
  state: string;
  reason: string | null;
  refs: PageRef[];
}

export interface PageSection {
  id: string;
  heading: string;
  statements: PageStatement[];
}

/** PageDocument is a run of lines of a document the page refers to. */
export interface PageDocument {
  file: string;
  first_line: number;
  lines: string[];
}

export interface OverviewPage {
  repository: string;
  index: IndexRun | null;
  ide: IdeStatus;
  /** none, written or unreadable. */
  state: string;
  /** False when graphvein.yaml rules such text out; reason says where. */
  allowed: boolean;
  reason: string | null;
  written: { at: string; agent: string | null; model: string | null } | null;
  left_aside: string | null;
  instruction: string | null;
  /** Why there is no instruction. */
  no_instruction: string | null;
  characters: number | null;
  /** What the agent would get; only when it was asked for. */
  package: string | null;
  sections: PageSection[];
  documents: PageDocument[];
  changed: number;
  total: number;
  new_since: string[];
  reasons: { text: string; statements: number }[];
  has_previous: boolean;
}

/** CURRENT is the state of a statement or reference whose code did not
 * change, GONE that of code that is no longer there. */
export const CURRENT = "current";
export const GONE = "gone";

function optional(obj: Record<string, unknown>, key: string, path: string): string | null {
  return obj[key] === undefined ? null : strOrNull(obj, key, path);
}

function list<T>(value: unknown, path: string, parse: (obj: Record<string, unknown>, path: string) => T): T[] {
  return array(value, path).map((v, i) => {
    const p = `${path}[${String(i)}]`;
    return parse(object(v, p), p);
  });
}

function texts(value: unknown, path: string): string[] {
  return array(value, path).map((v, i) => str({ v }, "v", `${path}[${String(i)}]`));
}

function parseRef(o: Record<string, unknown>, p: string): PageRef {
  return {
    kind: str(o, "kind", p),
    word: optional(o, "word", p),
    name: str(o, "name", p),
    node: strOrNull(o, "node", p),
    file: strOrNull(o, "file", p),
    line: intOrNull(o, "line", p),
    facts: texts(o.facts, `${p}.facts`),
    ide: parseIde(o.ide, `${p}.ide`),
    document: intOrNull(o, "document", p),
    state: str(o, "state", p),
    reason: strOrNull(o, "reason", p),
  };
}

/** parseOverviewPage checks the answer. */
export function parseOverviewPage(value: unknown): OverviewPage {
  const p = "overview page";
  const obj = object(value, p);
  version(obj, p);
  const written = obj.written === null ? null : object(obj.written, `${p}.written`);
  return {
    repository: str(obj, "repository", p),
    index: parseIndex(obj.index, `${p}.index`),
    ide: parseIdeStatus(obj.ide, `${p}.ide`),
    state: str(obj, "state", p),
    allowed: bool(obj, "allowed", p),
    reason: strOrNull(obj, "reason", p),
    written: written === null ? null : { at: str(written, "at", `${p}.written`), agent: strOrNull(written, "agent", `${p}.written`), model: strOrNull(written, "model", `${p}.written`) },
    left_aside: strOrNull(obj, "left_aside", p),
    instruction: strOrNull(obj, "instruction", p),
    no_instruction: strOrNull(obj, "no_instruction", p),
    characters: intOrNull(obj, "characters", p),
    package: optional(obj, "package", p),
    sections: list(obj.sections, `${p}.sections`, (s, sp) => ({
      id: str(s, "id", sp),
      heading: str(s, "heading", sp),
      statements: list(s.statements, `${sp}.statements`, (t, tp) => ({
        text: str(t, "text", tp),
        state: str(t, "state", tp),
        reason: strOrNull(t, "reason", tp),
        refs: list(t.refs, `${tp}.refs`, parseRef),
      })),
    })),
    documents: list(obj.documents, `${p}.documents`, (d, dp) => ({ file: str(d, "file", dp), first_line: count(d, "first_line", dp), lines: texts(d.lines, `${dp}.lines`) })),
    changed: count(obj, "changed", p),
    total: count(obj, "total", p),
    new_since: texts(obj.new_since, `${p}.new_since`),
    reasons: list(obj.reasons, `${p}.reasons`, (r, rp) => ({ text: str(r, "text", rp), statements: count(r, "statements", rp) })),
    has_previous: bool(obj, "has_previous", p),
  };
}

export interface OverviewPageParams {
  /** The page before the current one. */
  previous?: boolean;
  /** Also the text the agent would get. */
  package?: boolean;
  /** Only whether there is a page and whether it is allowed: the server then
   * does not make the package. */
  onlyState?: boolean;
  editor?: string;
}

export function overviewPagePath(p: OverviewPageParams): string {
  const q = new URLSearchParams();
  if (p.previous === true) q.set("version", "previous");
  if (p.package === true) q.set("package", "true");
  if (p.onlyState === true) q.set("only", "state");
  if (p.editor !== undefined) q.set("editor", p.editor);
  const query = q.toString();
  return `/api/v0/pages/overview${query === "" ? "" : `?${query}`}`;
}

export type OverviewPageFetcher = (p: OverviewPageParams, options: Signal) => Promise<OverviewPage>;

export const fetchOverviewPage: OverviewPageFetcher = (p, o) => getJSON(overviewPagePath(p), parseOverviewPage, o);
