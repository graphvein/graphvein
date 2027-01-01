// The API page's CLI and MCP tools tabs (T104 D2 and D14; rows
// EF-100..EF-126 of docs/contract/claims/entry-points.md). Developer
// decision on the mockup round: variant B by default, the sub-tabs
// "Facts" and "Inferred" (inferred records grouped by assumption, never in
// the fact list or its counts), with a per-browser switch to one combined
// list (variant A: the inferred group "Inferred: holds if ..." under the
// fact rows). The sub-tab is in the hash (`sub`). Commands are listed as a
// tree per program, tools per server file; the detail pane shows a
// selected record's tier and assumptions first, its facts, "Shares code
// with" and that callers are not modelled.

import { Fragment, useState, type ReactNode } from "react";

import {
  EVIDENCE_ORDER,
  evidenceLabel,
  type CliEndpointRow,
  type EntryAssumption,
  type EntryLibraryRelease,
  type EntryEvidence,
  type EntryRefinement,
  type EntrySummary,
  type McpEndpointRow,
  type Scope,
} from "@/api/endpoints";
import {
  httpEntryClient,
  type EntryClient,
  type EntryDetail,
} from "@/api/entryPoints";
import { MarkerColumnHeader, MarkerLegend, MarkerSlots, type LegendItem } from "@/components/markers/Markers";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiRequest } from "@/hooks/useApiRequest";
import { useDepth } from "@/hooks/useDepth";
import { useEditor, withEditor } from "@/hooks/useEditor";
import { entryAssumptionLabel } from "@/lib/entryAssumptions";
import { MAX_DEPTH } from "@/lib/depthChoice";
import { confidenceNumber } from "@/lib/labels";
import { countWords, markerColumns, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { ChipLinksProvider } from "@/sections/explorer/chipLinks";
import { unreadHash } from "@/sections/unread/model";
import {
  assumptionsOf,
  assumptionTitle,
  entryHits,
  entryMatches,
  ENTRY_CALLERS_TEXT,
  entryNone,
  FLAG_WORDS,
  entryTypedName,
  handlerName,
  refinementWords,
  shownFlags,
  unmarkedFlags,
  useEntryLayout,
  withoutFactTier,
} from "@/sections/api/entryParts";
import type { EntrySub } from "@/sections/api/params";
import { PathTail } from "@/components/PathTail";
import { PeekPopover } from "@/components/PeekPopover";
import { EntryBadge, IdeButton } from "@/sections/api/parts";
import { SharesCodeSection } from "@/sections/api/SharesCode";
import { frameworkName } from "@/lib/frameworks";
import { formatCount } from "@/lib/count";

type Row = CliEndpointRow | McpEndpointRow;

export interface EntryViewProps {
  summary: EntrySummary;
  /** The answer's assumption texts (row EF-32). */
  assumptions: EntryAssumption[];
  /** The standing premise of every record of the tab (row EF-38),
   * shown once under the strip (row EF-128); null from an older server. */
  premise?: EntryAssumption | null;
  scope: Scope;
  root: string | null;
  sub: EntrySub;
  onSub: (sub: EntrySub) => void;
  selected: string | null;
  onSelect: (id: string) => void;
  reload: number;
  client?: EntryClient;
}

/** SUB_INFERRED_LABEL names the Inferred sub-tab; its count follows it
 * (row EF-102), so it is never a bare tier word. */
const SUB_INFERRED_LABEL = "Inferred";

export { ENTRY_CALLERS_TEXT } from "@/sections/api/entryParts";

/** entryNoun is "command" / "tool" for counts. */
export function entryNoun(t: "cli" | "mcp", n: number): string {
  if (t === "cli") return n === 1 ? "command" : "commands";
  return n === 1 ? "tool" : "tools";
}

/** factFrameworks are the frameworks of the fact rows only (a fact line
 * never names a framework only inferred records use). */
export function factFrameworks(rows: readonly Row[]): string[] {
  const out = new Set<string>();
  for (const r of rows) {
    if (r.tier !== "fact") continue;
    const f = r.transport === "cli" ? r.framework : r.library;
    if (f !== null) out.add(frameworkName(f));
  }
  return [...out].sort();
}

/** InferredItem is one entry of the Inferred sub-tab (row EF-18): the
 * inferred details of a fact record (ref set; row is the fact row, or an
 * inferred answer's refinement row) or an inferred-only record (ref
 * null: the fact tier does not claim it at all). */
export interface InferredItem {
  row: Row;
  ref: EntryRefinement | null;
}

/** inferredItems lists the refinements of the fact rows, then the
 * inferred-only rows. */
export function inferredItems(rows: readonly Row[]): InferredItem[] {
  const refined: InferredItem[] = [];
  const only: InferredItem[] = [];
  for (const r of rows) {
    if (r.refinement !== null) refined.push({ row: r, ref: r.refinement });
    else if (r.tier !== "fact") only.push({ row: r, ref: null });
  }
  return [...refined, ...only];
}

function itemAssumes(i: InferredItem): string[] {
  return i.ref !== null ? i.ref.assumes : i.row.assumes;
}

function itemEvidence(i: InferredItem): EntryEvidence | null {
  return i.ref !== null ? i.ref.evidence : i.row.evidence;
}

/** inferredGroups groups inferred items by their first assumption, in id
 * order (variant B's sub-tab). */
export function inferredGroups(
  items: readonly InferredItem[],
): { id: string; items: InferredItem[] }[] {
  const by = new Map<string, InferredItem[]>();
  for (const i of items) {
    const id = itemAssumes(i)[0] ?? "";
    by.set(id, [...(by.get(id) ?? []), i]);
  }
  return [...by.entries()]
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([id, list]) => ({ id, items: list }));
}

/** evidenceRank orders a row's band strongest first; a row without a band
 * (an older server) goes last. */
function evidenceRank(e: EntryEvidence | null): number {
  const i = e === null ? -1 : EVIDENCE_ORDER.indexOf(e);
  return i < 0 ? EVIDENCE_ORDER.length : i;
}

/** BAND_TITLE names each evidence band's group (row EF-103, developer
 * decision 2026-12-08). */
export const BAND_TITLE: Record<EntryEvidence, string> = {
  checked: "Checked on real code",
  limited: "Limited evidence",
  unchecked: "Not yet checked on real code",
};

/** BAND_NOTE says what each band rests on. */
const BAND_NOTE: Record<EntryEvidence, string> = {
  checked:
    "Each assumption set these details and records rest on was checked on 30 or more claims of real repositories, all correct (confidence at most 0.9).",
  limited:
    "The assumption sets were checked on 5 to 29 claims of real repositories, all correct (confidence at most 0.6).",
  unchecked:
    "The assumption sets were checked on fewer than 5 claims of real repositories, or none (confidence 0.3).",
};

/** PART_TITLE names the two parts of a band (row EF-18). */
export const PART_TITLE = {
  refined: "Inferred details of fact records",
  only: "Inferred only",
} as const;

/** PART_NOTE says what each part holds. */
const PART_NOTE = {
  refined:
    "The command or tool is a fact (in Facts); what is shown here is added only under the assumption named.",
  only: "Each of these holds only under its assumptions.",
} as const;

