// The chosen service (ADR 0116): one choice shared by the API list, the
// Explorer, Couldn't read and Changes, kept per repository for the browser
// tab and written in the address of those sections (service=), so a copied
// link opens the same view. The Architecture and Schema sections ignore
// it. Nothing is shown and nothing is written while the repository's
// routes are not split by service.

import { X } from "lucide-react";
import { useCallback, useEffect, useRef, useSyncExternalStore } from "react";

import { ApiError, requestRepository, requestWorkspace } from "@/api/client";
import { fetchServices, FOLDER_PREFIX, NO_SERVICES, NOT_KNOWN, type ServiceOwner, type Services, type ServicesFetcher } from "@/api/services";
import { useApiRequest, useKept, type RequestState } from "@/hooks/useApiRequest";
import { cn } from "@/lib/utils";
import { parseHashQuery, replaceHash, useHash } from "@/router";

/** SERVICE_KEY prefixes the sessionStorage key of the choice, per
 * workspace entry and repository. */
export const SERVICE_KEY = "graphvein.service.v1";

const PARAM = "service";
const listeners = new Set<() => void>();
// The page's own copy: the choice also works where storage is blocked.
const chosen = new Map<string, string | null>();

function storageKey(repository: string | null): string {
  return `${SERVICE_KEY}.${requestWorkspace() ?? ""}.${repository ?? ""}`;
}

function readStored(key: string): string | null {
  const held = chosen.get(key);
  if (held !== undefined) return held;
  let v: string | null = null;
  try {
    v = window.sessionStorage.getItem(key);
  } catch {
    // Blocked storage: no choice yet.
  }
  chosen.set(key, v);
  return v;
}

function writeStored(key: string, service: string | null): void {
  chosen.set(key, service);
  try {
    if (service === null) window.sessionStorage.removeItem(key);
    else window.sessionStorage.setItem(key, service);
  } catch {
    // Blocked storage: the choice lasts for this page.
  }
}

// A name given in graphvein.yaml changes the services at once, without an
// index run: every reader of them asks again.
let version = 0;

/** announceServices tells the page that the declarations changed. */
export function announceServices(): void {
  version++;
  for (const l of listeners) l();
}

/** useServicesVersion changes with every announced change. */
export function useServicesVersion(): number {
  return useSyncExternalStore((l) => {
    listeners.add(l);
    return () => {
      listeners.delete(l);
    };
  }, () => version);
}

/** forgetServices clears every choice (tests). */
export function forgetServices(): void {
  chosen.clear();
  for (const l of listeners) l();
}

/** withServiceParam writes or removes service= in a section's hash. */
export function withServiceParam(hash: string, service: string | null): string {
  const q = parseHashQuery(hash);
  if (q.get(PARAM) === service) return hash;
  if (service === null) q.delete(PARAM);
  else q.set(PARAM, service);
  const at = hash.indexOf("?");
  const path = at === -1 ? hash : hash.slice(0, at);
  const query = q.toString();
  return query === "" ? path : `${path}?${query}`;
}

/** useServiceChoice is the chosen service (null: all) and its setter.
 * available is whether the shown repository's routes are split by service:
 * without it the choice is null and the address is left alone. A service=
 * in the address wins over the stored choice and becomes it. repository
 * is the member the choice is for, the selected one by default. */
export function useServiceChoice(available: boolean, repository: string | null = requestRepository()): [string | null, (service: string | null) => void] {
  const hash = useHash();
  const key = storageKey(repository);
  const stored = useSyncExternalStore((l) => {
    listeners.add(l);
    return () => {
      listeners.delete(l);
    };
  }, () => readStored(key));
  const named = parseHashQuery(hash).get(PARAM);
  const service = available ? (named ?? stored) : null;
  useEffect(() => {
    if (!available) return;
    if (named !== null && named !== stored) {
      writeStored(key, named);
      for (const l of listeners) l();
    } else if (named === null && stored !== null) {
      replaceHash(withServiceParam(window.location.hash, stored));
    }
  }, [available, named, stored, hash, key]);
  const set = useCallback((next: string | null) => {
    // The stored choice first, unannounced: the address and the choice
    // never disagree when a listener renders.
    writeStored(key, next);
    replaceHash(withServiceParam(window.location.hash, next));
    for (const l of listeners) l();
  }, [key]);
  return [service, set];
}

/** fileServiceOptions are the entries of a view of files: every known
 * service, with or without routes, and the files of none. */
export function fileServiceOptions(s: Services): ServiceOption[] {
  if (!s.several) return [];
  return [...serviceOptions([...s.services.filter((o) => o.known), ...s.withoutRoutes].map((owner) => ({ owner, n: null }))), { key: NOT_KNOWN, label: "Service not known", n: null }];
}

/** useServices reads the services of the shown repository, once per index
 * run. A failure reads as "not split": the views then show everything, as
 * they do without services; the section's own request reports the error. */
export function useServices(run: string | null, fetcher: ServicesFetcher = fetchServices): { services: Services; ready: boolean; state: RequestState<Services> } {
  const changed = useServicesVersion();
  const answer = useApiRequest(run === null ? null : JSON.stringify(["services", requestWorkspace(), requestRepository(), run, changed]), (signal) => fetcher({ signal }));
  const state = useKept(answer.state, run === null ? null : JSON.stringify([requestWorkspace(), requestRepository(), run]));
  return { services: state.kind === "ok" ? state.data : NO_SERVICES, ready: state.kind === "ok" || state.kind === "failed", state };
}

/** isUnknownService reports the refusal of a service= no service or folder
 * has (any more): a renamed one, or an old link. */
export function isUnknownService(err: unknown): boolean {
  return err instanceof ApiError && err.code === "unknown_service";
}

