// Types, guard and requests of "Help Graphvein read more" (docs/cli/serve.md
// "GET /api/v0/questions", claim contract help-read-more, ADR 0108): the
// questions of the couldn't-read page, one answer's preview, and the
// confirm through the guarded edits (POST /api/v0/config for
// graphvein.yaml, POST /api/v0/ignore for .graphveinignore).

import { fetchJSON } from "@/api/client";
import { ApiFormatError, array, bool, getJSON, intOrNull, object, str, strOrNull, version, type JSONObject, type Signal } from "@/api/endpoints";

export type KindId = "route_prefix" | "client_wrapper" | "env_base" | "unplaced_outbound" | "ignore_folder";

export interface Kind {
  id: KindId;
  label: string;
  file: string;
  key: string;
  applies: string;
  preview: "exact" | "estimated";
  assumption: string;
  unit: "reads_more" | "left_out";
  wired: boolean;
  count: number;
}

export interface Evidence {
  file: string;
  line: number | null;
  text: string;
}

export interface Preset {
  id: string;
  value: string;
  label: string;
  source: string;
  environment: string | null;
  count: number;
  evidence: Evidence[];
  gain: number | null;
}

export interface Hidden {
  key: string;
  file: string;
  line: number;
  text: string;
}

export interface Question {
  kind: KindId;
  key: string;
  question: string;
  evidence: Evidence[];
  records: number;
  /** hint: one plain sentence; example and result: a value from this
   * repository and what it gives; more: the technical rule (tooltip). */
  answer: { form: string; hint: string; example: string; result: string; more: string; other: boolean };
  presets: Preset[];
  hidden: Hidden[];
  gain: { unit: string; total: number; method: string; parts: Record<string, number> };
  declared: { value: string; line: number; used: boolean; reason: string | null } | null;
  depends_on: string[];
  notes: string[];
  /** suggested is the one route an unplaced call's path matches (a
   * suggestion, never a link), as routes are shown; null when none. */
  suggested: Suggested | null;
}

/** Suggested is a suggested target route: its identity (for the link),
 * method, shown path, file, line and the whole in words. */
export interface Suggested {
  route: string;
  method: string;
  path: string;
  file: string;
  line: number;
  text: string;
}

export interface EnvValue {
  environment: string;
  label: string;
  example: boolean;
  file: string;
  line: number;
  value: string | null;
  hidden: string | null;
  kind: string;
}

export interface EnvRow {
  key: string;
  why: string;
  values: EnvValue[];
  used_by: number;
}

export interface EnvFile {
  file: string;
  environment: string;
  label: string;
  example: boolean;
  state: string;
  keys: number;
  not_listed: number;
}

export interface QuestionsAnswer {
  repository: string;
  available: boolean;
  reason: string | null;
  config_error: string | null;
  kinds: Kind[];
  gain: { reads_more: number; left_out: number };
  questions: { total: number; truncated: boolean; items: Question[] };
  environments: { files: EnvFile[]; rows: EnvRow[]; use: string };
  settings: { state: string; changed_keys: string[] } | null;
}

const KIND_IDS: readonly KindId[] = ["route_prefix", "client_wrapper", "env_base", "unplaced_outbound", "ignore_folder"];

function kindId(v: string, p: string): KindId {
  const k = KIND_IDS.find((x) => x === v);
  if (k === undefined) throw new ApiFormatError(`${p} is not a known kind`);
  return k;
}

function num(o: JSONObject, key: string, p: string): number {
  const v = o[key];
  if (typeof v !== "number") throw new ApiFormatError(`${p}.${key} is not a number`);
  return v;
}

function strings(v: unknown, p: string): string[] {
  return array(v, p).map((x, i) => {
    if (typeof x !== "string") throw new ApiFormatError(`${p}[${String(i)}] is not a string`);
    return x;
  });
}

function counts(v: unknown, p: string): Record<string, number> {
  const o = object(v, p);
  const out: Record<string, number> = {};
  for (const k of Object.keys(o)) out[k] = num(o, k, p);
  return out;
}

function evidence(v: unknown, p: string): Evidence[] {
  return array(v, p).map((e, i) => {
    const at = `${p}[${String(i)}]`;
    const o = object(e, at);
    return { file: str(o, "file", at), line: intOrNull(o, "line", at), text: str(o, "text", at) };
  });
}

