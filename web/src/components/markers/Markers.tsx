// The shared marker pieces of every list (T117, variant A'): the fixed
// marker column of a row, the legend of a group header and the thin
// column header pinned above the marker column. They read the one marker
// table (lib/markers.ts), so every list draws the same icon, words and
// tooltip for a kind.
//
// Rules (developer decisions of 2026-12-13):
// - a marker is drawn on every row it applies to, always: a muted icon at
//   rest, its colour when the row is hovered, focused or selected (the
//   row carries the group name `mrow`, or passes active); colour only,
//   never display or opacity, so nothing moves;
// - one slot per kind, in the table's order; a row without a kind the
//   list uses keeps an empty slot (tooltip "not stated for this row");
// - every icon has its full text as accessible name and in the app
//   tooltip; the legend's and the column header's icons are focusable, so
//   each kind's tooltip is also reached from the keyboard;
// - the legend draws its icons in full colour (they are the key).

import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { useLabelStyle } from "@/hooks/useLabels";
import { hitText, legendText, legendTitle, MARKERS, NOT_STATED, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";

/** SLOT is one marker slot: 18 px wide, the 14 px icon centred. */
const SLOT = "inline-flex size-[18px] flex-none items-center justify-center";

/** REST is a row icon at rest; HOT is the colour a row's hover, focus or
 * selection gives it (per tone); FULL is the legend's colour. */
const REST = "text-muted-foreground";
const HOT = {
  neutral:
    "group-hover/mrow:text-foreground group-focus-visible/mrow:text-foreground group-aria-selected/mrow:text-foreground group-aria-[current=true]/mrow:text-foreground",
  inferred:
    "group-hover/mrow:text-dynamic group-focus-visible/mrow:text-dynamic group-aria-selected/mrow:text-dynamic group-aria-[current=true]/mrow:text-dynamic",
  absent: "text-login-none",
} as const;
const ACTIVE = { neutral: "text-foreground", inferred: "text-dynamic", absent: "text-login-none" } as const;
const FULL = ACTIVE;

/** Tip is the app tooltip around one trigger. */
export function Tip({ content, children, above = false }: { content: ReactNode; children: ReactNode; above?: boolean }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent side={above ? "top" : "bottom"} align={above ? "start" : "center"} sideOffset={6} collisionPadding={8} className={cn("max-w-[340px] text-left leading-[1.45] whitespace-pre-line", above && "max-w-[440px] text-wrap")}>
        {content}
      </TooltipContent>
    </Tooltip>
  );
}

/** MarkerIcon is one row marker: the kind's icon with the hit's full text
 * as accessible name and tooltip. focusable: the tooltip also opens from
 * the keyboard, for a row that isn't itself a control (a list option or a
 * button may not hold another focus stop). above: the tooltip stands over
 * the icon and starts at it, for a marker at the left edge of a text. */
export function MarkerIcon({ hit, active = false, focusable = false, above = false }: { hit: MarkerHit; active?: boolean; focusable?: boolean | undefined; above?: boolean }) {
  const d = MARKERS[hit.kind];
  const text = hitText(hit);
  const note = hit.note !== undefined && hit.note !== "" ? hit.note : null;
  return (
    <Tip
      above={above}
      content={
        note === null ? (
          text
        ) : (
          <>
            {text}
            <span className="block opacity-70">{note}</span>
          </>
        )
      }
    >
      <span
        role="img"
        aria-label={note === null ? text : `${text}\n${note}`}
        tabIndex={focusable ? 0 : undefined}
        className={cn(SLOT, active ? ACTIVE[d.tone] : cn(REST, HOT[d.tone]), focusable && "rounded-[4px] outline-none focus-visible:ring-2 focus-visible:ring-ring")}
        data-marker={hit.kind}
      >
        <d.Icon aria-hidden="true" className="size-3.5" strokeWidth={2} />
      </span>
    </Tip>
  );
}

/** MarkerSlots is a row's marker column: one slot per column, the row's
 * icon or an empty slot. active: the row is selected (lists whose rows
 * carry no aria-current or aria-selected of their own). */
