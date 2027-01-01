// The Explorer section (T029, variant B of the T029 mockups): API
// documentation for a repository Graphvein indexed, built from the
// generated OpenAPI document (GET /api/v0/openapi) only. Operations are
// grouped (router file, or the tag of the committed spec operation that
// documents them) and collapsible, with method-coloured rows; an expanded
// operation shows parameters, request body, responses and security with a
// provenance chip on every field (variant C). The Spec tab shows the
// document itself with its download. Routes that are not in the document
// are listed below the operations, with the unknown part of their path and
// a guarded edit to supply it.
//
// It shows only what the document proves: a section that was not read
// says so, "none" appears only where a stored state proves it, and a
// partial section says what may be missing.

import { ChevronDown, ChevronRight, ChevronsDownUp, ChevronsUpDown, Search } from "lucide-react";
import { useEffect, useEffectEvent, useMemo, useRef, useState, type ReactNode } from "react";

import { ApiError } from "@/api/client";
import { NOT_KNOWN, selects, type ServiceOwner } from "@/api/services";
import { httpExplorerClient, type DocOperation, type ExplorerClient, type OpenApiDocument } from "@/api/openapi";
import { httpTryItClient, type TryItClient } from "@/api/tryit";
import { NamedServicePanel, NamePanel, PendingLinks, ServiceContradiction, ServiceNaming, usePendingLinks, type NamingState } from "@/components/NameService";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import type { StatusView } from "@/hooks/useStatus";
import { formatShortTime } from "@/lib/time";
import { cn } from "@/lib/utils";
import { replaceHash, useHash } from "@/router";
import { documentingOperations, emptyDocumentText, groupByFile, groupByTag, matchesFilter, operationId, namesRoute, routeAbsentText, routeOperations, type GroupBy, type OperationGroup } from "@/sections/explorer/model";
import { RouteLinksProvider, routeLinksCache } from "@/sections/explorer/chipLinks";
import { explorerHash, parseExplorerParams, type ExplorerParams } from "@/sections/explorer/params";
import { Coverage, MemberSelect, OperationRow, Segmented } from "@/sections/explorer/parts";
import { ServiceBlocks } from "@/sections/explorer/ServiceBlocks";
import { NotInDocument } from "@/sections/explorer/PathValues";
import { DownloadButtons, SpecView } from "@/sections/explorer/SpecView";
import { EnvironmentBar } from "@/sections/explorer/tryit/EnvironmentBar";
import { DestinationNotice, TryItProvider } from "@/sections/explorer/tryit/TryIt";
import { useProject } from "@/shell/project";
import { serviceOptions, ServiceSelect, useServiceChoice, useServices, useServicesVersion } from "@/shell/service";
import { formatCount } from "@/lib/count";

/** OPEN_GROUPS_UP_TO: a document with at most this many operations opens
 * every group; a larger one starts collapsed so the groups fit on screen. */
export const OPEN_GROUPS_UP_TO = 40;

function runOf(status: StatusView): string {
  return status.kind === "ok" ? (status.status.index.last_run?.finished_at ?? "none") : "pending";
}

/** LinkNote is a note a link into the Explorer puts on the operation it
 * opens (an equivalent registration written as another's operation), so
 * it is in view where the link lands instead of above the list. */
interface LinkNote {
  op: string;
  node: ReactNode;
}

const METHOD_TEXT: Record<string, string> = { get: "text-m-get", post: "text-m-post", put: "text-m-put", patch: "text-m-patch", delete: "text-m-delete" };

/** MethodCounts summarises a collapsed group's methods ("GET 3 · POST 1"). */
function MethodCounts({ ops }: { ops: readonly DocOperation[] }) {
  const counts = new Map<string, number>();
  for (const m of ["get", "post", "put", "patch", "delete"]) {
    const n = ops.filter((o) => o.method === m).length;
    if (n > 0) counts.set(m, n);
  }
  for (const op of ops) if (!counts.has(op.method)) counts.set(op.method, ops.filter((o) => o.method === op.method).length);
  return (
    <span className="flex gap-2 font-mono text-[11px] max-[1100px]:hidden" aria-hidden="true">
      {[...counts.entries()].map(([m, n]) => (
        <span key={m} className={cn("font-semibold", METHOD_TEXT[m] ?? "text-foreground")}>
          {m.toUpperCase()} {n}
        </span>
      ))}
    </span>
  );
}

