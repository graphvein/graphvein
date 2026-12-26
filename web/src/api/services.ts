// The services a repository's routes belong to (ADR 0116): GET
// /api/v0/services, and the owner objects the endpoints answer carries.
// The server decides the owner of a file; nothing here derives one.

import { ApiError, fetchJSON } from "@/api/client";

/** NOT_KNOWN selects every route whose service is not known. */
export const NOT_KNOWN = "folder:*";

/** FOLDER_PREFIX starts the key of an application folder whose service is
 * not known; a service's key never holds a colon. */
export const FOLDER_PREFIX = "folder:";

/** DeclaredFolder is one entry of services.folders. */
export interface DeclaredFolder {
  folder: string;
  service: string;
  line: number;
  /** host:port of the calls linked to it. */
  addresses?: string[];
}

/** ServiceOwner is a service, or an application folder whose service is
 * not known (known false: label is the folder with a trailing slash). */
export interface ServiceOwner {
  key: string;
  label: string;
  known: boolean;
  folder: string;
  /** The Compose service's evidence; empty and 0 for a folder. */
  file: string;
  line: number;
  assumption: { id: string; text: string } | null;
  /** Every folder of a service that has several. */
  folders?: string[];
  /** The entries of graphvein.yaml behind the owner ("declared by you"). */
  declared?: DeclaredFolder[];
  /** With declared: the other names Compose gives the folder; neither is
   * picked (row RS-13). */
  conflict?: { name: string; file: string; line: number }[];
}

/** ServiceCount is an owner with its number of routes and, when asked for,
 * the operations of its own document. */
export interface ServiceCount extends ServiceOwner {
  routes: number;
  operations: number | null;
}

export interface Services {
  /** False when fewer than two known services own routes: then no view
   * names or filters services. */
  several: boolean;
  services: ServiceCount[];
  /** The other known services: they own files but no route. */
  withoutRoutes: ServiceOwner[];
}

export const NO_SERVICES: Services = { several: false, services: [], withoutRoutes: [] };

function bad(path: string, what: string): never {
  throw new ApiError("format", `${path} ${what}`);
}

function record(v: unknown, path: string): Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : bad(path, "is not an object");
}

function text(o: Record<string, unknown>, key: string, path: string): string {
  const v = o[key];
  return typeof v === "string" ? v : bad(`${path}.${key}`, "is not a string");
}

function whole(v: unknown, path: string): number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 ? v : bad(path, "is not a count");
}

function list(v: unknown, path: string): unknown[] {
  return Array.isArray(v) ? v : bad(path, "is not a list");
}

/** parseOwner reads one owner object. */
export function parseOwner(value: unknown, path: string): ServiceOwner {
  const o = record(value, path);
  const known = typeof o.known === "boolean" ? o.known : bad(`${path}.known`, "is not true or false");
  const a = o.assumption === undefined || o.assumption === null ? null : record(o.assumption, `${path}.assumption`);
  return {
    key: text(o, "key", path),
    label: text(o, "label", path),
    known,
    folder: text(o, "folder", path),
    file: o.file === undefined ? "" : text(o, "file", path),
    line: o.line === undefined ? 0 : whole(o.line, `${path}.line`),
    assumption: a === null ? null : { id: text(a, "id", `${path}.assumption`), text: text(a, "text", `${path}.assumption`) },
    ...(o.folders === undefined ? {} : { folders: list(o.folders, `${path}.folders`).filter((v) => typeof v === "string") }),
    ...(o.declared === undefined
      ? {}
      : {
          declared: list(o.declared, `${path}.declared`).map((v, i) => {
            const p = `${path}.declared[${String(i)}]`;
            const d = record(v, p);
            return {
              folder: text(d, "folder", p),
              service: text(d, "service", p),
              line: whole(d.line, `${p}.line`),
              ...(d.addresses === undefined ? {} : { addresses: list(d.addresses, `${p}.addresses`).filter((a) => typeof a === "string") }),
            };
          }),
        }),
    ...(o.conflict === undefined
      ? {}
      : {
          conflict: list(o.conflict, `${path}.conflict`).map((v, i) => {
            const p = `${path}.conflict[${String(i)}]`;
            const c = record(v, p);
            return { name: text(c, "name", p), file: text(c, "file", p), line: whole(c.line, `${p}.line`) };
          }),
        }),
  };
}

/** parseServiceCounts reads a list of owners with route counts. */
export function parseServiceCounts(value: unknown, path: string): ServiceCount[] {
  return list(value, path).map((v, i) => {
    const p = `${path}[${String(i)}]`;
    const o = record(v, p);
    return { ...parseOwner(v, p), routes: whole(o.routes, `${p}.routes`), operations: o.operations === undefined || o.operations === null ? null : whole(o.operations, `${p}.operations`) };
  });
}

/** parseServices reads the /api/v0/services answer. */
export function parseServices(value: unknown): Services {
  const o = record(value, "services");
  return {
    several: typeof o.several === "boolean" ? o.several : bad("services.several", "is not true or false"),
    services: parseServiceCounts(o.services, "services.services"),
    withoutRoutes: list(o.without_routes, "services.without_routes").map((v, i) => parseOwner(v, `services.without_routes[${String(i)}]`)),
  };
}

export type ServicesFetcher = (options: { signal?: AbortSignal }) => Promise<Services>;

/** fetchServices reads the services with the operation count of each one's
 * document. */
export const fetchServices: ServicesFetcher = async (options) => parseServices(await fetchJSON("/api/v0/services?operations=true", options));

/** fetchServicesOf reads the services of a repository (a project's member,
 * or null: the shown one), without counting operations. */
export async function fetchServicesOf(repository: string | null, options: { signal?: AbortSignal }): Promise<Services> {
  return parseServices(await fetchJSON(`/api/v0/services${repository === null ? "" : `?repository=${encodeURIComponent(repository)}`}`, options));
}

/** withService adds service= to an API path (null: unchanged). */
export function withService(path: string, service: string | null): string {
  return service === null ? path : `${path}${path.includes("?") ? "&" : "?"}service=${encodeURIComponent(service)}`;
}

/** serviceTitle is an owner's tooltip and accessible detail: what proves
 * the service, or that it is not known. */
export function serviceTitle(o: ServiceOwner): string {
  const declared = o.declared ?? [];
  if (!o.known) return (o.conflict ?? []).length > 0 ? `Folder ${o.label}: you and Compose name different services` : `Folder ${o.label}: service not known`;
  const by = declared.length === 0 ? "" : `declared by you for ${declared.map((d) => (d.folder === "." ? "the repository root" : `${d.folder}/`)).join(", ")} (graphvein.yaml)`;
  if (o.file === "graphvein.yaml") return `Service ${o.label}: ${by}`;
  return `Service ${o.label}: ${o.file}${o.line > 0 ? `:${String(o.line)}` : ""} builds it from ${o.folder}/${by === "" ? "" : `; ${by}`}${o.assumption === null ? "" : `. Assumes ${o.assumption.id}: ${o.assumption.text}`}`;
}

/** selects says whether a filter's key selects an owner's key. */
export function selects(filter: string | null, key: string | undefined): boolean {
  return filter === null || key === filter || (filter === NOT_KNOWN && (key ?? "").startsWith(FOLDER_PREFIX));
}