export function MarkerSlots({ columns, hits, active = false, className }: { columns: readonly MarkerKind[]; hits: readonly MarkerHit[]; active?: boolean; className?: string }) {
  if (columns.length === 0) return null;
  return (
    <TooltipProvider delayDuration={200}>
      <span className={cn("inline-flex flex-none items-center gap-0.5", className)} data-testid="marker-slots">
        {columns.map((k) => {
          const h = hits.find((x) => x.kind === k);
          return h !== undefined ? (
            <MarkerIcon key={k} hit={h} active={active} />
          ) : (
            <Tip key={k} content={NOT_STATED}>
              <span aria-hidden="true" className={SLOT} data-marker-gap={k} />
            </Tip>
          );
        })}
      </span>
    </TooltipProvider>
  );
}

/** LegendItem is one entry of a legend: the kind, its count in words
 * (countWords) and an optional trailing part (a link). */
export interface LegendItem {
  kind: MarkerKind;
  count: string;
  /** Replaces the entry's words ("all 3 inferred · 0.7"). */
  text?: string | undefined;
  /** Replaces the tooltip. */
  title?: string | undefined;
  extra?: ReactNode;
  testId?: string | undefined;
}

/** MarkerLegend is a group's legend: each icon of its rows once, in full
 * colour, with the plain words and the count. It sits in the group
 * header and scrolls with it (never pinned); it may wrap. */
export function MarkerLegend({ items, className }: { items: readonly LegendItem[]; className?: string }) {
  const technical = useLabelStyle() === "technical";
  if (items.length === 0) return null;
  return (
    <TooltipProvider delayDuration={200}>
      <span className={cn("flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-[12px] font-normal whitespace-normal text-muted-foreground", className)} data-testid="marker-legend">
        {items.map((it) => {
          const d = MARKERS[it.kind];
          return (
            <span key={it.kind} className="inline-flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5" data-legend={it.kind}>
              <Tip content={it.title ?? legendTitle(it.kind)}>
                {/* With a trailing part (a chip, a long text) the words stay
                    on one line and the trailing part wraps below them. */}
                <span tabIndex={0} className={cn("inline-flex min-w-0 items-center gap-1 rounded-[4px] outline-none focus-visible:ring-2 focus-visible:ring-ring", it.extra !== undefined && "flex-none whitespace-nowrap")} data-testid={it.testId}>
                  <d.Icon aria-hidden="true" className={cn("size-3.5 flex-none", FULL[d.tone])} />
                  <span>{it.text ?? legendText(it.kind, it.count, technical)}</span>
                </span>
              </Tip>
              {it.extra}
            </span>
          );
        })}
      </span>
    </TooltipProvider>
  );
}

/** MarkerColumnHeader is the thin row pinned above the marker column: one
 * small icon per column, aligned with the rows' slots, its plain words on
 * hover and keyboard focus; always one line. children go on its left (a
 * group's title, on the Inferred tab). */
export function MarkerColumnHeader({ columns, className, children, trailing, testId = "marker-column-header" }: { columns: readonly MarkerKind[]; className?: string; children?: ReactNode; /** A further column's icon, right of the others. */ trailing?: ReactNode; testId?: string }) {
  return (
    <TooltipProvider delayDuration={200}>
      <div className={cn("flex min-w-0 items-center gap-2 whitespace-nowrap", className)} data-testid={testId}>
        <span className="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">{children}</span>
        <span className="inline-flex flex-none items-center gap-0.5" role="group" aria-label="Marker columns">
          {columns.map((k) => {
            const d = MARKERS[k];
            return (
              <Tip key={k} content={`${d.plain} (${d.term})`}>
                <span tabIndex={0} role="img" aria-label={d.plain} className={cn(SLOT, "rounded-[4px] text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring")} data-column={k}>
                  <d.Icon aria-hidden="true" className="size-3" />
                </span>
              </Tip>
            );
          })}
          {trailing}
        </span>
      </div>
    </TooltipProvider>
  );
}

/** ColumnIcon is the header icon of a column that is no single marker: its
 * words are the tooltip and the accessible name. */
export function ColumnIcon({ Icon, text, column }: { Icon: LucideIcon; text: string; column: string }) {
  return (
    <Tip content={text}>
      <span tabIndex={0} role="img" aria-label={text} className={cn(SLOT, "rounded-[4px] text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring")} data-column={column}>
        <Icon aria-hidden="true" className="size-3" />
      </span>
    </Tip>
  );
}