/** NO_FACT_TIER_NOTE is the "Inferred only" note for the records of a
 * language without a fact tier (TypeScript, JavaScript and Python,
 * developer decision 2026-12-10): they are not records the fact tier left
 * out, so the note says how they are shown instead. */
export const NO_FACT_TIER_NOTE =
  "Commands and tools in TypeScript, JavaScript and Python are shown with the assumptions they rest on.";

/** partNote is a part's note: for "Inferred only", the note of a
 * language without a fact tier when every record of the part is one of
 * its records, both notes when the part mixes them. */
export function partNote(part: keyof typeof PART_TITLE, items: readonly InferredItem[]): string {
  if (part !== "only") return PART_NOTE[part];
  const without = items.filter((i) => withoutFactTier(i.row)).length;
  if (without === 0) return PART_NOTE.only;
  if (without === items.length) return NO_FACT_TIER_NOTE;
  return `${PART_NOTE.only} ${NO_FACT_TIER_NOTE}`;
}

/** inferredBands groups the inferred items by evidence band, strongest
 * first and the weakest last (row EF-103); each band in two parts, the
 * inferred details of fact records, then the inferred-only records (row
 * EF-18), each by first assumption. An item without a band (an older
 * server) forms a last group. */
export function inferredBands(items: readonly InferredItem[]): {
  band: EntryEvidence | null;
  parts: { part: keyof typeof PART_TITLE; groups: { id: string; items: InferredItem[] }[] }[];
}[] {
  const by = new Map<number, InferredItem[]>();
  for (const i of items) {
    const k = evidenceRank(itemEvidence(i));
    by.set(k, [...(by.get(k) ?? []), i]);
  }
  return [...by.entries()]
    .sort(([a], [b]) => a - b)
    .map(([k, list]) => {
      const refined = list.filter((i) => i.ref !== null);
      const only = list.filter((i) => i.ref === null);
      return {
        band: EVIDENCE_ORDER[k] ?? null,
        parts: [
          ...(refined.length > 0 ? [{ part: "refined" as const, groups: inferredGroups(refined) }] : []),
          ...(only.length > 0 ? [{ part: "only" as const, groups: inferredGroups(only) }] : []),
        ],
      };
    });
}

/** bandCount counts the items of one band, both parts. */
function bandCount(b: ReturnType<typeof inferredBands>[number]): number {
  return b.parts.reduce((n, p) => n + p.groups.reduce((m, g) => m + g.items.length, 0), 0);
}

/** factsNote is the Facts sub-tab's note (rows EF-102, EF-18): how many
 * fact records have inferred details and how many more records hold only
 * under assumptions, or that every record is proven from the code. */
export function factsNote(refined: number, inferred: number): string {
  const parts: string[] = [];
  if (refined > 0) parts.push(`${String(refined)} ${refined === 1 ? "has" : "have"} inferred details`);
  if (inferred > 0) parts.push(`${formatCount(inferred)} more hold only under assumptions`);
  if (parts.length === 0) return "Every record here is proven from the code.";
  return `${parts.join("; ")}: see Inferred.`;
}

/** byBand orders inferred rows by band, the weakest last (the combined
 * list). */
function byBand(rows: readonly Row[]): Row[] {
  return [...rows].sort((a, b) => evidenceRank(a.evidence) - evidenceRank(b.evidence));
}

