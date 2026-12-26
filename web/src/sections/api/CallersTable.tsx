// The callers of one endpoint (D3, D8). Precision rules:
// - callers come only from the response's `callers` (stored call edges);
// - those whose status is exactly "linked" come first; a caller with a
//   stored edge but another status (one alternative links, T016d F5) is in
//   a separate group with its reasons;
// - near misses (ambiguous or test-only calls that list this endpoint among
//   their candidates) are listed apart and not counted as callers;
// - dynamic and unmatched calls record no candidates and never appear
//   here unless the index stored an edge for them.

import { ArrowDown, CodeXml, Keyboard } from "lucide-react";
import { Fragment, useRef, type KeyboardEvent, type MouseEvent, type ReactNode, type Ref } from "react";

import { CATEGORY_LABEL, categoryOf, endpointNoun, rawLabel } from "@/api/categories";
import type { Caller, CallerAssumption, IdeStatus, NearMiss, PresentedNode, ScopeLabel, Transport } from "@/api/endpoints";
import { AssumptionLine } from "@/components/Assumptions";
import { MarkerLegend } from "@/components/markers/Markers";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { FLAG_WIDTH_PX, WrongFactFlag } from "@/components/WrongFactFlag";
import { DECLARED_ADDRESS } from "@/components/DeclaredLink";
import { assumption, parsePlace, type Assumption } from "@/lib/assumptions";
import { countWords, markerColumns, markerCounts } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { CALLER_LEGEND, callerHits, CallerRow } from "@/sections/api/CallerRow";
import { PARTLY_TITLE, partlyLinked } from "@/sections/api/partly";
import { FamilyChip } from "@/sections/api/precision";
import { useReport, type WrongFact } from "@/shell/report";
import {
  BADGE,
  CategoryBadge,
  IdeButton,
  TONE_CLASS,
  callerName,
  EdgeConfidence,
  statusOf,
} from "@/sections/api/parts";

/** splitCallers separates linked callers from callers whose status is not
 * exactly "linked" (grouped by raw status, in order of first appearance). */
export function splitCallers(callers: Caller[]): { linked: Caller[]; others: { status: string; callers: Caller[] }[] } {
  const linked: Caller[] = [];
  const others = new Map<string, Caller[]>();
  for (const c of callers) {
    const s = statusOf(c.node);
    if (s === "linked") linked.push(c);
    else others.set(s, [...(others.get(s) ?? []), c]);
  }
  return { linked, others: [...others.entries()].map(([status, list]) => ({ status, callers: list })) };
}

/** shownNearMisses drops anything that is not an ambiguous or test-only
 * candidate: a dynamic or unmatched call is never a near miss. */
export function shownNearMisses(transport: Transport, nearMisses: NearMiss[]): NearMiss[] {
  return nearMisses.filter((n) => {
    const c = categoryOf(transport, statusOf(n.node));
    return c === "ambiguous" || c === "test_only";
  });
}

const ASSUMED = /_assumed$/;

/** callerAssumptions are the assumptions the callers' links rest on: the
 * list of the answer, or, where it sends none, the callers' own assumption
 * reasons (codes ending in "_assumed"), each text once. ids are the ones
 * of each caller, in the callers' order. */
export function callerAssumptions(callers: readonly Caller[], stated: readonly CallerAssumption[] = []): { all: Assumption[]; ids: Map<string, string[]> } {
  const all = new Map(stated.map((a) => [a.id, assumption({ ...a, places: a.places.map(parsePlace) })]));
  const ids = new Map<string, string[]>();
  for (const c of callers) {
    const named = (c.assumes ?? []).filter((id) => all.has(id));
    const own =
      named.length > 0
        ? named
        : c.reasons
            .filter((r) => ASSUMED.test(r.code))
            .map((r) => {
              const text = r.text.replace(/^Assumption: /, "");
              const id = `${r.detail ?? r.code}|${text}`;
              if (!all.has(id)) all.set(id, assumption({ id, rule: r.detail ?? r.code.replace(ASSUMED, ""), text }));
              return id;
            });
    ids.set(c.node.identity, own);
  }
  return { all: [...all.values()], ids };
}

