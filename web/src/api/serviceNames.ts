// "Name this service" (ADR 0116): the names the server offers for a folder
// whose service is not known, and the preview of a declaration. The write
// is the Settings edit of graphvein.yaml with the previewed text, as a
// Help answer's is.

import { ApiError, fetchJSON } from "@/api/client";
import { parseOwner, type ServiceOwner } from "@/api/services";

const PATH = "/api/v0/services/name";

export interface NamePreset {
  value: string;
  label: string;
  file: string | null;
  line: number | null;
  /** The addresses a deployment file states for the service: ticked when
   * it is picked. */
  addresses: AddressPreset[];
}

/** CallAt is one call: what it requests and where it is. */
export interface CallAt {
  name: string;
  file: string;
  line: number;
}

/** AddressPreset is an address calls go to that no known service has. */
export interface AddressPreset {
  address: string;
  calls: CallAt[];
  /** The deployment file that states it, for a picked service. */
  file: string | null;
  line: number | null;
}

/** AddressCheck is the server's answer for a typed address. */
export interface AddressCheck {
  address: string;
  refused: string | null;
  /** What was left out of the typed text. */
  note: string | null;
  calls: CallAt[];
}

/** AnsweredBase is a base with an answer in "Help Graphvein read more":
 * its calls keep that answer. */
export interface AnsweredBase {
  base: string;
  address: string;
  calls: number;
}

/** LeftOutCalls are calls to an address that do not reach the service from
 * where they run: "container", or "own_port" for code whose own service
 * listens on the port. */
export interface LeftOutCalls {
  address: string;
  reason: string;
  calls: CallAt[];
}

/** LinkEffect is what an answer does to links. */
export interface LinkEffect {
  service: string;
  added: CallAt[];
  removed: CallAt[];
  /** Calls to the address that no route of the folder answers. */
  unlinked: CallAt[];
  answered: AnsweredBase[];
  /** Calls to an address on localhost from code whose localhost is another
   * place. */
  leftOut: LeftOutCalls[];
  addresses: string[];
  confidence: number;
}

export interface NameOptions {
  folder: string;
  /** The other folders that can be named instead, with their routes. */
  choices: { folder: string; routes: number }[];
  routes: number;
  owner: ServiceOwner;
  /** The folder's declaration, when it has one. */
  current: { folder: string; service: string; line: number } | null;
  presets: NamePreset[];
  /** The addresses offered for the folder, those it has included. */
  addresses: AddressPreset[];
  /** The addresses the folder's entry has. */
  listed: string[];
  answered: AnsweredBase[];
  /** What the next index run changes with the file as it is. */
  links: LinkEffect | null;
  hint: string;
  example: string;
  editable: boolean;
  reason: string | null;
}

export interface MovedRoutes {
  key: string;
  label: string;
  known: boolean;
  routes: number;
}

export interface NamePreview {
  folder: string;
  service: string;
  refused: string | null;
  label: string;
  moves: number;
  from: MovedRoutes[];
  to: MovedRoutes[];
  kept: MovedRoutes[];
  notices: string[];
  file: string;
  baseHash: string;
  text: string | null;
  diff: string;
  links: LinkEffect | null;
}

export interface ServiceNamesClient {
  options: (folder: string, o: { signal?: AbortSignal }) => Promise<NameOptions>;
  preview: (body: { folder: string; service: string; addresses?: string[] } | { folder: string; action: "remove" }, o: { signal?: AbortSignal }) => Promise<NamePreview>;
  /** checkAddress reads a typed address: host and port kept, the rest left
   * out. */
  checkAddress: (body: { folder: string; service: string; address: string }) => Promise<AddressCheck>;
  /** folderOf is the folder of the service an address is listed for. */
  folderOf: (address: string, o: { signal?: AbortSignal }) => Promise<string>;
  /** save writes the previewed text of graphvein.yaml through the guarded
   * edit: refused when the file changed since. */
  save: (p: NamePreview) => Promise<void>;
}

type Obj = Record<string, unknown>;
const bad = (what: string): never => {
  throw new ApiError("format", `service name answer: ${what}`);
};
const obj = (v: unknown): Obj => (typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Obj) : bad("not an object"));
const text = (v: unknown): string => (typeof v === "string" ? v : bad("not a string"));
const textOrNull = (v: unknown): string | null => (v === null || v === undefined ? null : text(v));
const int = (v: unknown): number => (typeof v === "number" ? v : bad("not a number"));
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : bad("not a list"));