/** EntryView renders one CLI or MCP tools tab. */
export function EntryView(props: EntryViewProps) {
  const { summary, sub } = props;
  const [layout, setLayout] = useEntryLayout();
  const [filter, setFilter] = useState("");
  const t = summary.transport;
  const rows = summary.endpoints.filter((r) => entryMatches(r, filter));
  const facts = rows.filter((r) => r.tier === "fact");
  // Inferred-only records: the fact tier does not claim them (row EF-18).
  const inferred = rows.filter((r) => r.tier !== "fact" && r.refines === null);
  const items = inferredItems(rows);
  const inferredTotal = summary.refined_count + summary.inferred_count;
  const showInferred = layout === "combined" || sub === "inferred";
  const showFacts = layout === "combined" || sub === "facts";
  // One marker column set for the fact list (and, combined, for the
  // inferred rows below it): every row draws the same slots, so the
  // column header above lines up with every row.
  const columns = markerColumns([
    ...facts.map((r) => entryHits(r, [])),
    ...(layout === "combined"
      ? [
          ...inferred.map((r) => entryHits(r, props.assumptions)),
          ...facts.flatMap((r) => (r.refinement !== null ? [refinementHits(r.refinement, props.assumptions)] : [])),
        ]
      : []),
  ]);
  return (
    <>
      <EntryStrip summary={summary} premise={props.premise ?? null} />
      <div
        className="flex min-h-[340px] flex-1 gap-3"
        data-testid="entry-view"
        data-transport={t}
        data-layout={layout}
      >
        <div
          className="flex min-h-0 flex-none flex-col overflow-hidden rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]"
          style={{ width: "clamp(360px, 44%, 560px)" }}
        >
          <div className="flex items-center gap-2 border-b p-2">
            <input
              type="search"
              aria-label={
                t === "cli"
                  ? "Filter commands, aliases and handlers"
                  : "Filter tools, titles and handlers"
              }
              placeholder={
                t === "cli"
                  ? "Filter commands, aliases and handlers"
                  : "Filter tools, titles and handlers"
              }
              value={filter}
              onChange={(e) => {
                setFilter(e.target.value);
              }}
              className="h-[30px] min-w-0 flex-1 rounded-md border border-input bg-transparent px-2.5 text-[13px] outline-none focus:border-ring focus:ring-2 focus:ring-ring/50"
            />
          </div>
          <div className="flex flex-wrap items-center gap-2 border-b p-2 text-[12px]">
            {layout === "tabs" && (
              <div
                role="tablist"
                aria-label="Tier"
                className="inline-flex h-7 items-center gap-0.5 rounded-md bg-muted p-[2px]"
              >
                <SubTab
                  on={sub === "facts"}
                  onClick={() => {
                    props.onSub("facts");
                  }}
                  testId="sub-facts"
                >
                  Facts{" "}
                  <span className="text-muted-foreground tabular-nums">
                    {formatCount(summary.fact_count)}
                  </span>
                </SubTab>
                <SubTab
                  on={sub === "inferred"}
                  onClick={() => {
                    props.onSub("inferred");
                  }}
                  testId="sub-inferred"
                >
                  <span
                    className={cn(
                      sub !== "inferred" &&
                        inferredTotal > 0 &&
                        "text-dynamic",
                    )}
                  >
                    {SUB_INFERRED_LABEL}
                  </span>{" "}
                  <span className="text-muted-foreground tabular-nums">
                    {inferredTotal}
                  </span>
                </SubTab>
              </div>
            )}
            {/* The tabs carry no note (T117 A'): the group legends say what
                the rows hold; the combined list says how it is ordered. */}
            <span className="min-w-0 flex-1 text-muted-foreground">
              {layout === "combined"
                ? "Fact records first, each with its inferred details beneath; the inferred-only ones below, apart."
                : null}
            </span>
            <button
              type="button"
              aria-pressed={layout === "combined"}
              title="Show the fact and inferred records in one list (remembered in this browser)"
              className={cn(
                "h-7 rounded-md border px-2 font-medium",
                layout === "combined"
                  ? "bg-accent text-foreground"
                  : "text-muted-foreground hover:bg-accent",
              )}
              onClick={() => {
                setLayout(layout === "combined" ? "tabs" : "combined");
              }}
              data-testid="layout-switch"
            >
              Combined list
            </button>
          </div>
          <div
            className="relative min-h-0 flex-1 overflow-auto"
            role="list"
            aria-label={t === "cli" ? "CLI commands" : "MCP tools"}
            data-testid="entry-rows"
          >
            {showFacts && columns.length > 0 && (
              <MarkerColumnHeader
                columns={columns}
                className="sticky top-0 z-[2] h-6 border-b bg-card pr-3 pl-3"
              />
            )}
            {showFacts && (
              <FactGroups
                t={t}
                notRead={summary.not_read !== null}
                rows={facts}
                selected={props.selected}
                onSelect={props.onSelect}
                filtered={filter !== ""}
                details={layout === "combined"}
                texts={props.assumptions}
                columns={columns}
                onSeeInferred={
                  layout === "tabs"
                    ? () => {
                        props.onSub("inferred");
                      }
                    : null
                }
              />
            )}
            {showInferred && inferred.length > 0 && layout === "combined" && (
              <InferredHeader
                noun={entryNoun(t, inferred.length)}
                count={inferred.length}
                ids={[...new Set(inferred.flatMap((r) => r.assumes))].sort()}
              />
            )}
            {showInferred &&
              (layout === "combined"
                ? byBand(inferred).map((r) => (
                    <EntryRow
                      key={r.id}
                      row={r}
                      texts={props.assumptions}
                      selected={props.selected === r.id}
                      onSelect={props.onSelect}
                      columns={columns}
                    />
                  ))
                : inferredBands(items).map((b) => (
                    <div
                      key={b.band ?? "none"}
                      data-testid="evidence-band"
                      data-evidence={b.band ?? ""}
                    >
                      <BandHeader
                        band={b.band}
                        count={bandCount(b)}
                        noun={entryNoun(t, bandCount(b))}
                      />
                      {b.parts.map((part) => (
                        <div
                          key={part.part}
                          data-testid="inferred-part"
                          data-part={part.part}
                        >
                          <PartHeader
                            part={part.part}
                            note={partNote(part.part, part.groups.flatMap((g) => g.items))}
                            count={part.groups.reduce((n, g) => n + g.items.length, 0)}
                            noun={entryNoun(t, part.groups.reduce((n, g) => n + g.items.length, 0))}
                          />
                          {part.groups.map((g) => (
                            <div
                              key={g.id}
                              data-testid="inferred-group"
                              data-assumption={g.id}
                            >
                              <InferredGroup
                                id={g.id}
                                items={g.items}
                                texts={props.assumptions}
                                noun={entryNoun(t, g.items.length)}
                                selected={props.selected}
                                onSelect={props.onSelect}
                              />
                            </div>
                          ))}
                        </div>
                      ))}
                    </div>
                  )))}
            {showInferred && items.length === 0 && layout === "tabs" && (
              <p
                className="m-0 px-3 py-4 text-[13px] text-muted-foreground"
                data-testid="no-inferred"
              >
                No inferred {t === "cli" ? "command" : "tool"}{" "}
                {filter !== "" ? "matches the filter" : "in this answer"}.
              </p>
            )}
          </div>
          <div
            className="flex h-[30px] items-center gap-2 border-t px-3 text-[12px] text-muted-foreground"
            data-testid="entry-footer"
          >
            {formatCount(summary.fact_count)} {entryNoun(t, summary.fact_count)}
            {summary.refined_count > 0 &&
              ` · ${String(summary.refined_count)} with inferred details`}
            {summary.inferred_count > 0 &&
              ` · ${String(summary.inferred_count)} inferred, shown apart`}
          </div>
        </div>
        <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-auto rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]">
          {props.selected === null ||
          !summary.endpoints.some((r) => r.id === props.selected) ? (
            <div className="grid h-full place-items-center px-6 py-10 text-center text-[13px] text-muted-foreground">
              Select a {t === "cli" ? "command" : "tool"} to see its handler,
              its tier and the code it shares.
            </div>
          ) : (
            <EntryDetailPane
              id={props.selected}
              scope={props.scope}
              root={props.root}
              reload={props.reload}
              client={props.client ?? httpEntryClient}
              onOpen={props.onSelect}
            />
          )}
        </div>
      </div>
    </>
  );
}

function SubTab({
  on,
  onClick,
  children,
  testId,
}: {
  on: boolean;
  onClick: () => void;
  children: ReactNode;
  testId: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={on}
      className={cn(
        "inline-flex h-6 items-center gap-1.5 rounded px-2.5 text-[12.5px] font-medium",
        on
          ? "bg-background text-foreground shadow-[0_1px_3px_rgba(0,0,0,.1)]"
          : "text-muted-foreground",
      )}
      onClick={onClick}
      data-testid={testId}
    >
      {children}
    </button>
  );
}

/** PREMISE_SHORT is the one-line form of a standing premise (row EF-128):
 * the strip shows it, the full sentence is in its tooltip and its
 * details. An id without a short form shows its full text. */
export const PREMISE_SHORT: Readonly<Record<string, string>> = {
  "EP-1": "Assumes the program is valid for its runtime",
};

/** factGroupCount is the number of fact groups the list draws: programs
 * (CLI) or server files (MCP). */
export function factGroupCount(rows: readonly Row[]): number {
  return new Set(rows.filter((r) => r.tier === "fact").map((r) => (r.transport === "cli" ? (r.program ?? "") : r.file))).size;
}

/** EntryStrip is the tab's one-line summary (row EF-101): the fact count
 * ("program gh with N commands": a root is its program, not one of N) and
 * the fact rows' frameworks (its tooltip says that callers are not
 * modelled), "+ M inferred (assumptions shown)" and, with several
 * programs or server files, the totals of inferred details and flags; one
 * program's group legend says those (T117 A'). */
