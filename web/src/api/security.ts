// Types, guard and requests of the security overview (ADR 0142,
// docs/cli/serve.md "GET /api/v0/security"): counts per kind, the places of
// passwords and tokens, outside systems, published ports, routes without a
// caller, and what to look at first. The
// answer names a value and its place; it never holds the value.

import { array, bool, count, getJSON, object, parseIde, parseIdeStatus, parseIndex, str, strOrNull, type IdeLink, type IdeStatus, type IndexRun, type JSONObject, type Signal } from "@/api/endpoints";
import { parseAccess, type AccessReport } from "@/api/loginCheck";

export const SECURITY_PATH = "/api/v0/security";

/** Inferred is the mark of a row that rests on an assumption. */
export interface Inferred {
  confidence: number;
  /** The id of its text in the kind's assumptions. */
  assumption: string;
}

/** FirstEntry is one cause in "What to look at first". */
export interface FirstEntry {
  id: string;
  /** The place in the server's fixed order; it is no rating. */
  step: number;
  kind: string;
  title: string;
  detail: string;
  /** The rows it stands for: row keys, or the ids of routes. */
  keys: string[];
  inferred: Inferred | null;
  notes: string[];
}

export interface SharedNote {
  id: string;
  text: string;
  count: number;
}

export interface SecurityAssumption extends SharedNote {
  confidence: number;
  /** Right of judged places on public repositories held what the row says. */
  right: number;
  judged: number;
}

export interface LeftOut {
  cause: string;
  count: number;
  text: string;
  files: string[];
}

export interface PasswordRow {
  key: string;
  group: string;
  file: string;
  line: number;
  name: string;
  form: string;
  service: string | null;
  setting: string | null;
  notes: string[];
  toReplace: boolean;
  publicByDesign: boolean;
  inferred: Inferred | null;
  /** The file for the source endpoint, "" when its lines can't be shown. */
  source: string;
  ide: IdeLink | null;
}

export interface PortRow {
  key: string;
  group: string;
  file: string;
  line: number;
  service: string;
  image: string;
  built: boolean;
  imageFile: string | null;
  published: string;
  target: string;
  protocol: string;
  chosen: boolean;
  opened: string;
  address: string | null;
  defaults: string[];
  unset: string[];
  notes: string[];
  source: string;
  ide: IdeLink | null;
}

/** Encryption is what the scheme of a call's address says. */
export type Encryption = "encrypted" | "not_encrypted" | "mixed" | "not_known";

/** OutsidePlace is one call to an outside system. */
export interface OutsidePlace {
  file: string;
  line: number;
  client: string | null;
  method: string | null;
  path: string | null;
  origin: string | null;
  encryption: Encryption;
  /** What an inferred call rests on, with its real names. */
  why: string | null;
  /** Where the value of a variable stands: file:line. */
  from: string | null;
  /** The class that hands the address to its base class. */
  className: string | null;
  /** The stored call, or the class that hands the address on: its lines can be
   * shown; null when there is none. */
  node: string | null;
  /** The file, for a call that is no stored node. */
  source: string;
  inferred: Inferred | null;
  ide: IdeLink | null;
}

export interface OutsideRow {
  key: string;
  group: string;
  host: string;
  encryption: Encryption;
  notEncryptedCalls: number;
  notKnownCalls: number;
  file: string;
  line: number;
  places: OutsidePlace[];
  routes: { id: string; method: string; path: string }[];
  /** False: other routes may lead to it, because their code was not followed. */
  routesKnown: boolean;
  notes: string[];
  inferred: Inferred | null;
  ide: IdeLink | null;
}

/** OutsideCall is a call whose address could not be read. */
export interface OutsideCall {
  key: string;
  group: string;
  file: string;
  line: number;
  client: string | null;
  method: string | null;
  path: string | null;
  helper: boolean;
  className: string | null;
  /** The stored call, whose lines can be shown; null when there is none. */
  node: string | null;
  /** The file, for a call that is no stored node. */
  source: string;
  ide: IdeLink | null;
}