function Group({ group, doc, openGroup, onGroup, openOps, onOp, claimScroll, note }: { group: OperationGroup; doc: OpenApiDocument; openGroup: boolean; onGroup: () => void; openOps: ReadonlySet<string>; onOp: (id: string) => void; claimScroll: (id: string) => boolean; note: LinkNote | null }) {
  return (
    <section className="rounded-lg border bg-card" data-testid="operation-group" aria-label={group.title}>
      <button type="button" aria-expanded={openGroup} onClick={onGroup} className="flex w-full min-w-0 items-center gap-2 px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring">
        {openGroup ? <ChevronDown aria-hidden="true" className="size-4 flex-none" /> : <ChevronRight aria-hidden="true" className="size-4 flex-none" />}
        <span className="text-[15px] font-semibold">{group.title}</span>
        <span className="min-w-0 truncate font-mono text-[12px] text-muted-foreground" title={group.subtitle}>
          {group.subtitle}
        </span>
        <span className="ml-auto flex flex-none items-center gap-2 text-[12.5px] text-muted-foreground tabular-nums">
          {!openGroup && <MethodCounts ops={group.operations} />}
          {formatCount(group.operations.length)} operation{group.operations.length === 1 ? "" : "s"}
        </span>
      </button>
      {openGroup && (
        <ul className="grid gap-1.5 px-2.5 pb-2.5">
          {group.operations.map((op) => (
            <OperationRow
              key={operationId(op)}
              op={op}
              doc={doc}
              open={openOps.has(operationId(op))}
              onToggle={() => {
                onOp(operationId(op));
              }}
              claimScroll={claimScroll}
              note={note !== null && note.op === operationId(op) ? note.node : null}
            />
          ))}
        </ul>
      )}
    </section>
  );
}

/** useTags reads the tags of the committed spec operations that document
 * the operations, only while grouping by tag. */
function useTags(client: ExplorerClient, doc: OpenApiDocument | null, on: boolean, run: string) {
  const ids = useMemo(() => (doc === null ? [] : documentingOperations(doc.operations)), [doc]);
  return useApiRequest(on && doc !== null && ids.length > 0 ? JSON.stringify(["op-tags", run, ids.length, ids[0] ?? ""]) : null, (signal) => client.operationTags(ids, { signal }));
}

/** PathValuesTarget answers a Settings link to the path value editors:
 * it scrolls to them once, or says why this document has none (they are
 * offered only on routes whose path has an unknown part). */
function PathValuesTarget({ doc }: { doc: OpenApiDocument }) {
  const editors = doc.unresolved.length > 0;
  useEffect(() => {
    if (!editors) return;
    const target = document.getElementById("not-in-document");
    if (target === null) return;
    if (typeof target.scrollIntoView === "function") target.scrollIntoView({ block: "start" });
    target.focus({ preventScroll: true });
  }, [editors]);
  return (
    <p role="status" className="rounded-lg border border-dashed px-3 py-2 text-[13px]" data-testid="path-values-target">
      {editors
        ? `Path values are entered below, under "Unknown path part": ${formatCount(doc.unresolved.length)} route${doc.unresolved.length === 1 ? " has" : "s have"} a part of the path that is not read.`
        : `No route of ${doc.repository} has an unknown path part, so there is no path value to enter here${doc.userValues.length > 0 ? `; the ${String(doc.userValues.length)} value${doc.userValues.length === 1 ? "" : "s"} set by you ${doc.userValues.length === 1 ? "is" : "are"} listed below` : ""}.`}
    </p>
  );
}