function EntryStrip({ summary, premise }: { summary: EntrySummary; premise: EntryAssumption | null }) {
  const t = summary.transport;
  const facts = summary.endpoints.filter((r) => r.tier === "fact");
  const flags = new Map<string, number>();
  for (const r of facts)
    for (const f of shownFlags(r)) flags.set(f, (flags.get(f) ?? 0) + 1);
  const fw = factFrameworks(summary.endpoints);
  const none = entryNone(summary);
  // One program or server file: its group legend counts the flags and
  // inferred details, so the strip does not repeat them.
  const totals = factGroupCount(summary.endpoints) > 1;
  // A program's root command is the program, not one of its commands (T104
  // review RG D5, second review RG2 D1): the counts are the commands below
  // the programs, as on the Overview (row EF-41) and the API's
  // program_count (row EF-23).
  const roots = (tier: "fact" | "inferred") =>
    summary.endpoints.filter(
      (r) => r.transport === "cli" && r.tier === tier && r.path.length === 0,
    );
  const factRoots = roots("fact");
  const inferredRoots = roots("inferred");
  const commands = summary.fact_count - factRoots.length;
  const inferredCommands = summary.inferred_count - inferredRoots.length;
  const rootNames = [
    ...new Set(
      factRoots
        .map((r) => (r.transport === "cli" ? r.program : null))
        .filter((p): p is string => p !== null),
    ),
  ].sort();
  const programs =
    factRoots.length === 0
      ? ""
      : factRoots.length === 1 && rootNames.length === 1
        ? `program ${rootNames[0] ?? ""}`
        : `${String(factRoots.length)} programs`;
  const inferredPrograms =
    inferredRoots.length === 0
      ? ""
      : `, ${String(inferredRoots.length)} inferred ${inferredRoots.length === 1 ? "program" : "programs"}`;
  // Row EF-129: with nothing listed, the sentence on what was found and not
  // read says it all.
  const onlyNotRead =
    summary.not_read !== null &&
    summary.fact_count === 0 &&
    summary.inferred_count === 0;
  return (
    <div
      className="relative flex flex-none items-start rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]"
      data-testid={`strip-${t}`}
    >
      <span
        aria-hidden="true"
        className={cn(
          "absolute inset-y-1.5 left-0 w-[3px] rounded-r-[2px]",
          t === "cli" ? "bg-cli-bar" : "bg-mcp-bar",
        )}
      />
      <div className="flex min-h-10 min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1 py-[5px] pr-2.5 pl-3 text-[12.5px]">
        <EntryBadge transport={t} />
        {onlyNotRead ? null : none !== null ? (
          <span data-testid={`strip-count-${t}`} title={none.title}>
            {t === "cli" ? "Command-line commands" : "MCP tools"}:{" "}
            <b className="text-[13px] font-semibold">{none.text}</b>
          </span>
        ) : (
          <span data-testid={`strip-count-${t}`} title={`${ENTRY_CALLERS_TEXT}: shells, scripts and MCP clients call these from outside the repository`}>
            {programs !== "" && `${programs} with `}
            <b className="text-[13px] font-semibold tabular-nums">
              {commands}
            </b>{" "}
            {t === "cli"
              ? programs !== ""
                ? entryNoun(t, commands)
                : commands === 1
                  ? "command-line command"
                  : "command-line commands"
              : commands === 1
                ? "MCP tool"
                : "MCP tools"}
            {fw.length > 0 && (
              <span className="text-muted-foreground"> {fw.join(", ")}</span>
            )}
          </span>
        )}
        {totals && summary.refined_count > 0 && (
          <span
            className="inline-flex h-5 items-center rounded-full border border-dashed border-dynamic/60 px-2 text-[11.5px] font-medium text-dynamic"
            title="Fact records with inferred details: the fact is counted here; what holds only under named assumptions is shown apart, in Inferred"
            data-testid={`strip-refined-${t}`}
          >
            {formatCount(summary.refined_count)} with inferred details
          </span>
        )}
        {summary.inferred_count > 0 && (
          <span
            className="inline-flex h-5 items-center rounded-full border border-dashed border-dynamic/70 bg-dynamic-soft px-2 text-[11.5px] font-medium text-dynamic"
            title="Records that hold only under named assumptions; listed apart, never in the fact counts"
            data-testid={`strip-inferred-${t}`}
          >
            +{" "}
            {inferredCommands === 0 && inferredRoots.length > 0
              ? `${String(inferredRoots.length)} inferred ${inferredRoots.length === 1 ? "program" : "programs"}`
              : `${String(inferredCommands)} inferred${inferredPrograms}`}{" "}
            (assumptions shown)
          </span>
        )}
        {totals && [...flags.entries()].map(([f, n]) => (
          <span
            key={f}
            className="inline-flex h-[22px] items-center gap-1.5 rounded-md border px-2 text-[12px]"
          >
            <b className="tabular-nums">{n}</b>{" "}
            <span className="text-muted-foreground">{FLAG_WORDS[f] ?? f}</span>
          </span>
        ))}
        {summary.partial !== null && (
          <span
            className="basis-full text-[12px] text-muted-foreground"
            data-testid={`strip-partial-${t}`}
          >
            {summary.partial}.
          </span>
        )}
        {summary.not_read !== null && (
          <span
            className={cn(
              "text-muted-foreground",
              !onlyNotRead && "basis-full text-[12px]",
            )}
            data-testid={`strip-not-read-${t}`}
          >
            {summary.not_read.text}{" "}
            <a href={unreadHash({ cause: summary.not_read.cause, all: true })} className="text-primary hover:underline">
              Show the files
            </a>
          </span>
        )}
        {premise !== null && (
          <details
            className="group/premise min-w-0 basis-full text-xs text-muted-foreground"
            data-testid={`strip-premise-${t}`}
          >
            <summary
              className="cursor-pointer truncate marker:text-muted-foreground"
              title={`${premise.text} The standing premise of every record here, fact or inferred: Graphvein does not check it.`}
            >
              {PREMISE_SHORT[premise.id] ?? premise.text} ({premise.id})
            </summary>
            <p className="m-0 mt-0.5 pl-3">
              {premise.text} The standing premise of every record here, fact
              or inferred: Graphvein does not check it.
            </p>
          </details>
        )}
      </div>
    </div>
  );
}

/** isRoot is a program's root command: the program, not one of its
 * commands (RG2 D1). */
function isRoot(r: Row): boolean {
  return r.transport === "cli" && r.path.length === 0;
}

/** groupCount counts a group's commands or tools: a program's root
 * command is the program, not one of its commands (RG2 D1). */
function groupCount(list: readonly Row[]): number {
  return list.filter((r) => !isRoot(r)).length;
}

/** groupLegend is a group's legend (T117 A'): every marker of its rows
 * once, with the plain words and the count of commands or tools that
 * carry it ("all" when every row, the root included, does). */
export function groupLegend(list: readonly Row[], hits: readonly (readonly MarkerHit[])[], columns: readonly MarkerKind[]): { kind: MarkerKind; count: string }[] {
  const n = groupCount(list);
  return columns
    .map((k) => {
      const has = hits.map((h) => h.some((x) => x.kind === k));
      const counted = list.filter((r, i) => !isRoot(r) && has[i] === true).length;
      const every = has.length > 0 && has.every(Boolean);
      // Only the program's root carries it: the legend says so.
      return { kind: k, count: counted === 0 && !every ? "the program" : countWords(counted, n, every), any: has.some(Boolean) };
    })
    .filter((x) => x.any)
    .map(({ kind, count }) => ({ kind, count }));
}

/** FactGroups lists the fact rows: commands per program as a tree (the
 * server's order: program, then path), tools per server file. Each
 * group header has its legend; the rows draw the list's marker columns. */
