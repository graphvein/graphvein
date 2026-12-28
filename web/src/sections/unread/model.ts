// The model of "What Graphvein couldn't read" (ADR 0145): the rows of the
// page from the server's causes and questions, its state in the address, and
// "Copy as text". Pure, so the rules are tested: the server's words are shown
// as they are, a question stands in the cause it helps with, and an answer
// keeps its row when its cause is gone.

import type { Question, QuestionCause, QuestionRef, QuestionsAnswer } from "@/api/questions";
import type { SchemaSummary } from "@/api/schema";
import type { Cause, CauseGroup, CauseItem, UnreadPage } from "@/api/unread";
import { formatCount } from "@/lib/count";
import { plainText } from "@/lib/words";
import { parseHashQuery } from "@/router";
import { refusalReason, toolLabel } from "@/sections/schema/tools";

/** UNUSED is the row of the answers that apply to nothing; it stands first. */
export const UNUSED = "unused_answers";
export const CLIENT_CALLS = "client_calls";
export const LEFT_OUT = "left_out_folders";
const SCHEMA = "schema_models";

/** Row is one row on the left: a cause, the questions that help with it, or
 * both. */
export interface Row {
  /** The member and the cause, unique on the page. */
  key: string;
  repository: string;
  id: string;
  title: string;
  meaning: string;
  about: string;
  /** Null when only questions or answers stand in the row. */
  cause: Cause | null;
  questions: QuestionCause | null;
}

export interface MemberRows {
  page: UnreadPage;
  rows: Row[];
  /** "Also not read". */
  also: Row[];
}

function plural(v: number, one: string, many: string): string {
  return `${formatCount(v)} ${v === 1 ? one : many}`;
}

/** schemaCause is the row of the model sources the schema summary names as
 * found and not read (T070): the Schema view's own list and words. */
export function schemaCause(summary: SchemaSummary | null): Cause | null {
  const refused = summary?.refused_sources ?? [];
  if (refused.length === 0) return null;
  const items = refused.map((r) => ({ ...EMPTY_ITEM, code: r.file, text: `${toolLabel(r.tool)} models: ${refusalReason(r)}` }));
  const group = (list: CauseItem[]): CauseGroup => ({ title: "", note: "", code: "", total: list.length, truncated: false, items: list });
  return {
    id: SCHEMA,
    count: refused.length,
    title: `${plural(refused.length, "model source isn't", "model sources aren't")} read`,
    meaning: "The Schema view has no tables from " + (refused.length === 1 ? "it." : "them."),
    about: "Graphvein found these models but couldn't read them, so the Schema view has no tables from them. Each row says why.",
    also: false,
    first: { label: refused.length > 5 ? "First 5" : plural(refused.length, "source", "sources"), groups: [group(items.slice(0, 5))] },
    all: items.length > 5 ? { label: `All ${plural(refused.length, "source", "sources")}`, groups: [group(items)] } : null,
  };
}

export const EMPTY_ITEM: CauseItem = { method: "", code: "", text: "", full: "", detail: "", right: "", file: "", line: null, more: 0, test: false, mark: "", route: "", mount: "", include: "", ide: null, source: "" };

/** memberRows are the rows of one repository: answers no longer used first,
 * then the causes in the server's order with their questions, then the
 * questions and answers without a cause. */
export function memberRows(page: UnreadPage, questions: QuestionsAnswer | null, schema: Cause | null): MemberRows {
  const asked = questions?.causes ?? [];
  const row = (cause: Cause | null, q: QuestionCause | null): Row => {
    const words = cause ?? q;
    const id = words?.id ?? "";
    return { key: `${page.repository}/${id}`, repository: page.repository, id, title: words?.title ?? "", meaning: words?.meaning ?? "", about: words?.about ?? "", cause, questions: q };
  };
  const causes = [...page.causes.filter((c) => !c.also), ...(schema === null ? [] : [schema])];
  const placed = new Set(causes.map((c) => c.id));
  return {
    page,
    rows: [
      ...asked.filter((q) => q.id === UNUSED).map((q) => row(null, q)),
      ...causes.map((c) => row(c, asked.find((q) => q.id === c.id) ?? null)),
      ...asked.filter((q) => q.id !== UNUSED && !placed.has(q.id)).map((q) => row(null, q)),
    ],
    also: page.causes.filter((c) => c.also).map((c) => row(c, null)),
  };
}

/** questionOf finds a question by its reference. */
export function questionOf(a: QuestionsAnswer | null, ref: QuestionRef): Question | null {
  return a?.questions.items.find((q) => q.kind === ref.kind && q.key === ref.key) ?? null;
}

/** leadText is the sentence under the title. The server writes it for its own
 * causes; it is written here when the page adds the schema's row or shows
 * several repositories. */
export function leadText(members: readonly MemberRows[]): string {
  const only = members[0];
  if (only === undefined) return "";
  const things = members.reduce((n, m) => n + m.rows.filter((r) => r.cause !== null).length, 0);
  if (members.length === 1 && (things === 0 || !only.rows.some((r) => r.id === SCHEMA))) return only.page.lead;
  if (things === 0) return "Nothing is missing in the code that Graphvein reads in these repositories.";
  return `Graphvein read ${members.length === 1 ? "this repository" : `these ${String(members.length)} repositories`}, except for ${plural(things, "thing", "things")}. Other views show what depends on ${things === 1 ? "it" : "them"} as unknown.`;
}

/** UnreadHashParams is the page's state in the address:
 * #/unread?tests=1&m=<member>&cause=<id>&in=<member>&all=1. */