export interface UncalledRow {
  /** The route's id. */
  key: string;
  method: string;
  path: string;
  file: string;
  line: number;
  verdict: string;
  /** True for "no caller found" only. */
  known: boolean;
  possibleCallers: number;
  notes: string[];
  ide: IdeLink | null;
}

export interface LoginNumbers {
  noneSeen: number;
  notKnown: number;
  seen: number;
  declared: number;
  /** Parts of noneSeen. */
  openOnPurpose: number;
  onlyBehind: number;
  writes: number;
  /** False: some code was not read, so more may write. */
  writesComplete: boolean;
}

/** KindHead is what every kind says about itself. */
export interface KindHead {
  count: number;
  notKnown: number;
  toReplace: number;
  publicByDesign: number;
  /** The line under the count. */
  text: string;
  about: string;
  groups: Record<string, number>;
  leftOut: LeftOut[];
  notes: SharedNote[];
  assumptions: SecurityAssumption[];
}

export interface SecurityOverview {
  index: IndexRun | null;
  /** False when the index does not hold these facts; reason says why. */
  known: boolean;
  reason: string | null;
  files: number;
  configError: string | null;
  ide: IdeStatus | null;
  first: FirstEntry[];
  /** The number of causes that first leaves out. */
  firstMore: number;
  /** A kind the server does not send is null, never a count of zero. */
  login: (KindHead & { numbers: LoginNumbers }) | null;
  passwords: (KindHead & { rows: PasswordRow[] }) | null;
  ports: (KindHead & { rows: PortRow[] }) | null;
  outside: (KindHead & { rows: OutsideRow[]; callsNotKnown: OutsideCall[] }) | null;
  uncalled: (KindHead & { rows: UncalledRow[] }) | null;
}

const each = <T>(v: unknown, path: string, read: (o: JSONObject, p: string) => T): T[] =>
  v === undefined || v === null
    ? []
    : array(v, path).map((x, i) => {
        const p = `${path}[${String(i)}]`;
        return read(object(x, p), p);
      });
const texts = (v: unknown, path: string): string[] => (v === undefined || v === null ? [] : array(v, path).filter((x): x is string => typeof x === "string"));
const optional = (o: JSONObject, key: string, path: string): string | null => {
  if (o[key] === undefined) return null;
  const v = strOrNull(o, key, path);
  return v === "" ? null : v;
};
const number = (o: JSONObject, key: string, path: string): number => (o[key] === undefined ? 0 : count(o, key, path));
const decimal = (v: unknown): number => (typeof v === "number" ? v : 0);

function parseInferred(o: JSONObject, p: string): Inferred | null {
  return o.provenance === "inferred" ? { confidence: decimal(o.confidence), assumption: str(o, "assumption", p) } : null;
}

const note = (o: JSONObject, p: string): SharedNote => ({ id: str(o, "id", p), text: str(o, "text", p), count: count(o, "count", p) });

function parseHead(o: JSONObject, p: string): KindHead {
  const read = object(o.read, `${p}.read`);
  const groups = o.groups === undefined || o.groups === null ? {} : object(o.groups, `${p}.groups`);
  return {
    count: count(o, "count", p),
    notKnown: number(o, "not_known", p),
    toReplace: number(o, "to_replace", p),
    publicByDesign: number(o, "public_by_design", p),
    text: str(o, "text", p),
    about: optional(o, "about", p) ?? "",
    groups: Object.fromEntries(Object.entries(groups).map(([k, v]) => [k, decimal(v)])),
    leftOut: each(read.left_out, `${p}.read.left_out`, (l, q) => ({ cause: str(l, "cause", q), count: count(l, "count", q), text: str(l, "text", q), files: texts(l.files, `${q}.files`) })),
    notes: each(o.notes, `${p}.notes`, note),
    assumptions: each(o.assumptions, `${p}.assumptions`, (a, q) => ({ ...note(a, q), confidence: decimal(a.confidence), right: count(a, "right", q), judged: count(a, "judged", q) })),
  };
}

