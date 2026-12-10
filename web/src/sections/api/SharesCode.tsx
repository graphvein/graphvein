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
import { depthSourceText, type DepthState } from "@/hooks/useDepth";
import { MAX_DEPTH } from "@/lib/depthChoice";
import { entryAssumptionLabel } from "@/lib/entryAssumptions";
import { confidenceNumber } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { AssumptionChip } from "@/sections/api/entryParts";
import { BADGE, ENTRY_CLASS } from "@/sections/api/parts";

/** KIND_BADGE names an entry point's kind, in the list's colours. */
const KIND_BADGE: Record<string, [string, string]> = {
  route: ["HTTP", "bg-http-soft text-http"],
  ipc_command: ["Tauri IPC", "bg-ipc-soft text-ipc"],
  server_action: ["Server action", "bg-action-soft text-action"],
  cli_command: ["CLI", ENTRY_CLASS.cli],
  mcp_tool: ["MCP tool", ENTRY_CLASS.mcp],
};

/** stepsText is "2 steps from this tool, 3 steps from it". */
export function stepsText(e: ShareEntry, self: string): string {
  const n = (k: number) => (k === 1 ? "1 step" : `${String(k)} steps`);
  return `${n(e.steps_from_this)} from this ${self}, ${n(e.steps_from_other)} from it`;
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

/** SharesCodeSection renders the section; nothing from an older server. */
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
  return (
    <section
      className="grid gap-1.5 px-5 py-3"
      data-testid="shares-code"
      aria-labelledby="shares-code-title"
    >
      <h3
        id="shares-code-title"
        className="m-0 text-[14px] font-semibold whitespace-nowrap"
      >
        Shares code with
      </h3>
      <p
        className="m-0 text-[12px] text-muted-foreground"
        title={depth === null ? undefined : depthSourceText("chain", depth)}
      >
        Entry points whose handlers reach the same repository functions within
        depth {shares.depth} (stored calls).
      </p>
      {own.length > 0 && shares.entries.length > 0 && (
        <SelfInferred self={self} assumptions={own} />
      )}
      {shares.entries.length === 0 ? (
        <p
          className="m-0 text-[13px] text-muted-foreground"
          data-testid="shares-none"
        >
          No other entry point found within depth {shares.depth}; calls
          Graphvein could not link are not followed, so this is not proof that
          none shares code.
        </p>
      ) : (
        <ul className="m-0 grid list-none gap-1.5 p-0">
          {shares.entries.map((e) => (
            <ShareRow key={e.id} e={e} self={self} onOpen={onOpen} />
          ))}
        </ul>
      )}
      {shares.capped && (
        <p className="m-0 text-[12px] text-dynamic">
          The walk reached its cap of 2,000 functions: entry points beyond it
          are not listed.
        </p>
      )}
      <p
        className="m-0 text-[12px] text-muted-foreground"
        data-testid="shares-footer"
      >
        A shorter path may exist through calls Graphvein could not link; this
        list is a lower bound. {depthFooter(shares.depth, depth, raised)}{" "}
        {onMore !== undefined && shares.depth < MAX_DEPTH && (
          <button
            type="button"
            className="font-medium text-brand-text underline underline-offset-[3px]"
            onClick={onMore}
            data-testid="shares-more"
          >
            Show more (depth {MAX_DEPTH})
          </button>
        )}
      </p>
    </section>
  );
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

function ShareRow({
  e,
  self,
  onOpen,
}: {
  e: ShareEntry;
  self: string;
  onOpen?: ((id: string) => void) | undefined;
}) {
  // The pair may rest on the endpoint or on an inferred step ("may
  // share"); the drawing (dashed, italic, chip) is the entry's own.
  const mayShare = e.tier !== "fact";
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
      className={cn("rounded-lg border px-3 py-2", record && "border-dashed")}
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
        {e.entry_assumptions.length > 0 && (
          <AssumptionChip assumptions={e.entry_assumptions} />
        )}
        <span
          className="ml-auto text-[12px] text-muted-foreground"
          title={mayShare ? mayShareTitle(e, self) : "every step is a stored fact"}
        >
          {mayShare ? "may share" : "shares"}
        </span>
      </div>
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