function FactGroups({
  t,
  rows,
  selected,
  onSelect,
  filtered,
  details,
  texts,
  columns,
  onSeeInferred,
  notRead,
}: {
  t: "cli" | "mcp";
  /** Commands or tools were found and not read (row EF-129). */
  notRead: boolean;
  rows: Row[];
  selected: string | null;
  onSelect: (id: string) => void;
  filtered: boolean;
  /** The combined list: each fact row's inferred details beneath it. */
  details: boolean;
  texts: EntryAssumption[];
  columns: readonly MarkerKind[];
  /** Opens the Inferred sub-tab (the legend's "see Inferred"); null in
   * the combined list. */
  onSeeInferred: (() => void) | null;
}) {
  const groups = new Map<string, Row[]>();
  for (const r of rows) {
    const key = r.transport === "cli" ? (r.program ?? "") : r.file;
    groups.set(key, [...(groups.get(key) ?? []), r]);
  }
  if (rows.length === 0) {
    // The strip above says what was found and not read.
    if (notRead && !filtered) return null;
    return (
      <p
        className="m-0 px-3 py-4 text-[13px] text-muted-foreground"
        data-testid="no-facts"
      >
        {filtered
          ? "No fact record matches the filter."
          : `No fact ${t === "cli" ? "command" : "tool"} in this answer.`}
      </p>
    );
  }
  return (
    <>
      {[...groups.entries()].map(([key, list]) => {
        const hits = list.map((r) => entryHits(r, []));
        const legend: LegendItem[] = groupLegend(list, hits, markerColumns(hits)).map((it) =>
          it.kind === "refined" && onSeeInferred !== null
            ? {
                ...it,
                extra: (
                  <button
                    type="button"
                    className="font-medium text-brand-text underline underline-offset-2"
                    onClick={onSeeInferred}
                    data-testid="legend-see-inferred"
                  >
                    see Inferred
                  </button>
                ),
              }
            : it,
        );
        return (
          <div key={key} data-testid="fact-group">
            <div
              className={cn(
                "grid gap-0.5 border-b bg-card py-[7px] pr-3 pl-[9px] text-[12.5px]",
                t === "cli"
                  ? "shadow-[inset_3px_0_0_hsl(var(--cli-bar))]"
                  : "shadow-[inset_3px_0_0_hsl(var(--mcp-bar))]",
              )}
              data-testid="fact-group-header"
            >
              <div className="flex min-w-0 items-center gap-2 whitespace-nowrap">
                <EntryBadge transport={t} />
                <span className="truncate text-muted-foreground">
                  {t === "cli" ? (
                    key === "" ? (
                      "program not proven"
                    ) : (
                      `program ${key}`
                    )
                  ) : (
                    <>
                      server file <span className="font-mono">{key}</span>
                    </>
                  )}
                </span>
                <span className="ml-auto tabular-nums">
                  <b className="font-semibold">{groupCount(list)}</b>{" "}
                  <span className="text-muted-foreground">
                    {entryNoun(t, groupCount(list))}
                  </span>
                </span>
              </div>
              <MarkerLegend items={legend} className="pl-0.5" />
            </div>
            {list.map((r) => (
              <Fragment key={r.id}>
                <EntryRow
                  row={r}
                  texts={[]}
                  selected={selected === r.id}
                  onSelect={onSelect}
                  columns={columns}
                />
                {details && r.refinement !== null && (
                  <RefinementRow
                    row={r}
                    refinement={r.refinement}
                    texts={texts}
                    selected={false}
                    onSelect={onSelect}
                    columns={columns}
                    beneath
                  />
                )}
              </Fragment>
            ))}
          </div>
        );
      })}
    </>
  );
}

function InferredHeader({
  noun,
  count,
  ids,
}: {
  noun: string;
  count: number;
  ids: string[];
}) {
  return (
    <div
      className="grid gap-px border-t-[1.5px] border-b border-dashed bg-[repeating-linear-gradient(135deg,hsl(var(--muted)/.55)_0_6px,hsl(var(--card))_6px_12px)] py-[7px] pr-3 pl-[9px] text-[12.5px]"
      data-testid="inferred-header"
    >
      <div className="flex items-center gap-2">
        <span className="font-semibold">Inferred: holds if …</span>
        <span className="ml-auto tabular-nums">
          <b className="font-semibold">{formatCount(count)}</b>{" "}
          <span className="text-muted-foreground">{noun}</span>
        </span>
      </div>
      <div className="text-[12px] text-muted-foreground">
        Each row holds only if its assumption holds (
        {ids.map(entryAssumptionLabel).join(", ")}); never counted as a fact.
        Hover a chip for the full text.
      </div>
    </div>
  );
}

function BandHeader({
  band,
  count,
  noun,
}: {
  band: EntryEvidence | null;
  count: number;
  noun: string;
}) {
  return (
    <div
      className="grid gap-px border-b bg-muted/60 py-[7px] pr-3 pl-[9px] text-[12.5px]"
      data-testid="evidence-band-header"
    >
      <div className="flex items-center gap-2">
        <span className="font-semibold">
          {band === null ? "Evidence not recorded" : BAND_TITLE[band]}
        </span>
        <span className="ml-auto tabular-nums">
          <b className="font-semibold">{formatCount(count)}</b>{" "}
          <span className="text-muted-foreground">{noun}</span>
        </span>
      </div>
      {band !== null && (
        <div className="text-[12px] text-muted-foreground">
          {BAND_NOTE[band]}
        </div>
      )}
    </div>
  );
}

function PartHeader({
  part,
  note,
  count,
  noun,
}: {
  part: keyof typeof PART_TITLE;
  note: string;
  count: number;
  noun: string;
}) {
  return (
    <div
      className="grid gap-px border-b bg-card py-[6px] pr-3 pl-[9px] text-[12.5px]"
      data-testid="inferred-part-header"
    >
      <div className="flex items-center gap-2">
        <span className="font-semibold">{PART_TITLE[part]}</span>
        <span className="ml-auto tabular-nums">
          <b className="font-semibold">{formatCount(count)}</b>{" "}
          <span className="text-muted-foreground">{noun}</span>
        </span>
      </div>
      <div className="text-[12px] text-muted-foreground">{note}</div>
    </div>
  );
}

/** refinementHits are a refinement row's markers: its assumptions (what
 * the details add stays text on the row). */
function refinementHits(ref: EntryRefinement, texts: readonly EntryAssumption[]): MarkerHit[] {
  return [{ kind: "assumption", text: assumptionTitle(assumptionsOf(ref.assumes, texts), ref.releases_read) }];
}

/** itemHits are an Inferred sub-tab item's markers. */
function itemHits(i: InferredItem, texts: readonly EntryAssumption[]): MarkerHit[] {
  return i.ref !== null ? refinementHits(i.ref, texts) : entryHits(i.row, texts);
}

/** InferredGroup is one assumption group of the Inferred sub-tab: its
 * header line is the pinned column header of the group's rows (T117 A',
 * the only header of the tab that sticks), its legend and the
 * assumption's full text scroll with it. */
function InferredGroup({
  id,
  items,
  texts,
  noun,
  selected,
  onSelect,
}: {
  id: string;
  items: readonly InferredItem[];
  texts: EntryAssumption[];
  noun: string;
  selected: string | null;
  onSelect: (id: string) => void;
}) {
  const text = texts.find((a) => a.id === id)?.text ?? "";
  const hits = items.map((i) => itemHits(i, texts));
  const columns = markerColumns(hits);
  const legend = columns.map((k) => {
    const n = hits.filter((h) => h.some((x) => x.kind === k)).length;
    return { kind: k, count: countWords(n, items.length, n === items.length) };
  });
  const hatch = "bg-[repeating-linear-gradient(135deg,hsl(var(--muted)/.55)_0_6px,hsl(var(--card))_6px_12px)]";
  return (
    <>
      <MarkerColumnHeader
        columns={columns}
        className={cn("sticky top-0 z-[2] h-8 border-b bg-card pr-3 pl-[9px] text-[12.5px]", hatch)}
        testId="inferred-group-header"
      >
        <span className="truncate font-semibold">
          Holds if {entryAssumptionLabel(id)}
        </span>
        <span className="flex-none font-mono text-[11.5px] text-muted-foreground">
          {id}
        </span>
        <span className="ml-auto flex-none tabular-nums">
          <b className="font-semibold">{formatCount(items.length)}</b>{" "}
          <span className="text-muted-foreground">{noun}</span>
        </span>
      </MarkerColumnHeader>
      <div className={cn("grid gap-0.5 border-b py-[5px] pr-3 pl-[9px] text-[12.5px]", hatch)}>
        <div
          className="text-[12px] text-muted-foreground"
          data-testid="group-assumption-text"
        >
          {text}
        </div>
        <MarkerLegend items={legend} />
      </div>
      {items.map((i, n) =>
        i.ref !== null ? (
          <RefinementRow
            key={i.row.id}
            row={i.row}
            refinement={i.ref}
            texts={texts}
            selected={selected === i.row.id}
            onSelect={onSelect}
            columns={columns}
            hits={hits[n]}
          />
        ) : (
          <EntryRow
            key={i.row.id}
            row={i.row}
            texts={texts}
            selected={selected === i.row.id}
            onSelect={onSelect}
            columns={columns}
          />
        ),
      )}
    </>
  );
}

