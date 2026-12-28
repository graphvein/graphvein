// One caller of an endpoint, two lines: who calls, whether the link holds
// for the whole call and how strong it is; then where, with one icon per
// thing worth knowing about the call (its full sentence in the tooltip).
// What a tooltip cannot hold, the call's code and the reasons, is behind
// "Details".

import { useId, useState, type ReactNode } from "react";

import type { Caller, PresentedNode, Reason } from "@/api/endpoints";
import { MarkerSlots } from "@/components/markers/Markers";
import { assumptionTitle, type Assumption } from "@/lib/assumptions";
import type { MarkerHit, MarkerKind } from "@/lib/markers";
import { callerName, callExpression, conditionalText, FileStateChip, isDocumentationScope, isTestScope, viaWrapper } from "@/sections/api/parts";
import { partlyLinked } from "@/sections/api/partly";

/** callerHits are a caller row's markers. declared: the text of the
 * address the user gave, or null. */
export function callerHits(node: PresentedNode, rests: readonly Assumption[], declared: string | null): MarkerHit[] {
  const out: MarkerHit[] = [];
  const cond = conditionalText(node);
  if (cond !== null) out.push({ kind: "conditional", text: `Conditional: ${cond}.` });
  if (isTestScope(node)) out.push({ kind: "test_scope", text: "The call is in test code." });
  if (isDocumentationScope(node)) out.push({ kind: "docs_only", text: "A documentation example: not a production caller." });
  // What the reader wrote in graphvein.yaml has the marker of its own, with
  // the whole sentence in its tooltip; the line above the list says it once.
  const mine = rests.filter((a) => a.declared);
  const others = rests.filter((a) => !a.declared);
  if (others.length > 0) out.push({ kind: "assumption", text: assumptionTitle(others) });
  if (viaWrapper(node)) out.push({ kind: "wrapper" });
  if (declared === null && mine.length > 0) out.push({ kind: "declared", text: `Declared by you: ${mine.map((a) => a.full).join("\n")}` });
  if (declared !== null) out.push({ kind: "declared", text: `Declared by you: ${declared.replace(/^Assumption: /, "")}` });
  return out;
}

/** CALLER_LEGEND is the legend's words where the marker table speaks of a
 * route; the assumption line above the list is the assumption's own. */
export const CALLER_LEGEND: Partial<Record<MarkerKind, string>> = {
  conditional: "called only under a condition",
  docs_only: "documentation example",
};

/** reasonText words a reason for a call with several addresses: the
 * reasons are those of the address that leads nowhere. */
function reasonText(node: PresentedNode, r: Reason): string {
  return partlyLinked(node) !== null && r.text.startsWith("No route with a known full path") ? "The other address leads to no route Graphvein knows:" : r.text;
}

/** CallerRow is the row's content; status and confidence are the chips of
 * its first line. */
export function CallerRow({ node, owner, reasons, peeking, columns, hits, status = null, confidence }: { node: PresentedNode; owner: Caller["owner"]; reasons: readonly Reason[]; peeking: boolean; columns: readonly MarkerKind[]; hits: readonly MarkerHit[]; status?: ReactNode; confidence: ReactNode }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  // The chip "1 of 2 addresses linked" says it already.
  const shown = partlyLinked(node) === null ? reasons : reasons.filter((r) => r.code !== "alternative_linked");
  const line = node.span?.start_line ?? null;
  const cut = node.file.lastIndexOf("/") + 1;
  const place = `${node.file}${line === null ? "" : `:${String(line)}`}`;
  return (
    <>
      <div className="flex min-w-0 items-center gap-2">
        <span className="min-w-0 truncate font-medium" title={callerName(owner, node)}>
          {callerName(owner, node)}
        </span>
        {peeking && <span className="flex-none rounded-[4px] border border-brand/35 bg-card px-[5px] text-[12px] leading-[17px] font-semibold text-brand-text">peeking</span>}
        <FileStateChip state={node.file_state} />
        {status !== null && <span className="min-w-0 flex-none">{status}</span>}
        <span className="flex flex-none items-center gap-1">{confidence}</span>
      </div>
      <div className="mt-0.5 flex min-w-0 items-center gap-2 text-foreground/80">
        {/* A long folder is cut, the file and its line never are. */}
        <span className="flex min-w-0 font-mono text-xs" title={place}>
          <span className="min-w-0 truncate">{node.file.slice(0, cut)}</span>
          <span className="flex-none">
            {node.file.slice(cut)}
            {line !== null && <span className="text-muted-foreground">:{line}</span>}
          </span>
        </span>
        <MarkerSlots columns={columns} hits={hits} />
        <button
          type="button"
          aria-expanded={open}
          aria-controls={open ? id : undefined}
          aria-label={`Details of ${callerName(owner, node)}`}
          className="flex-none text-xs text-muted-foreground underline decoration-foreground/30 underline-offset-[3px] outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          onClick={() => {
            setOpen((o) => !o);
          }}
        >
          Details
        </button>
      </div>
      {open && (
        <div id={id} className="mt-1.5 grid gap-1 text-[12.5px]" data-testid="caller-details">
          <div className="rounded-[4px] border bg-background/70 px-[7px] py-[3px] font-mono text-[11.5px] [overflow-wrap:anywhere]">{callExpression(node)}</div>
          {hits
            .filter((h) => h.kind === "conditional")
            .map((h) => (
              <div key={h.kind} className="text-muted-foreground">
                {h.text}
              </div>
            ))}
          {shown.length > 0 && (
            <ul className="grid gap-0.5 text-muted-foreground">
              {shown.map((r, i) => (
                <li key={`${r.code}-${String(i)}`} data-reason={r.code}>
                  {reasonText(node, r)}
                  {r.detail !== null && r.detail !== "" && (
                    <>
                      {" "}
                      <span className="font-mono text-[11.5px] text-foreground/80 [overflow-wrap:anywhere]">{r.detail}</span>
                    </>
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </>
  );
}