function Body({ doc, params, set, client, run, onReload, linked, note }: { doc: OpenApiDocument; params: ExplorerParams; set: (p: Partial<ExplorerParams>) => void; client: ExplorerClient; run: string; onReload: () => void; linked: readonly string[]; note: LinkNote | null }) {
  const documented = doc.operations.some((o) => o.documentedBy.length > 0);
  const group: GroupBy = params.group === "tag" && documented ? "tag" : "file";
  const tags = useTags(client, doc, group === "tag", run);
  const filtered = useMemo(() => doc.operations.filter((o) => matchesFilter(o, params.q)), [doc, params.q]);
  const groups = useMemo(() => {
    if (group === "tag") return tags.state.kind === "ok" ? groupByTag(filtered, tags.state.data) : [];
    return groupByFile(filtered);
  }, [group, tags.state, filtered]);
  const defaultOpen = doc.operations.length <= OPEN_GROUPS_UP_TO || params.q !== "";
  const [toggled, setToggled] = useState<ReadonlySet<string>>(new Set());
  const [openOps, setOpenOps] = useState<ReadonlySet<string>>(() => new Set([...(params.op !== null ? [params.op] : []), ...linked]));
  // The operation a link points at scrolls into view once.
  const scrollTo = useRef<string | null>(params.op);
  const claimScroll = (id: string) => {
    if (scrollTo.current !== id) return false;
    scrollTo.current = null;
    return true;
  };
  const isOpen = (g: OperationGroup) => (toggled.has(g.id) ? !defaultOpen : defaultOpen) || (params.op !== null && g.operations.some((o) => operationId(o) === params.op) && !toggled.has(g.id));
  const setAll = (open: boolean) => {
    setToggled(new Set(open === defaultOpen ? [] : groups.map((g) => g.id)));
  };
  return (
    <>
      <DestinationNotice />
      <EnvironmentBar openAtStart={params.edit === "environments"} />
      {params.edit === "path-values" && <PathValuesTarget doc={doc} />}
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
        <div className="flex items-center gap-2">
          <span className="text-[13px] text-muted-foreground">Group by</span>
          <Segmented<GroupBy>
            label="Group by"
            value={group}
            disabled={documented ? [] : ["tag"]}
            options={[
              { value: "file", text: "Router file" },
              { value: "tag", text: "OpenAPI tag", title: documented ? "the first tag of the committed spec operation that documents each route" : "no committed spec documents a route here" },
            ]}
            onChange={(v) => {
              set({ group: v });
            }}
          />
        </div>
        <div className="flex items-center gap-1">
          <Button
            size="icon-sm"
            variant="ghost"
            title="Expand all groups"
            aria-label="Expand all groups"
            onClick={() => {
              setAll(true);
            }}
          >
            <ChevronsUpDown aria-hidden="true" />
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            title="Collapse all groups"
            aria-label="Collapse all groups"
            onClick={() => {
              setAll(false);
            }}
          >
            <ChevronsDownUp aria-hidden="true" />
          </Button>
        </div>
      </div>
      <Coverage doc={doc} />
      {params.q !== "" && (
        <p className="text-[12.5px] text-muted-foreground" data-testid="filter-note">
          Showing {formatCount(filtered.length)} of {formatCount(doc.operations.length)} operations matching “{params.q}”.
        </p>
      )}
      {doc.operations.length === 0 ? (
        <div className="rounded-lg border border-dashed px-4 py-3 text-[13.5px]" data-testid="no-operations">
          {emptyDocumentText(doc)}
        </div>
      ) : group === "tag" && tags.state.kind !== "ok" ? (
        tags.state.kind === "failed" ? (
          <p className="text-[13px] text-unmatched">The committed spec operations could not be read: {tags.state.error.message}</p>
        ) : (
          <div className="grid gap-2" aria-busy="true">
            <span className="text-[13px] text-muted-foreground">Reading the tags of {documentingOperations(doc.operations).length} committed spec operations…</span>
            <Skeleton className="h-10" />
            <Skeleton className="h-10" />
          </div>
        )
      ) : filtered.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">No operation matches “{params.q}”.</p>
      ) : (
        // One column no wider than the section: a group header's long
        // file path truncates instead of widening every group (about
        // 900 px wide).
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2.5" data-testid="operation-groups">
          {groups.map((g) => (
            <Group
              key={g.id}
              group={g}
              doc={doc}
              openGroup={isOpen(g)}
              onGroup={() => {
                setToggled((t) => {
                  const n = new Set(t);
                  if (n.has(g.id)) n.delete(g.id);
                  else n.add(g.id);
                  return n;
                });
              }}
              openOps={openOps}
              claimScroll={claimScroll}
              note={note}
              onOp={(id) => {
                const n = new Set(openOps);
                const opening = !n.has(id);
                if (opening) n.add(id);
                else n.delete(id);
                setOpenOps(n);
                set({ op: opening ? id : params.op === id ? null : params.op });
              }}
            />
          ))}
        </div>
      )}
      <NotInDocument
        doc={doc}
        client={client}
        reloadKey={run}
        onApplied={onReload}
        focusPrefix={params.prefix}
        onPrefixDone={() => {
          set({ prefix: null });
        }}
      />
    </>
  );
}

/** ExplorerSection is the page: one document, or while the routes belong
 * to several services (ADR 0116) the chosen service's document, or one
 * block per service. client replaces the requests in tests. */
