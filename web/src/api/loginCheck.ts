// Types, guard and requests of the login checks (ADR 0131,
// docs/contract/claims/login-checks.md): the state of a route in the lists,
// its evidence in the route's page and the preview of a mark.
// A mark is written by the guarded edit of graphvein.yaml with the
// previewed text, as the name of a service is.

import { ApiError, fetchJSON } from "@/api/client";

/** LoginState is what is known about a route's login check. "declared" is
 * the user's mark on a function; no code decides it. */
export type LoginState = "none_seen" | "not_known" | "seen" | "declared";

/** LOGIN_STATES is the order of the filter: what stands out first. */
export const LOGIN_STATES: readonly LoginState[] = ["none_seen", "not_known", "seen", "declared"];

/** LoginBrief is the login check in a list row. */
export interface LoginBrief {
  state: LoginState;
  /** The check, or the function the user marked. */
  name: string | null;
  /** The code or the user opens the route on purpose (state none_seen). */
  open: boolean;
  why: string | null;
  /** What stands in front of the route in a few words: "called by 4 routes
   * of orchestrator, 1 without a login check". */
  front: string | null;
  /** No login check seen, and every caller that was found has one. */
  behind: boolean;
}

/** LoginStep is one thing that runs before or in the handler: file and
 * line make it run, func is the repository function it names (null when
 * that is not known), defined where that is declared. */
export interface LoginStep {
  name: string;
  file: string;
  line: number;
  place: string;
  func: { name: string; file: string; id: string } | null;
  defined: { file: string; line: number } | null;
  /** The step is the route's handler itself. */
  own: boolean;
}

export interface LoginCheckStep extends LoginStep {
  /** What a request without a login gets: "401", "redirect to /login". */
  answers: string[];
  further: { text: string; file: string; line: number }[];
  assumptions: { id: string; text: string }[];
  /** For which routes one of several checks stands: "only this route", "all
   * routes under /api/v1/request"; null when that is not known. */
  standsFor: string | null;
  /** What the check's own call asks beyond a login: "Permission.ADMIN". */
  alsoAsksFor: string | null;
}

export interface LoginReason {
  text: string;
  func: { name: string; file: string } | null;
}

export interface LoginTable {
  name: string;
  operations: string[];
}

/** LoginCheck is a route's login check with its evidence. */
export interface LoginCheck {
  /** "route", "server_action" or "rpc_procedure". */
  kind: string;
  state: LoginState;
  method: string;
  path: string;
  why: string | null;
  checks: LoginCheckStep[];
  /** How several checks relate: "2 checks, one after the other"; null for one. */
  checksText: string | null;
  declared: { function: string; file: string; line: number; changed: boolean } | null;
  reasons: LoginReason[];
  /** Every reason, those the server left out included. */
  reasonCount: number;
  /** Steps that read a login and let a request without one through. */
  reads: LoginStep[];
  opened: { text: string; file: string; line: number } | null;
  openByYou: { route: string; reason: string | null } | null;
  steps: LoginStep[];
  tables: LoginTable[];
  tablesByCheck: LoginTable[];
  tablesComplete: boolean;
  /** Why it is not known which tables this code writes; null when they are
   * read. */
  tablesUnread: string | null;
  /** What the checks ask other services, a sentence each. */
  asks: string[];
  front: LoginFront | null;
}

/** LoginCaller is a route of another service that calls the route. */
export interface LoginCaller {
  id: string;
  repository: string | null;
  service: string | null;
  method: string;
  path: string;
  file: string;
  line: number;
  state: LoginState;
}

/** LoginFront is what stands in front of a route. It never changes the
 * route's own state. */
export interface LoginFront {
  line: string;
  text: string[];
  /** Those without a login check come first. */
  callers: LoginCaller[];
  /** Calls that may lead here and are linked to no route. */
  unplaced: number;
  /** Below 1: a link in it is inferred. */
  confidence: number;
  /** Every call that was found comes from a route with a login check. */
  onlyChecked: boolean;
}

type Obj = Record<string, unknown>;

