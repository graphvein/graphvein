// The model of "Text in files" in the jump-to palette (ADR 0127): the rows
// of an answer, moving through them, the pages read so far as one answer,
// and every sentence of the view. Pure, so it is tested without a browser.

import type { TextAnswer, TextFile, TextMatch, TextPattern, TextRange, TextScope } from "@/api/searchText";
import { TEXT_SCOPES } from "@/api/searchText";
import { formatCount } from "@/lib/count";

/** SCOPE_LABEL names the chips. */
export const SCOPE_LABEL: Record<TextScope, string> = {
  production: "Production code",
  test: "Tests",
  documentation: "Documentation",
  generated: "Generated",
  all: "All files",
};

/** IN_SCOPE names a scope inside a sentence. */
const IN_SCOPE: Record<TextScope, string> = {
  production: "production code",
  test: "tests",
  documentation: "documentation",
  generated: "generated files",
  all: "all files",
};

/** TextOptions are the choices beside the typed text. */
export interface TextOptions {
  scope: TextScope;
  regexp: boolean;
  caseSensitive: boolean;
  path: string;
}

/** NO_OPTIONS is the view at rest. */
export const NO_OPTIONS: TextOptions = { scope: "production", regexp: false, caseSensitive: false, path: "" };

/** TextAsked is one search as it was asked: the text, the options, and the
 * members ("all", or one). */
export interface TextAsked extends TextOptions {
  q: string;
  member: string;
}

export function sameSearch(a: TextAsked | null, b: TextAsked): boolean {
  return a !== null && a.q === b.q && a.scope === b.scope && a.regexp === b.regexp && a.caseSensitive === b.caseSensitive && a.path === b.path && a.member === b.member;
}

export function patternOf(a: TextAsked): TextPattern {
  return { q: a.q, regexp: a.regexp, caseSensitive: a.caseSensitive };
}

/** TextRow is one matching line with its file. head marks the first row of
 * a file; place whether the row names what is around it: rows that follow
 * each other in one function name it once. */
export interface TextRow {
  key: string;
  file: TextFile;
  match: TextMatch;
  head: boolean;
  place: boolean;
}

/** textRows lists the matching lines in the answer's order. */
export function textRows(answer: TextAnswer | null): TextRow[] {
  const out: TextRow[] = [];
  for (const file of answer?.files ?? []) {
    file.matches.forEach((match, i) => {
      const before = file.matches[i - 1];
      out.push({
        key: `${file.repository}\u0000${file.file}\u0000${String(match.line)}`,
        file,
        match,
        head: i === 0,
        place: match.in !== null && before?.in?.id !== match.in.id,
      });
    });
  }
  return out;
}

/** nextFile is the first row of the next file (Tab) or of the previous one
 * (Shift+Tab), wrapping around. */
export function nextFile(rows: readonly TextRow[], index: number, dir: 1 | -1): number {
  const starts = rows.flatMap((r, i) => (r.head ? [i] : []));
  if (starts.length === 0) return -1;
  const current = starts.filter((s) => s <= index).length - 1;
  return starts[(current + dir + starts.length) % starts.length] ?? -1;
}

/** loadedLines counts the matching lines an answer holds. */
export function loadedLines(answer: TextAnswer): number {
  return answer.files.reduce((n, f) => n + f.matches.length, 0);
}

/** addPage joins the next page to what is shown. A file both hold (the page
 * ended inside it) becomes one again. The counts are the new page's: the
 * files may have changed in between. */
export function addPage(shown: TextAnswer, next: TextAnswer): TextAnswer {
  const files = [...shown.files];
  for (const f of next.files) {
    const last = files[files.length - 1];
    if (last?.file === f.file && last.repository === f.repository) {
      const seen = new Set(last.matches.map((m) => m.line));
      files[files.length - 1] = { ...f, matches: [...last.matches, ...f.matches.filter((m) => !seen.has(m.line))] };
    } else {
      files.push(f);
    }
  }
  return { ...next, offset: shown.offset, files };
}

/** Piece is a part of a line, marked where it matches. */
export interface Piece {
  text: string;
  match: boolean;
}

/** pieces cuts a line at its matched parts. */
export function pieces(text: string, ranges: readonly TextRange[]): Piece[] {
  const out: Piece[] = [];
  let at = 0;
  for (const [start, end] of ranges) {
    if (start > at) out.push({ text: text.slice(at, start), match: false });
    out.push({ text: text.slice(start, end), match: true });
    at = end;
  }
  if (at < text.length || out.length === 0) out.push({ text: text.slice(at), match: false });
  return out;
}

/** fitLine drops the start of a line whose first matched part would not be
 * seen in room characters; a third of the room stands before the match. room
 * 0 (not measured) keeps the line. */
