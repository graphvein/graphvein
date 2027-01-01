// A route's request and responses as sections that open and close
// (developer decision 2026-12-23, layout D1): the request on the left, the
// responses on the right. What the handler uses is open, what middleware
// adds is closed; sections without an item join into one line per state.
// The Explorer's operation and the API section's route detail both render
// this, so a section reads the same in both. Nothing here reads a document
// or a route: callers pass the views (model.ts) and a field reader.

import { ChevronsDownUp, ChevronsUpDown, CircleSlash } from "lucide-react";
import { useContext, useMemo, type ReactNode } from "react";

import type { ShapeAssumption, ShapeGap, ShapeProvenance } from "@/api/routeShape";
import { AssumptionLine, AssumptionMark } from "@/components/Assumptions";
import { FoldScope, useFoldAll } from "@/components/fold";
import { MarkerIcon } from "@/components/markers/Markers";
import { TooltipProvider } from "@/components/ui/tooltip";
import type { Assumption } from "@/lib/assumptions";
import { cn } from "@/lib/utils";
import { codeName, namesText } from "@/lib/words";
import { ProvenanceChip } from "@/sections/explorer/chips";
import { Count, FoldRow, Title } from "@/sections/explorer/FoldRow";
import { Items, MiddlewareGroup, MiddlewareItems, ResponseRow, type FieldsOf } from "@/sections/explorer/items";
import { SECTION_TITLE, type ItemView, type SectionKey, type SectionView } from "@/sections/explorer/model";
import { Incomplete } from "@/sections/explorer/reasons";
import { ItemContext, NOUN, rowsOf, shapeAssumptions, size, split, unread } from "@/sections/explorer/shapeRows";
import { formatCount } from "@/lib/count";

const LINE = "m-0 text-[12.5px] leading-[22px] text-muted-foreground";

/** Marks are a section header's markers: what is not sure about the items
 * inside stays visible while they are closed. */
function Marks({ incomplete, resting, slot }: { incomplete: boolean; resting: readonly Assumption[]; slot: boolean }) {
  return (
    <>
      {incomplete && (
        <TooltipProvider delayDuration={200}>
          <MarkerIcon hit={{ kind: "unknown", text: "This list may be incomplete" }} />
        </TooltipProvider>
      )}
      {resting.length > 0 ? <AssumptionMark list={resting} /> : slot && <span aria-hidden="true" className="size-[18px]" />}
    </>
  );
}

