// The API section's title row: transport filter with counts, "Include
// tests" (scope all instead of production), the service filter (ADR 0116),
// "Calls from" (the source folder whose calls are counted) and, at
// the right end, the time of the index the data comes from. A transport
// with neither endpoints nor calls is a dashed "none found" tab (T061 D3)
// whose tooltip names what the reader looks for. "All" counts every
// entry point the list shows: the call transports' endpoints and the CLI
// commands and MCP tools that are facts, with their inferred records as
// "+M" (row EF-125). A CLI or MCP tab with no fact record says where it
// looked ("none found", or "none in Go" in a repository whose other code
// is not read for them), never a bare 0 (row EF-126).

import type { ReactNode } from "react";

import { transportLabel } from "@/api/categories";
import type { EntrySummary, NotReadHere, TransportSummary } from "@/api/endpoints";
import { formatShortTime } from "@/lib/time";
import { cn } from "@/lib/utils";
import { manifestTitle, noneFound, noneFoundTitle, rootLabel } from "@/sections/api/coverage";
import type { TransportFilter } from "@/sections/api/params";
import { entryNone, type EntryNone } from "@/sections/api/entryParts";
import { ENTRY_BAR, ENTRY_LABEL, TRANSPORT_BAR } from "@/sections/api/parts";

export interface RootOption {
  root: string;
  total: number;
  title: string;
}

/** rootOptions merges the roots of the given transports (a root may call
 * both) in byte order with "." first, as the server sorts them. */
export function rootOptions(transports: TransportSummary[]): RootOption[] {
  const m = new Map<string, RootOption>();
  for (const t of transports) {
    for (const r of t.roots) {
      const prev = m.get(r.root);
      if (prev === undefined) m.set(r.root, { root: r.root, total: r.total, title: manifestTitle(r) });
      else prev.total += r.total;
    }
  }
  return [...m.values()].sort((a, b) =>
    a.root === b.root ? 0 : a.root === "." ? -1 : b.root === "." ? 1 : a.root < b.root ? -1 : 1,
  );
}

export interface ToolbarProps {
  /** The service select, while the routes are split by service (ADR
   * 0116); the counts of transports and entries are then the chosen
   * service's, and unfiltered says which transports exist at all. */
  serviceSelect?: ReactNode;
  unfiltered?: TransportSummary[] | null;
  transports: TransportSummary[] | null;
  /** The CLI and MCP summaries (T104): a tab each while the transport is
   * extracted (the server lists it), with the fact count and "+ M" for
   * the inferred records (row EF-100). */
  entries?: EntrySummary[] | null;
  unfilteredEntries?: EntrySummary[] | null;
  transport: TransportFilter;
  onTransport: (t: TransportFilter) => void;
  tests: boolean;
  onTests: (on: boolean) => void;
  /** "Include docs examples" (T124): calls in documentation examples,
   * which production scope leaves out; Include tests implies it. */
  docs?: boolean;
  onDocs?: (on: boolean) => void;
  root: string | null;
  onRoot: (root: string | null) => void;
  /** Roots of the transports shown (all transports when "All"). */
  roots: RootOption[];
  finishedAt: string | null;
  /** The scope the counts were read in (the endpoints answer's). */
  scope: string;
  /** The export, at the right end of the row. */
  exports?: ReactNode;
}

/** entryTabTitle is a CLI or MCP tab's tooltip (rows EF-100, EF-18): the
 * fact count, how many of them have inferred details, and the
 * inferred-only records; undefined when there is nothing inferred. */
export function entryTabTitle(facts: number, refined: number, inferred: number): string | undefined {
  if (refined === 0 && inferred === 0) return undefined;
  const parts = [refined > 0 ? `${String(facts)} fact (${String(refined)} with inferred details, shown apart)` : `${String(facts)} fact`];
  if (inferred > 0) parts.push(`${String(inferred)} inferred (they hold only under named assumptions, shown apart)`);
  return parts.join(", ");
}

