// Types, guards and requests of the decision records (ADR 0138,
// docs/cli/serve.md "GET /api/v0/decisions"): the list, one record with its
// text, and the code named by most records. A record's text belongs to other
// people: it is carried as plain text and drawn by lib/recordText.

import {
  ApiFormatError,
  array,
  bool,
  count,
  getJSON,
  intOrNull,
  object,
  parseIde,
  parseIdeStatus,
  parseIndex,
  str,
  strOrNull,
  version,
  type IdeLink,
  type IdeStatus,
  type IndexRun,
  type JSONObject,
  type Signal,
} from "@/api/endpoints";

/** Field is one value a record states about itself; text is null when it was
 * not read, and reason says why. line is its line in file. */
export interface Field {
  text: string | null;
  label: string | null;
  file: string | null;
  line: number | null;
  row: string;
  reason: string | null;
}

export interface StatusField extends Field {
  /** Further lines of a status section. */
  more: string[];
  meaning: string | null;
  /** The graphvein.yaml entry the meaning comes from. */
  declared: { folder: string; line: number | null } | null;
}

export interface DateField extends Field {
  /** The date as 2026-12-27; null when it has another form. */
  day: string | null;
}

/** RecordRef is another record. */
export interface RecordRef {
  id: string;
  path: string;
  title: string;
}

export interface DecisionRecord {
  id: string;
  path: string;
  folder: string;
  number: string | null;
  title: Field;
  status: StatusField;
  status_group: string;
  date: DateField;
  replaced_by: RecordRef[];
  replaces: RecordRef[];
  amended_by: RecordRef[];
  amends: RecordRef[];
  /** What the record names by kind; missing counts names not found. */
  names: Record<string, number>;
  ide: IdeLink | null;
}

export interface DecisionFolder {
  folder: string;
  records: number;
  statuses: Record<string, number>;
}

export interface DecisionList {
  index: IndexRun | null;
  /** Null when known is false. */
  ide: IdeStatus | null;
  /** False when the last index run did not read records. */
  known: boolean;
  reason: string | null;
  folders: DecisionFolder[];
  total: number;
  records: DecisionRecord[];
  /** Files of record folders that are not in records. */
  leftOutTotal: number;
  reasons: Record<string, string>;
}

/** LeftOut is a file of a record folder that is not listed as a record. */
export interface LeftOut {
  path: string;
  reason: string;
}

export interface MentionTarget {
  id: string;
  label: string;
  file: string;
  line: number | null;
  ide: IdeLink | null;
}

/** Mention is something a record names, and what it leads to. */
export interface Mention {
  kind: string;
  written: string;
  line: number;
  provenance: string | null;
  confidence: number | null;
  assumption: string | null;
  reason: string | null;
  targets: MentionTarget[];
}

export interface RecordText {
  /** Null: the file is the one the index read. */
  state: string | null;
  text: string;
  truncated: boolean;
}

export interface DecisionDetail {
  index: IndexRun | null;
  ide: IdeStatus;
  record: DecisionRecord;
  /** Null from a server without the files. */
  text: RecordText | null;
  mentions: Mention[];
  /** Set when reading the names was cut short. */
  names_reason: string | null;
  assumptions: Record<string, string>;
  reasons: Record<string, string>;
}

export interface NamedCode extends MentionTarget {
  kind: string;
  records: number;
  inferred: number;
}

export interface NamedList {
  ide: IdeStatus | null;
  known: boolean;
  total: number;
  named: NamedCode[];
}

function optional(o: JSONObject, key: string, p: string): string | null {
  return o[key] === undefined ? null : strOrNull(o, key, p);
}

function optionalInt(o: JSONObject, key: string, p: string): number | null {
  return o[key] === undefined ? null : intOrNull(o, key, p);
}

function optionalNumber(o: JSONObject, key: string, p: string): number | null {
  const v = o[key];
  if (v === undefined || v === null) return null;
  if (typeof v !== "number") throw new ApiFormatError(`${p}.${key} is not a number`);
  return v;
}

function strings(v: unknown, p: string): string[] {
  if (v === undefined || v === null) return [];
  return array(v, p).map((x) => {
    if (typeof x !== "string") throw new ApiFormatError(`${p} holds a value that is not a string`);
    return x;
  });
}