function ShapeSection({ view, fieldsOf, bodyPresence, all }: { view: SectionView; fieldsOf: FieldsOf; bodyPresence: ItemView["presence"]; all: readonly Assumption[] }) {
  const { key, status } = view;
  const { own, middleware } = useMemo(() => split(view.items), [view.items]);
  const responses = key === "responses";
  const rows = responses ? rowsOf(own) : [];
  const middlewareRows = middleware.flatMap((m) => rowsOf(m.items));
  // The rows a reader counts, each with the assumptions it rests on.
  const counted = responses ? [...rows, ...middlewareRows].map((r) => r.items) : view.items.map((i) => [i]);
  const rests = counted.map((items) => [...new Set(items.flatMap((i) => i.provenance.assumes ?? []))]);
  const resting = all.filter((a) => rests.some((ids) => ids.includes(a.id)));
  const fromMiddleware = all.filter((a) => middleware.some((m) => m.items.some((i) => i.provenance.assumes?.includes(a.id) === true)));
  // Only a section with an assumption keeps the marker's column.
  const slot = resting.length > 0;
  const { of } = useContext(ItemContext);
  const context = useMemo(() => ({ of, slot }), [of, slot]);
  const onlyMiddleware = own.length === 0 && middleware.length > 0;
  const incomplete = status.kind === "partial" || status.kind === "not_read";
  // Bodies nothing on their row says anything of.
  const silent = responses ? view.items.filter((i) => unread(i.type) && i.contentType === null).map((i) => i.name) : [];
  const names = [...new Set(silent)];
  const firstOk = rows.find((r) => r.name.startsWith("2"))?.name;
  const from = [...new Set(middleware.map((m) => codeName(m.name)))];
  return (
    <ItemContext.Provider value={context}>
    <section aria-label={SECTION_TITLE[key]} data-testid={`section-${key}`} data-state={status.kind} className="border-t py-1">
      <FoldRow
        id={`section:${key}`}
        open={!onlyMiddleware || responses}
        remember
        level="section"
        title={<Title>{SECTION_TITLE[key]}</Title>}
        info={
          <>
            <Count n={responses ? counted.length : size(view.items, key, fieldsOf)} />
            {(bodyPresence === "required" || bodyPresence === "optional") && <span className="flex-none">{bodyPresence}</span>}
            {onlyMiddleware && !responses && <span className="min-w-0 truncate">from {from.length > 2 ? `${String(from.length)} middleware functions` : namesText(from)}</span>}
          </>
        }
        marks={<Marks incomplete={incomplete} resting={resting} slot={slot} />}
      >
        <AssumptionLine place={responses ? "responses" : "request"} items={rests} all={all} noun={NOUN[key]} className="mb-1" />
        {responses
          ? rows.length > 0 && (
              <ul className="m-0 -ml-5 list-none p-0" aria-label="Responses of the handler">
                {rows.map((r) => (
                  <ResponseRow key={r.name} row={r} id={`responses:handler:${r.name}`} open={r.name === firstOk} fieldsOf={fieldsOf} level="own" />
                ))}
              </ul>
            )
          : own.length > 0 && <Items items={own} section={key} fieldsOf={fieldsOf} />}
        {middleware.length > 0 &&
          (onlyMiddleware && !responses ? (
            <MiddlewareItems sources={middleware} section={key} fieldsOf={fieldsOf} />
          ) : (
            <div className="-ml-5">
              <MiddlewareGroup sources={middleware} section={key} fieldsOf={fieldsOf} marks={fromMiddleware} />
            </div>
          ))}
        {bodyPresence === "unknown" && <p className={LINE}>Whether the body is required: not known.</p>}
        {names.length > 0 && (
          <p className={LINE} data-testid="bodies-unread">
            Graphvein didn&apos;t read the {silent.length === 1 ? "body" : "bodies"} of {silent.length === view.items.length ? (silent.length === 1 ? "this response" : "these responses") : namesText(names)}.
          </p>
        )}
        {status.kind === "partial" && <Incomplete id={`reasons:${key}`} gaps={status.gaps} reason={status.reason} />}
        {status.kind === "not_read" && <Incomplete id={`reasons:${key}`} gaps={status.gaps ?? []} reason={status.note} lead="Graphvein didn't read this section to its end, so there may be more." />}
        {(status.kind === "complete" || status.kind === "provably_none") && status.note !== undefined && (
          <p className={LINE} data-testid="section-note">
            {status.note}
          </p>
        )}
      </FoldRow>
    </section>
    </ItemContext.Provider>
  );
}

// Sections without an item, one line per state.

interface EmptyLine {
  id: string;
  keys: SectionKey[];
  text: string;
  /** What is not sure, behind a marker. */
  unsure: string | null;
  title: string | null;
  evidence: ShapeProvenance | null;
  gaps: ShapeGap[];
  reason: string | null;
  unread: boolean;
}

/** joinGaps are the causes of two sections of one line. The cause that
 * names nothing but the section itself is said for all of them; other
 * sentences that differ are kept. */
function joinGaps(a: readonly ShapeGap[], b: readonly ShapeGap[]): ShapeGap[] {
  const all = [...a, ...b.filter((g) => !a.some((x) => x.cause === g.cause && x.text === g.text))];
  const unread = all.find((g) => g.cause === "unread_code");
  if (unread === undefined) return all;
  return [...all.filter((g) => g.cause !== "unread_code"), { ...unread, text: "Code Graphvein didn't read may use some of these" }];
}