function SepRow({ children, rowRef, tone }: { children: ReactNode; rowRef?: Ref<HTMLTableRowElement> | undefined; tone: "dynamic" | "muted" }) {
  return (
    <tr ref={rowRef} className="scroll-mt-2">
      <td colSpan={2} className={cn("border-b-0 pt-3.5 pb-1.5 text-left text-[12.5px] font-semibold", tone === "dynamic" ? "text-dynamic" : "text-muted-foreground")}>
        {children}
      </td>
    </tr>
  );
}

/** scrollToRow scrolls the detail pane (the nearest element marked
 * data-scroll-container) so row is at its top. Element.scrollIntoView
 * would also scroll the page and the shell around the pane. */
export function scrollToRow(row: HTMLElement): void {
  const box = row.closest<HTMLElement>("[data-scroll-container]");
  if (box === null) {
    row.scrollIntoView({ block: "start" });
    return;
  }
  const top = row.getBoundingClientRect().top - box.getBoundingClientRect().top + box.scrollTop - 8;
  box.scrollTo({ top, behavior: "smooth" });
}

const TD = "border-b px-2 py-[7px] align-top first:pl-0 last:pr-0 last:text-right";

/** PEEK_PANEL_ID is the element id of the API section's code peek, so
 * rows and peek buttons can name it with aria-controls. */
export const PEEK_PANEL_ID = "api-code-peek";

/** PeekButton toggles the code peek of one row (T016e2 Q2). label is its
 * accessible name; it names the node, since a screen reader lists every
 * row's button. data-peek-opener lets focus return here on close. */
export function PeekButton({ pressed, onClick, label, opener }: { pressed: boolean; onClick: () => void; label: string; opener: string }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      aria-label={label}
      aria-controls={pressed ? PEEK_PANEL_ID : undefined}
      title={pressed ? "Close the code peek (Enter)" : "Peek source (Enter)"}
      data-testid="peek-button"
      data-peek-opener={opener}
      className={cn(
        "inline-flex size-6 flex-none items-center justify-center rounded-md [&_svg]:size-3.5",
        pressed ? "bg-brand text-brand-foreground hover:bg-brand/90" : "text-foreground hover:bg-accent",
      )}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
    >
      <CodeXml aria-hidden="true" />
    </button>
  );
}

/** peekLabel is the accessible name of a row's peek button: the caller and
 * where it is, so the buttons of different rows can be told apart. */
export function peekLabel(name: string, node: PresentedNode): string {
  const line = node.span?.start_line ?? null;
  const where = node.file === "" ? "" : ` (${node.file}${line !== null ? `:${String(line)}` : ""})`;
  return `Peek source of ${name}${where}`;
}

/** rowKeys handles the keyboard shortcuts of a peekable row while the
 * focus is on the row or on a control inside it: Up/Down move to the
 * previous or next peekable row in the same table (the peek follows while
 * it is open), Esc closes the peek, and Enter on the row itself toggles
 * it. Enter and Space on a link or button inside the row are left to that
 * control. */
function rowKeys(event: KeyboardEvent<HTMLTableRowElement>, id: string, peek: string | null, onPeek: (id: string | null) => void): void {
  const row = event.currentTarget;
  const onRow = event.target === row;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    const rows = [...(row.closest("tbody")?.querySelectorAll<HTMLTableRowElement>("tr[data-peek-row]") ?? [])];
    const next = rows[rows.indexOf(row) + (event.key === "ArrowDown" ? 1 : -1)];
    event.preventDefault();
    if (next === undefined) return;
    next.focus();
    const nextId = next.getAttribute("data-peek-row");
    if (peek !== null && nextId !== null) onPeek(nextId);
  } else if (event.key === "Enter" && onRow) {
    event.preventDefault();
    onPeek(peek === id ? null : id);
  } else if (event.key === "Escape" && peek !== null) {
    event.preventDefault();
    onPeek(null);
  }
}

/** rowClick opens the row's peek, unless the click was on a link or
 * button inside it or the user was selecting text. */
function rowClick(event: MouseEvent<HTMLTableRowElement>, id: string, onPeek: (id: string | null) => void): void {
  const target = event.target as HTMLElement;
  if (target.closest("a, button") !== null) return;
  const selection = window.getSelection();
  if (selection !== null && !selection.isCollapsed && event.currentTarget.contains(selection.anchorNode)) return;
  onPeek(id);
}