function counts(v: unknown, p: string): Record<string, number> {
  const o = object(v, p);
  return Object.fromEntries(Object.keys(o).map((k) => [k, count(o, k, p)]));
}

function texts(v: unknown, p: string): Record<string, string> {
  const o = object(v, p);
  return Object.fromEntries(Object.keys(o).map((k) => [k, str(o, k, p)]));
}

function field(o: JSONObject, p: string): Field {
  return { text: optional(o, "text", p), label: optional(o, "label", p), file: optional(o, "file", p), line: optionalInt(o, "line", p), row: str(o, "row", p), reason: optional(o, "reason", p) };
}

function refs(v: unknown, p: string): RecordRef[] {
  if (v === undefined || v === null) return [];
  return array(v, p).map((x) => {
    const o = object(x, p);
    return { id: str(o, "id", p), path: str(o, "path", p), title: str(o, "title", p) };
  });
}

function record(v: unknown, p: string): DecisionRecord {
  const o = object(v, p);
  const status = object(o.status, `${p}.status`);
  const date = object(o.date, `${p}.date`);
  const declared = status.declared === undefined || status.declared === null ? null : object(status.declared, `${p}.status.declared`);
  return {
    id: str(o, "id", p),
    path: str(o, "path", p),
    folder: str(o, "folder", p),
    number: optional(o, "number", p),
    title: field(object(o.title, `${p}.title`), `${p}.title`),
    status: {
      ...field(status, `${p}.status`),
      more: strings(status.more, `${p}.status.more`),
      meaning: optional(status, "meaning", `${p}.status`),
      declared: declared === null ? null : { folder: str(declared, "folder", p), line: optionalInt(declared, "line", p) },
    },
    status_group: str(o, "status_group", p),
    date: { ...field(date, `${p}.date`), day: optional(date, "day", `${p}.date`) },
    replaced_by: refs(o.replaced_by, `${p}.replaced_by`),
    replaces: refs(o.replaces, `${p}.replaces`),
    amended_by: refs(o.amended_by, `${p}.amended_by`),
    amends: refs(o.amends, `${p}.amends`),
    names: counts(o.names, `${p}.names`),
    ide: parseIde(o.ide, `${p}.ide`),
  };
}

function ideOrNull(v: unknown, p: string): IdeStatus | null {
  return v === undefined || v === null ? null : parseIdeStatus(v, p);
}

function target(o: JSONObject, p: string): MentionTarget {
  return { id: str(o, "id", p), label: str(o, "label", p), file: str(o, "file", p), line: optionalInt(o, "line", p), ide: parseIde(o.ide, `${p}.ide`) };
}

/** parseDecisions checks a GET /api/v0/decisions body. */
export function parseDecisions(value: unknown): DecisionList {
  const p = "decisions";
  const o = object(value, p);
  version(o, p);
  return {
    index: parseIndex(o.index, `${p}.index`),
    ide: ideOrNull(o.ide, `${p}.ide`),
    known: bool(o, "known", p),
    reason: strOrNull(o, "reason", p),
    folders: array(o.folders, `${p}.folders`).map((f) => {
      const fo = object(f, `${p}.folders`);
      return { folder: str(fo, "folder", p), records: count(fo, "records", p), statuses: counts(fo.statuses, `${p}.folders.statuses`) };
    }),
    total: count(o, "total", p),
    leftOutTotal: count(o, "left_out_total", p),
    records: array(o.records, `${p}.records`).map((r, i) => record(r, `${p}.records[${String(i)}]`)),
    reasons: texts(o.reasons, `${p}.reasons`),
  };
}

/** parseLeftOut checks a GET /api/v0/decisions?left_out=true body. */
export function parseLeftOut(value: unknown): LeftOut[] {
  const p = "left_out";
  const o = object(value, p);
  version(o, p);
  return array(o.left_out, p).map((x) => {
    const l = object(x, p);
    return { path: str(l, "path", p), reason: str(l, "reason", p) };
  });
}

