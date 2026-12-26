// What a route without a linked caller means (ADR 0114): the server's
// verdict, its sentence and the evidence. The UI shows the server's words
// and derives none of its own, so it says what MCP and the CLI say.

import { ApiFormatError, array, object } from "@/api/endpoints";

/** VERDICT_LEAD opens the sentences of the MCP and CLI answers. The panel's
 * headline says it already, so the panel leaves it out. */
export const VERDICT_LEAD = "No linked caller found. ";

/** UncalledCall is a call that may reach the route, or one whose address
 * is not known at all (then without a reason). Never a caller. */
export interface UncalledCall {
  repository: string | null;
  file: string;
  line: number;
  client: string;
  method: string | null;
  path: string | null;
  text: string | null;
}

/** UnreadClient is client code Graphvein found and does not read. */
export interface UnreadClient {
  repository: string | null;
  label: string;
  sites: number;
  file_count: number;
  files: string[];
}

export interface Uncalled {
  verdict: string;
  text: string;
  possible_caller_count: number;
  possible_callers: UncalledCall[];
  unread_clients: UnreadClient[];
  unknown_address_count: number;
  unknown_address_calls: UncalledCall[];
}

function text(value: unknown, path: string): string {
  if (typeof value !== "string") throw new ApiFormatError(`${path} is not a string`);
  return value;
}

function number(value: unknown, path: string): number {
  if (typeof value !== "number") throw new ApiFormatError(`${path} is not a number`);
  return value;
}

function optional(value: unknown, path: string): string | null {
  return value === undefined || value === null ? null : text(value, path);
}

function parseCall(value: unknown, path: string): UncalledCall {
  const o = object(value, path);
  return {
    repository: optional(o.repository, `${path}.repository`),
    file: text(o.file, `${path}.file`),
    line: number(o.line, `${path}.line`),
    client: text(o.client, `${path}.client`),
    method: optional(o.method, `${path}.method`),
    path: optional(o.path, `${path}.path`),
    text: optional(o.text, `${path}.text`),
  };
}

/** parseUncalled reads an endpoint's uncalled; null when absent (the route
 * has a caller, another scope, or an older server). */
export function parseUncalled(value: unknown, path: string): Uncalled | null {
  if (value === undefined || value === null) return null;
  const o = object(value, path);
  return {
    verdict: text(o.verdict, `${path}.verdict`),
    text: text(o.text, `${path}.text`),
    possible_caller_count: number(o.possible_caller_count, `${path}.possible_caller_count`),
    possible_callers: array(o.possible_callers, `${path}.possible_callers`).map((c, i) => parseCall(c, `${path}.possible_callers[${String(i)}]`)),
    unread_clients: array(o.unread_clients, `${path}.unread_clients`).map((c, i) => {
      const p = `${path}.unread_clients[${String(i)}]`;
      const co = object(c, p);
      return {
        repository: optional(co.repository, `${p}.repository`),
        label: text(co.label, `${p}.label`),
        sites: number(co.sites, `${p}.sites`),
        file_count: number(co.file_count, `${p}.file_count`),
        files: array(co.files, `${p}.files`).map((f, j) => text(f, `${p}.files[${String(j)}]`)),
      };
    }),
    unknown_address_count: number(o.unknown_address_count, `${path}.unknown_address_count`),
    unknown_address_calls: array(o.unknown_address_calls, `${path}.unknown_address_calls`).map((c, i) => parseCall(c, `${path}.unknown_address_calls[${String(i)}]`)),
  };
}