/** peekRowProps makes a table row open the code peek: pointer cursor,
 * hover and selected styles, a roving tab stop, mouse and keyboard. */
function peekRowProps(id: string, peek: string | null, onPeek: ((id: string | null) => void) | undefined, tabStop: boolean) {
  if (onPeek === undefined) return {};
  const on = peek === id;
  return {
    "data-peek-row": id,
    "data-peeking": on ? "true" : undefined,
    "aria-expanded": on,
    "aria-controls": on ? PEEK_PANEL_ID : undefined,
    tabIndex: tabStop ? 0 : -1,
    onClick: (e: MouseEvent<HTMLTableRowElement>) => {
      rowClick(e, id, onPeek);
    },
    onKeyDown: (e: KeyboardEvent<HTMLTableRowElement>) => {
      rowKeys(e, id, peek, onPeek);
    },
    className: cn(
      "cursor-pointer outline-none focus-visible:[&>td]:shadow-[inset_0_2px_0_hsl(var(--ring)),inset_0_-2px_0_hsl(var(--ring))]",
      on
        ? "[&>td]:bg-brand-soft [&>td:first-child]:pl-2.5 [&>td:first-child]:shadow-[inset_3px_0_0_hsl(var(--brand))] [&>td:last-child]:pr-1.5"
        : "hover:[&>td]:bg-accent/70",
    ),
  };
}

export interface CallersTableProps {
  transport: Transport;
  callers: Caller[];
  /** The answer's caller_assumptions; the callers name them by id. */
  assumptions?: readonly CallerAssumption[] | undefined;
  nearMisses: NearMiss[];
  nearMissesIncomplete: number;
  ide: IdeStatus;
  /** The identity whose code peek is open, or null. */
  peek?: string | null | undefined;
  /** Opens (an identity) or closes (null) the code peek; without it rows
   * are not peekable. */
  onPeek?: ((id: string | null) => void) | undefined;
  /** T020: the calls' scope label (client calls or IPC calls), or null. */
  precision?: ScopeLabel | null;
  /** T022 review (serve --project): callers whose in-repository link
   * contradicts a scope declaration; their rows are marked. */
  conflicts?: Set<string>;
  /** The fact a caller row's wrong-fact flag reports (T040); no flag
   * without it, or while the public-repository switch is off. */
  factOf?: ((c: Caller) => WrongFact) | undefined;
}

