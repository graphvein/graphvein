// "Shares code with" (T104, rows EF-34, EF-35, EF-120..EF-124): on the
// detail of a route, Tauri command, server action, CLI command or MCP
// tool, the other entry points whose handlers reach the same repository
// functions within the chain depth, each with the first shared function
// and the steps from both sides. A pair that rests on an inferred step or
// record is worded "may share". An inferred endpoint's own assumptions are
// stated once, in the section's header; each entry's chip, italics and
// dashed border describe only that entry's own record (its
// entry_assumptions), so a fact route is never drawn as if it depended on
// the endpoint's assumptions. The depth is the chain depth (useDepth "chain": this browser's
// choice, graphvein.yaml ui.chain_depth, else 6); "Show more" raises it
// for the current view only, up to 10.

import type {
  EntryAssumption,
  SharesCode,
  ShareEntry,
} from "@/api/endpoints";
import { RowPair } from "@/components/RowPair";
import { MarkerIcon, MarkerLegend, MarkerSlots, type LegendItem } from "@/components/markers/Markers";
import { SideIcon, SideNote, SideSection } from "@/components/SideSection";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { DepthState } from "@/hooks/useDepth";
import { formatCount } from "@/lib/count";
import { MAX_DEPTH } from "@/lib/depthChoice";
import { entryAssumptionLabel } from "@/lib/entryAssumptions";
import { confidenceNumber } from "@/lib/labels";
import { countWords, markerColumns, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { assumptionTitle } from "@/sections/api/entryParts";
import { BADGE, ENTRY_CLASS } from "@/sections/api/parts";

/** KIND_BADGE names an entry point's kind, in the list's colours. */
const KIND_BADGE: Record<string, [string, string]> = {
  route: ["HTTP", "bg-http-soft text-http"],
  ipc_command: ["IPC", "bg-ipc-soft text-ipc"],
  server_action: ["Server action", "bg-action-soft text-action"],
  rpc_procedure: ["Procedure", "bg-action-soft text-action"],
  cli_command: ["CLI", ENTRY_CLASS.cli],
  mcp_tool: ["MCP tool", ENTRY_CLASS.mcp],
};

/** stepsText is "2 steps from this tool, 3 steps from it". */
export function stepsText(e: ShareEntry, self: string): string {
  const n = (k: number) => (k === 1 ? "1 step" : `${String(k)} steps`);
  return `${n(e.steps_from_this)} from this ${self}, ${n(e.steps_from_other)} from it`;
}

/** sharedLine is an entry's second line: the first shared function and
 * the steps from both sides. */
export function sharedLine(e: ShareEntry, self: string): string {
  return `first shared function ${e.shared.name}() · ${stepsText(e, self)}`;
}

/** shareHits are an entry's markers (T117 A'): its own assumptions when
 * its record is inferred, "shares" or "may share", and the shared-detail
 * icon when every entry has the same second line (said once in the
 * legend). */
export function shareHits(e: ShareEntry, self: string, sameLine: boolean): MarkerHit[] {
  const out: MarkerHit[] = [];
  if (e.entry_assumptions.length > 0) out.push({ kind: "assumption", text: assumptionTitle(e.entry_assumptions) });
  out.push(e.tier !== "fact" ? { kind: "may_share", text: `may share: ${mayShareTitle(e, self)}` } : { kind: "shares", text: "shares: every step is a stored fact" });
  if (sameLine) out.push({ kind: "shared_detail", text: sharedLine(e, self) });
  return out;
}

/** depthFooter names the depth in use, where it comes from and where to
 * change it (row EF-123). */
export function depthFooter(
  depth: number,
  state: DepthState | null,
  raised: boolean,
): string {
  const from = raised
    ? "raised for this view"
    : state === null
      ? "the server's default"
      : state.source === "browser"
        ? "your choice in this browser"
        : state.source === "repository"
          ? "the repository default (graphvein.yaml ui.chain_depth)"
          : state.source === "link"
            ? "set by this link"
            : "the built-in default";
  return `Depth ${String(depth)} of ${String(MAX_DEPTH)} (${from}); change it in Settings › Chain depth or with the Architecture chain's depth switch.`;
}

export interface SharesCodeProps {
  shares: SharesCode | null;
  /** The noun of this endpoint ("route", "command", "tool", ...). */
  self: string;
  /** An inferred command's or tool's own assumptions (with their texts),
   * stated once in the header; empty or absent for a fact endpoint. */
  selfAssumptions?: readonly EntryAssumption[] | undefined;
  depth: DepthState | null;
  /** The view raised the depth above the applied one (Show more). */
  raised: boolean;
  /** Raises the depth of this view to the maximum. */
  onMore?: (() => void) | undefined;
  /** Opens another entry point. */
  onOpen?: ((id: string) => void) | undefined;
}

/** UNFOLLOWED is why the list may be incomplete (rows EF-122, EF-123). */
const UNFOLLOWED = "Graphvein doesn't follow calls it could not link, so there may be more.";

/** entriesText is the section's result ("Shares code with 12 entry points"). */
export function entriesText(n: number): string {
  return `Shares code with ${formatCount(n)} ${n === 1 ? "entry point" : "entry points"}`;
}

/** SharesCodeSection is one closed line with the count and the first entry
 * (rule 8 of the page: what stands beside the main content is closed);
 * without an entry it is a muted line. Nothing from an older server. */
export function SharesCodeSection({
  shares,
  self,
  selfAssumptions,
  depth,
  raised,
  onMore,
  onOpen,
}: SharesCodeProps) {
  if (shares === null) return null;
  const own = selfAssumptions ?? [];
  const more = onMore !== undefined && shares.depth < MAX_DEPTH && (
    <button
      type="button"
      className="flex-none font-medium text-brand-text underline underline-offset-[3px]"
      onClick={onMore}
      data-testid="shares-more"
    >
      Show more (depth {MAX_DEPTH})
    </button>
  );
  const first = shares.entries[0];
  if (first === undefined) {
    return (
      <SideNote label="Shares code with" testId="shares" kind="shares" text="No shared code found">
        <MarkerIcon hit={{ kind: "unknown", text: `Graphvein found no other entry point within ${callsText(shares.depth)}. It doesn't follow calls it could not link, so there may be some.` }} focusable />
        {more}
      </SideNote>
    );
  }
  const inferred = shares.entries.every((e) => e.tier !== "fact");
  const rest = shares.entries.length === 1 ? first.name : `first: ${first.name}`;
  return (
    <SideSection
      fold="api:shares-code"
      label="Shares code with"
      testId="shares"
      icon={<SideIcon kind={inferred ? "may_share" : "shares"} />}
      title={entriesText(shares.entries.length)}
      rest={<span className="font-mono text-xs">{rest}</span>}
      restTitle={rest}
    >
      <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1" data-testid="shares-footer">
        <TooltipProvider delayDuration={200}>
          <span>
            {shares.entries.length === 1 ? "It runs" : "They run"} code that this {self} runs too, within {callsText(shares.depth)}.
          </span>
          <MarkerIcon hit={{ kind: "unknown", text: UNFOLLOWED, note: depthFooter(shares.depth, depth, raised) }} focusable />
          {more}
        </TooltipProvider>
      </div>
      {shares.capped && <p className="m-0 text-[12px] text-dynamic">Graphvein stopped after 2,000 functions, so entry points beyond them are not listed.</p>}
      {own.length > 0 && <SelfInferred self={self} assumptions={own} />}
      <ShareLegend shares={shares} self={self} />
      <ShareList entries={shares.entries} self={self} onOpen={onOpen} />
    </SideSection>
  );
}

function callsText(n: number): string {
  return n === 1 ? "1 call" : `${n.toLocaleString("en-US")} calls`;
}

/** SelfInferred states an inferred endpoint's own assumptions once, for
 * every entry below (row EF-121). */
function SelfInferred({
  self,
  assumptions,
}: {
  self: string;
  assumptions: readonly EntryAssumption[];
}) {
  const labels = assumptions.map((a) => entryAssumptionLabel(a.id));
  return (
    <p
      className="m-0 rounded-md border border-dashed border-dynamic/70 bg-dynamic-soft px-2.5 py-1.5 text-[12.5px]"
      data-testid="shares-self-inferred"
      title={`Holds only if:\n${assumptions.map((a) => `${a.id}: ${a.text}`).join("\n")}`}
    >
      This {self} is inferred, so each entry below may share code with it:{" "}
      <b className="font-semibold">holds if {labels.join(" and ")}</b>{" "}
      <span className="font-mono text-[11px] text-muted-foreground">
        {assumptions.map((a) => a.id).join(" · ")}
      </span>
    </p>
  );
}

/** sameSharedLine: the list has two entries or more and every one has
 * the same second line. */
function sameSharedLine(entries: readonly ShareEntry[], self: string): boolean {
  return entries.length >= 2 && entries.every((e) => sharedLine(e, self) === sharedLine(entries[0] ?? e, self));
}

/** ShareLegend is the list's legend: each marker of its entries once,
 * with the count; a second line every entry shares is said here. */
function ShareLegend({ shares, self }: { shares: SharesCode; self: string }) {
  const same = sameSharedLine(shares.entries, self);
  const hits = shares.entries.map((e) => shareHits(e, self, same));
  const items: LegendItem[] = markerColumns(hits).map((k) => {
    const n = hits.filter((h) => h.some((x) => x.kind === k)).length;
    const count = countWords(n, hits.length, n === hits.length);
    const first = shares.entries[0];
    return k === "shared_detail" && first !== undefined ? { kind: k, count, text: `${sharedLine(first, self)} · ${count}`, title: "Said once: every entry below has the same first shared function and steps." } : { kind: k, count };
  });
  return <MarkerLegend items={items} className="py-0.5" />;
}

function ShareList({ entries, self, onOpen }: { entries: readonly ShareEntry[]; self: string; onOpen?: ((id: string) => void) | undefined }) {
  const same = sameSharedLine(entries, self);
  const hits = entries.map((e) => shareHits(e, self, same));
  const columns = markerColumns(hits);
  return (
    <ul className="m-0 grid list-none gap-1.5 p-0">
      {entries.map((e, i) => (
        <ShareRow key={e.id} e={e} self={self} onOpen={onOpen} hits={hits[i] ?? []} columns={columns} sameLine={same} />
      ))}
    </ul>
  );
}

function ShareRow({
  e,
  self,
  onOpen,
  hits,
  columns,
  sameLine,
}: {
  e: ShareEntry;
  self: string;
  onOpen?: ((id: string) => void) | undefined;
  hits: readonly MarkerHit[];
  columns: readonly MarkerKind[];
  sameLine: boolean;
}) {
  // The pair may rest on the endpoint or on an inferred step ("may
  // share"); the drawing (dashed, italic, chip) is the entry's own.
  const record = e.entry_tier !== "fact";
  const [label, tone] = KIND_BADGE[e.kind] ?? [
    e.kind,
    "bg-muted text-muted-foreground",
  ];
  const nameClass = cn(
    "min-w-0 font-mono text-[13px] [overflow-wrap:anywhere]",
    record && "italic",
  );
  return (
    <li
      className={cn("group/mrow rounded-lg border px-3 py-2 hover:bg-accent/40", record && "border-dashed")}
      data-testid="share-entry"
      data-tier={e.tier}
      data-entry-tier={e.entry_tier}
      data-entry={e.id}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className={cn(BADGE, tone)}>{label}</span>
        {onOpen !== undefined ? (
          <button
            type="button"
            className={cn(nameClass, "hover:underline")}
            onClick={() => {
              onOpen(e.id);
            }}
          >
            {e.name}
          </button>
        ) : (
          <span className={nameClass}>{e.name}</span>
        )}
        <span className="font-mono text-[11.5px] text-muted-foreground">
          {e.file}
          {e.line !== null ? `:${String(e.line)}` : ""}
        </span>
        <span className="flex-1" />
        {e.line !== null && <RowPair file={e.file} line={e.line} of={e.name} node={e.id} />}
        <MarkerSlots columns={columns} hits={hits} />
      </div>
      {!sameLine && (
        <div className="mt-0.5 text-[12px] text-muted-foreground">
          first shared function{" "}
          <span
            className="font-mono text-brand-text"
            title={`${e.shared.file}${e.shared.line !== null ? `:${String(e.shared.line)}` : ""}`}
          >
            {e.shared.name}()
          </span>{" "}
          · {stepsText(e, self)}
        </div>
      )}
    </li>
  );
}

/** mayShareTitle says what an inferred pair rests on: this endpoint (its
 * assumptions are in the header), the entry (its chip) or an inferred
 * step on the way, with the weakest step's confidence. */
export function mayShareTitle(e: ShareEntry, self: string): string {
  const on: string[] = [];
  if (e.self_assumptions.length > 0) on.push(`this ${self} is inferred`);
  if (e.entry_tier !== "fact") on.push("this entry is inferred");
  if (on.length === 0) on.push("an inferred step on the way");
  const weakest =
    e.confidence !== null
      ? ` (weakest step ${confidenceNumber(e.confidence)})`
      : "";
  return `inferred: ${on.join("; ")}${weakest}; holds only if the assumptions hold`;
}
