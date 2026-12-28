// Types, guard and request of the text search (docs/cli/serve.md
// "GET /api/v0/search/text", claim contract text-search, ADR 0127). A
// repository and a project answer the same shape. The matched parts come
// from the server: a browser reads some Go expressions differently.

import { ApiFormatError, array, bool, count, getJSON, intOrNull, object, parseIde, parseIdeStatus, str, strOrNull, version, type IdeLink, type IdeStatus, type JSONObject, type Signal } from "@/api/endpoints";

/** TextScope is a kind of files the search tells apart (row TX-5). */
export type TextScope = "production" | "test" | "documentation" | "generated" | "all";

/** TEXT_SCOPES is the order of the chips. */
export const TEXT_SCOPES: readonly TextScope[] = ["production", "test", "documentation", "generated", "all"];

/** TextRange is a matched part: start and end (exclusive) in UTF-16 units,
 * what String.slice takes. */
export type TextRange = readonly [number, number];

export interface TextCount {
  lines: number;
  files: number;
}

/** TextPlace is the stored function, route or declaration around a line. */
export interface TextPlace {
  id: string;
  kind: string;
  name: string;
  method: string | null;
  path: string | null;
  test: boolean;
}

export interface TextMatch {
  line: number;
  text: string;
  ranges: TextRange[];
  /** Null when only the file is around the line. */
  in: TextPlace | null;
  ide: IdeLink | null;
}

export interface TextFile {
  repository: string;
  file: string;
  /** The file's stored node; null without one: the file cannot be shown. */
  id: string | null;
  scope: TextScope;
  changed: boolean;
  /** Matching lines of the whole file, also when the page ends in it. */
  lines: number;
  matches: TextMatch[];
}

/** TextReach says what the search read (rows TX-4, TX-11, TX-12). */
export interface TextReach {
  searched: number;
  not_reached: number;
  not_read: number;
  long_lines: number;
  path_files: number;
}

export interface TextMember extends TextReach {
  repository: string;
  indexed: boolean;
  checkout: boolean;
  ide: IdeStatus;
  total: TextCount;
}

export interface TextAnswer extends TextReach {
  project: string | null;
  query: string;
  scope: TextScope;
  total: TextCount;
  by_scope: Record<TextScope, TextCount>;
  time_limit_seconds: number;
  offset: number;
  limit: number;
  members: TextMember[];
  files: TextFile[];
}

function counts(value: unknown, path: string): TextCount {
  const obj = object(value, path);
  return { lines: count(obj, "lines", path), files: count(obj, "files", path) };
}

function reach(obj: JSONObject, path: string): TextReach {
  return {
    searched: count(obj, "searched", path),
    not_reached: count(obj, "not_reached", path),
    not_read: count(obj, "not_read", path),
    long_lines: count(obj, "long_lines", path),
    path_files: count(obj, "path_files", path),
  };
}

function scopeOf(obj: JSONObject, path: string): TextScope {
  const s = str(obj, "scope", path);
  const known = TEXT_SCOPES.find((k) => k === s);
  if (known === undefined) throw new ApiFormatError(`${path}.scope is not a known scope`);
  return known;
}

/** parseRanges checks matched parts: ascending, inside a text of length. */
export function parseRanges(value: unknown, path: string, length: number): TextRange[] {
  let from = 0;
  return array(value, path).map((v, i) => {
    const pair = array(v, `${path}[${String(i)}]`);
    const [start, end] = pair;
    if (pair.length !== 2 || typeof start !== "number" || typeof end !== "number" || !Number.isInteger(start) || !Number.isInteger(end) || start < from || end <= start || end > length) {
      throw new ApiFormatError(`${path}[${String(i)}] is not a range of the text`);
    }
    from = end;
    return [start, end] as const;
  });
}

function place(value: unknown, path: string): TextPlace | null {
  if (value === null || value === undefined) return null;
  const obj = object(value, path);
  return {
    id: str(obj, "id", path),
    kind: str(obj, "kind", path),
    name: str(obj, "name", path),
    method: strOrNull(obj, "method", path),
    path: strOrNull(obj, "path", path),
    test: bool(obj, "test", path),
  };
}