/** CallersTable renders the Callers heading and table. */
export function CallersTable({ transport, callers, assumptions, nearMisses, nearMissesIncomplete, ide, peek = null, onPeek, precision = null, conflicts, factOf }: CallersTableProps) {
  // The flag's column width is reserved only while the switch is on, so
  // the table is unchanged without it.
  const flags = useReport().url !== null && factOf !== undefined;
  const { linked, others } = splitCallers(callers);
  const near = shownNearMisses(transport, nearMisses);
  const { all: assumed, ids: assumes } = callerAssumptions(callers, assumptions);
  // The line above the table and the row's marker say the assumptions.
  const ownReasons = (c: Caller) => c.reasons.filter((r) => !ASSUMED.test(r.code));
  const restsOf = (c: Caller) => assumed.filter((a) => assumes.get(c.node.identity)?.includes(a.id) === true);
  const firstGap = useRef<HTMLTableRowElement>(null);
  const notFully = others.reduce((n, g) => n + g.callers.length, 0);
  const noun = endpointNoun(transport, 1);
  // One tab stop for all rows (roving): the peeking row, else the first.
  const ids = [...linked, ...others.flatMap((g) => g.callers), ...near].map((c) => c.node.identity);
  const tabStop = peek !== null && ids.includes(peek) ? peek : (ids[0] ?? null);

  const peekCell = (id: string, node: PresentedNode, name: string, fact?: () => WrongFact) => (
    <div className="flex items-center justify-end gap-0.5">
      {onPeek !== undefined && (
        <PeekButton
          label={peekLabel(name, node)}
          opener={id}
          pressed={peek === id}
          onClick={() => {
            onPeek(peek === id ? null : id);
          }}
        />
      )}
      <IdeButton ide={node.ide} status={ide} place={node.identity} />
      {flags && (fact !== undefined ? <WrongFactFlag fact={fact} /> : <span className="w-6 flex-none" />)}
    </div>
  );

  const declaredOf = (c: Caller) => c.reasons.find((r) => r.detail === DECLARED_ADDRESS) ?? null;

  const hitsOf = new Map([
    ...callers.map((c) => [c.node.identity, callerHits(c.node, restsOf(c), declaredOf(c)?.text ?? null)] as const),
    ...near.map((n) => [n.node.identity, callerHits(n.node, [], null)] as const),
  ]);
  const lists = [...hitsOf.values()];
  const columns = markerColumns(lists);
  const counts = markerCounts(lists);
  const total = callers.length + near.length;

  const callerRow = (c: Caller, status: ReactNode) => {
    const id = c.node.identity;
    const row = peekRowProps(id, peek, onPeek, tabStop === id);
    return (
      <tr key={id} data-caller={id} data-category={categoryOf(transport, statusOf(c.node))} {...row} className={cn("group/mrow", flags && "group/fact", row.className)}>
        <td className={TD}>
          <CallerRow
            node={c.node}
            owner={c.owner}
            reasons={ownReasons(c)}
            peeking={peek === id}
            columns={columns}
            hits={hitsOf.get(id) ?? []}
            status={
              conflicts?.has(id) === true ? (
                <>
                  {status}
                  <span
                    className={cn(BADGE, TONE_CLASS.dynamic)}
                    title="This call is linked to a different part of its repository than your project file says. A link that Graphvein finds inside the repository stays."
                    data-testid="declaration-conflict"
                  >
                    differs from your project file
                  </span>
                </>
              ) : (
                status
              )
            }
            confidence={c.edges.map((e, i) => (
              <EdgeConfidence key={i} edge={e} size="sm" />
            ))}
          />
        </td>
        <td className={TD}>{peekCell(id, c.node, callerName(c.owner, c.node), factOf !== undefined ? () => factOf(c) : undefined)}</td>
      </tr>
    );
  };
  const partlyChip = (c: Caller) => {
    const p = partlyLinked(c.node);
    return p === null ? (
      <CategoryBadge transport={transport} raw={statusOf(c.node)} />
    ) : (
      <span className={cn(BADGE, TONE_CLASS.dynamic)} title={PARTLY_TITLE}>
        {p.linked} of {p.total} addresses linked
      </span>
    );
  };

  const parts: string[] = [`${String(linked.length)} linked`];
  if (notFully > 0) parts.push(`${String(notFully)} partly linked`);
  if (near.length > 0) parts.push(`${String(near.length)} ${near.length === 1 ? "near miss" : "near misses"}`);

  return (
    <div>
      <h4 className="m-0 mb-2 flex flex-wrap items-center gap-2 text-sm font-semibold">
        {callers.length === 0 ? "Near misses" : "Callers"}{" "}
        <span className="text-[13px] font-normal text-muted-foreground">
          {callers.length === 0 ? "not linked; this endpoint is among their recorded candidates" : parts.join(" · ")}
        </span>
        <FamilyChip transport={transport} which="calls" label={precision} testId="callers-precision" />
        {onPeek !== undefined && callers.length + near.length > 0 && (
          <TooltipProvider delayDuration={200}>
            <Tooltip>
              <TooltipTrigger asChild>
                <span tabIndex={0} role="img" aria-label="Keyboard: up and down select a caller, Enter opens the code, Escape closes it" className="ml-auto grid size-6 place-items-center rounded-md text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring" data-testid="callers-keys">
                  <Keyboard aria-hidden="true" className="size-4" />
                </span>
              </TooltipTrigger>
              <TooltipContent side="bottom" sideOffset={6}>
                ↑ ↓ select · Enter peek · Esc close
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        )}
        {callers.length > 0 && (notFully > 0 || near.length > 0) && (
          <button
            type="button"
            className="inline-flex items-center gap-1 text-[12.5px] font-medium text-brand-text underline decoration-brand-text/35 underline-offset-[3px]"
            onClick={() => {
              const row = firstGap.current;
              if (row !== null) scrollToRow(row);
            }}
          >
            <ArrowDown aria-hidden="true" className="size-3.5" />
            {notFully > 0 ? "Jump to partly linked" : "Jump to near misses"}
          </button>
        )}
      </h4>
      <AssumptionLine place="callers" items={callers.map((c) => assumes.get(c.node.identity) ?? [])} all={assumed} noun={{ one: "caller", many: "callers" }} className="mb-1.5" />
      {total > 0 && (
        <div data-testid="callers-table">
          <MarkerLegend
            items={columns
              .filter((kind) => kind !== "assumption")
              .map((kind) => {
                const count = countWords(counts.get(kind) ?? 0, total, counts.get(kind) === total);
                const words = CALLER_LEGEND[kind];
                return { kind, count, ...(words === undefined ? {} : { text: `${words} · ${count}`, title: words }) };
              })}
            className="mb-1"
          />
          <table className="w-full table-fixed border-collapse text-[13px]">
            <colgroup>
              <col />
              <col style={{ width: `${String((onPeek !== undefined ? 64 : 38) + (flags ? FLAG_WIDTH_PX : 0))}px` }} />
            </colgroup>
            <thead className="sr-only">
              <tr>
                <th>Caller</th>
                <th>Open</th>
              </tr>
            </thead>
            <tbody>
              {linked.map((c) => callerRow(c, null))}
              {others.map((g, i) => (
                <Fragment key={g.status}>
                  <SepRow tone="dynamic" rowRef={i === 0 ? firstGap : undefined}>
                    {g.callers.every((c) => partlyLinked(c.node) !== null) ? (
                      <>
                        Some addresses not linked <span className="font-normal text-muted-foreground">· these calls build their address in several ways, and at least one leads to this {noun}</span>
                      </>
                    ) : (
                      <>
                    Linked alternative of {g.status === "" || categoryOf(transport, g.status) === "other" ? `a call with status ${rawLabel(g.status)}` : `${/^[aeiou]/i.test(CATEGORY_LABEL[categoryOf(transport, g.status)]) ? "an" : "a"} ${CATEGORY_LABEL[categoryOf(transport, g.status)].toLowerCase()} call`}{" "}
                    <span className="font-normal text-muted-foreground">
                      · one alternative has a stored link to this {noun}; the call is not counted as linked
                    </span>
                      </>
                    )}
                  </SepRow>
                  {g.callers.map((c) => callerRow(c, partlyChip(c)))}
                </Fragment>
              ))}
              {near.length > 0 && (
                <SepRow tone="muted" rowRef={notFully === 0 ? firstGap : undefined}>
                  Near misses · not linked, not counted above{" "}
                  <span className="font-normal">· this {noun} is among their recorded candidates</span>
                </SepRow>
              )}
              {near.map((n) => {
                const id = n.node.identity;
                const row = peekRowProps(id, peek, onPeek, tabStop === id);
                return (
                <tr key={id} data-near-miss={id} {...row} className={cn("group/mrow", row.className)}>
                  <td className={TD}>
                    <CallerRow
                      node={n.node}
                      owner={n.owner}
                      reasons={n.reasons}
                      peeking={peek === id}
                      columns={columns}
                      hits={hitsOf.get(id) ?? []}
                      status={<CategoryBadge transport={transport} raw={statusOf(n.node)} />}
                      confidence={
                        <span className="text-xs text-muted-foreground">
                          {n.relation === "ambiguous_candidate"
                            ? `1 of ${n.candidate_count_exact ? "" : "at least "}${String(n.candidate_count)} tied candidates`
                            : n.relation === "test_only_candidate"
                              ? "test-only candidate"
                              : n.relation}
                        </span>
                      }
                    />
                  </td>
                  <td className={TD}>{peekCell(id, n.node, callerName(n.owner, n.node))}</td>
                </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {nearMissesIncomplete > 0 && (
        <p className="mt-2.5 text-[12.5px] text-muted-foreground" data-testid="near-misses-incomplete">
          {nearMissesIncomplete} ambiguous or test-only {nearMissesIncomplete === 1 ? "call lists" : "calls list"} only
          their first 10 candidates; this endpoint may be among the unlisted ones.
        </p>
      )}
    </div>
  );
}