const passwordRow = (o: JSONObject, p: string): PasswordRow => ({
  key: str(o, "key", p),
  group: str(o, "group", p),
  file: str(o, "file", p),
  line: count(o, "line", p),
  name: str(o, "name", p),
  form: str(o, "form", p),
  service: optional(o, "service", p),
  setting: optional(o, "setting", p),
  notes: texts(o.notes, `${p}.notes`),
  toReplace: o.to_replace === true,
  publicByDesign: o.public_by_design === true,
  inferred: parseInferred(o, p),
  source: optional(o, "source", p) ?? "",
  ide: parseIde(o.ide, `${p}.ide`),
});

const portRow = (o: JSONObject, p: string): PortRow => ({
  key: str(o, "key", p),
  group: str(o, "group", p),
  file: str(o, "file", p),
  line: count(o, "line", p),
  service: str(o, "service", p),
  image: str(o, "image", p),
  built: o.built_here === true,
  imageFile: optional(o, "image_file", p),
  published: str(o, "published", p),
  target: str(o, "target", p),
  protocol: str(o, "protocol", p),
  chosen: o.chosen_by_docker === true,
  opened: str(o, "opened", p),
  address: optional(o, "address", p),
  defaults: texts(o.defaults, `${p}.defaults`),
  unset: texts(o.unset, `${p}.unset`),
  notes: texts(o.notes, `${p}.notes`),
  source: optional(o, "source", p) ?? "",
  ide: parseIde(o.ide, `${p}.ide`),
});

const ENCRYPTIONS: readonly Encryption[] = ["encrypted", "not_encrypted", "mixed"];

/** A word this page doesn't know is not known, never encrypted. */
const encryption = (v: unknown): Encryption => ENCRYPTIONS.find((e) => e === v) ?? "not_known";

const outsidePlace = (o: JSONObject, p: string): OutsidePlace => ({
  file: str(o, "file", p),
  line: count(o, "line", p),
  client: optional(o, "client", p),
  method: optional(o, "method", p),
  path: optional(o, "path", p),
  origin: optional(o, "origin", p),
  encryption: encryption(o.encryption),
  why: optional(o, "why", p),
  from: optional(o, "from", p),
  className: optional(o, "class", p),
  node: optional(o, "id", p) ?? optional(o, "node", p),
  source: optional(o, "source", p) ?? "",
  inferred: parseInferred(o, p),
  ide: parseIde(o.ide, `${p}.ide`),
});

const outsideRow = (o: JSONObject, p: string): OutsideRow => ({
  key: str(o, "key", p),
  group: str(o, "group", p),
  host: str(o, "host", p),
  encryption: encryption(o.encryption),
  notEncryptedCalls: number(o, "not_encrypted_calls", p),
  notKnownCalls: number(o, "not_known_calls", p),
  file: str(o, "file", p),
  line: count(o, "line", p),
  places: each(o.places, `${p}.places`, outsidePlace),
  routes: each(o.routes, `${p}.routes`, (r, q) => ({ id: str(r, "id", q), method: str(r, "method", q), path: str(r, "path", q) })),
  routesKnown: o.routes_known === true,
  notes: texts(o.notes, `${p}.notes`),
  inferred: parseInferred(o, p),
  ide: parseIde(o.ide, `${p}.ide`),
});

const outsideCall = (o: JSONObject, p: string): OutsideCall => ({
  key: str(o, "key", p),
  group: str(o, "group", p),
  file: str(o, "file", p),
  line: count(o, "line", p),
  client: optional(o, "client", p),
  method: optional(o, "method", p),
  path: optional(o, "path", p),
  helper: o.helper === true,
  className: optional(o, "class", p),
  node: optional(o, "id", p) ?? optional(o, "node", p),
  source: optional(o, "source", p) ?? "",
  ide: parseIde(o.ide, `${p}.ide`),
});