/** emptyLines joins the sections without an item that say the same. */
export function emptyLines(views: readonly SectionView[]): EmptyLine[] {
  const out: EmptyLine[] = [];
  for (const { key, status: s } of views) {
    const line: Omit<EmptyLine, "keys"> = { id: s.kind, text: "", unsure: null, title: null, evidence: null, gaps: [], reason: null, unread: false };
    switch (s.kind) {
      case "none_found": {
        // The server's sentence; what it leaves open is a second one.
        const i = s.reason.indexOf(". ");
        const first = i < 0 ? s.reason : s.reason.slice(0, i + 1);
        line.text = first === "" ? "none used in the handler." : first.charAt(0).toLowerCase() + first.slice(1);
        line.unsure = i < 0 ? null : s.reason.slice(i + 2);
        break;
      }
      case "provably_none":
        line.text = "none.";
        line.title = "The code shows that there are none.";
        line.evidence = s.evidence;
        line.reason = s.note ?? null;
        break;
      case "none_besides_scheme":
        line.text = `none besides what the security scheme ${namesText(s.schemes)} reads.`;
        line.evidence = s.evidence;
        break;
      case "partial":
        line.text = "none found, but there may be some.";
        line.gaps = s.gaps;
        line.reason = s.reason;
        break;
      case "not_read":
        line.text = "not read by Graphvein.";
        line.title = "This doesn't mean that there are none.";
        line.unread = true;
        line.gaps = s.gaps ?? [];
        line.reason = s.note ?? null;
        break;
      case "no_template_params":
        line.text = "the path has no parameters.";
        break;
      default:
        line.text = "none.";
        line.reason = "note" in s ? (s.note ?? null) : null;
    }
    line.id = JSON.stringify([s.kind, line.text, line.unsure, line.reason, line.evidence?.file, line.evidence?.line, line.gaps.map((g) => g.cause)]);
    const same = out.find((l) => l.id === line.id);
    if (same !== undefined) {
      same.keys.push(key);
      same.gaps = joinGaps(same.gaps, line.gaps);
    } else out.push({ ...line, keys: [key] });
  }
  return out;
}

function EmptyLines({ views }: { views: readonly SectionView[] }) {
  const lines = emptyLines(views);
  if (lines.length === 0) return null;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-0.5 border-t py-2.5 pl-5 text-[12.5px] text-muted-foreground" data-testid="empty-sections">
      {lines.map((l) => {
        const lead = (
          <>
            <span className="text-foreground/80">{l.keys.map((k, i) => (i === 0 ? SECTION_TITLE[k] : SECTION_TITLE[k].toLowerCase())).join(", ")}</span>: {l.text}
          </>
        );
        return (
          <div key={l.id} className="relative -ml-5 pl-5" title={l.title ?? undefined} data-testid="empty-line" data-sections={l.keys.join(" ")}>
            {l.unread && <CircleSlash aria-hidden="true" className="absolute top-1 left-0 size-3.5" />}
            {l.gaps.length > 0 || l.reason !== null ? (
              <Incomplete id={`reasons:${l.keys.join(",")}`} gaps={l.gaps} reason={l.reason} lead={lead} />
            ) : (
              <p className="group/mrow m-0 flex flex-wrap items-center gap-x-1.5 leading-[22px]">
                <span>{lead}</span>
                {l.unsure !== null && (
                  <TooltipProvider delayDuration={200}>
                    <MarkerIcon hit={{ kind: "unknown", text: l.unsure }} />
                  </TooltipProvider>
                )}
                {l.evidence !== null && <ProvenanceChip p={l.evidence} />}
              </p>
            )}
          </div>
        );
      })}
    </div>
  );
}

/** ExpandAll opens or closes every part of the operation. */
function ExpandAll() {
  const fold = useFoldAll();
  if (fold === null) return null;
  const open = fold.all === true;
  const Icon = open ? ChevronsDownUp : ChevronsUpDown;
  return (
    <button
      type="button"
      onClick={() => {
        fold.setAll(!open);
      }}
      className="inline-flex h-7 w-[104px] items-center justify-end gap-1.5 rounded-md text-[12.5px] text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      data-testid="expand-all"
    >
      <Icon aria-hidden="true" className="size-3.5" />
      {open ? "Collapse all" : "Expand all"}
    </button>
  );
}

/** leftOut says which items the OpenAPI document leaves out of its
 * standard fields, and per reason which; null when it holds all of them.
 * The reasons differ (a type not known, a content type OpenAPI needs), so
 * the sentence claims none for all. */