/** rowText is a row's visible name: a command's last path element
 * indented under its parent (fact rows), or its whole path (inferred rows,
 * whose parent may be a fact); a tool's name. */
function rowText(r: Row): string {
  if (r.transport === "mcp") return r.tool ?? r.name;
  const program = r.program ?? "";
  if (r.tier !== "fact")
    return [program, ...r.path].filter((s) => s !== "").join(" ") || r.name;
  return r.path.length === 0
    ? program || "(program root)"
    : (r.path[r.path.length - 1] ?? r.name);
}

function EntryRow({
  row: r,
  texts,
  selected,
  onSelect,
  columns,
}: {
  row: Row;
  texts: EntryAssumption[];
  selected: boolean;
  onSelect: (id: string) => void;
  /** The list's marker columns (every row draws the same slots). */
  columns: readonly MarkerKind[];
}) {
  const inferred = r.tier !== "fact";
  const depth = r.transport === "cli" && !inferred ? r.path.length : 0;
  const proven = r.handler === "function" && r.handler_id !== null;
  return (
    <button
      type="button"
      role="listitem"
      aria-current={selected ? "true" : undefined}
      className={cn(
        "group/mrow flex h-[34px] w-full min-w-0 items-center gap-2 border-b pr-3 text-left text-[12.5px] whitespace-nowrap hover:bg-accent/60",
        selected && "bg-accent shadow-[inset_3px_0_0_hsl(var(--brand))]",
      )}
      style={{ paddingLeft: `${String(12 + depth * 16)}px` }}
      onClick={() => {
        onSelect(r.id);
      }}
      data-testid="entry-row"
      data-tier={r.tier}
      data-entry={r.id}
    >
      <span className={cn("min-w-0 truncate font-mono font-medium", inferred && "italic")}>
        {rowText(r)}
      </span>
      {r.transport === "cli" && r.aliases !== null && r.aliases.length > 0 && (
        <span className="flex-none font-mono text-[11px] text-muted-foreground">
          ({r.aliases.join(", ")})
        </span>
      )}
      {r.transport === "mcp" && r.title !== null && (
        <span className="min-w-0 truncate text-[12px] text-muted-foreground max-[1299px]:hidden">
          {r.title}
        </span>
      )}
      {unmarkedFlags(r).map((f) => (
        <Flag key={f} text={FLAG_WORDS[f] ?? f} />
      ))}
      <span className="min-w-0 flex-1" />
      {proven && (
        <span
          className={cn(
            "min-w-0 flex-none truncate font-mono text-[12px] text-brand-text underline underline-offset-2",
            inferred
              ? "decoration-dashed decoration-brand-text/70"
              : "decoration-brand-text/35",
          )}
          title={`${inferred ? "may be handled by" : "handled by"} ${r.handler_id ?? ""}`}
        >
          {handlerName(r)}
        </span>
      )}
      <MarkerSlots columns={columns} hits={entryHits(r, texts)} />
    </button>
  );
}

/** RefinementRow is the inferred details of a fact record (row EF-18):
 * the command's whole path or the tool's name, what the details add in
 * words ("always registered", "handler runLint()"), the assumption marker
 * and the handler as the inferred tier states it (underlined dashed for a
 * function). beneath: drawn under its fact row in the combined list.
 * Selecting it selects the fact record. */
function RefinementRow({
  row: r,
  refinement,
  texts,
  selected,
  onSelect,
  columns,
  hits,
  beneath = false,
}: {
  row: Row;
  refinement: EntryRefinement;
  texts: EntryAssumption[];
  selected: boolean;
  onSelect: (id: string) => void;
  columns: readonly MarkerKind[];
  hits?: readonly MarkerHit[] | undefined;
  beneath?: boolean;
}) {
  const words = refinementWords(refinement);
  const depth = beneath && r.transport === "cli" ? r.path.length + 1 : 0;
  const handler = refinement.handler === "function" && refinement.handler_id !== null
    ? `${refinement.handler_id.slice(refinement.handler_id.lastIndexOf("#") + 1)}()`
    : null;
  return (
    <button
      type="button"
      role="listitem"
      aria-current={selected ? "true" : undefined}
      aria-label={`${entryTypedName(r)}: inferred details, ${words.join(", ")}`}
      className={cn(
        "group/mrow flex h-[30px] w-full min-w-0 items-center gap-2 border-b pr-3 text-left text-[12px] whitespace-nowrap hover:bg-accent/60",
        beneath && "border-dashed bg-[repeating-linear-gradient(135deg,hsl(var(--muted)/.35)_0_6px,transparent_6px_12px)]",
        selected && "bg-accent shadow-[inset_3px_0_0_hsl(var(--brand))]",
      )}
      style={{ paddingLeft: `${String(12 + depth * 16)}px` }}
      onClick={() => {
        onSelect(r.id);
      }}
      data-testid="refinement-row"
      data-entry={r.id}
    >
      {beneath ? (
        <span className="flex-none text-[11.5px] text-dynamic" aria-hidden="true">
          ↳ inferred
        </span>
      ) : (
        <span className="min-w-0 truncate font-mono font-medium italic">{entryTypedName(r)}</span>
      )}
      <span className="min-w-0 truncate italic text-dynamic" data-testid="refinement-words">
        {words.join(", ")}
      </span>
      <span className="min-w-0 flex-1" />
      {handler !== null && (
        <span
          className="flex-none font-mono text-[12px] text-brand-text underline decoration-dashed decoration-brand-text/70 underline-offset-2"
          title={`may be handled by ${refinement.handler_id ?? ""}`}
        >
          {handler}
        </span>
      )}
      <MarkerSlots columns={columns} hits={hits ?? refinementHits(refinement, texts)} />
    </button>
  );
}

/** Flag is a row flag that has no marker: it stays a word. */
function Flag({ text }: { text: string }) {
  return (
    <span className="inline-flex h-[18px] flex-none items-center rounded-[5px] border bg-muted px-1.5 text-[11px] text-muted-foreground">
      {text}
    </span>
  );
}


/** EntryDetailPane loads and shows one command or tool (rows EF-110..);
 * the CLI and MCP tabs and the "All" tab's detail pane (row EF-125). */