const bad = (path: string, what: string): never => {
  throw new ApiError("format", `${path} is not ${what}`);
};
const obj = (v: unknown, path: string): Obj => (typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Obj) : bad(path, "an object"));
const text = (v: unknown, path: string): string => (typeof v === "string" ? v : bad(path, "a string"));
const optional = (v: unknown, path: string): string | null => (v === undefined || v === null || v === "" ? null : text(v, path));
const int = (v: unknown, path: string): number => (typeof v === "number" ? v : bad(path, "a number"));
const list = (v: unknown, path: string): unknown[] => (v === undefined || v === null ? [] : Array.isArray(v) ? v : bad(path, "a list"));

/** parseState reads a state; one this page doesn't know is "not known",
 * never a check. */
function parseState(v: unknown, path: string): LoginState {
  const s = text(v, path);
  return LOGIN_STATES.find((x) => x === s) ?? "not_known";
}

export function parseLoginBrief(value: unknown, path: string): LoginBrief {
  const o = obj(value, path);
  return { state: parseState(o.state, `${path}.state`), name: optional(o.name, `${path}.name`), open: o.open_on_purpose === true, why: optional(o.why, `${path}.why`), front: optional(o.front, `${path}.front`), behind: o.only_behind_checks === true };
}

/** fileNode is the identity of a file, for the source of one of its lines. */
export function fileNode(file: string): string {
  const escape = (s: string) => encodeURIComponent(s).replace(/[!'()*]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`);
  return `file:${file.split("/").map(escape).join("/")}#${escape(file)}`;
}

/** functionOf reads a function's identity ("function:src/a.ts#checkAuth"):
 * the name and file a mark is written with. */
export function functionOf(identity: string | null): { name: string; file: string; id: string } | null {
  const m = /^(?:function|method):([^#]+)#(.+)$/.exec(identity ?? "");
  if (m === null) return null;
  try {
    return { file: decodeURIComponent(m[1] ?? ""), name: decodeURIComponent(m[2] ?? ""), id: identity ?? "" };
  } catch {
    return null;
  }
}

function parseStep(value: unknown, path: string, handler: string | null): LoginStep {
  const o = obj(value, path);
  const file = optional(o.defined_file, `${path}.defined_file`);
  return {
    name: text(o.name, `${path}.name`),
    file: text(o.file, `${path}.file`),
    line: int(o.line, `${path}.line`),
    place: text(o.place, `${path}.place`),
    func: functionOf(optional(o.function, `${path}.function`)),
    own: handler !== null && o.function === handler,
    defined: file === null ? null : { file, line: int(o.defined_line, `${path}.defined_line`) },
  };
}

const texts = (v: unknown, path: string): string[] => list(v, path).map((x, i) => text(x, `${path}[${String(i)}]`));

function each<T>(v: unknown, path: string, read: (o: Obj, p: string) => T): T[] {
  return list(v, path).map((x, i) => {
    const p = `${path}[${String(i)}]`;
    return read(obj(x, p), p);
  });
}

const table = (o: Obj, p: string): LoginTable => ({ name: text(o.name, `${p}.name`), operations: texts(o.operations, `${p}.operations`) });

function parseFront(value: unknown, path: string): LoginFront {
  const o = obj(value, path);
  return {
    line: text(o.line, `${path}.line`),
    text: texts(o.text, `${path}.text`),
    callers: each(o.callers, `${path}.callers`, (c, p) => ({
      id: text(c.id, `${p}.id`),
      repository: optional(c.repository, `${p}.repository`),
      service: optional(c.service, `${p}.service`),
      method: text(c.method, `${p}.method`),
      path: text(c.path, `${p}.path`),
      file: text(c.file, `${p}.file`),
      line: int(c.line, `${p}.line`),
      state: parseState(c.state, `${p}.state`),
    })),
    unplaced: o.unplaced === undefined ? 0 : int(o.unplaced, `${path}.unplaced`),
    confidence: int(o.confidence, `${path}.confidence`),
    onlyChecked: o.only_behind_checks === true,
  };
}

export function parseLoginCheck(value: unknown, path: string): LoginCheck {
  const o = obj(value, path);
  const handler = optional(o.handler, `${path}.handler`);
  const declared = o.declared === undefined || o.declared === null ? null : obj(o.declared, `${path}.declared`);
  const opened = o.opened === undefined || o.opened === null ? null : obj(o.opened, `${path}.opened`);
  const mine = o.open_by_you === undefined || o.open_by_you === null ? null : obj(o.open_by_you, `${path}.open_by_you`);
  const reasons = each(o.reasons, `${path}.reasons`, (r, p) => ({ text: optional(r.text, `${p}.text`) ?? "", func: functionOf(optional(r.function, `${p}.function`)) })).filter((r) => r.text !== "");
  return {
    kind: optional(o.kind, `${path}.kind`) ?? "route",
    state: parseState(o.state, `${path}.state`),
    method: text(o.method, `${path}.method`),
    path: text(o.path, `${path}.path`),
    why: optional(o.why, `${path}.why`),
    checks: each(o.checks, `${path}.checks`, (c, p) => ({
      ...parseStep(c, p, handler),
      answers: texts(c.answers, `${p}.answers`),
      further: each(c.further_checks, `${p}.further_checks`, (f, q) => ({ text: text(f.text, `${q}.text`), file: text(f.file, `${q}.file`), line: int(f.line, `${q}.line`) })),
      assumptions: each(c.assumptions, `${p}.assumptions`, (a, q) => ({ id: text(a.id, `${q}.id`), text: text(a.text, `${q}.text`) })),
      standsFor: optional(c.stands_for, `${p}.stands_for`),
      alsoAsksFor: optional(c.also_asks_for, `${p}.also_asks_for`),
    })),
    checksText: optional(o.checks_text, `${path}.checks_text`),
    declared:
      declared === null
        ? null
        : { function: text(declared.function, `${path}.declared.function`), file: text(declared.file, `${path}.declared.file`), line: int(declared.line, `${path}.declared.line`), changed: declared.changed === true },
    reasons,
    reasonCount: o.reason_count === undefined ? reasons.length : int(o.reason_count, `${path}.reason_count`),
    reads: list(o.reads, `${path}.reads`).map((s, i) => parseStep(s, `${path}.reads[${String(i)}]`, handler)),
    opened: opened === null ? null : { text: text(opened.text, `${path}.opened.text`), file: text(opened.file, `${path}.opened.file`), line: int(opened.line, `${path}.opened.line`) },
    openByYou: mine === null ? null : { route: text(mine.route, `${path}.open_by_you.route`), reason: optional(mine.reason, `${path}.open_by_you.reason`) },
    steps: list(o.steps, `${path}.steps`).map((s, i) => parseStep(s, `${path}.steps[${String(i)}]`, handler)),
    tables: each(o.tables_written, `${path}.tables_written`, table),
    tablesByCheck: each(o.tables_written_by_check, `${path}.tables_written_by_check`, table),
    tablesComplete: o.tables_read_complete === true,
    tablesUnread: optional(o.tables_unread, `${path}.tables_unread`),
    asks: each(o.asks, `${path}.asks`, (a, p) => optional(a.text, `${p}.text`) ?? "").filter((x) => x !== ""),
    front: o.front === undefined || o.front === null ? null : parseFront(o.front, `${path}.front`),
  };
}

/** LoginAssumption is what a route's login check rests on. */
export interface LoginAssumption {
  id: string;
  text: string;
}

/** restsOn are the assumptions without which no check of the route holds:
 * none when one of its checks needs none. */
export function restsOn(c: LoginCheck): LoginAssumption[] {
  if (c.state !== "seen" || c.checks.some((x) => x.assumptions.length === 0)) return [];
  return c.checks[0]?.assumptions ?? [];
}

/** parseAssumed reads every route's answer for the assumptions its login
 * check rests on, by the route's id. */
export function parseAssumed(value: unknown): Map<string, LoginAssumption[]> {
  const out = new Map<string, LoginAssumption[]>();
  list(obj(value, "access").rows, "access.rows").forEach((r, i) => {
    const p = `access.rows[${String(i)}]`;
    const on = restsOn(parseLoginCheck(r, p));
    if (on.length > 0) out.set(text(obj(r, p).id, `${p}.id`), on);
  });
  return out;
}

/** AccessRow is one route of the whole list. */
export interface AccessRow extends LoginCheck {
  id: string;
  /** Its own among all rows: a route with several paths has a row for each. */
  key: string;
  /** False: what stands in front of path was not read. */
  pathKnown: boolean;
  /** The handler as the index names it, "" when it has no name. */
  handler: string;
  file: string;
  line: number;
}

export interface AccessReport {
  rows: AccessRow[];
  configError: string | null;
}

/** parseAccess reads the login checks of every route. */
export function parseAccess(value: unknown): AccessReport {
  const o = obj(value, "access");
  return {
    rows: each(o.rows, "access.rows", (r, p) => ({
      ...parseLoginCheck(r, p),
      id: text(r.id, `${p}.id`),
      key: optional(r.key, `${p}.key`) ?? text(r.id, `${p}.id`),
      pathKnown: r.path_known !== false,
      handler: optional(r.handler, `${p}.handler`) ?? "",
      file: text(r.file, `${p}.file`),
      line: int(r.line, `${p}.line`),
    })),
    configError: optional(o.config_error, "access.config_error"),
  };
}

/** LoginMark is one edit of access: in graphvein.yaml: a function that is a
 * login check, or a route opened on purpose, and the undo of each. */
export type LoginMark = { op: "mark" | "unmark"; function: string; file: string } | { op: "open"; route: string; reason: string } | { op: "close"; route: string };

/** MarkedRoute is a route whose answer a mark changes. */
export interface MarkedRoute {
  id: string;
  method: string;
  path: string;
  after: LoginState;
}

export interface MarkPreview {
  file: string;
  baseHash: string;
  text: string;
  diff: string;
  changes: MarkedRoute[];
}

export interface LoginClient {
  preview: (mark: LoginMark, options?: { signal?: AbortSignal }) => Promise<MarkPreview>;
  save: (p: MarkPreview) => Promise<void>;
  /** assumed are the routes whose login check rests on an assumption; the
   * list's own rows don't carry it. */
  assumed: (options?: { signal?: AbortSignal }) => Promise<Map<string, LoginAssumption[]>>;
}

export function parseMarkPreview(value: unknown): MarkPreview {
  const o = obj(value, "preview");
  return {
    file: text(o.file, "preview.file"),
    baseHash: text(o.base_hash, "preview.base_hash"),
    text: text(o.text, "preview.text"),
    diff: text(o.diff, "preview.diff"),
    changes: each(o.changes, "preview.changes", (c, p) => ({ id: text(c.id, `${p}.id`), method: text(c.method, `${p}.method`), path: text(c.path, `${p}.path`), after: parseState(c.after, `${p}.after`) })),
  };
}

/** EMPTY_HASH is the hash of a file without content. */
const EMPTY_HASH = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855";

export const httpLoginClient: LoginClient = {
  preview: async (mark, o) => parseMarkPreview(await fetchJSON("/api/v0/access/preview", { method: "POST", body: mark, ...o })),
  save: async (p) => {
    const now = obj(await fetchJSON("/api/v0/config"), "config");
    const headers = { "X-Graphvein-Token": text(now.token, "config.token") };
    // Without a graphvein.yaml the preview is made from an empty text and
    // names its hash; the edit asks for the hash that says there is no file.
    const base = p.baseHash === EMPTY_HASH && now.exists === false ? text(now.hash, "config.hash") : p.baseHash;
    const body = { base_hash: base, text: p.text };
    const step = obj(await fetchJSON("/api/v0/config", { method: "POST", body, headers }), "config");
    await fetchJSON("/api/v0/config", { method: "POST", body: { ...body, apply: true, result_hash: text(step.result_hash, "config.result_hash") }, headers });
  },
  assumed: async (o) => parseAssumed(await fetchJSON("/api/v0/access?state=seen", o)),
};