const uncalledRow = (o: JSONObject, p: string): UncalledRow => ({
  key: str(o, "key", p),
  method: str(o, "method", p),
  path: str(o, "path", p),
  file: str(o, "file", p),
  line: count(o, "line", p),
  verdict: str(o, "verdict", p),
  known: o.known === true,
  possibleCallers: number(o, "possible_caller_count", p),
  notes: texts(o.notes, `${p}.notes`),
  ide: parseIde(o.ide, `${p}.ide`),
});

function parseNumbers(v: unknown, p: string): LoginNumbers {
  const o = object(v, p);
  return {
    noneSeen: count(o, "none_seen", p),
    notKnown: count(o, "not_known", p),
    seen: count(o, "seen", p),
    declared: count(o, "declared", p),
    openOnPurpose: count(o, "open_on_purpose", p),
    onlyBehind: count(o, "only_behind_checks", p),
    writes: count(o, "writes", p),
    writesComplete: bool(o, "writes_complete", p),
  };
}

export function parseSecurity(value: unknown): SecurityOverview {
  const o = object(value, "security");
  const kinds = new Map(each(o.kinds, "security.kinds", (k, p) => [str(k, "kind", p), { k, p }] as const));
  const login = kinds.get("login_checks");
  const passwords = kinds.get("passwords");
  const ports = kinds.get("ports");
  const outside = kinds.get("outside_systems");
  const uncalled = kinds.get("uncalled_routes");
  return {
    index: parseIndex(o.index, "security.index"),
    known: bool(o, "known", "security"),
    reason: strOrNull(o, "reason", "security"),
    files: count(o, "files", "security"),
    configError: optional(o, "config_error", "security"),
    ide: o.ide === undefined || o.ide === null ? null : parseIdeStatus(o.ide, "security.ide"),
    first: each(o.first, "security.first", (e, p) => ({
      id: str(e, "id", p),
      step: count(e, "step", p),
      kind: str(e, "kind", p),
      title: str(e, "title", p),
      detail: str(e, "detail", p),
      keys: texts(e.keys, `${p}.keys`),
      inferred: parseInferred(e, p),
      notes: texts(e.notes, `${p}.notes`),
    })),
    firstMore: count(o, "first_more", "security"),
    login: login === undefined ? null : { ...parseHead(login.k, login.p), numbers: parseNumbers(login.k.login, `${login.p}.login`) },
    passwords: passwords === undefined ? null : { ...parseHead(passwords.k, passwords.p), rows: each(passwords.k.rows, `${passwords.p}.rows`, passwordRow) },
    ports: ports === undefined ? null : { ...parseHead(ports.k, ports.p), rows: each(ports.k.rows, `${ports.p}.rows`, portRow) },
    outside: outside === undefined ? null : { ...parseHead(outside.k, outside.p), rows: each(outside.k.rows, `${outside.p}.rows`, outsideRow), callsNotKnown: each(outside.k.calls_not_known, `${outside.p}.calls_not_known`, outsideCall) },
    uncalled: uncalled === undefined ? null : { ...parseHead(uncalled.k, uncalled.p), rows: each(uncalled.k.rows, `${uncalled.p}.rows`, uncalledRow) },
  };
}

export interface SecurityClient {
  /** tests lists the rows of test files too. */
  overview: (q: { tests?: boolean; editor?: string }, options: Signal) => Promise<SecurityOverview>;
  access: (options: Signal) => Promise<AccessReport>;
}

export function securityPath(q: Record<string, string | undefined>): string {
  const p = new URLSearchParams(Object.entries(q).filter((e): e is [string, string] => e[1] !== undefined));
  const s = p.toString();
  return s === "" ? SECURITY_PATH : `${SECURITY_PATH}?${s}`;
}

export const httpSecurityClient: SecurityClient = {
  overview: ({ tests, editor }, o) => getJSON(securityPath({ tests: tests === true ? "true" : undefined, editor }), parseSecurity, o),
  access: (o) => getJSON("/api/v0/access", parseAccess, o),
};