export function ExplorerSection({ status, client = httpExplorerClient, tryItClient = httpTryItClient }: { status: StatusView; client?: ExplorerClient; tryItClient?: TryItClient }) {
  const run = runOf(status);
  const answer = useServices(client.services !== undefined && status.kind === "ok" ? run : null, client.services);
  const { several, services, withoutRoutes } = answer.services;
  const [service, setService] = useServiceChoice(several);
  const waiting = client.services !== undefined && status.kind === "ok" && !answer.ready;
  const parts = useMemo(() => services.filter((s) => selects(service, s.key)), [services, service]);
  const only = service !== null && parts.length === 1 ? (parts[0] ?? null) : null;
  const scopedClient = useMemo(() => (only === null ? client : (client.forService?.(only.key) ?? client)), [client, only]);
  const scopedTryIt = useMemo(() => (only === null ? tryItClient : (tryItClient.forService?.(only.key) ?? tryItClient)), [tryItClient, only]);
  if (!several || waiting) return <OneDocument status={status} client={client} tryItClient={tryItClient} waiting={waiting} />;
  const select = (
    <ServiceSelect
      options={serviceOptions(services.map((owner) => ({ owner, n: owner.routes })))}
      service={service}
      onService={setService}
      title="One OpenAPI document per service"
    />
  );
  if (only !== null) {
    return (
      <OneDocument
        key={only.key}
        status={status}
        client={scopedClient}
        memberClient={client}
        tryItClient={scopedTryIt}
        service={only}
        serviceSelect={select}
        onAllServices={() => {
          setService(null);
        }}
      />
    );
  }
  return (
    <ServiceBlocks
      key={service ?? ""}
      run={run}
      client={client}
      tryItClient={tryItClient}
      parts={parts}
      service={service}
      serviceName={service === NOT_KNOWN ? "a folder whose service is not known" : (withoutRoutes.find((o) => o.key === service)?.label ?? null)}
      onAll={() => {
        setService(null);
      }}
      serviceSelect={select}
    />
  );
}

/** OneDocument shows one generated document: the repository's, a
 * member's, or one service's. */