export function EntryDetailPane({
  id,
  scope,
  root,
  reload,
  client,
  onOpen,
}: {
  id: string;
  scope: Scope;
  root: string | null;
  reload: number;
  client: EntryClient;
  onOpen: (id: string) => void;
}) {
  const [raised, setRaised] = useState<string | null>(null);
  const depthState = useDepth("chain", raised === id ? MAX_DEPTH : null);
  const { requestEditor } = useEditor();
  const depth = depthState.depth;
  const key =
    depth === null
      ? null
      : JSON.stringify([
          "entry",
          id,
          scope,
          root,
          reload,
          depth,
          requestEditor ?? null,
        ]);
  const req = useApiRequest(
    key,
    (signal) =>
      client.entry(
        {
          id,
          scope,
          root,
          ...(depth !== null ? { depth } : {}),
          ...withEditor(requestEditor),
        },
        { signal },
      ),
    requestEditor === undefined,
  );
  if (req.state.kind === "failed") {
    return (
      <div className="p-5 text-[13px]" role="alert">
        Could not load the record: {req.state.error.message}{" "}
        <button
          type="button"
          className="font-medium text-brand-text underline"
          onClick={req.retry}
        >
          Retry
        </button>
      </div>
    );
  }
  if (req.state.kind !== "ok") {
    return (
      <div className="grid gap-3 p-5" aria-busy="true">
        <span className="sr-only">Loading the record</span>
        <Skeleton className="h-7 w-2/3" />
        <Skeleton className="h-24" />
      </div>
    );
  }
  return (
    <EntryDetailView
      d={req.state.data}
      depth={depthState}
      raised={raised === id}
      onMore={() => {
        setRaised(id);
      }}
      onOpen={onOpen}
    />
  );
}

/** EntryDetailView renders a loaded command or tool. */
export function EntryDetailView({
  d,
  depth,
  raised,
  onMore,
  onOpen,
}: {
  d: EntryDetail;
  depth: ReturnType<typeof useDepth> | null;
  raised: boolean;
  onMore?: () => void;
  onOpen?: (id: string) => void;
}) {
  const a = d.endpoint.attributes;
  const inferred = d.tier !== "fact";
  const name = typeof a.name === "string" ? a.name : null;
  const path = Array.isArray(a.path) ? a.path.map(String) : [];
  const program = typeof a.program === "string" ? a.program : null;
  const heading =
    d.transport === "cli"
      ? [program ?? "", ...path].filter((s) => s !== "").join(" ") ||
        d.endpoint.name
      : (name ?? d.endpoint.name);
  const handlerNode = d.handler.node;
  const line = d.endpoint.span?.start_line;
  return (
    <div
      data-testid="entry-detail"
      data-entry={d.endpoint.identity}
      data-tier={d.tier}
    >
      <div className="grid gap-3 px-5 pt-3.5 pb-3">
        <div className="flex items-start gap-2.5">
          <div className="flex min-w-0 flex-[0_1_auto] flex-wrap items-center gap-2.5">
            <EntryBadge
              transport={d.transport}
              label={d.transport === "cli" ? "CLI" : "MCP tool"}
            />
            <h2
              className={cn(
                "m-0 font-mono text-[17px] font-semibold [overflow-wrap:anywhere]",
                inferred && "italic",
              )}
            >
              {heading}
            </h2>
            {inferred && (
              <span
                className="inline-flex h-5 items-center rounded-full border border-dashed border-dynamic/70 bg-dynamic-soft px-2 text-[11.5px] font-medium text-dynamic"
                data-testid="inferred-badge"
              >
                inferred
              </span>
            )}
          </div>
          {/* The place and its buttons stay on one line; a long path loses its start. */}
          <div className="flex h-[25px] min-w-[180px] flex-1 items-center justify-end gap-2.5" data-testid="entry-place">
            <span className="min-w-0 text-[11.5px] text-muted-foreground" title={d.endpoint.file}>
              {line !== undefined ? <PathTail file={d.endpoint.file} line={line} /> : <span className="font-mono">{d.endpoint.file}</span>}
            </span>
            <PeekPopover id={d.endpoint.identity} of={d.endpoint.name} />
            <IdeButton
              ide={d.endpoint.ide}
              status={d.ide}
              place={d.endpoint.file}
            />
          </div>
        </div>
        {d.transport === "mcp" && typeof a.title === "string" && (
          <p className="m-0 -mt-2 text-muted-foreground">{a.title}</p>
        )}
        {inferred && (
          <div
            className="rounded-[10px] border-[1.5px] border-dashed border-dynamic/65 bg-dynamic-soft/60 px-3 py-2.5 text-[13px]"
            data-testid="tier-box"
          >
            <div className="mb-0.5 font-semibold">Inferred: holds only if</div>
            <ul className="m-0 grid gap-1 pl-[18px]">
              {d.assumptions.map((x, i) => (
                <li key={`${x.id}-${String(i)}`}>
                  <b>{entryAssumptionLabel(x.id)}</b>{" "}
                  <span className="font-mono text-[11.5px] text-muted-foreground">
                    {x.id}
                  </span>
                  <br />
                  <span data-testid="assumption-text">{x.text}</span>
                  {x.id === "EA-2" && releaseReadAt(d.assumptions, i, d.releases_read, d.version_read) !== null && (
                    <>
                      <br />
                      <span className="text-[12px] text-muted-foreground">
                        Release read: {releaseReadAt(d.assumptions, i, d.releases_read, d.version_read)}
                      </span>
                    </>
                  )}
                </li>
              ))}
            </ul>
            <div
              className="mt-1.5 text-[12.5px]"
              data-testid="evidence-detail"
            >
              <b>Evidence:</b>{" "}
              {d.evidence_label ?? evidenceLabel(d.evidence, d.adjudicated)}
            </div>
            <div className="mt-1.5 text-[12px] text-muted-foreground">
              Not part of the fact list or its counts.
              {d.handler.edge !== null &&
                d.handler.edge.provenance !== "fact" &&
                ` Technical: tier inferred, confidence ${confidenceNumber(d.handler.edge.confidence)} (the handler edge).`}
            </div>
          </div>
        )}
        <dl className="m-0 grid grid-cols-[120px_1fr] gap-x-3 gap-y-1.5 text-[13px]">
          {d.transport === "cli" ? (
            <>
              <Fact term="Program">{program ?? <Quiet>not proven</Quiet>}</Fact>
              <Fact term="Path">
                {path.length > 0 ? (
                  <span className="font-mono">{path.join(" ")}</span>
                ) : (
                  <Quiet>the program's root</Quiet>
                )}
              </Fact>
              <Fact term="Aliases">
                {Array.isArray(a.aliases) ? (
                  a.aliases.length > 0 ? (
                    <span className="font-mono">
                      {a.aliases.map(String).join(", ")}
                    </span>
                  ) : (
                    "none"
                  )
                ) : (
                  <Quiet>not known</Quiet>
                )}
              </Fact>
              <Fact term="Framework">
                {typeof a.framework === "string" ? (
                  frameworkName(a.framework)
                ) : (
                  <Quiet>not known</Quiet>
                )}
              </Fact>
            </>
          ) : (
            <>
              <Fact term="Server file">
                <span className="font-mono">{d.endpoint.file}</span>
              </Fact>
              <Fact term="Hints">
                {a.read_only === true || a.destructive !== undefined ? (
                  [
                    a.read_only === true ? "read-only" : null,
                    a.destructive === true
                      ? "destructive"
                      : a.destructive === false
                        ? "not destructive"
                        : null,
                  ]
                    .filter((x) => x !== null)
                    .join(", ")
                ) : (
                  <Quiet>
                    read-only and destructive not stated by literals
                  </Quiet>
                )}
              </Fact>
              <Fact term="Library">
                {typeof a.library === "string" ? (
                  a.library
                ) : (
                  <Quiet>not known</Quiet>
                )}
              </Fact>
              <Fact term="Served names">
                {Array.isArray(a.served_names) ? (
                  <span className="font-mono">
                    {a.served_names.map(String).join(", ")}
                  </span>
                ) : (
                  <Quiet>no composition proven</Quiet>
                )}
              </Fact>
            </>
          )}
          <Fact term="Handler">
            {handlerNode !== null ? (
              <span className="inline-flex flex-wrap items-center gap-1.5">
                <span
                  className={cn(
                    "font-mono text-brand-text underline underline-offset-2",
                    inferred ||
                      (d.handler.edge !== null &&
                        d.handler.edge.provenance !== "fact")
                      ? "decoration-dashed"
                      : "decoration-brand-text/35",
                  )}
                  data-testid="handler-link"
                >
                  {handlerNode.name}()
                </span>
                <Quiet>
                  {inferred ||
                  (d.handler.edge !== null &&
                    d.handler.edge.provenance !== "fact")
                    ? "may be handled by"
                    : "handled by"}{" "}
                  · {handlerNode.file}
                  {handlerNode.span !== null
                    ? `:${String(handlerNode.span.start_line)}`
                    : ""}
                </Quiet>
                <PeekPopover id={handlerNode.identity} of={handlerNode.name} />
                <IdeButton
                  ide={handlerNode.ide}
                  status={d.ide}
                  place={handlerNode.file}
                />
              </span>
            ) : (
              <Quiet>{HANDLER_STATE[d.handler.state] ?? d.handler.state}</Quiet>
            )}
          </Fact>
        </dl>
        {d.refinement !== null && <RefinementBox d={d} refinement={d.refinement} />}
      </div>
      <ChipLinksProvider value={{ status: d.ide, links: d.shape_links ?? {} }}>
      <SharesCodeSection
        shares={d.shares_code}
        self={d.transport === "cli" ? "command" : "tool"}
        selfAssumptions={inferred ? d.assumptions : undefined}
        depth={depth}
        raised={raised}
        onMore={onMore}
        onOpen={onOpen}
      />
      </ChipLinksProvider>
      <div
        className="mx-5 mb-4 rounded-lg border p-3 text-[13px]"
        data-testid="entry-callers"
      >
        <b>Callers</b>{" "}
        <span className="text-muted-foreground">
          not modelled:{" "}
          {d.transport === "cli"
            ? "shells and scripts run commands"
            : "MCP clients call tools"}{" "}
          from outside the repository. An empty list says nothing about who
          calls it.
        </span>
      </div>
    </div>
  );
}