function parseQuestion(v: unknown, p: string): Question {
  const o = object(v, p);
  const a = object(o.answer, `${p}.answer`);
  const g = object(o.gain, `${p}.gain`);
  const d = o.declared === null ? null : object(o.declared, `${p}.declared`);
  return {
    kind: kindId(str(o, "kind", p), `${p}.kind`),
    key: str(o, "key", p),
    question: str(o, "question", p),
    evidence: evidence(o.evidence, `${p}.evidence`),
    records: num(o, "records", p),
    answer: { form: str(a, "form", p), hint: str(a, "hint", p), example: str(a, "example", p), result: str(a, "result", p), more: str(a, "more", p), other: bool(a, "other", p) },
    presets: array(o.presets, `${p}.presets`).map((x, i) => {
      const at = `${p}.presets[${String(i)}]`;
      const po = object(x, at);
      return {
        id: str(po, "id", at),
        value: str(po, "value", at),
        label: str(po, "label", at),
        source: str(po, "source", at),
        environment: typeof po.environment === "string" ? po.environment : null,
        count: num(po, "count", at),
        evidence: evidence(po.evidence, `${at}.evidence`),
        gain: intOrNull(po, "gain", at),
      };
    }),
    hidden: array(o.hidden, `${p}.hidden`).map((x, i) => {
      const at = `${p}.hidden[${String(i)}]`;
      const ho = object(x, at);
      return { key: str(ho, "key", at), file: str(ho, "file", at), line: num(ho, "line", at), text: str(ho, "text", at) };
    }),
    gain: { unit: str(g, "unit", p), total: num(g, "total", p), method: str(g, "method", p), parts: counts(g.parts, `${p}.gain.parts`) },
    declared: d === null ? null : { value: str(d, "value", p), line: num(d, "line", p), used: bool(d, "used", p), reason: strOrNull(d, "reason", p) },
    depends_on: strings(o.depends_on, `${p}.depends_on`),
    notes: strings(o.notes, `${p}.notes`),
    suggested: suggested(o.suggested, `${p}.suggested`),
  };
}

function suggested(value: unknown, p: string): Suggested | null {
  // An older server sends no field: no suggestion shown.
  if (value === undefined || value === null) return null;
  const o = object(value, p);
  return { route: str(o, "route", p), method: str(o, "method", p), path: str(o, "path", p), file: str(o, "file", p), line: num(o, "line", p), text: str(o, "text", p) };
}

/** parseQuestions checks a GET /api/v0/questions body. */
export function parseQuestions(value: unknown): QuestionsAnswer {
  const p = "questions";
  const o = object(value, p);
  version(o, p);
  const q = object(o.questions, `${p}.questions`);
  const env = object(o.environments, `${p}.environments`);
  const gain = object(o.gain, `${p}.gain`);
  const settings = o.settings === null || o.settings === undefined ? null : object(o.settings, `${p}.settings`);
  return {
    repository: str(o, "repository", p),
    available: bool(o, "available", p),
    reason: strOrNull(o, "reason", p),
    config_error: strOrNull(o, "config_error", p),
    kinds: array(o.kinds, `${p}.kinds`).map((k, i) => {
      const at = `${p}.kinds[${String(i)}]`;
      const ko = object(k, at);
      const unit = str(ko, "unit", at);
      return {
        id: kindId(str(ko, "id", at), at),
        label: str(ko, "label", at),
        file: str(ko, "file", at),
        key: str(ko, "key", at),
        applies: str(ko, "applies", at),
        preview: str(ko, "preview", at) === "exact" ? "exact" : "estimated",
        assumption: str(ko, "assumption", at),
        unit: unit === "left_out" ? "left_out" : "reads_more",
        wired: bool(ko, "wired", at),
        count: num(ko, "count", at),
      };
    }),
    gain: { reads_more: num(gain, "reads_more", p), left_out: num(gain, "left_out", p) },
    questions: { total: num(q, "total", p), truncated: bool(q, "truncated", p), items: array(q.items, `${p}.questions.items`).map((x, i) => parseQuestion(x, `${p}.questions.items[${String(i)}]`)) },
    environments: {
      use: str(env, "use", p),
      files: array(env.files, `${p}.environments.files`).map((f, i) => {
        const at = `${p}.environments.files[${String(i)}]`;
        const fo = object(f, at);
        return { file: str(fo, "file", at), environment: str(fo, "environment", at), label: str(fo, "label", at), example: bool(fo, "example", at), state: str(fo, "state", at), keys: num(fo, "keys", at), not_listed: num(fo, "not_listed", at) };
      }),
      rows: array(env.rows, `${p}.environments.rows`).map((r, i) => {
        const at = `${p}.environments.rows[${String(i)}]`;
        const ro = object(r, at);
        return {
          key: str(ro, "key", at),
          why: str(ro, "why", at),
          used_by: num(ro, "used_by", at),
          values: array(ro.values, `${at}.values`).map((v, j) => {
            const vat = `${at}.values[${String(j)}]`;
            const vo = object(v, vat);
            return { environment: str(vo, "environment", vat), label: str(vo, "label", vat), example: bool(vo, "example", vat), file: str(vo, "file", vat), line: num(vo, "line", vat), value: strOrNull(vo, "value", vat), hidden: strOrNull(vo, "hidden", vat), kind: str(vo, "kind", vat) };
          }),
        };
      }),
    },
    settings: settings === null ? null : { state: str(settings, "state", p), changed_keys: strings(settings.changed_keys, `${p}.settings.changed_keys`) },
  };
}

