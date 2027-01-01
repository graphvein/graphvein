// Types, guard and request of the "What Graphvein couldn't read" page
// (docs/cli/serve.md "GET /api/v0/unread/causes", claim contract
// couldnt-read rows CR-53 to CR-60, ADR 0145). The server groups what is
// missing by cause and writes the words, which the page, its "Copy as text"
// and the Overview's card show as they are. A project without repository=
// answers every member.

import { atOnce } from "@/api/client";
import { array, bool, getJSON, intOrNull, object, parseIde, parseIdeStatus, parseIndex, str, strOrNull, version, type IdeLink, type IdeStatus, type IndexRun, type JSONObject, type Scope, type Signal } from "@/api/endpoints";

/** CauseItem is one line: code as written in the source or text in words,
 * where it is, and what is said about it. */
export interface CauseItem {
  method: string;
  code: string;
  text: string;
  /** The whole text when code or text is shortened. */
  full: string;
  /** Stands beside the place. */
  detail: string;
  /** Stands at the end of the line. */
  right: string;
  file: string;
  line: number | null;
  /** Further places of the same item. */
  more: number;
  test: boolean;
  /** The stored code of this item alone. */
  mark: string;
  /** A route's identity. */
  route: string;
  /** The key of a missing part of paths, for the Explorer. */
  mount: string;
  /** The line of .graphveinignore that brings a folder in. */
  include: string;
  ide: IdeLink | null;
  /** What the source endpoint is asked with; empty for a file the index does
   * not hold. */
  source: string;
}

/** CauseGroup is a list under one heading; total is never capped. */
export interface CauseGroup {
  title: string;
  note: string;
  /** The stored code all items share. */
  code: string;
  total: number;
  truncated: boolean;
  items: CauseItem[];
}

export interface CauseView {
  label: string;
  groups: CauseGroup[];
}

/** Cause is one row of the page. */
export interface Cause {
  id: string;
  count: number;
  title: string;
  meaning: string;
  about: string;
  /** Listed under "Also not read": it changes little for the reader. */
  also: boolean;
  first: CauseView;
  /** Null when first holds everything. */
  all: CauseView | null;
}

/** UnreadPage is one repository's answer. */
export interface UnreadPage {
  repository: string;
  scope: string;
  ide: IdeStatus;
  index: IndexRun | null;
  /** "error" when graphvein.yaml does not load: test files are not known. */
  config: string;
  routes: number;
  lead: string;
  causes: Cause[];
}

export type UnreadAnswer = { kind: "page"; page: UnreadPage } | { kind: "project"; project: string; members: UnreadPage[] };

function text(o: JSONObject, key: string, p: string): string {
  return o[key] === undefined ? "" : str(o, key, p);
}

function num(o: JSONObject, key: string, p: string): number {
  const v = intOrNull(o, key, p);
  if (v === null) throw new Error(`${p}.${key} is not an integer`);
  return v;
}

function item(v: unknown, p: string): CauseItem {
  const o = object(v, p);
  return {
    method: text(o, "method", p),
    code: text(o, "code", p),
    text: text(o, "text", p),
    full: text(o, "full", p),
    detail: text(o, "detail", p),
    right: text(o, "right", p),
    file: text(o, "file", p),
    line: o.line === undefined ? null : intOrNull(o, "line", p),
    more: o.more === undefined ? 0 : num(o, "more", p),
    test: o.test === true,
    mark: text(o, "mark", p),
    route: text(o, "route", p),
    mount: text(o, "mount", p),
    include: text(o, "include", p),
    ide: o.ide === undefined ? null : parseIde(o.ide, `${p}.ide`),
    source: text(o, "source", p),
  };
}

function view(v: unknown, p: string): CauseView {
  const o = object(v, p);
  return {
    label: str(o, "label", p),
    groups: array(o.groups, `${p}.groups`).map((g, i) => {
      const at = `${p}.groups[${String(i)}]`;
      const go = object(g, at);
      return { title: str(go, "title", at), note: str(go, "note", at), code: str(go, "code", at), total: num(go, "total", at), truncated: bool(go, "truncated", at), items: array(go.items, `${at}.items`).map((x, j) => item(x, `${at}.items[${String(j)}]`)) };
    }),
  };
}

function cause(v: unknown, p: string): Cause {
  const o = object(v, p);
  return {
    id: str(o, "id", p),
    count: num(o, "count", p),
    title: str(o, "title", p),
    meaning: str(o, "meaning", p),
    about: str(o, "about", p),
    also: bool(o, "also", p),
    first: view(o.first, `${p}.first`),
    all: o.all === null ? null : view(o.all, `${p}.all`),
  };
}

/** parsePage checks one repository's answer. */
export function parsePage(value: unknown, p = "unread"): UnreadPage {
  const o = object(value, p);
  return {
    repository: str(o, "repository", p),
    scope: str(o, "scope", p),
    ide: parseIdeStatus(o.ide, `${p}.ide`),
    index: parseIndex(o.index, `${p}.index`),
    config: str(o, "config", p),
    routes: num(o, "routes", p),
    lead: str(o, "lead", p),
    causes: array(o.causes, `${p}.causes`).map((c, i) => cause(c, `${p}.causes[${String(i)}]`)),
  };
}

/** parseUnread checks either body of GET /api/v0/unread/causes. */
export function parseUnread(value: unknown): UnreadAnswer {
  const p = "unread";
  const o = object(value, p);
  version(o, p);
  const project = strOrNull({ project: o.project ?? null }, "project", p);
  if (project === null) return { kind: "page", page: parsePage(o, p) };
  return { kind: "project", project, members: array(o.members, `${p}.members`).map((m, i) => parsePage(m, `${p}.members[${String(i)}]`)) };
}

/** UNREAD_LIMIT is the list bound the page asks for: the server's
 * maximum (row CR-4), so most lists are complete; counts are never capped. */
export const UNREAD_LIMIT = 2000;

export interface UnreadParams {
  scope: Scope;
  /** Project mode: a member, or "all" for every member. Absent on a single
   * repository. */
  member?: string;
  editor?: string;
  /** Only what is in one service's files (ADR 0116). */
  service?: string;
  /** Items per list; the Overview needs none of them. */
  limit?: number;
  /** The answer as it was made for the shown index run, without reading the
   * files again that it came from. */
  asOfRun?: boolean;
}

export function unreadPath(p: UnreadParams): string {
  const q = new URLSearchParams();
  q.set("scope", p.scope);
  q.set("limit", String(p.limit ?? UNREAD_LIMIT));
  if (p.editor !== undefined) q.set("editor", p.editor);
  if (p.member !== undefined && p.member !== "all") q.set("repository", p.member);
  if (p.service !== undefined) q.set("service", p.service);
  const path = `/api/v0/unread/causes?${q.toString()}`;
  return p.asOfRun === true ? atOnce(path) : path;
}

export type UnreadFetcher = (p: UnreadParams, options: Signal) => Promise<UnreadAnswer>;

export const fetchUnread: UnreadFetcher = (p, o) => getJSON(unreadPath(p), parseUnread, o);