function match(value: unknown, path: string): TextMatch {
  const obj = object(value, path);
  const line = intOrNull(obj, "line", path);
  if (line === null || line < 1) throw new ApiFormatError(`${path}.line is not a line number`);
  const text = str(obj, "text", path);
  return { line, text, ranges: parseRanges(obj.ranges, `${path}.ranges`, text.length), in: place(obj.in, `${path}.in`), ide: parseIde(obj.ide, `${path}.ide`) };
}

/** parseTextSearch checks the body of GET /api/v0/search/text. */
export function parseTextSearch(value: unknown): TextAnswer {
  const p = "searchText";
  const obj = object(value, p);
  version(obj, p);
  const scopes = object(obj.by_scope, `${p}.by_scope`);
  const production = counts(scopes.production, `${p}.by_scope.production`);
  const test = counts(scopes.test, `${p}.by_scope.test`);
  const documentation = counts(scopes.documentation, `${p}.by_scope.documentation`);
  const generated = counts(scopes.generated, `${p}.by_scope.generated`);
  const every = [production, test, documentation, generated];
  return {
    project: strOrNull(obj, "project", p),
    query: str(obj, "query", p),
    scope: scopeOf(obj, p),
    total: counts(obj.total, `${p}.total`),
    by_scope: { production, test, documentation, generated, all: { lines: every.reduce((n, c) => n + c.lines, 0), files: every.reduce((n, c) => n + c.files, 0) } },
    ...reach(obj, p),
    time_limit_seconds: count(obj, "time_limit_seconds", p),
    offset: count(obj, "offset", p),
    limit: count(obj, "limit", p),
    members: array(obj.members, `${p}.members`).map((m, i) => {
      const q = `${p}.members[${String(i)}]`;
      const mo = object(m, q);
      return { repository: str(mo, "repository", q), indexed: bool(mo, "indexed", q), checkout: bool(mo, "checkout", q), ide: parseIdeStatus(mo.ide, `${q}.ide`), total: counts(mo.total, `${q}.total`), ...reach(mo, q) };
    }),
    files: array(obj.files, `${p}.files`).map((f, i) => {
      const q = `${p}.files[${String(i)}]`;
      const fo = object(f, q);
      return {
        repository: str(fo, "repository", q),
        file: str(fo, "file", q),
        id: strOrNull(fo, "id", q),
        scope: scopeOf(fo, q),
        changed: bool(fo, "changed", q),
        lines: count(fo, "lines", q),
        matches: array(fo.matches, `${q}.matches`).map((m, j) => match(m, `${q}.matches[${String(j)}]`)),
      };
    }),
  };
}

/** TextPattern is what a line is compared with; the file panel marks the
 * matches of the same one. */
export interface TextPattern {
  q: string;
  regexp: boolean;
  caseSensitive: boolean;
}

export interface TextSearchParams extends TextPattern {
  scope: TextScope;
  /** A file, a folder or a pattern; "" is every indexed file. */
  path: string;
  offset: number;
  limit: number;
  editor?: string;
  /** As in SearchParams: "all" members with `first` first, or one member. */
  project?: { member: "all"; first: string } | { member: string };
}

/** searchTextPath builds the request. As for the names search, the path
 * names its members itself. */
export function searchTextPath(p: TextSearchParams): string {
  const q = new URLSearchParams();
  q.set("q", p.q);
  if (p.regexp) q.set("regexp", "1");
  if (p.caseSensitive) q.set("case", "1");
  if (p.path !== "") q.set("path", p.path);
  q.set("scope", p.scope);
  q.set("limit", String(p.limit));
  if (p.offset > 0) q.set("offset", String(p.offset));
  if (p.editor !== undefined) q.set("editor", p.editor);
  if (p.project !== undefined) {
    if ("first" in p.project) q.set("first", p.project.first);
    else q.set("repository", p.project.member);
  }
  return `/api/v0/search/text?${q.toString()}`;
}

/** TextFetcher runs one text search; tests pass their own. */
export type TextFetcher = (p: TextSearchParams, options: Signal) => Promise<TextAnswer>;

export const fetchTextSearch: TextFetcher = (p, o) => getJSON(searchTextPath(p), parseTextSearch, o);