/** Toolbar renders the title row. */
export function Toolbar(props: ToolbarProps) {
  const counts = new Map(props.transports?.map((t) => [t.transport, t.endpoint_count]) ?? []);
  const none = new Set((props.unfiltered ?? props.transports)?.filter(noneFound).map((t) => t.transport) ?? []);
  // Found and not read, and nothing listed (row FN-S13): never "none found".
  const notRead = new Map<TransportFilter, NotReadHere>();
  for (const t of props.unfiltered ?? props.transports ?? []) if (t.not_read !== undefined && t.endpoint_count === 0) notRead.set(t.transport, t.not_read);
  const entries = props.entries ?? [];
  const calls = props.transports?.reduce((n, t) => n + t.endpoint_count, 0);
  const total = calls === undefined ? undefined : entries.reduce((n, e) => n + e.fact_count, calls);
  const allInferred = entries.reduce((n, e) => n + e.inferred_count, 0);
  const partial = entries.filter((e) => e.partial !== null);
  // "All" with nothing found while some code is not read for CLI commands
  // or MCP tools: no bare 0 (the title says what was not read).
  const allNone: EntryNone | null =
    total === 0 && allInferred === 0 && partial.length > 0
      ? { text: "", title: `No entry point found in the code read. ${partial.map((e) => `${e.partial ?? ""}.`).join(" ")}`, empty: false }
      : null;
  // While a service is chosen its counts are narrower than the
  // repository's: their place keeps the whole count's width, so choosing
  // moves nothing beside the tabs.
  const whole = new Map<string, number>([
    ...(props.unfiltered ?? []).map((t) => [t.transport, t.endpoint_count] as const),
    ...(props.unfilteredEntries ?? []).map((e) => [e.transport, e.fact_count] as const),
  ]);
  whole.set("all", [...whole.values()].reduce((n, x) => n + x, 0));
  const options: { value: TransportFilter; label: string; n: number | undefined; inferred?: number; refined?: number; bar?: string; none?: EntryNone | null }[] = [
    { value: "all", label: "All", n: allNone === null ? total : undefined, inferred: allInferred, none: allNone },
    { value: "http", label: "HTTP", n: counts.get("http"), bar: TRANSPORT_BAR.http },
    { value: "tauri_ipc", label: transportLabel("tauri_ipc", (props.unfiltered ?? props.transports ?? []).find((t) => t.transport === "tauri_ipc")?.frameworks ?? []), n: counts.get("tauri_ipc"), bar: TRANSPORT_BAR.tauri_ipc },
    { value: "server_action", label: "Server actions", n: counts.get("server_action"), bar: TRANSPORT_BAR.server_action },
  ];
  // Remote procedures have a tab only where there are some: most
  // repositories have none, and the row has no room for one more empty tab.
  const procedures = props.transport === "rpc" || (counts.has("rpc") && !none.has("rpc"));
  if (procedures) options.push({ value: "rpc", label: "Procedures", n: counts.get("rpc"), bar: TRANSPORT_BAR.rpc });
  for (const e of props.entries ?? []) {
    const none = entryNone(e);
    options.push({ value: e.transport, label: ENTRY_LABEL[e.transport], n: none === null ? e.fact_count : undefined, inferred: e.inferred_count, refined: e.refined_count, bar: ENTRY_BAR[e.transport], none });
  }
  const known = props.root === null || props.roots.some((r) => r.root === props.root);
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
      <h1 id="api-title" className="m-0 text-[22px] font-semibold tracking-tight compact:text-xl">
        API
      </h1>
      <div role="group" aria-label="Transport" className="inline-flex h-[34px] items-center gap-0.5 rounded-lg bg-muted p-[3px] text-muted-foreground">
        {options.map((o) => {
          const on = props.transport === o.value;
          const missing = notRead.get(o.value);
          const empty = missing === undefined && ((o.value !== "all" && o.value !== "cli" && o.value !== "mcp" && none.has(o.value)) || o.none?.empty === true);
          return (
            <button
              key={o.value}
              type="button"
              aria-pressed={on}
              title={
                missing !== undefined
                  ? missing.text
                  : o.value !== "all" && o.value !== "cli" && o.value !== "mcp" && empty
                  ? noneFoundTitle(o.value, props.scope)
                  : o.none !== undefined && o.none !== null
                    ? o.none.title
                    : entryTabTitle(o.n ?? 0, o.refined ?? 0, o.inferred ?? 0)
              }
              data-not-read={missing !== undefined ? "true" : undefined}
              data-none={o.none !== undefined && o.none !== null && o.none.text !== "" ? o.none.text : undefined}
              data-none-found={empty ? "true" : undefined}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded-md px-[11px] text-[13px] font-medium whitespace-nowrap max-[1299px]:px-2",
                empty && "border border-dashed border-border px-2.5 font-normal text-muted-foreground/90 max-[1299px]:px-2",
                on && "bg-background text-foreground shadow-[0_1px_3px_rgba(0,0,0,.1),0_1px_2px_rgba(0,0,0,.06)]",
              )}
              onClick={() => {
                props.onTransport(o.value);
              }}
            >
              {o.bar !== undefined && !empty && <i aria-hidden="true" className={cn("size-[7px] rounded-[2px]", o.bar)} />}
              {o.label}
              {o.none !== undefined && o.none !== null ? (
                o.none.text !== "" && (
                  <span className="text-xs" data-testid={`tab-none-${o.value}`}>
                    {o.none.text}
                  </span>
                )
              ) : missing !== undefined ? (
                <span className="text-xs">not read</span>
              ) : empty ? (
                <span className={cn("text-xs", procedures && "max-[1099px]:hidden")}>none found</span>
              ) : (
                o.n !== undefined && (
                  <span className="inline-flex flex-col text-right text-xs text-muted-foreground tabular-nums before:invisible before:h-0 before:content-[attr(data-whole)]" data-whole={whole.get(o.value)}>
                    {o.n}
                  </span>
                )
              )}
              {o.refined !== undefined && o.refined > 0 && o.none === null && (
                <span className="text-xs text-muted-foreground max-[1299px]:hidden" data-testid={`tab-refined-${o.value}`}>
                  · {o.refined} with inferred details
                </span>
              )}
              {o.inferred !== undefined && o.inferred > 0 && (
                <span className="text-xs text-dynamic tabular-nums" data-testid={`tab-inferred-${o.value}`}>
                  +{o.inferred}
                </span>
              )}
            </button>
          );
        })}
      </div>
      <label className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-md border border-input px-2.5 text-[13px] font-medium select-none has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring">
        <input
          type="checkbox"
          className="size-3.5 accent-brand"
          checked={props.tests}
          onChange={(e) => {
            props.onTests(e.target.checked);
          }}
        />
        Include tests
      </label>
      {props.onDocs !== undefined && (
        <label
          className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-md border border-input px-2.5 text-[13px] font-medium select-none has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:disabled]:cursor-default has-[:disabled]:opacity-60"
          title={props.tests ? "Include tests shows every call, documentation examples too" : "Show the calls in documentation examples (docs folders), which production scope leaves out"}
        >
          <input
            type="checkbox"
            className="size-3.5 accent-brand"
            checked={props.tests || (props.docs ?? false)}
            disabled={props.tests}
            onChange={(e) => {
              props.onDocs?.(e.target.checked);
            }}
          />
          Include docs examples
        </label>
      )}
      {props.serviceSelect}
      <label
        className="inline-flex h-8 items-center rounded-md border border-input bg-background pl-2.5 text-[13px] text-muted-foreground has-[select:focus-visible]:ring-2 has-[select:focus-visible]:ring-ring"
        title="Count only the calls made from one source folder; the list keeps every route"
      >
        Calls from
        <select
          data-testid="root-filter"
          className="h-full max-w-[220px] cursor-pointer bg-transparent px-1.5 text-[13px] font-medium text-foreground outline-none max-[1299px]:max-w-[150px]"
          value={props.root ?? ""}
          onChange={(e) => {
            props.onRoot(e.target.value === "" ? null : e.target.value);
          }}
        >
          <option value="">All folders</option>
          {props.roots.map((r) => (
            <option key={r.root} value={r.root} title={r.title}>
              {rootLabel(r.root)} ({r.total})
            </option>
          ))}
          {!known && props.root !== null && <option value={props.root}>{rootLabel(props.root)} (no calls)</option>}
        </select>
      </label>
      <span className="ml-auto flex items-center gap-3">
        {props.finishedAt !== null && (
          <span className="text-[12.5px] whitespace-nowrap text-muted-foreground" title={props.finishedAt} data-testid="index-time">
            <span className="max-[1299px]:hidden">Data from the index of</span>
            <span className="hidden max-[1299px]:inline">Index of</span> {formatShortTime(props.finishedAt)}
          </span>
        )}
        {props.exports}
      </span>
    </div>
  );
}
