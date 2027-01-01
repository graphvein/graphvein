// The endpoint list (left pane): one group per transport with a sticky
// header, fixed-height rows in a windowed listbox, a filter box and a
// footer with counts and the key hint. On the "All" tab the CLI commands
// and MCP tools follow the call transports, fact records only (row
// EF-125): the inferred ones stay on their own tabs, apart.

import { KeyRound, ListFilter } from "lucide-react";
import { useMemo } from "react";

import { NO_LINKED_CALLER_HINT, POSSIBLY_CALLED, TRANSPORT_LABEL, endpointNoun, isNeverRow, isPossiblyCalledRow, neverCalledLabel, transportLabel } from "@/api/categories";
import type { CliEndpointRow, EndpointRow, EntrySummary, EntryTransport, McpEndpointRow, Transport, TransportSummary } from "@/api/endpoints";
import { ColumnIcon, MarkerColumnHeader, MarkerIcon, MarkerLegend, MarkerSlots, type LegendItem } from "@/components/markers/Markers";
import { TooltipProvider } from "@/components/ui/tooltip";
import { VirtualList, type VirtualItem } from "@/components/VirtualList";
import { useLabelStyle } from "@/hooks/useLabels";
import { label } from "@/lib/labels";
import { countWords, markerColumns, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { AssumptionLine } from "@/components/Assumptions";
import { NO_PATH_TITLE, NO_PATH_WORDS, noPathKind, pathAssumption } from "@/lib/routePath";
import { frameworkName, frameworksBeside } from "@/lib/frameworks";
import { namesText } from "@/lib/words";
import { cn } from "@/lib/utils";
import { filesWhere } from "@/sections/api/coverage";
import { entryHits, entryMatches, entryTypedName, FLAG_WORDS, handlerName, languageList, unmarkedFlags } from "@/sections/api/entryParts";
import { AssumedLine, LoginLegend, LoginSelect, NOT_ASSUMED, OpenSwitch, type LoginControl } from "@/sections/api/login/LoginControls";
import { keepsLogin, loginCounts, NO_LOGIN_FILTER, withLogin } from "@/sections/api/login/loginFilter";
import { assumedTitle, loginAria, loginHit, STATE_TITLE } from "@/sections/api/login/loginText";
import type { LoginAssumption } from "@/api/loginCheck";
import { ENTRY_LABEL, EntryBadge, Method, PathText, TransportBadge } from "@/sections/api/parts";
import type { ChangeItem } from "@/api/changes";
import { itemsFor, markerTitle, VIEW_GROUPS } from "@/sections/changes/markers";
import { serviceTitle, type ServiceOwner } from "@/api/services";
import { serviceLabel } from "@/shell/service";
import { groupHash } from "@/sections/changes/params";
import { ChangeMarker } from "@/shell/ChangeMarker";
import { useChangeMarkers } from "@/shell/markers";
import { formatCount } from "@/lib/count";

export const ROW_HEIGHT = 34;
export const HEADER_HEIGHT = 36;

type EntryRow = CliEndpointRow | McpEndpointRow;

type ListItem =
  | (VirtualItem & { kind: "header"; entry?: undefined; summary: TransportSummary; shown: number; never: number; possibly: number; columns: MarkerKind[]; login: boolean })
  | (VirtualItem & { kind: "row"; entry?: undefined; row: EndpointRow; columns: MarkerKind[]; hits: MarkerHit[]; login: boolean; service: ServiceOwner | null; callersCh: number })
  | (VirtualItem & { kind: "header"; entry: EntrySummary; shown: number; columns: MarkerKind[] })
  | (VirtualItem & { kind: "row"; entry: EntrySummary; row: EntryRow; columns: MarkerKind[]; service: ServiceOwner | null });

/** entryAriaLabel is the accessible name of a CLI or MCP row in the "All"
 * list: what the user types or sees, the handler, and that callers are
 * not modelled (never a caller count). */
export function entryAriaLabel(row: EntryRow): string {
  return `${ENTRY_LABEL[row.transport]} ${entryTypedName(row)}, ${handlerName(row)}, callers not modelled`;
}

/** filterWords names what the filter covers in this repository: a list with
 * routes and procedures says "Filter routes and procedures". */
export function filterWords(transports: readonly Transport[], entries: readonly EntryTransport[], frameworks: readonly string[] = []): string {
  const electron = frameworks.includes("electron");
  const words = [
    ...(transports.includes("http") ? ["routes"] : []),
    ...(transports.includes("rpc") ? ["procedures"] : []),
    ...(transports.includes("server_action") ? ["actions"] : []),
    ...(transports.includes("tauri_ipc") && electron ? ["channels"] : []),
    ...((transports.includes("tauri_ipc") && (!electron || frameworks.includes("tauri"))) || entries.includes("cli") ? ["commands"] : []),
    ...(entries.includes("mcp") ? ["tools"] : []),
  ];
  // More than two would not fit beside the login filter; the accessible name
  // of the field has them all.
  if (words.length === 0) return "Filter this list";
  return `Filter ${words.length > 2 ? `${words.slice(0, 2).join(", ")}, …` : namesText(words)}`;
}

/** endpointLabel is the text a row stands for (search, aria-label). */
export function endpointLabel(row: EndpointRow): string {
  if (row.transport === "http") {
    // A path whose prefix the code does not fix is shown with "…" for the
    // prefix (T033 row UP-29), never as a full path.
    const path = row.path ?? row.prefix_unknown?.path ?? row.pattern ?? row.name;
    return `${row.method ?? "?"} ${path}`;
  }
  if (row.transport === "server_action") return row.action ?? row.name;
  if (row.transport === "rpc") return row.path ?? row.name;
  return row.command ?? row.name;
}

/** rowAriaLabel is the accessible name of a list row: transport,
 * endpoint and how many callers it has in scope (neverCalledLabel). */
export function rowAriaLabel(row: EndpointRow, scope: string): string {
  const n = row.caller_count;
  const p = row.project_caller_count ?? 0;
  const callers = isPossiblyCalledRow(row)
    ? POSSIBLY_CALLED
    : n === 0 && p === 0
      ? mayBeCalled(row)
        ? MAY_BE_CALLED
        : neverCalledLabel(scope, undefined, row.project_caller_count !== null).toLowerCase()
      : n === 1
        ? "1 caller"
        : `${formatCount(n)} callers`;
  const project = p > 0 ? `, ${String(p)} from other repositories` : "";
  const d = row.documentation_caller_count ?? 0;
  const docs = n === 0 && d > 0 ? `, only called from documentation examples (${String(d)})` : "";
  return `${transportLabel(row.transport, [row.framework])} ${endpointLabel(row)}${row.place === undefined ? "" : ` in ${row.place}`}, ${callers}${project}${docs}`;
}

/** MAY_BE_CALLED labels a server action without a linked use that an
 * unread use (a prop, an argument, a member read) may reach (T024b R1):
 * it is never shown as having no linked caller. */
export const MAY_BE_CALLED = "may be called (unread use)";

/** mayBeCalled reports a row the server flags unread_use. */
export function mayBeCalled(row: EndpointRow): boolean {
  return row.flags.includes("unread_use");
}

/** matchesFilter searches method, path, pattern, command, name and file. */
export function matchesFilter(row: EndpointRow, q: string): boolean {
  if (q === "") return true;
  const hay = [endpointLabel(row), row.name, row.file, row.transport === "http" ? (row.pattern ?? "") : (row.handler ?? "")]
    .join(" ")
    .toLowerCase();
  return hay.includes(q.toLowerCase());
}

/** PREFIX_UNKNOWN marks a route path whose prefix the code does not fix
 * (T033 row UP-29); the row's tooltip names the reason. */
export const PREFIX_UNKNOWN = "prefix unknown";

/** noPathText is the marker and tooltip of an http row with neither a
 * full path nor an unknown-prefix path, from the server's flags: shadowed,
 * path_withheld (row CR-44), else "path not known"; never "not mounted"
 * (ADR 0089 Revision 5). */
export function noPathText(row: EndpointRow): { text: string; title: string } {
  const kind = noPathKind(row.flags.includes("shadowed"), row.flags.includes("path_withheld"));
  return { text: NO_PATH_WORDS[kind], title: NO_PATH_TITLE[kind] };
}

/** ROUTE_FLAG_MARKER is the marker of each route flag (T117 A': an icon
 * in the row's marker column, always shown) and the row's own words for
 * it (the tooltip and the accessible name). */
const ROUTE_FLAG_MARKER: readonly { flag: string; kind: MarkerKind; text: string }[] = [
  { flag: "conditional", kind: "conditional", text: "Conditional: some composed paths depend on a runtime condition" },
  { flag: "shadowed", kind: "mount_shadowed", text: "Shadowed: a mount added before the route takes every composed path first; the route is mounted, no path is stored" },
  { flag: "path_withheld", kind: "path_withheld", text: `Path withheld: ${NO_PATH_TITLE.withheld}` },
  { flag: "path_assumed", kind: "path_assumed", text: "Path assumption: a composed path rests on an assumption (a mount at an unknown prefix or a mounted app's catch-all may answer first, or a wrapper); the endpoint names it" },
  { flag: "cfg_gated", kind: "cfg_gated", text: "cfg-gated: registered only in some build configurations" },
  { flag: "test_only", kind: "test_scope", text: "Test only" },
  { flag: "unreachable", kind: "unreachable", text: "Unreachable registration" },
];

/** routeHits are a route, Tauri command or server action row's markers:
 * its flags and its test scope. */
export function routeHits(row: EndpointRow): MarkerHit[] {
  const out: MarkerHit[] = [];
  for (const m of ROUTE_FLAG_MARKER) {
    if (row.flags.includes(m.flag) && !out.some((h) => h.kind === m.kind)) out.push({ kind: m.kind, text: m.text });
  }
  if (row.scope === "test") {
    if (!out.some((h) => h.kind === "test_scope")) out.push({ kind: "test_scope", text: "Registered in test code." });
  } else if (row.flags.includes("test_paths_only")) out.push({ kind: "test_scope", text: "Graphvein saw this route mounted in tests only." });
  else if (row.flags.includes("test_paths")) out.push({ kind: "test_mount" });
  const docs = row.documentation_caller_count ?? 0;
  if (row.caller_count === 0 && docs > 0) {
    // T124 (PREB wording): only documentation examples call it. The
    // marker carries the count; the row gets no extra text.
    out.push({ kind: "docs_only", text: `Only called from documentation examples: ${docs === 1 ? "1 caller is a code example" : `${formatCount(docs)} callers are code examples`} in the documentation, not production code` });
  }
  return out;
}

function CallerCount({ n, scope, may = false, project = null, possible = null }: { n: number; scope: string; may?: boolean; project?: number | null; possible?: number | null }) {
  if (n === 0 && may) {
    return <span className="rounded-[4px] bg-other-soft px-1.5 text-[11.5px] leading-[18px] whitespace-nowrap text-other">{MAY_BE_CALLED}</span>;
  }
  // Project mode (T022 B9): calls of other repositories linked to the
  // route; the route then has a linked caller in the project.
  if (n === 0 && (project ?? 0) === 0 && possible !== null && possible > 0) {
    // T022 review: only ambiguous or incomplete calls of other
    // repositories may reach it.
    return (
      <span
        className="rounded-[4px] bg-other-soft px-1.5 text-[11.5px] leading-[18px] whitespace-nowrap text-other"
        title={`${String(possible)} ${possible === 1 ? "call" : "calls"} of other repositories may call it; not linked`}
        data-testid="possibly-called"
      >
        {POSSIBLY_CALLED}
      </span>
    );
  }
  if (project !== null && project > 0) {
    return (
      <span className="text-xs whitespace-nowrap text-muted-foreground tabular-nums" title={`${String(n)} in this repository, ${String(project)} from other repositories of the project`}>
        {n} <span className="text-brand-text">+{project}</span> {n + project === 1 ? "caller" : "callers"}
      </span>
    );
  }
  return n > 0 ? (
    <span className="text-xs whitespace-nowrap text-foreground tabular-nums">
      {n} {n === 1 ? "caller" : "callers"}
    </span>
  ) : (
    <NoCaller scope={scope} project={project !== null} />
  );
}

/** NoCaller is the caller cell of a row with no linked caller: quiet text
 * ("0 linked", label row 69), not a chip, since most rows of a large
 * repository carry it (T071 question 9). The headline's sentence is in the
 * tooltip and the group header counts the rows. */
function NoCaller({ scope, project }: { scope: string; project: boolean }) {
  const l = label(useLabelStyle(), "rowNoCaller", { full: neverCalledLabel(scope, undefined, project), hint: NO_LINKED_CALLER_HINT });
  return (
    <span className="text-xs whitespace-nowrap text-muted-foreground tabular-nums" title={l.title} data-testid="row-no-caller">
      {l.text}
    </span>
  );
}

/** SERVICE_COLUMN is the width of the service column: fixed, so the names
 * of every row start at one place and a long one is cut (its full text is
 * the tooltip and the row's accessible name). */
const SERVICE_COLUMN = "84px";

/** serviceWords is a row's service in its accessible name. */
function serviceWords(o: ServiceOwner): string {
  return o.known ? `service ${o.label}` : `folder ${o.label}, service not known`;
}

/** ServiceName is the muted service of a row; a folder whose service is
 * not known is in the code font with a trailing slash. */
function ServiceName({ owner }: { owner: ServiceOwner }) {
  return (
    <span className={cn("truncate text-xs text-muted-foreground", !owner.known && "font-mono text-[11.5px]")} title={serviceTitle(owner)} data-testid="row-service" data-known={owner.known}>
      {owner.label}
    </span>
  );
}

/** callerText is about what CallerCount shows, to size its column when
 * the service column stands before it. */
function callerText(r: EndpointRow): string {
  if (r.caller_count === 0 && mayBeCalled(r)) return `${MAY_BE_CALLED}....`;
  if (isPossiblyCalledRow(r)) return `${POSSIBLY_CALLED}....`;
  const p = r.project_caller_count ?? 0;
  if (p > 0) return `${String(r.caller_count)} +${formatCount(p)} callers`;
  return r.caller_count > 0 ? `${formatCount(r.caller_count)} callers` : "0 linked.";
}

/** loginAssumedHit marks a row whose login check rests on an assumption;
 * the line above the list says it once. */
function loginAssumedHit(on: readonly LoginAssumption[]): MarkerHit[] {
  return on.length === 0 ? [] : [{ kind: "login_assumed", text: assumedTitle(on) }];
}

/** RowMarkers is the row's marker column and, right of it, its login
 * check: one slot whose icon is the state (login: some row of the group
 * has one). */
function RowMarkers({ row, columns, hits, login, selected }: { row: EndpointRow; columns: readonly MarkerKind[]; hits: readonly MarkerHit[]; login: boolean; selected: boolean }) {
  const slots = <MarkerSlots columns={columns} hits={hits} active={selected} />;
  if (!login) return slots;
  return (
    <span className="inline-flex flex-none items-center gap-0.5">
      {slots}
      <TooltipProvider delayDuration={200}>
        {row.login_check === undefined ? <span aria-hidden="true" className="size-[18px]" /> : <MarkerIcon hit={loginHit(row.login_check)} active={selected} />}
      </TooltipProvider>
    </span>
  );
}

function Row({ row, scope, selected, mark, columns, hits, login, service, callersCh }: { row: EndpointRow; scope: string; selected: boolean; mark: Mark | null; columns: readonly MarkerKind[]; hits: readonly MarkerHit[]; login: boolean; service: ServiceOwner | null; callersCh: number }) {
  // The marker follows the path in the same cell and shrinks before it:
  // the path keeps at least about half the cell, cut with an ellipsis,
  // and the row's tooltip has the full text (T019 Revision 5, R5-6). In a
  // cell narrower than 200 px (a side-by-side window) the marker is a dot.
  const marker = mark === null ? null : <ChangeMarker items={mark.items} baseText={mark.baseText} as="decoration" className="max-w-[45%] min-w-[3.5rem] flex-[0_1_auto]" shrinkInCell />;
  const cls = cn(
    "group/row group/mrow grid h-full cursor-pointer items-center gap-2 border-b border-border/70 px-3 text-[13px] hover:bg-accent/70",
    selected && "bg-brand-soft shadow-[inset_2px_0_0_hsl(var(--brand))] hover:bg-brand-soft",
  );
  const callers = <CallerCount n={row.caller_count} scope={scope} may={mayBeCalled(row)} project={row.project_caller_count} possible={row.project_possible_caller_count} />;
  // With the service column the callers' cell has one width in every row,
  // so the names stand in one column.
  const tail = service === null ? callers : (
    <>
      <ServiceName owner={service} />
      <span className="text-right" style={{ minWidth: `${String(callersCh * 0.82)}ch` }}>
        {callers}
      </span>
    </>
  );
  const tracks = `${service === null ? "" : `${SERVICE_COLUMN} `}auto${columns.length > 0 || login ? " auto" : ""}`;
  if (row.transport === "http") {
    return (
      <div
        className={cls}
        style={{ gridTemplateColumns: `54px minmax(0,1fr) ${tracks}` }}
        title={
          row.path !== null
            ? endpointLabel(row)
            : row.prefix_unknown !== null
              ? `${endpointLabel(row)} · ${row.prefix_unknown.reason_text}`
              : `${endpointLabel(row)} · ${noPathText(row).title}`
        }
      >
        <Method method={row.method} />
        <span className="@container/cell flex min-w-0 items-center gap-1.5">
          <span className="min-w-0 flex-[1_1_auto] truncate font-mono text-[12.5px]" data-testid="endpoint-path">
            {row.path !== null ? (
              <PathText path={row.path} />
            ) : row.prefix_unknown !== null ? (
              <span>
                <PathText path={row.prefix_unknown.path} />{" "}
                <span className="font-sans text-xs text-muted-foreground" data-testid="prefix-unknown">
                  {PREFIX_UNKNOWN}
                </span>
              </span>
            ) : (
              <>
                <PathText path={row.pattern ?? row.name} />{" "}
                <span className="font-sans text-xs text-muted-foreground" data-testid="no-path">
                  {noPathText(row).text}
                </span>
              </>
            )}
          </span>
          {/* Another file has the same route: only this tells them apart. */}
          {row.place !== undefined && (
            <span className="max-w-[45%] flex-none truncate font-mono text-[11.5px] text-muted-foreground" title={row.place} data-testid="row-place">
              {row.place}
            </span>
          )}
          {marker}
        </span>
        {tail}
        <RowMarkers row={row} columns={columns} hits={hits} login={login} selected={selected} />
      </div>
    );
  }
  return (
    <div className={cls} style={{ gridTemplateColumns: `minmax(0,1fr) ${tracks}` }} title={endpointLabel(row)}>
      <span className="@container/cell flex min-w-0 items-center gap-1.5">
        <span className="min-w-0 flex-[1_1_auto] truncate font-mono text-[12.5px]" data-testid="endpoint-path">
          {row.transport === "server_action" ? (
            (row.action ?? <span className="text-muted-foreground">anonymous inline action</span>)
          ) : row.transport === "rpc" ? (
            <>
              {row.path ?? row.name}
              {row.procedure_type !== null && <span className="ml-2 font-sans text-xs text-muted-foreground">{row.procedure_type}</span>}
            </>
          ) : (
            row.command ?? <span className="text-muted-foreground">{row.name} ({row.framework === "electron" ? "channel not read" : "entry not resolved"})</span>
          )}
        </span>
        {marker}
      </span>
      {tail}
      <RowMarkers row={row} columns={columns} hits={hits} login={login} selected={selected} />
    </div>
  );
}

const HEADER_EDGE: Record<Transport, string> = {
  http: "shadow-[inset_3px_0_0_hsl(var(--http-bar))]",
  tauri_ipc: "shadow-[inset_3px_0_0_hsl(var(--ipc-bar))]",
  server_action: "shadow-[inset_3px_0_0_hsl(var(--action-bar))]",
  rpc: "shadow-[inset_3px_0_0_hsl(var(--action-bar))]",
};

/** Header is a call transport's group header, pinned while its rows
 * scroll: the counts, and at its right end the column header of the
 * rows' marker column (T117 A'; the legend is under the list). */
function Header({
  summary,
  shown,
  never,
  possibly,
  columns,
  login,
  repository,
  scope,
  filtered,
  total,
}: {
  summary: TransportSummary;
  shown: number;
  never: number;
  possibly: number;
  columns: readonly MarkerKind[];
  login: boolean;
  repository: string;
  scope: string;
  filtered: boolean;
  /** Every row of the transport when a service is chosen, else null. */
  total: number | null;
}) {
  const noCaller = neverCalledLabel(scope, undefined, summary.never_called_in_project !== null).toLowerCase();
  return (
    <MarkerColumnHeader
      columns={columns}
      trailing={login ? <ColumnIcon Icon={KeyRound} text="login check" column="login" /> : undefined}
      testId="endpoint-group-header"
      className={cn(
        "@container/hdr h-full border-b bg-card pr-3 pl-[9px] text-[12.5px]",
        HEADER_EDGE[summary.transport],
      )}
    >
      <TransportBadge transport={summary.transport} frameworks={summary.frameworks} />
      {/* The repository and frameworks are in the strip above; a narrow
          header leaves them out before its counts. */}
      <span className="truncate text-muted-foreground @max-[560px]/hdr:hidden">
        {repository}
        {frameworksBeside(summary.transport, summary.frameworks).map((f) => ` · ${f}`).join("")}
      </span>
      <span className="ml-auto flex min-w-0 items-center gap-2.5 whitespace-nowrap tabular-nums @max-[400px]/hdr:gap-2">
        <span className="flex-none">
          <b className="font-semibold">{shown}</b>
          {filtered || total !== null ? <span className="text-muted-foreground"> of {total ?? summary.endpoints.length}</span> : null}{" "}
          <span className="text-muted-foreground @max-[400px]/hdr:sr-only">{endpointNoun(summary.transport, total ?? summary.endpoints.length, summary.frameworks)}</span>
        </span>
        {/* A narrow header leaves out where the callers were looked for: the
            tooltip says it. */}
        <span className="flex-none text-muted-foreground" title={`${String(never)} ${noCaller}\n${NO_LINKED_CALLER_HINT}`} data-testid="group-no-caller">
          {never} no linked caller<span className="@max-[400px]/hdr:hidden">{noCaller.replace(/^no linked caller/, "")}</span>
        </span>
        {possibly > 0 && (
          <span className="truncate text-muted-foreground" title={`${String(possibly)} ${POSSIBLY_CALLED}`} data-testid="possibly-called-count">
            {possibly} {POSSIBLY_CALLED}
          </span>
        )}
      </span>
    </MarkerColumnHeader>
  );
}

/** groupLegendItems is the legend of one group of the list: each marker
 * of its rows once, with the count of rows that carry it. */
export function groupLegendItems(hits: readonly (readonly MarkerHit[])[], columns: readonly MarkerKind[]): LegendItem[] {
  return columns.map((k) => {
    const n = hits.filter((h) => h.some((x) => x.kind === k)).length;
    return { kind: k, count: countWords(n, hits.length, n === hits.length), testId: k === "path_assumed" ? "group-path-assumed" : undefined };
  });
}

/** ListLegend is the legend under the list (never pinned): per group with
 * markers, its transport and each marker's words and count. The path
 * assumption's entry reads label row 70. */
function ListLegend({ groups }: { groups: readonly { key: string; name: string; items: LegendItem[]; noun: string; shown: number; assumed: number }[] }) {
  const style = useLabelStyle();
  const shown = groups.filter((g) => g.items.length > 0);
  if (shown.length === 0) return null;
  return (
    <div className="grid gap-0.5 border-t px-3 py-1.5" data-testid="endpoints-legend">
      {shown.map((g) => (
        <div key={g.key} className="flex min-w-0 items-baseline gap-2 text-[12px]">
          {shown.length > 1 && <span className="flex-none font-medium text-muted-foreground">{g.name}</span>}
          <MarkerLegend
            items={g.items.map((it) => {
              if (it.kind !== "path_assumed") return it;
              const l = label(style, "groupAssumed", { count: g.assumed, of: g.shown, noun: g.noun });
              return { ...it, text: l.text, title: l.title };
            })}
          />
        </div>
      ))}
    </div>
  );
}

/** EntryHeader is a CLI or MCP group of the "All" list: the fact count,
 * the frameworks, that callers are not modelled, the inferred records
 * left to the transport's tab and, for a mixed repository, the server's
 * partial sentence in the title (row EF-125). */
function EntryHeader({ summary, shown, repository, filtered, total, columns }: { summary: EntrySummary; shown: number; repository: string; filtered: boolean; total: number | null; columns: readonly MarkerKind[] }) {
  const t = summary.transport;
  const noun = t === "cli" ? (summary.fact_count === 1 ? "command" : "commands") : summary.fact_count === 1 ? "tool" : "tools";
  return (
    <MarkerColumnHeader
      columns={columns}
      className={cn(
        "@container/hdr h-full border-b bg-card pr-3 pl-[9px] text-[12.5px]",
        t === "cli" ? "shadow-[inset_3px_0_0_hsl(var(--cli-bar))]" : "shadow-[inset_3px_0_0_hsl(var(--mcp-bar))]",
      )}
      testId={`entry-group-${t}`}
    >
      <EntryBadge transport={t} />
      <span className="truncate text-muted-foreground @max-[560px]/hdr:hidden">
        {repository}
        {summary.frameworks.length > 0 ? ` · ${summary.frameworks.map(frameworkName).join(", ")}` : ""}
      </span>
      <span className="ml-auto flex items-center gap-2.5 tabular-nums">
        <span title={summary.partial === null ? undefined : `${summary.partial}.`}>
          <b className="font-semibold">{shown}</b>
          {filtered || total !== null ? <span className="text-muted-foreground"> of {total ?? summary.fact_count}</span> : null} <span className="text-muted-foreground">{noun}</span>
          {summary.partial !== null && summary.languages_read.length > 0 && <span className="text-muted-foreground"> in {languageList(summary.languages_read)} code</span>}
        </span>
        <span className="text-muted-foreground" title="Shells, scripts and MCP clients call these from outside the repository">
          callers not modelled
        </span>
        {summary.inferred_count > 0 && (
          <span className="text-dynamic" title={`${formatCount(summary.inferred_count)} more hold only under named assumptions: listed apart on the ${ENTRY_LABEL[t]} tab, never in this list`} data-testid={`entry-group-inferred-${t}`}>
            +{formatCount(summary.inferred_count)} inferred on the {ENTRY_LABEL[t]} tab
          </span>
        )}
      </span>
    </MarkerColumnHeader>
  );
}

/** EntryListRow is a fact CLI command or MCP tool in the "All" list: the
 * name the user types or sees, the flags without a marker in words, a
 * proven handler's name and the marker column (the same markers as the
 * CLI and MCP tabs); no caller cell (callers are not modelled). */
function EntryListRow({ row, selected, columns, service }: { row: EntryRow; selected: boolean; columns: readonly MarkerKind[]; service: ServiceOwner | null }) {
  const proven = row.handler === "function" && row.handler_id !== null;
  return (
    <div
      className={cn(
        "group/row group/mrow grid h-full cursor-pointer items-center gap-2 border-b border-border/70 px-3 text-[13px] hover:bg-accent/70",
        selected && "bg-brand-soft shadow-[inset_2px_0_0_hsl(var(--brand))] hover:bg-brand-soft",
      )}
      style={{ gridTemplateColumns: `minmax(0,1fr) auto ${service === null ? "" : `${SERVICE_COLUMN} `}auto auto` }}
      title={entryTypedName(row)}
      data-testid="all-entry-row"
    >
      <span className="min-w-0 truncate font-mono text-[12.5px]" data-testid="endpoint-path">
        {entryTypedName(row)}
      </span>
      <span className="flex items-center gap-1">
        {unmarkedFlags(row).map((f) => (
          <span key={f} className="inline-flex h-[18px] flex-none items-center rounded-[5px] border bg-muted px-1.5 text-[11px] text-muted-foreground">
            {FLAG_WORDS[f] ?? f}
          </span>
        ))}
      </span>
      {service !== null && <ServiceName owner={service} />}
      <span className="font-mono text-xs whitespace-nowrap text-foreground">{proven ? handlerName(row) : ""}</span>
      <MarkerSlots columns={columns} hits={entryHits(row, [])} active={selected} />
    </div>
  );
}

export interface EndpointListProps {
  transports: TransportSummary[];
  /** The CLI and MCP summaries listed after the call transports (the
   * "All" tab, row EF-125): their fact rows only. */
  entries?: EntrySummary[];
  repository: string;
  /** The owners the rows' service keys name: the service column is shown
   * while they are given (all services, ADR 0116). total says how many
   * rows there are without the service filter, when one is chosen. */
  owners?: readonly ServiceOwner[] | null;
  totals?: ReadonlyMap<string, number> | null;
  /** The scope the caller counts were read in (the endpoints answer's scope). */
  scope: string;
  query: string;
  onQuery: (q: string) => void;
  selected: string | null;
  onSelect: (id: string) => void;
  /** The login check filter and export (ADR 0131), shown while the routes
   * carry a login check. */
  login?: LoginControl | undefined;
}

/** optionId is the DOM id of an endpoint's list option. */
export function optionId(id: string): string {
  return `ep-${encodeURIComponent(id).replace(/%/g, "_")}`;
}

/** Mark is a row's "changed since" marker. */
interface Mark {
  items: ChangeItem[];
  baseText: string;
}

/** restingOn are the ids that a row's path with an unknown prefix rests on. */
function restingOn(row: EndpointRow): readonly string[] {
  return row.transport === "http" ? (row.prefix_unknown?.assumptions ?? []) : [];
}

/** PathsLine says once, above the list, what the paths of its routes with an
 * unknown prefix rest on and how many routes that covers. */
function PathsLine({ items, texts }: { items: readonly (readonly string[])[]; texts: ReadonlyMap<string, string> }) {
  const all = [...new Set(items.flat())].map((id) => ({ ...pathAssumption(id, texts.get(id) ?? null), id }));
  return all.length === 0 ? null : <AssumptionLine place="endpoint-paths" items={items} all={all} noun={{ one: "route", many: "routes" }} className="flex-none border-b px-3 py-1.5" />;
}

/** EndpointList renders the list card. */
export function EndpointList(props: EndpointListProps) {
  const { query, owners = null, totals = null } = props;
  const counts = useMemo(() => loginCounts(props.transports.flatMap((t) => t.endpoints)), [props.transports]);
  const control = counts.total > 0 ? props.login : undefined;
  const filter = control?.filter ?? NO_LOGIN_FILTER;
  // A state is asked of the routes that have one: groups without a login
  // check are left out while the filter is on.
  const chosen = filter.state !== null;
  const { state: loginState, leaveOpen, behind = false } = filter;
  const transports = useMemo(() => (chosen ? withLogin(props.transports) : props.transports), [props.transports, chosen]);
  const entries = chosen ? undefined : props.entries;
  const markers = useChangeMarkers(VIEW_GROUPS.api);
  const markOf = (id: string): Mark | null => {
    if (markers.kind !== "ok") return null;
    const items = itemsFor(markers.index, id);
    return items.length === 0 ? null : { items, baseText: markers.baseText };
  };
  // Endpoints the base had and the current index lacks are no rows here;
  // test-scope ones count only with Include tests on, like the rows
  // (R5-6).
  const gone = markers.kind === "ok" ? markers.items.filter((i) => i.record === "node" && (i.kind === "route" || i.kind === "ipc_command") && i.change === "removed" && (props.scope === "all" || !i.test)) : [];
  const assumed = control?.assumed ?? NOT_ASSUMED;
  const pathTexts = useMemo(() => new Map(props.transports.flatMap((t) => t.path_assumptions ?? []).map((a) => [a.id, a.text])), [props.transports]);
  const { items, legends, shownLogin, loginRows, resting } = useMemo(() => {
    const out: ListItem[] = [];
    const byKey = new Map((owners ?? []).map((o) => [o.key, o]));
    const ownerOf = (key: string | undefined): ServiceOwner | null =>
      owners === null || key === undefined ? null : (byKey.get(key) ?? { key, label: serviceLabel(key, []), known: !key.startsWith("folder:"), folder: "", file: "", line: 0, assumption: null });
    const legends: { key: string; name: string; items: LegendItem[]; noun: string; shown: number; assumed: number }[] = [];
    const kept: EndpointRow[] = [];
    const resting: (readonly string[])[] = [];
    for (const t of transports) {
      if (t.endpoints.length === 0) continue;
      const rows = t.endpoints.filter((r) => matchesFilter(r, query) && keepsLogin(r, { state: loginState, leaveOpen, behind }));
      const login = t.endpoints.some((r) => r.login_check !== undefined);
      const hits = rows.map((r) => [...routeHits(r), ...loginAssumedHit(assumed === "failed" ? [] : (assumed.get(r.id) ?? []))]);
      const all = markerColumns(hits);
      // An assumption that every row shares stands in the line above alone.
      const shared = rows.every((r) => restingOn(r).length > 0);
      const columns = shared ? all.filter((k) => k !== "path_assumed") : all;
      if (t.transport === "http") resting.push(...rows.map(restingOn));
      out.push({ key: `h:${t.transport}`, kind: "header", summary: t, shown: rows.length, never: rows.filter((r) => isNeverRow(r) && !mayBeCalled(r)).length, possibly: rows.filter(isPossiblyCalledRow).length, columns, login });
      const callersCh = owners === null ? 0 : Math.max(0, ...rows.map((r) => callerText(r).length));
      for (const [i, row] of rows.entries()) out.push({ key: row.id, kind: "row", row, columns, hits: hits[i] ?? [], login, service: ownerOf(row.service), callersCh });
      legends.push({ key: t.transport, name: transportLabel(t.transport, t.frameworks), items: groupLegendItems(hits, columns.filter((k) => k !== "login_assumed")), noun: endpointNoun(t.transport, rows.length, t.frameworks), shown: rows.length, assumed: rows.filter((r) => r.flags.includes("path_assumed")).length });
      if (login) kept.push(...rows);
    }
    for (const e of entries ?? []) {
      if (e.fact_count === 0) continue;
      const rows = e.endpoints.filter((r) => r.tier === "fact" && entryMatches(r, query));
      const hits = rows.map((r) => entryHits(r, []));
      const columns = markerColumns(hits);
      out.push({ key: `h:${e.transport}`, kind: "header", entry: e, shown: rows.length, columns });
      for (const row of rows) out.push({ key: row.id, kind: "row", entry: e, row, columns, service: ownerOf(row.service) });
      legends.push({ key: e.transport, name: ENTRY_LABEL[e.transport], items: groupLegendItems(hits, columns), noun: e.transport === "cli" ? "commands" : "tools", shown: rows.length, assumed: 0 });
    }
    return { items: out, legends, shownLogin: loginCounts(kept), loginRows: kept.map((r) => r.id), resting };
  }, [transports, entries, query, owners, loginState, leaveOpen, behind, assumed]);
  const shown = items.filter((i) => i.kind === "row").length;
  const groups = items.filter((i) => i.kind === "header").length;
  // The page's line says what was found and not read.
  const notRead = transports.some((t) => t.not_read !== undefined) || (entries ?? []).some((e) => e.not_read !== null);
  const emptyTransport = transports.length === 1 && transports[0]?.endpoints.length === 0 ? transports[0] : undefined;

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]">
      <div className="flex flex-wrap items-center gap-1.5 border-b p-2">
        <label className="flex h-[30px] min-w-[206px] flex-1 items-center gap-1.5 rounded-md border border-input pr-1 pl-2 text-[13px] text-muted-foreground focus-within:border-ring focus-within:ring-2 focus-within:ring-ring/50">
          <ListFilter aria-hidden="true" className="size-3.5 flex-none" />
          <input
            type="search"
            aria-label="Filter routes, procedures and commands"
            placeholder={filterWords(transports.filter((t) => t.endpoints.length > 0).map((t) => t.transport), (entries ?? []).map((e) => e.transport), transports.flatMap((t) => t.frameworks))}
            className="min-w-0 flex-1 bg-transparent text-foreground outline-none placeholder:text-muted-foreground"
            value={query}
            onChange={(e) => {
              props.onQuery(e.target.value);
            }}
          />
        </label>
        {control !== undefined && (
          <>
            <LoginSelect counts={counts} control={control} />
            <OpenSwitch counts={counts} control={control} />
          </>
        )}
      </div>
      {control !== undefined && <AssumedLine rows={loginRows} assumed={assumed} />}
      <PathsLine items={resting} texts={pathTexts} />
      <VirtualList
        items={items}
        rowHeight={ROW_HEIGHT}
        headerHeight={HEADER_HEIGHT}
        selectedKey={props.selected}
        onSelect={props.onSelect}
        optionId={optionId}
        ariaLabel="Endpoints"
        optionLabel={(item) => {
          if (item.kind !== "row") return "";
          const service = item.service === null ? "" : `, ${serviceWords(item.service)}`;
          if (item.entry !== undefined) return entryAriaLabel(item.row) + service;
          const mark = markOf(item.row.id);
          return rowAriaLabel(item.row, props.scope) + service + loginAria(item.row.login_check) + (mark === null ? "" : `, ${markerTitle(mark.items, mark.baseText).replace(/: open in Changes$/, "")}`);
        }}
        renderRow={(item, selected) =>
          item.kind !== "row" ? null : item.entry !== undefined ? (
            <EntryListRow row={item.row} selected={selected} columns={item.columns} service={item.service} />
          ) : (
            <Row row={item.row} scope={props.scope} selected={selected} mark={markOf(item.row.id)} columns={item.columns} hits={item.hits} login={item.login} service={item.service} callersCh={item.callersCh} />
          )
        }
        renderHeader={(item) =>
          item.kind !== "header" ? null : item.entry !== undefined ? (
            <EntryHeader summary={item.entry} shown={item.shown} repository={props.repository} filtered={query !== ""} total={totals?.get(item.entry.transport) ?? null} columns={item.columns} />
          ) : (
            <Header summary={item.summary} shown={item.shown} never={item.never} possibly={item.possibly} columns={item.columns} login={item.login} repository={props.repository} scope={props.scope} filtered={query !== "" || chosen} total={totals?.get(item.summary.transport) ?? null} />
          )
        }
        empty={
          <div className="px-4 py-8 text-center text-[13px] text-muted-foreground">
            {emptyTransport !== undefined
              ? emptyTransport.not_read !== undefined ? `No ${endpointNoun(emptyTransport.transport, 2)} listed` : `${TRANSPORT_LABEL[emptyTransport.transport]}: no ${endpointNoun(emptyTransport.transport, 2)} found ${filesWhere(props.scope)}`
              : loginState !== null
                ? `No route ${query !== "" ? `matches "${query}" and has` : "has"} the state “${STATE_TITLE[loginState]}”`
                : query !== ""
                ? `No route or command matches "${query}"`
                : notRead
                  ? "No routes or commands listed"
                  : `No routes or commands found ${filesWhere(props.scope)}`}
          </div>
        }
      />
      <ListLegend groups={legends} />
      <div className="@container/foot flex-none border-t">
      <div className="flex min-h-[30px] flex-wrap items-center gap-x-2.5 gap-y-0.5 px-3 py-1.5 text-xs text-muted-foreground" data-testid="endpoints-footer">
        <span>
          <b className="font-semibold text-foreground">{shown}</b> {query !== "" || chosen ? "matching" : shown === 1 ? "endpoint" : "endpoints"}
        </span>
        <span className={cn(shownLogin.total > 0 && "@max-[600px]/foot:hidden")}>·</span>
        <span className={cn(shownLogin.total > 0 && "@max-[600px]/foot:hidden")}>
          {groups} {groups === 1 ? "group" : "groups"}
        </span>
        {gone.length > 0 && markers.kind === "ok" && (
          <>
            <span>·</span>
            <a href={groupHash(gone[0]?.group ?? "routes")} className="text-brand-text underline underline-offset-2" data-testid="endpoints-gone" title={`Endpoints the ${markers.baseText} had that the current index lacks; they are listed in Changes`}>
              {formatCount(gone.length)} {gone.length === 1 ? "endpoint" : "endpoints"} no longer in the index since {markers.baseText}
            </a>
          </>
        )}
        <span className="flex-1" />
        {/* The login check's legend takes the key hint's place in a list
            too narrow for both, so that it costs no row. */}
        <LoginLegend counts={shownLogin} />
        <span className={cn("max-[1400px]:hidden", shownLogin.total > 0 && "@max-[720px]/foot:hidden")}>
          <Kbd>↑</Kbd> <Kbd>↓</Kbd> <Kbd>PgUp</Kbd> <Kbd>PgDn</Kbd> move
        </span>
      </div>
      </div>
    </div>
  );
}

/** Kbd is a key cap. */
export function Kbd({ children }: { children: string }) {
  return (
    <kbd className="rounded-[4px] border border-b-2 bg-muted px-[5px] font-mono text-[11px] leading-4 font-medium text-muted-foreground">
      {children}
    </kbd>
  );
}