export const QUESTIONS_PATH = "/api/v0/questions";

export type QuestionsFetcher = (options: Signal) => Promise<QuestionsAnswer>;

export const fetchQuestions: QuestionsFetcher = (o) => getJSON(`${QUESTIONS_PATH}?limit=500`, parseQuestions, o);

/** PreviewItem is one record or link an answer changes. */
export interface PreviewItem {
  change: string;
  record: string;
  name: string;
  file: string;
  line: number | null;
  before: { status: string; confidence: number | null } | null;
  after: { status: string; confidence: number | null; assumes: string[] } | null;
}

export interface Preview {
  kind: KindId;
  key: string;
  value: string;
  source: "preset" | "other" | "remove";
  in_index: boolean;
  note: string | null;
  refused: string | null;
  file: string;
  base_hash: string;
  text: string | null;
  diff: string;
  class: string;
  summary: Record<string, number>;
  items: { total: number; items: PreviewItem[] };
  checks: string[];
  not_checked: string[];
}

function linkState(v: unknown, p: string): { status: string; confidence: number | null; assumes: string[] } | null {
  if (v === null || v === undefined) return null;
  const o = object(v, p);
  return { status: str(o, "status", p), confidence: typeof o.confidence === "number" ? o.confidence : null, assumes: strings(o.assumes ?? [], `${p}.assumes`) };
}

function sourceOf(v: string): "preset" | "other" | "remove" {
  return v === "preset" || v === "remove" ? v : "other";
}

export function parsePreview(value: unknown): Preview {
  const p = "preview";
  const o = object(value, p);
  version(o, p);
  const items = object(o.items, `${p}.items`);
  return {
    kind: kindId(str(o, "kind", p), p),
    key: str(o, "key", p),
    value: str(o, "value", p),
    source: sourceOf(str(o, "source", p)),
    in_index: bool(o, "in_index", p),
    note: strOrNull(o, "note", p),
    refused: strOrNull(o, "refused", p),
    file: str(o, "file", p),
    base_hash: str(o, "base_hash", p),
    text: strOrNull(o, "text", p),
    diff: str(o, "diff", p),
    class: str(o, "class", p),
    summary: counts(o.summary, `${p}.summary`),
    items: {
      total: num(items, "total", p),
      items: array(items.items, `${p}.items.items`).map((x, i) => {
        const at = `${p}.items.items[${String(i)}]`;
        const io = object(x, at);
        return { change: str(io, "change", at), record: str(io, "record", at), name: str(io, "name", at), file: str(io, "file", at), line: intOrNull(io, "line", at), before: linkState(io.before, `${at}.before`), after: linkState(io.after, `${at}.after`) };
      }),
    },
    checks: strings(o.checks, `${p}.checks`),
    not_checked: strings(o.not_checked, `${p}.not_checked`),
  };
}

/** AnswerRequest is a preset id or a typed value. */
export type AnswerRequest = { kind: KindId; key: string } & ({ preset: string } | { value: string; environment?: string } | { action: "remove" });

/** QuestionsClient previews and confirms answers; tests pass their own. */
export interface QuestionsClient {
  preview: (a: AnswerRequest, options: Signal) => Promise<Preview>;
  /** confirm writes the previewed text through the file's guarded edit
   * (a preview of the edit, then the apply with its result hash). */
  confirm: (p: Preview) => Promise<{ reindex_needed: boolean }>;
}

interface EditStep {
  result_hash: string;
  reindex_needed: boolean;
}

function editStep(v: unknown): EditStep {
  const o = object(v, "edit");
  return { result_hash: str(o, "result_hash", "edit"), reindex_needed: bool(o, "reindex_needed", "edit") };
}

export const httpQuestionsClient: QuestionsClient = {
  preview: async (a, o) => parsePreview(await fetchJSON("/api/v0/questions/preview", { method: "POST", body: a, ...o })),
  confirm: async (p) => {
    if (p.text === null) throw new ApiFormatError("nothing to confirm");
    const cfg = object(await fetchJSON("/api/v0/config"), "config");
    const token = str(cfg, "token", "config");
    const path = p.file === ".graphveinignore" ? "/api/v0/ignore" : "/api/v0/config";
    const headers = { "X-Graphvein-Token": token };
    const first = editStep(await fetchJSON(path, { method: "POST", body: { base_hash: p.base_hash, text: p.text }, headers, timeoutMs: 60_000 }));
    const applied = editStep(await fetchJSON(path, { method: "POST", body: { base_hash: p.base_hash, text: p.text, apply: true, result_hash: first.result_hash }, headers, timeoutMs: 60_000 }));
    return { reindex_needed: applied.reindex_needed };
  },
};