export interface UnreadHashParams {
  tests: boolean;
  /** Project mode: a member, or null for every member. */
  member: string | null;
  /** The chosen cause, null for the first; in names its member when several
   * are shown. */
  cause: string | null;
  in: string | null;
  /** The whole list of the cause instead of what matters most. */
  all: boolean;
}

export function parseUnreadParams(hash: string): UnreadHashParams {
  const q = parseHashQuery(hash);
  return { tests: q.get("tests") === "1", member: q.get("m") || null, cause: q.get("cause") || null, in: q.get("in") || null, all: q.get("all") === "1" };
}

/** unreadHash is the address of the page's state. from keeps what else the
 * address holds, such as the chosen service. */
export function unreadHash(p: Partial<UnreadHashParams>, from = ""): string {
  const q = parseHashQuery(from);
  const set = (key: string, value: string | null) => {
    if (value === null) q.delete(key);
    else q.set(key, value);
  };
  if (p.tests !== undefined) set("tests", p.tests ? "1" : null);
  if (p.member !== undefined) set("m", p.member);
  if (p.cause !== undefined) set("cause", p.cause);
  if (p.in !== undefined) set("in", p.in);
  if (p.all !== undefined) set("all", p.all ? "1" : null);
  const s = q.toString();
  return s === "" ? "#/unread" : `#/unread?${s}`;
}

/** chosenRow is the row the address names, else the first. */
export function chosenRow(members: readonly MemberRows[], p: Pick<UnreadHashParams, "cause" | "in">): Row | null {
  const all = members.flatMap((m) => [...m.rows, ...m.also]);
  return all.find((r) => r.id === p.cause && (p.in === null || p.in === r.repository)) ?? all[0] ?? null;
}

/** placeText is where an item is: "app.ts:12 and 2 more". */
export function placeText(i: Pick<CauseItem, "file" | "line" | "more">): string {
  const at = i.line === null ? i.file : `${i.file}:${String(i.line)}`;
  return i.more > 0 ? `${at} and ${formatCount(i.more)} more` : at;
}

/** underText is an item's second line. A file that is the item itself is not
 * named again. */
export function underText(i: CauseItem): string {
  const place = i.file === i.code && i.line === null ? "" : placeText(i);
  // The function around a call leads to its place; a reason follows it.
  const parts = i.detail.startsWith("in ") ? [i.detail, place] : [place, i.detail];
  return [i.code === "" ? "" : i.text, ...parts].filter((x) => x !== "").join(" · ");
}

/** keptItems are a group's items whose text holds the filter. */
export function keptItems(g: CauseGroup, filter: string): CauseItem[] {
  const f = filter.trim().toLowerCase();
  if (f === "") return g.items;
  return g.items.filter((i) => `${i.method} ${i.code} ${i.text} ${i.detail} ${i.file}`.toLowerCase().includes(f));
}

function itemText(i: CauseItem): string {
  const under = underText(i);
  return `${i.method === "" ? "" : `${i.method} `}${i.code === "" ? i.text : i.code}${under === "" ? "" : ` · ${under}`}${i.right === "" ? "" : ` (${i.right})`}${i.mark === "" ? "" : ` [${i.mark}]`}${i.include === "" ? "" : `. Line for .graphveinignore: ${i.include}`}`;
}

function groupLines(g: CauseGroup): string[] {
  const out: string[] = [];
  const head = [g.title, g.code === "" ? "" : `[${g.code}]`].filter((x) => x !== "").join(" ");
  if (head !== "") out.push(`  ${head}`);
  if (g.note !== "") out.push(`  ${g.note}`);
  for (const i of g.items) out.push(`  - ${itemText(i)}`);
  if (g.truncated) out.push(`  - and ${formatCount(g.total - g.items.length)} more`);
  return out;
}

/** helpText ends a row: "1 answer fixes this", or that an answer waits for
 * the next index run. */
export function helpText(r: Row): string {
  return r.questions?.help ?? "";
}

/** rowText is one row with everything behind it, as plain text. */
export function rowText(r: Row, questions: QuestionsAnswer | null): string[] {
  const out = [[`${r.title}.`, r.meaning, helpText(r)].filter((x) => x !== "").join(" ")];
  if (r.about !== r.meaning) out.push(r.about);
  if (r.cause !== null) for (const g of (r.cause.all ?? r.cause.first).groups) out.push(...groupLines(g));
  // The folders of the list are what is asked: their questions say no more.
  if (r.questions !== null && r.id !== LEFT_OUT) {
    for (const g of r.questions.groups) {
      out.push(`  ${g.title === "" ? "Questions" : g.title}${g.note === "" ? "" : `. ${g.note}`}`);
      for (const ref of g.questions) out.push(`  - ${plainText(questionOf(questions, ref)?.question ?? ref.key)}`);
    }
  }
  for (const ref of r.questions?.answered ?? []) {
    const q = questionOf(questions, ref);
    if (q !== null) out.push(`  - declared by you: ${plainText(q.question)} Your answer: ${q.declared?.value ?? ""}`);
  }
  return out;
}

/** pageText is the page as plain text ("Copy as text"). */
export function pageText(members: readonly MemberRows[], questions: QuestionsAnswer | null): string[] {
  const out = ["What Graphvein couldn't read", leadText(members)];
  for (const m of members) {
    const p = m.page;
    out.push("", `Repository ${p.repository}, ${p.scope === "production" ? "production code" : "production and test code"}${p.index !== null ? `, index of ${p.index.finished_at} (${p.index.indexer.name} ${p.index.indexer.version})` : ""}`);
    for (const r of m.rows) out.push("", ...rowText(r, questions));
    if (m.also.length > 0) out.push("", "Also not read");
    for (const r of m.also) out.push("", ...rowText(r, questions));
  }
  return out;
}