/** RefinementBox is the "Inferred" box of a fact record's detail (row
 * EF-18), under the fact parts: what the inferred details add, the
 * handler they add ("may be handled by"), each assumption's label, id and
 * text, the release read for EA-2, the evidence band in words and the
 * confidence. The fact parts above are unchanged by it. */
function RefinementBox({ d, refinement: r }: { d: EntryDetail; refinement: EntryRefinement }) {
  const h = d.inferred_handler;
  const node = h?.node ?? null;
  return (
    <div
      className="rounded-[10px] border-[1.5px] border-dashed border-dynamic/65 bg-dynamic-soft/60 px-3 py-2.5 text-[13px]"
      data-testid="refinement-box"
    >
      <div className="mb-0.5 font-semibold">Inferred details</div>
      <div data-testid="refinement-adds">
        <span className="text-muted-foreground">Adds: </span>
        <i>{refinementWords(r).join(", ")}</i>
      </div>
      {node !== null && (
        <div className="mt-0.5 inline-flex flex-wrap items-center gap-1.5">
          <span className="text-muted-foreground">may be handled by</span>
          <span
            className="font-mono text-brand-text underline decoration-dashed underline-offset-2"
            data-testid="inferred-handler-link"
          >
            {node.name}()
          </span>
          <Quiet>
            · {node.file}
            {node.span !== null ? `:${String(node.span.start_line)}` : ""}
          </Quiet>
          <PeekPopover id={node.identity} of={node.name} />
          <IdeButton ide={node.ide} status={d.ide} place={node.file} />
        </div>
      )}
      <div className="mt-1.5 font-semibold">Holds only if</div>
      <ul className="m-0 grid gap-1 pl-[18px]">
        {r.assumptions.map((x, i) => (
          <li key={`${x.id}-${String(i)}`}>
            <b>{entryAssumptionLabel(x.id)}</b>{" "}
            <span className="font-mono text-[11.5px] text-muted-foreground">
              {x.id}
            </span>
            <br />
            <span data-testid="refinement-assumption-text">{x.text}</span>
            {x.id === "EA-2" && releaseReadAt(r.assumptions, i, r.releases_read, r.version_read) !== null && (
              <>
                <br />
                <span className="text-[12px] text-muted-foreground">
                  Release read: {releaseReadAt(r.assumptions, i, r.releases_read, r.version_read)}
                </span>
              </>
            )}
          </li>
        ))}
      </ul>
      <div className="mt-1.5 text-[12.5px]" data-testid="refinement-evidence">
        <b>Evidence:</b> {r.evidence_label ?? evidenceLabel(r.evidence, r.adjudicated)}
        {r.confidence !== null && (
          <span className="text-muted-foreground">
            {" "}
            · confidence {confidenceNumber(r.confidence)}
          </span>
        )}
      </div>
      <div className="mt-1.5 text-[12px] text-muted-foreground">
        The fact record above is unchanged: these details are not part of
        the fact list or its counts.
      </div>
    </div>
  );
}

const HANDLER_STATE: Record<string, string> = {
  inline: "written inline (no function to point at)",
  none: "the framework runs nothing for it",
  executable: "a separate program runs it",
  unresolved: "named but not proven",
  missing: "the handler is no longer in the index",
};

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-muted-foreground">{term}</dt>
      <dd className="m-0 min-w-0">{children}</dd>
    </>
  );
}

function Quiet({ children }: { children: ReactNode }) {
  return (
    <span className="text-[12.5px] text-muted-foreground">{children}</span>
  );
}

/** releaseReadAt is the release the i-th assumption text names when it is
 * an EA-2 text: with several libraries read (releases_read, row EF-15) the
 * server sends one EA-2 text per library, in that order; otherwise the
 * record's one release read. */
function releaseReadAt(
  assumptions: readonly EntryAssumption[],
  i: number,
  releases: readonly EntryLibraryRelease[],
  versionRead: string | null,
): string | null {
  if (releases.length > 1) {
    const k = assumptions.slice(0, i).filter((a) => a.id === "EA-2").length;
    const r = releases[k];
    return r === undefined ? null : `${r.library}@${r.release}`;
  }
  return versionRead;
}
