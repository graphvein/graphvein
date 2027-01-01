// The Explorer while every service is shown (ADR 0116): one block per
// service with its own document and address, then, under "Service not
// known", one block per application folder. Equal paths of several blocks
// each have their row; two equal routes inside one block are listed with
// their files and why neither is an operation.

import { ChevronDown, ChevronRight, ChevronsDownUp, ChevronsUpDown, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import type { DocCounts, ExplorerClient, OpenApiDocument } from "@/api/openapi";
import { NOT_KNOWN, serviceTitle, type ServiceCount } from "@/api/services";
import type { TryItClient } from "@/api/tryit";
import { NamedServicePanel, NamePanel, PendingLinks, ServiceContradiction, ServiceNaming, useNamedFocus, usePendingLinks, type NamingState } from "@/components/NameService";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { formatShortTime } from "@/lib/time";
import { cn } from "@/lib/utils";
import { replaceHash, useHash } from "@/router";
import { RouteLinksProvider, routeLinksCache } from "@/sections/explorer/chipLinks";
import { matchesFilter, namesRoute, operationId, routeAbsentText, routeOperations } from "@/sections/explorer/model";
import { explorerHash, parseExplorerParams, type ExplorerParams } from "@/sections/explorer/params";
import { Counts, MemberSelect, OperationRow, Segmented } from "@/sections/explorer/parts";
import { ConflictList } from "@/sections/explorer/PathValues";
import { DownloadButtons } from "@/sections/explorer/SpecView";
import { EnvironmentBar } from "@/sections/explorer/tryit/EnvironmentBar";
import { DestinationNotice, TryItProvider, useTryIt } from "@/sections/explorer/tryit/TryIt";
import { useProject } from "@/shell/project";
import { ServiceGone, useServicesVersion, withServiceParam } from "@/shell/service";
import { formatCount } from "@/lib/count";

/** OPEN_BLOCKS_UP_TO: with more operations than this the blocks start
 * closed, so the services fit on screen. */
export const OPEN_BLOCKS_UP_TO = 60;

interface Part {
  owner: ServiceCount;
  doc: OpenApiDocument;
}

/** sumCounts adds the counts of the shown documents. */
export function sumCounts(docs: readonly OpenApiDocument[]): DocCounts | null {
  const first = docs[0];
  if (first === undefined) return null;
  const out = { ...first.counts } as Record<string, number>;
  for (const d of docs.slice(1)) for (const [k, n] of Object.entries(d.counts)) out[k] = (out[k] ?? 0) + (n as number);
  return out as unknown as DocCounts;
}

/** matchingConflicts are the conflicts a filter shows: by path, method or
 * file. */
function matchingConflicts(doc: OpenApiDocument, q: string) {
  const needle = q.toLowerCase();
  return doc.conflicts.filter((c) => q === "" || [c.method ?? "", ...c.keys, ...c.routes, ...(c.places ?? []).map((p) => p.file)].join(" ").toLowerCase().includes(needle));
}

const ADDRESS_LINK = "flex-none rounded text-[12.5px] whitespace-nowrap text-muted-foreground underline decoration-muted-foreground/40 underline-offset-[3px] outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring";

/** PartAddress is a block's address for the selected environment, or the
 * link that adds one. */
function PartAddress({ owner }: { owner: ServiceCount }) {
  const t = useTryIt();
  if (t === null || t.envs === null) return null;
  const env = t.selected;
  if (env !== null && env.addressMissing !== true) {
    return (
      <span className="min-w-0 truncate font-mono text-[12px]" title={`requests to ${owner.label} go to ${env.baseUrl} (${env.name})${env.shared === true ? ": one address for all services" : ""}`} data-testid="part-address">
        {env.baseUrl}
      </span>
    );
  }
  // An address given for what the service was before is not used, only
  // offered (TI-55).
  const old = env?.addresses?.find((a) => a.service === "" && a.mayBeFor.includes(owner.key));
  if (env !== null && old !== undefined) {
    return (
      <button
        type="button"
        className={ADDRESS_LINK}
        title={`You gave ${old.baseUrl} for ${old.label} in ${env.name}. ${old.label} is not what it was then, so nothing is sent to it.`}
        onClick={() => {
          t.openAdd({ url: old.baseUrl, name: env.name, from: { id: old.id, label: old.label, auth: old.auth } });
        }}
        aria-label={`Confirm the address of ${owner.label}`}
        data-testid="part-address"
      >
        Confirm its address
      </button>
    );
  }
  const has = env === null ? t.envs.environments.filter((e) => (e.addresses ?? []).some((a) => a.service === owner.key || (a.service === "" && a.mayBeFor.includes(owner.key))) || e.shared === true) : [];
  if (has.length > 0) {
    const names = has.map((e) => e.name).join(", ");
    return (
      <span className="min-w-0 truncate text-[12.5px] text-muted-foreground" title={`${owner.label} has an address in ${names}. Select an environment above to use it.`} data-testid="part-address">
        address in {names}: select an environment
      </span>
    );
  }
  return (
    <button
      type="button"
      className={ADDRESS_LINK}
      onClick={() => {
        t.openAdd({ url: "", ...(env !== null ? { name: env.name } : {}) });
      }}
      aria-label={`Set the Try it address of ${owner.label}`}
      data-testid="part-address"
    >
      Set Try it address
    </button>
  );
}

function Block({
  part,
  q,
  startOpen,
  linkedRoute,
  onOnly,
}: {
  part: Part;
  q: string;
  startOpen: boolean;
  /** The route a link points at, when this block holds it. */
  linkedRoute: string | null;
  onOnly: () => void;
}) {
  const { owner, doc } = part;
  // Null until the user opens or closes the block: it then follows the page
  // (few operations, or a filter that finds something here).
  const [chosen, setChosen] = useState<boolean | null>(linkedRoute !== null ? true : null);
  const open = chosen ?? startOpen;
  const linked = useMemo(() => (linkedRoute === null ? [] : routeOperations(doc, linkedRoute).ops.map(operationId)), [doc, linkedRoute]);
  const [openOps, setOpenOps] = useState<ReadonlySet<string>>(() => new Set(linked));
  const scrollTo = useRef<string | null>(linked[0] ?? null);
  const heading = useRef<HTMLButtonElement>(null);
  useNamedFocus(owner, heading);
  const [naming, setNaming] = useState<NamingState | null>(null);
  const pending = usePendingLinks(owner);
  const ops = doc.operations.filter((o) => matchesFilter(o, q));
  const conflicts = matchingConflicts(doc, q);
  if (ops.length === 0 && conflicts.length === 0 && q !== "") return null;
  const files = new Set(doc.operations.map((o) => o.file));
  const file = files.size === 1 ? [...files][0] : undefined;
  // Routes of this block that are in no operation and no conflict: named
  // here, listed in the block's own document view.
  const other = doc.counts.unresolved + doc.counts.unrepresentable + doc.counts.any_method;
  return (
    <section className="rounded-lg border bg-card" aria-label={owner.known ? `Service ${owner.label}` : `Folder ${owner.label}, service not known`} data-testid="service-part" data-service={owner.key}>
      <div className="flex min-w-0 items-center gap-3 pr-3">
        <button
          ref={heading}
          type="button"
          aria-expanded={open}
          title={serviceTitle(owner)}
          onClick={() => {
            setChosen(!open);
          }}
          className="flex min-w-0 flex-1 items-center gap-2 rounded-lg py-2 pl-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {open ? <ChevronDown aria-hidden="true" className="size-4 flex-none" /> : <ChevronRight aria-hidden="true" className="size-4 flex-none" />}
          <span className={cn("flex-none whitespace-nowrap", owner.known ? "text-[15px] font-semibold" : "font-mono text-[13.5px] font-medium")}>{owner.label}</span>
          {file !== undefined && <span className="min-w-0 truncate font-mono text-[12px] text-muted-foreground">{file}</span>}
        </button>
        <ServiceNaming owner={owner} open={naming} onOpen={setNaming} />
        <PartAddress owner={owner} />
        <span className="w-[92px] flex-none text-right text-[12.5px] text-muted-foreground tabular-nums">
          {formatCount(ops.length)} operation{ops.length === 1 ? "" : "s"}
        </span>
      </div>
      {((owner.conflict ?? []).length > 0 || naming !== null || pending !== null) && (
        <div className="grid gap-2 px-2.5 pb-2.5">
          <ServiceContradiction owner={owner} />
          {pending !== null && naming === null && <PendingLinks links={pending} />}
          {naming !== null && (
            <NamePanel
              key={`${naming.folder} ${String(naming.removing)}`}
              folder={naming.folder}
              removing={naming.removing}
              onClose={() => {
                setNaming(null);
              }}
            />
          )}
        </div>
      )}
      {open && (
        <div className="grid gap-2 px-2.5 pb-2.5">
          {ops.length > 0 && (
            <ul className="grid gap-1.5">
              {ops.map((op) => {
                const id = operationId(op);
                return (
                  <OperationRow
                    key={id}
                    op={op}
                    doc={doc}
                    open={openOps.has(id)}
                    onToggle={() => {
                      const n = new Set(openOps);
                      if (!n.delete(id)) n.add(id);
                      setOpenOps(n);
                    }}
                    claimScroll={(x) => {
                      if (scrollTo.current !== x) return false;
                      scrollTo.current = null;
                      return true;
                    }}
                    note={null}
                  />
                );
              })}
            </ul>
          )}
          {conflicts.length > 0 && (
            <div className="grid gap-1.5 px-0.5" data-testid="part-conflicts">
              <p className="text-[12.5px] text-muted-foreground">
                Registered more than once in {owner.label}. Graphvein can&apos;t tell which one answers, so it isn&apos;t in the spec.
              </p>
              <ConflictList conflicts={conflicts} />
            </div>
          )}
          {other > 0 && q === "" && (
            <p className="px-0.5 text-[12.5px] text-muted-foreground" data-testid="part-other">
              {other} more route{other === 1 ? "" : "s"} without an operation.{" "}
              <button type="button" className="rounded underline underline-offset-[3px] outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring" onClick={onOnly}>
                Show {owner.label} alone
              </button>
            </p>
          )}
        </div>
      )}
    </section>
  );
}

/** ServiceBlocks is the page with one block per service. parts are the
 * shown owners: every one, or the folders whose service is not known. */
export function ServiceBlocks({
  run,
  client,
  tryItClient,
  parts,
  service,
  serviceName,
  serviceSelect,
  onAll,
}: {
  run: string;
  client: ExplorerClient;
  tryItClient: TryItClient;
  parts: readonly ServiceCount[];
  service: string | null;
  onAll: () => void;
  /** The chosen service's name, for one without a route; null when there
   * is no such service. */
  serviceName: string | null;
  serviceSelect: ReactNode;
}) {
  const params = parseExplorerParams(useHash());
  const project = useProject();
  const version = useServicesVersion();
  const set = (p: Partial<ExplorerParams>) => {
    replaceHash(withServiceParam(explorerHash({ ...params, ...p }), service));
  };
  const keys = parts.map((p) => p.key);
  const answer = useApiRequest(keys.length === 0 ? null : JSON.stringify(["service-documents", run, version, keys]), async (signal) => {
    if (client.documents !== undefined) {
      const docs = await client.documents(service, { signal });
      return parts.flatMap((owner): Part[] => {
        const d = docs.get(owner.key);
        return d === undefined ? [] : [{ owner, doc: d }];
      });
    }
    return Promise.all(
      parts.map(async (owner): Promise<Part> => {
        const a = await (client.forService?.(owner.key) ?? client).document({ signal });
        if (a.kind !== "document") throw new Error("a service's document was expected");
        return { owner, doc: a.document };
      }),
    );
  });
  // Read again after a change (a name given, a request refused): the page
  // keeps its blocks and what was typed in them until the answer is there.
  const answered = useKept(answer.state, JSON.stringify([run, service]));
  const shown = answered.kind === "ok" ? answered.data : null;
  const doc = shown?.[0]?.doc ?? null;
  const counts = useMemo(() => (shown === null ? null : sumCounts(shown.map((p) => p.doc))), [shown]);
  const [toggled, setToggled] = useState<{ open: boolean | null; n: number }>({ open: null, n: 0 });
  // One provider per block holds that service's address and auth; a change
  // in one (or in the bar) makes the others read theirs again.
  const [tick, setTick] = useState(0);
  const onChanged = useCallback(() => {
    setTick((t) => t + 1);
  }, []);
  const barScope = useMemo(() => ({ service: null, parts }), [parts]);
  const clients = useMemo(() => new Map(parts.map((p) => [p.key, { scope: { service: p, parts: [p] }, tryIt: tryItClient.forService?.(p.key) ?? tryItClient }])), [parts, tryItClient]);
  const routeLinks = useMemo(() => {
    const load = client.routeLinks;
    if (load === undefined || shown === null) return null;
    return routeLinksCache((route, editor, signal) => load(route, editor, { signal }), JSON.stringify([run, doc?.repository]));
  }, [client, shown, run, doc]);
  const home = params.route === null || shown === null ? undefined : shown.find((p) => namesRoute(p.doc, params.route ?? ""));
  const absent = params.route !== null && shown !== null && (home === undefined || routeOperations(home.doc, params.route).ops.length === 0);
  const matching = shown === null ? 0 : shown.reduce((n, p) => n + p.doc.operations.filter((o) => matchesFilter(o, params.q)).length, 0);
  const conflicting = shown === null || params.q === "" ? 0 : shown.reduce((n, p) => n + matchingConflicts(p.doc, params.q).length, 0);
  const startOpen = toggled.open ?? ((counts?.operations ?? 0) <= OPEN_BLOCKS_UP_TO || params.q !== "");
  const known = shown?.filter((p) => p.owner.known) ?? [];
  const folders = shown?.filter((p) => !p.owner.known && (params.q === "" || p.doc.operations.some((o) => matchesFilter(o, params.q)) || matchingConflicts(p.doc, params.q).length > 0)) ?? [];
  // The Spec view and the operation of a link belong to one document.
  const stale = params.view === "spec" || params.op !== null;
  useEffect(() => {
    if (stale) replaceHash(withServiceParam(explorerHash({ ...parseExplorerParams(window.location.hash), view: "operations", op: null }), service));
  }, [stale, service]);
  const block = (p: Part) => {
    const c = clients.get(p.owner.key);
    if (c === undefined) return null;
    return (
      <TryItProvider key={`${p.owner.key} ${String(toggled.n)}`} client={c.tryIt} scope={c.scope} reloadKey={`${run}-${String(tick)}-${String(version)}`} onChanged={onChanged}>
        <Block
          part={p}
          q={params.q}
          startOpen={startOpen}
          linkedRoute={home === p ? params.route : null}
          onOnly={() => {
            replaceHash(withServiceParam(window.location.hash, p.owner.key));
          }}
        />
      </TryItProvider>
    );
  };
  return (
    <TryItProvider client={tryItClient} scope={barScope} reloadKey={`${run}-${String(tick)}-${String(version)}`} onChanged={onChanged}>
      <RouteLinksProvider source={routeLinks}>
        <div className="grid min-w-0 gap-3" data-testid="explorer">
          <header className="grid gap-1">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
              <h1 className="text-[22px] font-semibold tracking-tight">Explorer</h1>
              <MemberSelect client={client} run={run} />
              {doc !== null && project === null && (
                <span className="rounded-md border bg-muted/60 px-2 py-0.5 text-[13px]" title={`repository ${doc.repository}`}>
                  {doc.repository}
                </span>
              )}
              {serviceSelect}
              <div className="ml-auto flex flex-wrap items-center gap-2">
                <Segmented
                  label="View"
                  value="operations"
                  disabled={["spec"]}
                  options={[
                    { value: "operations", text: "Operations" },
                    { value: "spec", text: "Spec", title: "Choose a service: each has its own document" },
                  ]}
                  onChange={() => undefined}
                />
                {doc !== null && <DownloadButtons client={client} repository={doc.repository} archive={{ service }} />}
              </div>
            </div>
            {doc !== null && counts !== null && (
              <p className="text-[13px] text-muted-foreground" data-testid="explorer-summary">
                {counts.operations} operation{counts.operations === 1 ? "" : "s"} generated from {doc.index !== null ? `the index of ${formatShortTime(doc.index.finishedAt)}` : "an empty index"}
                {service === NOT_KNOWN ? " · one document per folder" : " · one document per service"}
              </p>
            )}
          </header>
          <DestinationNotice />
          <NamedServicePanel />
          {parts.length === 0 && serviceName === null && service !== null ? (
            <ServiceGone
              service={service}
              onAll={() => {
                onAll();
              }}
            />
          ) : parts.length === 0 ? (
            <div className="rounded-lg border border-dashed px-4 py-3 text-[13.5px]" data-testid="service-without-routes">
              No route belongs to {serviceName}.
            </div>
          ) : answered.kind === "failed" ? (
            <div role="alert" className="rounded-lg border border-unmatched/40 bg-unmatched-soft px-3 py-2 text-[13px]">
              The documents could not be read: {answered.error.message}{" "}
              <button type="button" className="underline" onClick={answer.retry}>
                Retry
              </button>
            </div>
          ) : shown === null || counts === null ? (
            <div className="grid gap-2" aria-busy="true" data-testid="explorer-loading">
              <Skeleton className="h-11" />
              <Skeleton className="h-28" />
              <Skeleton className="h-28" />
            </div>
          ) : (
            <>
              <EnvironmentBar openAtStart={params.edit === "environments"} />
              <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border bg-card px-3 py-2" data-testid="explorer-toolbar">
                <label className="flex h-8 min-w-[220px] flex-1 items-center gap-2 rounded-md border bg-background px-2 text-[13px] max-[1100px]:min-w-[160px]">
                  <Search aria-hidden="true" className="size-4 text-muted-foreground" />
                  <input
                    value={params.q}
                    onChange={(e) => {
                      set({ q: e.target.value });
                    }}
                    placeholder="Filter by path, method, handler or file"
                    aria-label="Filter operations"
                    className="min-w-0 flex-1 bg-transparent outline-none"
                  />
                </label>
                <div className="flex items-center gap-1">
                  {([true, false] as const).map((open) => (
                    <Button
                      key={String(open)}
                      size="icon-sm"
                      variant="ghost"
                      title={open ? "Expand all services" : "Collapse all services"}
                      aria-label={open ? "Expand all services" : "Collapse all services"}
                      onClick={() => {
                        setToggled(({ n }) => ({ open, n: n + 1 }));
                      }}
                    >
                      {open ? <ChevronsUpDown aria-hidden="true" /> : <ChevronsDownUp aria-hidden="true" />}
                    </Button>
                  ))}
                </div>
              </div>
              <Counts c={counts} testRoutes={shown.reduce((n, p) => n + p.doc.excludedTest.routes, 0)} specs={[...new Map(shown.flatMap((p) => p.doc.importedSpecs).map((s) => [s.spec, s])).values()]} />
              {params.q !== "" && (
                <p className="text-[12.5px] text-muted-foreground" data-testid="filter-note">
                  Showing {matching} of {counts.operations} operations matching “{params.q}”{conflicting > 0 ? `, and ${String(conflicting)} conflict${conflicting === 1 ? "" : "s"}` : ""}.
                </p>
              )}
              {absent && params.route !== null && doc !== null && (
                <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-dashed px-3 py-2 text-[13px]" data-testid="route-absent">
                  <span>{routeAbsentText(home?.doc ?? doc, params.route)}</span>
                  <button
                    type="button"
                    className="underline"
                    onClick={() => {
                      set({ route: null });
                    }}
                  >
                    Dismiss
                  </button>
                </div>
              )}
              <div className="grid grid-cols-[minmax(0,1fr)] gap-2.5" data-testid="service-blocks">
                {known.map(block)}
              </div>
              {folders.length > 0 && (
                <section aria-labelledby="service-not-known" className="grid grid-cols-[minmax(0,1fr)] gap-2.5" data-testid="service-not-known">
                  <h2 id="service-not-known" className="mt-1 text-[14px] font-semibold">
                    Service not known <span className="font-normal text-muted-foreground">· by application folder</span>
                  </h2>
                  {folders.map(block)}
                </section>
              )}
            </>
          )}
          {doc !== null && (
            <p className="text-[12px] text-muted-foreground">
              Callers and impact of each operation are in the <a href="#/api" className="underline">API section</a>. Generated from stored facts only: no code is run, and nothing is sent until you press Send in Try it out.
            </p>
          )}
        </div>
      </RouteLinksProvider>
    </TryItProvider>
  );
}