function OneDocument({
  status,
  client,
  memberClient = client,
  tryItClient,
  waiting = false,
  service = null,
  serviceSelect,
  onAllServices,
}: {
  status: StatusView;
  client: ExplorerClient;
  /** The client of the whole member, for the member select's counts. */
  memberClient?: ExplorerClient;
  tryItClient: TryItClient;
  /** The services are still being read: which document to show is open. */
  waiting?: boolean;
  service?: ServiceOwner | null;
  serviceSelect?: ReactNode;
  onAllServices?: () => void;
}) {
  const hash = useHash();
  const params = parseExplorerParams(hash);
  const project = useProject();
  const run = runOf(status);
  const [naming, setNaming] = useState<NamingState | null>(null);
  const pending = usePendingLinks(service);
  const [reload, setReload] = useState(0);
  const version = useServicesVersion();
  const request = useApiRequest(status.kind === "ok" && !waiting ? JSON.stringify(["openapi", run, reload, version]) : null, (signal) => client.document({ signal }));
  const answered = useKept(request.state, `${run}-${String(reload)}`);
  const retry = request.retry;
  const set = (p: Partial<ExplorerParams>) => {
    replaceHash(explorerHash({ ...params, ...p }));
  };
  const doc = answered.kind === "ok" && answered.data.kind === "document" ? answered.data.document : null;
  // "Open in Explorer" from the API section names a route identity: open
  // the operations the document writes for it (the first in the hash), or
  // say why there is none. A route collapsed into another's operation as an
  // equivalent registration keeps route= beside op=, for the note.
  const linkedTo = doc !== null && params.route !== null ? routeOperations(doc, params.route) : { ops: [], equivalent: false };
  const routeOps = linkedTo.ops;
  const first = routeOps[0];
  const shown: ExplorerParams = first !== undefined && params.op === null ? { ...params, view: "operations", op: operationId(first), route: linkedTo.equivalent ? params.route : null } : params;
  const shownHash = explorerHash(shown);
  // A link to a route of another service: show every service, where it is.
  const elsewhere = service !== null && doc !== null && params.route !== null && first === undefined && !namesRoute(doc, params.route);
  const showAll = useEffectEvent(() => {
    onAllServices?.();
  });
  useEffect(() => {
    if (elsewhere) showAll();
  }, [elsewhere]);
  const scope = useMemo(() => (service === null ? null : { service, parts: [service] }), [service]);
  useEffect(() => {
    if (first !== undefined && params.op === null) replaceHash(shownHash);
  }, [first, params.op, shownHash]);
  const equivalentOf = linkedTo.equivalent && first !== undefined && shown.op === operationId(first) ? operationId(first) : null;
  // The chips' editor links: one endpoint detail per route and editor,
  // requested when an operation is opened, kept until the index, the
  // member or the client changes.
  const generation = doc !== null ? JSON.stringify([run, reload, doc.repository]) : null;
  const routeLinks = useMemo(() => {
    const load = client.routeLinks;
    if (load === undefined || generation === null) return null;
    return routeLinksCache((route, editor, signal) => load(route, editor, { signal }), generation);
  }, [client, generation]);
  return (
    <TryItProvider client={tryItClient} scope={scope} reloadKey={`${run}-${String(reload)}-${String(version)}`}>
    <RouteLinksProvider source={routeLinks}>
    <div className="grid min-w-0 gap-3" data-testid="explorer">
      <header className="grid gap-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <h1 className="text-[22px] font-semibold tracking-tight">Explorer</h1>
          <MemberSelect client={memberClient} run={run} />
          {doc !== null && project === null && (
            <span className="rounded-md border bg-muted/60 px-2 py-0.5 text-[13px]" title={`repository ${doc.repository}`}>
              {doc.repository}
            </span>
          )}
          {serviceSelect}
          {service !== null && <ServiceNaming owner={service} open={naming} onOpen={setNaming} />}
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <Segmented
              label="View"
              value={params.view}
              options={[
                { value: "operations", text: "Operations" },
                { value: "spec", text: "Spec" },
              ]}
              onChange={(v) => {
                set({ view: v });
              }}
            />
            {doc !== null && <DownloadButtons client={client} repository={doc.repository} service={service} />}
          </div>
        </div>
        {doc !== null && (
          <p className="text-[13px] text-muted-foreground" data-testid="explorer-summary">
            {doc.counts.operations} operation{doc.counts.operations === 1 ? "" : "s"} generated from {doc.index !== null ? `the index of ${formatShortTime(doc.index.finishedAt)}` : "an empty index"}
            {doc.importedSpecs.length > 0 ? ` · ${String(doc.operations.filter((o) => o.documentedBy.length > 0).length)} also documented by a committed spec` : ""}
            {service !== null ? (service.known ? " · one document per service" : ` · the service of the routes in ${service.label} is not known`) : project !== null ? ` · every count is of ${doc.repository}'s own document` : ""}
          </p>
        )}
      </header>
      <NamedServicePanel />
      {service !== null && <ServiceContradiction owner={service} />}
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
      {answered.kind === "failed" ? (
        <div role="alert" className="rounded-lg border border-unmatched/40 bg-unmatched-soft px-3 py-2 text-[13px]">
          The document could not be read: {answered.error.message}
          {answered.error instanceof ApiError && answered.error.code === "invalid_config" ? " Fix graphvein.yaml: the values set by you would otherwise be dropped silently." : ""}{" "}
          <button type="button" className="underline" onClick={retry}>
            Retry
          </button>
        </div>
      ) : answered.kind === "ok" && answered.data.kind === "members" ? (
        <div className="rounded-lg border px-3 py-2 text-[13px]">
          Project {answered.data.list.project}: one document per member ({answered.data.list.members.map((m) => m.repository).join(", ")}). Choose a member in the sidebar.
        </div>
      ) : doc === null ? (
        <div className="grid gap-2" aria-busy="true" data-testid="explorer-loading">
          <Skeleton className="h-11" />
          <Skeleton className="h-28" />
          <Skeleton className="h-28" />
        </div>
      ) : shown.view === "spec" ? (
        <SpecView doc={doc} client={client} reloadKey={`${run}-${String(reload)}`} />
      ) : (
        <>
        {params.route !== null && first === undefined && (
          <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-dashed px-3 py-2 text-[13px]" data-testid="route-absent">
            <span>{routeAbsentText(doc, params.route)}</span>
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
        <Body
          doc={doc}
          params={shown}
          linked={params.op === null ? routeOps.map(operationId) : []}
          note={
            params.route !== null && equivalentOf !== null
              ? {
                  op: equivalentOf,
                  node: (
                    <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-dashed bg-card px-3 py-2 text-[13px]" data-testid="route-equivalent">
                      <span>
                        Route {params.route} is an equivalent registration of {equivalentOf}: the document writes them as one operation, the first registration&apos;s, as the matcher picks it.
                      </span>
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
                  ),
                }
              : null
          }
          set={set}
          client={client}
          run={`${run}-${String(reload)}`}
          onReload={() => {
            setReload((r) => r + 1);
          }}
        />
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

export default ExplorerSection;