export function parseNameOptions(value: unknown): NameOptions {
  const o = obj(value);
  const c = o.current === null || o.current === undefined ? null : obj(o.current);
  return {
    folder: text(o.folder),
    choices: list(o.choices).map((v) => {
      const c = obj(v);
      return { folder: text(c.folder), routes: int(c.routes) };
    }),
    routes: int(o.routes),
    owner: parseOwner(o.owner, "owner"),
    current: c === null ? null : { folder: text(c.folder), service: text(c.service), line: int(c.line) },
    presets: list(o.presets).map((v) => {
      const p = obj(v);
      return { value: text(p.value), label: text(p.label), file: textOrNull(p.file), line: p.line === null || p.line === undefined ? null : int(p.line), addresses: addresses(p.addresses) };
    }),
    addresses: addresses(o.addresses),
    listed: o.listed === undefined ? [] : list(o.listed).map(text),
    answered: answered(o.answered),
    links: linkEffect(o.links),
    hint: text(o.hint),
    example: text(o.example),
    editable: o.editable === true,
    reason: textOrNull(o.reason),
  };
}

const call = (v: unknown): CallAt => {
  const c = obj(v);
  return { name: text(c.name), file: text(c.file), line: int(c.line) };
};
const calls = (v: unknown): CallAt[] => (v === undefined ? [] : list(v).map(call));
const address = (v: unknown): AddressPreset => {
  const a = obj(v);
  return { address: text(a.address), calls: calls(a.calls), file: textOrNull(a.file), line: a.line === null || a.line === undefined ? null : int(a.line) };
};

const moved = (v: unknown): MovedRoutes[] =>
  list(v).map((x) => {
    const m = obj(x);
    return { key: text(m.key), label: text(m.label), known: m.known === true, routes: int(m.routes) };
  });

const addresses = (v: unknown): AddressPreset[] => (v === undefined ? [] : list(v).map(address));
const answered = (v: unknown): AnsweredBase[] =>
  v === undefined
    ? []
    : list(v).map((x) => {
        const a = obj(x);
        return { base: text(a.base), address: text(a.address), calls: int(a.calls) };
      });

const leftOut = (v: unknown): LeftOutCalls[] =>
  v === undefined
    ? []
    : list(v).map((x) => {
        const l = obj(x);
        return { address: text(l.address), reason: text(l.reason), calls: calls(l.calls) };
      });

function linkEffect(v: unknown): LinkEffect | null {
  if (v === undefined || v === null) return null;
  const l = obj(v);
  return { service: text(l.service), added: calls(l.added), removed: calls(l.removed), unlinked: calls(l.unlinked), answered: answered(l.answered), leftOut: leftOut(l.left_out), addresses: list(l.addresses).map(text), confidence: int(l.confidence) };
}

export function parseNamePreview(value: unknown): NamePreview {
  const o = obj(value);
  return {
    folder: text(o.folder),
    service: text(o.service),
    refused: textOrNull(o.refused),
    label: text(o.label),
    moves: int(o.moves),
    from: moved(o.from),
    to: moved(o.to),
    kept: moved(o.kept),
    notices: list(o.notices).map(text),
    file: text(o.file),
    baseHash: text(o.base_hash),
    text: textOrNull(o.text),
    diff: text(o.diff),
    links: linkEffect(o.links),
  };
}

export const httpServiceNamesClient: ServiceNamesClient = {
  options: async (folder, o) => parseNameOptions(await fetchJSON(`${PATH}?folder=${encodeURIComponent(folder)}`, o)),
  preview: async (body, o) => parseNamePreview(await fetchJSON(PATH, { method: "POST", body, ...o })),
  folderOf: async (value, o) => parseNameOptions(await fetchJSON(`${PATH}?address=${encodeURIComponent(value)}`, o)).folder,
  checkAddress: async (body) => {
    const o = obj(await fetchJSON(`${PATH}/address`, { method: "POST", body }));
    return { address: text(o.address), refused: textOrNull(o.refused), note: textOrNull(o.note), calls: calls(o.calls) };
  },
  save: async (p) => {
    if (p.text === null) throw new ApiError("format", "nothing to save");
    const headers = { "X-Graphvein-Token": text(obj(await fetchJSON("/api/v0/config")).token) };
    const body = { base_hash: p.baseHash, text: p.text };
    const step = obj(await fetchJSON("/api/v0/config", { method: "POST", body, headers }));
    await fetchJSON("/api/v0/config", { method: "POST", body: { ...body, apply: true, result_hash: text(step.result_hash) }, headers });
  },
};