/** parseDecision checks a GET /api/v0/decision body. */
export function parseDecision(value: unknown): DecisionDetail {
  const p = "decision";
  const o = object(value, p);
  version(o, p);
  const t = o.text === undefined || o.text === null ? null : object(o.text, `${p}.text`);
  return {
    index: parseIndex(o.index, `${p}.index`),
    ide: parseIdeStatus(o.ide, `${p}.ide`),
    record: record(o.record, `${p}.record`),
    text: t === null ? null : { state: optional(t, "state", `${p}.text`), text: str(t, "text", `${p}.text`), truncated: t.truncated === true },
    mentions: array(o.mentions, `${p}.mentions`).map((m, i) => {
      const at = `${p}.mentions[${String(i)}]`;
      const mo = object(m, at);
      return {
        kind: str(mo, "kind", at),
        written: str(mo, "written", at),
        line: count(mo, "line", at),
        provenance: optional(mo, "provenance", at),
        confidence: optionalNumber(mo, "confidence", at),
        assumption: optional(mo, "assumption", at),
        reason: optional(mo, "reason", at),
        targets: array(mo.targets, `${at}.targets`).map((x) => target(object(x, `${at}.targets`), `${at}.targets`)),
      };
    }),
    names_reason: optional(o, "names_reason", p),
    assumptions: texts(o.assumptions, `${p}.assumptions`),
    reasons: texts(o.reasons, `${p}.reasons`),
  };
}

/** parseNamed checks a GET /api/v0/decisions/named body. */
export function parseNamed(value: unknown): NamedList {
  const p = "named";
  const o = object(value, p);
  version(o, p);
  return {
    ide: ideOrNull(o.ide, `${p}.ide`),
    known: bool(o, "known", p),
    total: count(o, "total", p),
    named: array(o.named, `${p}.named`).map((x) => {
      const no = object(x, `${p}.named`);
      return { ...target(no, `${p}.named`), kind: str(no, "kind", p), records: count(no, "records", p), inferred: count(no, "inferred", p) };
    }),
  };
}

/** PAGE is the number of records one request asks for (the server's most). */
const PAGE = 2000;

/** ListParams choose records: all of them, or those that name a file (its
 * path) or a node (its identity). limit 1 asks for the counts only. */
export interface ListParams {
  names?: string;
  limit?: number;
  editor?: string;
}

function listPath(p: ListParams, limit: number, offset: number): string {
  const q = [`limit=${String(limit)}`];
  if (offset > 0) q.push(`offset=${String(offset)}`);
  if (p.names !== undefined) q.push(`names=${encodeURIComponent(p.names)}`);
  if (p.editor !== undefined) q.push(`editor=${encodeURIComponent(p.editor)}`);
  return `/api/v0/decisions?${q.join("&")}`;
}

/** DecisionsClient is what the section requests; tests pass their own. */
export interface DecisionsClient {
  /** Every record chosen, or the first p.limit of them. */
  list: (p: ListParams, o: Signal) => Promise<DecisionList>;
  one: (path: string, editor: string | undefined, o: Signal) => Promise<DecisionDetail>;
  named: (editor: string | undefined, o: Signal) => Promise<NamedList>;
  /** Every file of a record folder that is not listed as a record. */
  leftOut: (o: Signal) => Promise<LeftOut[]>;
}

const withEditorParam = (editor: string | undefined) => (editor === undefined ? "" : `&editor=${encodeURIComponent(editor)}`);

export const httpDecisionsClient: DecisionsClient = {
  list: async (p, o) => {
    const first = await getJSON(listPath(p, p.limit ?? PAGE, 0), parseDecisions, o);
    if (p.limit !== undefined) return first;
    while (first.records.length < first.total) {
      const next = await getJSON(listPath(p, PAGE, first.records.length), parseDecisions, o);
      // A new index run between two pages, or a server that gives no more:
      // what is here is shown with the counts it has.
      if (next.records.length === 0 || next.index?.finished_at !== first.index?.finished_at) break;
      first.records.push(...next.records);
      Object.assign(first.reasons, next.reasons);
    }
    return first;
  },
  one: (path, editor, o) => getJSON(`/api/v0/decision?path=${encodeURIComponent(path)}&text=1${withEditorParam(editor)}`, parseDecision, o),
  named: (editor, o) => getJSON(`/api/v0/decisions/named?limit=8${withEditorParam(editor)}`, parseNamed, o),
  leftOut: async (o) => {
    const all: LeftOut[] = [];
    for (;;) {
      const next = await getJSON(`/api/v0/decisions?left_out=true&limit=${String(PAGE)}&offset=${String(all.length)}`, parseLeftOut, o);
      all.push(...next);
      if (next.length < PAGE) return all;
    }
  },
};