export function fitLine(text: string, ranges: readonly TextRange[], room: number): { text: string; ranges: TextRange[] } {
  const first = ranges[0];
  if (room <= 0 || first === undefined || first[1] <= room - 1) return { text, ranges: [...ranges] };
  let cut = Math.min(first[0], Math.max(0, first[0] - Math.floor(room / 3)));
  // Never between the two halves of a character outside the basic plane.
  const code = text.charCodeAt(cut);
  if (code >= 0xdc00 && code <= 0xdfff) cut -= 1;
  if (cut <= 0) return { text, ranges: [...ranges] };
  return { text: `…${text.slice(cut)}`, ranges: ranges.map(([a, b]) => [a - cut + 1, b - cut + 1] as const) };
}

/** plus marks a count as a lower bound: the time was up. */
export function countText(n: number, answer: TextAnswer | null): string {
  return `${formatCount(n)}${answer !== null && answer.not_reached > 0 ? "+" : ""}`;
}

function things(n: number, one: string, many: string, answer: TextAnswer | null = null): string {
  return `${countText(n, answer)} ${n === 1 ? one : many}`;
}

/** resultText is the status under an answer. */
export function resultText(a: TextAnswer): string {
  const found = a.total.lines === 0 ? "" : ` · ${things(a.total.lines, "line", "lines", a)} in ${things(a.total.files, "file", "files", a)}`;
  return `Text matches, not facts${found} · ${things(a.searched, "file", "files")} searched`;
}

/** reachText is the status line's tooltip: what the search did not read. */
export function reachText(a: TextAnswer): string {
  const out: string[] = [];
  if (a.long_lines > 0) out.push(`${things(a.long_lines, "line is", "lines are")} longer than 4,096 bytes: only the start was searched.`);
  if (a.not_read > 0) out.push(`${things(a.not_read, "indexed file", "indexed files")} could not be read now (deleted, larger than 4 MB, or no longer text).`);
  return out.join("\n");
}

/** limitText is the line above the results when the time was up. */
export function limitText(a: TextAnswer): { bold: string; rest: string } | null {
  if (a.not_reached === 0) return null;
  const all = a.searched + a.not_reached + a.not_read;
  return {
    bold: `Stopped after ${String(a.time_limit_seconds)} seconds.`,
    rest: `${formatCount(a.not_reached)} of ${formatCount(all)} files were not searched. Search in one folder, or for a longer text.`,
  };
}

/** NothingText says why there are no lines, and which other kinds of files
 * have some. */
export interface NothingText {
  title: string;
  detail: string | null;
  elsewhere: { scope: TextScope; label: string }[];
}

const NOT_PART = "The search covers the files in the index. Ignored files, binary files and files added since the last index are not part of it. Passwords and tokens are shown as * and cannot be found.";

export function nothingText(a: TextAnswer, asked: TextAsked): NothingText | null {
  if (a.total.lines > 0) return null;
  const here = a.members.filter((m) => m.checkout && m.indexed);
  if (here.length === 0) {
    const absent = a.members.filter((m) => !m.indexed).map((m) => m.repository);
    // Members without a checkout have a line of their own (notSearched).
    return { title: absent.length > 0 ? `Not indexed: ${absent.join(", ")}.` : "No file was searched.", detail: null, elsewhere: [] };
  }
  if (a.path_files === 0) {
    const where = /[*?[]/.test(asked.path) ? `matches “${asked.path}”` : `is at or below “${asked.path}”`;
    return { title: asked.path === "" ? "The index holds no files." : `No indexed file ${where}.`, detail: null, elsewhere: [] };
  }
  const elsewhere = asked.scope === "all" ? [] : TEXT_SCOPES.filter((s) => s !== "all" && s !== asked.scope && a.by_scope[s].lines > 0);
  if (elsewhere.length > 0) {
    return {
      title: `No line of ${IN_SCOPE[asked.scope]} ${asked.regexp ? "matches" : "contains"} “${asked.q}”.`,
      detail: null,
      elsewhere: elsewhere.map((scope) => ({ scope, label: `Show ${things(a.by_scope[scope].lines, "line", "lines", a)} in ${IN_SCOPE[scope]}` })),
    };
  }
  const searched = things(a.searched, "file", "files");
  return { title: asked.regexp ? `No line of the ${searched} searched matches “${asked.q}”.` : `“${asked.q}” is not in the ${searched} searched.`, detail: NOT_PART, elsewhere: [] };
}

/** notSearched names the members whose files are not here. */
export function notSearched(a: TextAnswer): string[] {
  return a.members.filter((m) => !m.checkout).map((m) => `Not searched in ${m.repository}: no checkout here`);
}

/** moreText is the last row while lines are left. */
export function moreText(a: TextAnswer, page: number): string | null {
  const left = a.total.lines - loadedLines(a);
  return left <= 0 ? null : `Show the next ${formatCount(Math.min(page, left))} of ${countText(a.total.lines, a)} lines`;
}

/** failureText is a failed search in words; a text that cannot be searched
 * is said without the error's code. */
export function failureText(message: string): string {
  const bad = /^bad_request: (.)(.*)$/s.exec(message);
  if (bad !== null) return `${(bad[1] ?? "").toUpperCase()}${bad[2] ?? ""}.`;
  return `The search failed: ${message}`;
}