export function leftOut(views: readonly SectionView[]): { text: string; why: string } | null {
  const parts: string[] = [];
  const why = new Map<string, string[]>();
  for (const v of views) {
    let items = v.items.filter((i) => i.readBy === undefined);
    // Several bodies of one status are one response, as the list counts
    // them, unless the document holds only some of them.
    const one = (i: ItemView, n: number) => items.findIndex((x) => x.name === i.name) === n;
    if (v.key === "responses" && items.every((i) => items.every((x) => x.name !== i.name || x.inDocument === i.inDocument))) items = items.filter(one);
    const out = items.filter((i) => !i.inDocument);
    if (out.length === 0) continue;
    for (const i of out) if (i.why !== null) why.set(i.why, [...(why.get(i.why) ?? []), v.key === "body" ? "request body" : i.name]);
    if (v.key === "body") {
      parts.push(items.length === out.length ? "the request body" : "part of the request body");
    } else if (out.length < items.length) parts.push(`${formatCount(out.length)} of ${formatCount(items.length)} ${NOUN[v.key].many}`);
    else parts.push(out.length === 1 ? `the ${NOUN[v.key].one}` : `${out.length === 2 ? "both" : `all ${String(out.length)}`} ${NOUN[v.key].many}`);
  }
  if (parts.length === 0) return null;
  return { text: `Left out of the OpenAPI file: ${namesText(parts)}.`, why: [...why].map(([reason, names]) => `${namesText([...new Set(names)])}: ${reason}`).join("\n") };
}

export interface ShapeSectionsProps {
  views: Record<SectionKey, SectionView>;
  fieldsOf: FieldsOf;
  assumptions: readonly ShapeAssumption[];
  bodyPresence: ItemView["presence"];
  /** False in the route detail, which shows no document. */
  document?: boolean;
  /** Below the two columns, over the whole width. */
  children?: ReactNode;
}

/** ShapeSections is the operation's request and responses. */
export function ShapeSections({ views, fieldsOf, assumptions, bodyPresence, document = true, children }: ShapeSectionsProps) {
  const all = useMemo(() => shapeAssumptions(assumptions), [assumptions]);
  const context = useMemo(() => ({ of: (i: ItemView) => all.filter((a) => i.provenance.assumes?.includes(a.id) === true), slot: false }), [all]);
  const request = (["path", "query", "header", "cookie", "body"] as const).map((k) => views[k]);
  const every = [...request, views.responses, views.security];
  // What the handler uses first; sections only middleware fills last.
  const late = (v: SectionView) => Number(v.items.every((i) => i.provenance.kind === "read_in_middleware"));
  const left = request.filter((v) => v.items.length > 0).toSorted((a, b) => late(a) - late(b));
  const right = [views.responses, views.security].filter((v) => v.items.length > 0);
  const empty = every.filter((v) => v.items.length === 0);
  const section = (v: SectionView) => <ShapeSection key={v.key} view={v} fieldsOf={fieldsOf} bodyPresence={v.key === "body" ? bodyPresence : null} all={all} />;
  const out = document ? leftOut(every) : null;
  return (
    <FoldScope>
      <ItemContext.Provider value={context}>
        <div className="@container min-w-0" data-testid="shape-sections">
          <div className="flex h-8 items-center justify-between">
            {document ? <h3 className="m-0 text-[13px] font-normal text-muted-foreground">Request and response</h3> : <span />}
            <ExpandAll />
          </div>
          <div className={cn("grid grid-cols-[minmax(0,1fr)] gap-x-8", right.length > 0 && "@[760px]:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]")}>
            <div className="min-w-0">
              {left.map(section)}
              <EmptyLines views={empty} />
            </div>
            {right.length > 0 && <div className="min-w-0">{right.map(section)}</div>}
          </div>
          {children}
          {out !== null && (
            <p className="m-0 border-t pt-2.5 pl-5 text-[12.5px] text-muted-foreground" title={out.why === "" ? undefined : out.why} data-testid="left-out">
              {out.text}
            </p>
          )}
        </div>
      </ItemContext.Provider>
    </FoldScope>
  );
}