/** ServiceGone stands for a view of a service that no longer exists, the
 * same in every section. */
export function ServiceGone({ service, onAll, text }: { service: string; onAll: () => void; text?: string }) {
  return (
    <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-dashed px-4 py-3 text-[13.5px]" data-testid="service-gone">
      <span>{text ?? `There is no service ${serviceLabel(service, [])} any more.`}</span>
      <button type="button" className="rounded underline underline-offset-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onClick={() => {
          keepFocus();
          onAll();
          document.querySelector<HTMLElement>("select[data-testid=service-filter]")?.focus();
        }}
      >
        Show all services
      </button>
    </div>
  );
}

/** ServiceAbsent stands for a list of routes without one of the chosen
 * service: a service that owns none, or one that is gone. */
export function ServiceAbsent({ service, run, onAll, fetcher }: { service: string; run: string | null; onAll: () => void; fetcher?: ServicesFetcher }) {
  const { services, ready } = useServices(run, fetcher);
  const o = services.withoutRoutes.find((x) => x.key === service);
  if (!ready) return null;
  return <ServiceGone service={service} onAll={onAll} {...(o !== undefined || service === NOT_KNOWN ? { text: o !== undefined ? `No route belongs to ${o.label}.` : "Every route belongs to a known service." } : {})} />;
}

/** ServiceOption is one entry of the select; n is null where the view has
 * no count. */
export interface ServiceOption {
  key: string;
  label: string;
  n: number | null;
}

/** serviceOptions builds the select's entries from owners with their
 * counts: known services by name, then every folder whose service is not
 * known as the one entry "Service not known". */
export function serviceOptions(owners: readonly { owner: Pick<ServiceOwner, "key" | "label" | "known">; n: number | null }[]): ServiceOption[] {
  const out: ServiceOption[] = [];
  let unknown: ServiceOption | null = null;
  for (const { owner, n } of owners) {
    if (owner.known) out.push({ key: owner.key, label: owner.label, n });
    else if (unknown === null) unknown = { key: NOT_KNOWN, label: "Service not known", n };
    else unknown.n = unknown.n === null || n === null ? null : unknown.n + n;
  }
  out.sort((a, b) => (a.label < b.label ? -1 : a.label > b.label ? 1 : 0));
  if (unknown !== null) out.push(unknown);
  return out;
}

/** serviceLabel is the text of a key: an owner's label, "Service not
 * known", or a folder with a trailing slash. */
export function serviceLabel(key: string, owners: readonly Pick<ServiceOwner, "key" | "label">[]): string {
  if (key === NOT_KNOWN) return "Service not known";
  const o = owners.find((x) => x.key === key);
  if (o !== undefined) return o.label;
  if (!key.startsWith(FOLDER_PREFIX)) return key;
  const dir = key.slice(FOLDER_PREFIX.length);
  return dir === "." ? "./" : `${dir}/`;
}

const count = (label: string, n: number | null) => (n === null ? label : `${label} · ${String(n)}`);

// The Explorer is another page for each choice, with a new select: until
// then it takes the focus the used one had.
let focusUntil = 0;
const keepFocus = () => {
  focusUntil = Date.now() + 1000;
};

/** ServiceSelect shows, changes and clears the choice. It is tinted while
 * a service is chosen; the clear button's place is always reserved, so
 * choosing moves nothing beside it. */
export function ServiceSelect({ options, service, onService, title, all }: { options: ServiceOption[]; service: string | null; onService: (s: string | null) => void; title: string; all?: number | null }) {
  const known = service === null || options.some((o) => o.key === service);
  const total = all !== undefined ? all : options.every((o) => o.n !== null) ? options.reduce((n, o) => n + (o.n ?? 0), 0) : null;
  const on = service !== null;
  const select = useRef<HTMLSelectElement>(null);
  useEffect(() => {
    if (Date.now() < focusUntil) select.current?.focus();
    focusUntil = 0;
  }, []);
  return (
    <span
      className={cn(
        "inline-flex h-8 flex-none items-center rounded-md border border-input bg-background text-[13px] text-muted-foreground has-[select:focus-visible]:ring-2 has-[select:focus-visible]:ring-ring",
        on && "border-brand/50 bg-brand-soft",
      )}
      data-testid="service-filter-box"
      data-on={on}
    >
      <label className="flex h-full items-center pl-2.5" title={title}>
        Service
        <select
          ref={select}
          data-testid="service-filter"
          className={cn("h-full max-w-[220px] cursor-pointer bg-transparent px-1.5 text-[13px] font-medium text-foreground outline-none max-[1299px]:max-w-[170px]", on && "text-brand-text")}
          value={service ?? ""}
          onChange={(e) => {
            keepFocus();
            onService(e.target.value === "" ? null : e.target.value);
          }}
        >
          <option value="">{count("All services", total)}</option>
          {options.map((o) => (
            <option key={o.key} value={o.key}>
              {count(o.label, o.n)}
            </option>
          ))}
          {!known && <option value={service}>{service.startsWith(FOLDER_PREFIX) ? `${serviceLabel(service, [])} (service not known)` : count(service, 0)}</option>}
        </select>
      </label>
      <button
        type="button"
        data-testid="service-clear"
        aria-label="Show all services"
        title="Show all services"
        onClick={() => {
          keepFocus();
          onService(null);
          // The button hides itself: the focus stays in the control.
          select.current?.focus();
        }}
        className={cn("mr-1 grid size-6 flex-none place-items-center rounded text-brand-text outline-none hover:bg-background/70 focus-visible:ring-2 focus-visible:ring-ring", !on && "invisible")}
      >
        <X aria-hidden="true" className="size-3.5" />
      </button>
    </span>
  );
}
