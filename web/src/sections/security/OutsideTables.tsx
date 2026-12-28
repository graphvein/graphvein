// The tables of outside systems and of routes without a caller. A system is one
// row; it opens to the places that call it and the routes that lead there. The
// calls whose address is not known stand below, closed.

import { ChevronDown, ChevronRight } from "lucide-react";
import { useMemo, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";

import type { IdeStatus } from "@/api/endpoints";
import type { FirstEntry, OutsideCall, OutsidePlace, OutsideRow, SecurityOverview, UncalledRow } from "@/api/security";
import { VirtualList, type VirtualItem } from "@/components/VirtualList";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { counted } from "@/lib/words";
import { apiHash, DEFAULT_PARAMS } from "@/sections/api/params";
import { GroupChips, Notes, optionId, useShown, type PlaceTableProps } from "@/sections/security/PlaceTables";
import { chipClass, FilePlace, Frame, HEADING, InferredMark, NoRows, openEditor, ROW, rowClass, Said, WhatWasRead } from "@/sections/security/parts";
import type { SecurityParams } from "@/sections/security/params";
import { callerText, callText, encryptionText, mixedText, routesText } from "@/sections/security/words";

type OutsideKind = NonNullable<SecurityOverview["outside"]>;
type CallerKind = NonNullable<SecurityOverview["uncalled"]>;

export const SYSTEMS = { one: "outside system", many: "outside systems" };

const ROUTES = { one: "route", many: "routes" };

const routeHash = (id: string) => apiHash({ ...DEFAULT_PARAMS, sel: id });

function openRoute(id: string): void {
  window.location.hash = routeHash(id);
}

const upper = (s: string) => `${s.charAt(0).toUpperCase()}${s.slice(1)}`;

/** shownOutside are the systems and the calls of the table with its filter. */
export function shownOutside(kind: OutsideKind, params: SecurityParams, entry: FirstEntry | null): { systems: OutsideRow[]; calls: OutsideCall[] } {
  const keys = entry === null ? null : new Set(entry.keys);
  const at = (group: string) => (params.group === "code" ? ["code", "deployment", "ci"].includes(group) : group === params.group);
  const systems = kind.rows.filter((r) => (keys === null ? at(r.group) && (!params.notEncrypted || r.notEncryptedCalls > 0) : keys.has(r.key)));
  return { systems, calls: keys === null && !params.notEncrypted ? kind.callsNotKnown.filter((c) => at(c.group)) : [] };
}

/** Line is one line of the table. */
type Line = VirtualItem &
  (
    | { kind: "row"; of: "system"; row: OutsideRow; open: boolean }
    | { kind: "row"; of: "place"; system: OutsideRow; place: OutsidePlace }
    | { kind: "row"; of: "route"; route: OutsideRow["routes"][number] }
    | { kind: "row"; of: "calls"; count: number; open: boolean }
    | { kind: "row"; of: "call"; call: OutsideCall }
  );

const WITH_ROUTES = "grid-cols-[minmax(0,1.5fr)_minmax(0,1.1fr)_minmax(0,1.7fr)_minmax(0,.8fr)_18px]";
const NO_ROUTES = "grid-cols-[minmax(0,1.5fr)_minmax(0,1.1fr)_minmax(0,1.9fr)_18px]";

const CALLS_KEY = "calls-not-known";

/** codeOf is what the code button of a call shows: the call, or the line of the
 * class that names the address. */
const codeOf = (c: OutsidePlace | OutsideCall | undefined) => (c === undefined || c.node === null ? undefined : { node: c.node, of: callText(c), line: c.className === null ? undefined : c.line });

/** onRow says that a click is on the row itself: not on a button or a link, nor
 * in the code window, which stands elsewhere in the page. */
function onRow(e: MouseEvent<HTMLElement>): boolean {
  return e.target instanceof Element && e.currentTarget.contains(e.target) && e.target.closest("a, button") === null;
}

function Fold({ open }: { open: boolean }) {
  const Icon = open ? ChevronDown : ChevronRight;
  return <Icon aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />;
}

export function OutsideTable({ kind, overview, ide, params, loading, onParams }: PlaceTableProps<OutsideKind> & { ide: IdeStatus }) {
  const entry = overview.first.find((e) => e.id === params.entry) ?? null;
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set());
  const { systems, calls } = useMemo(() => shownOutside(kind, params, entry), [kind, params, entry]);
  const { notes, assumptions } = useShown(systems, kind, params, entry);
  const lines = useMemo(() => {
    const out: Line[] = [];
    for (const r of systems) {
      const open = opened.has(r.key);
      out.push({ kind: "row", key: r.key, of: "system", row: r, open });
      if (!open) continue;
      r.places.forEach((place, i) => out.push({ kind: "row", key: `${r.key}#${String(i)}`, of: "place", system: r, place }));
      for (const route of r.routes) out.push({ kind: "row", key: `${r.key}>${route.id}`, of: "route", route });
    }
    if (calls.length > 0) out.push({ kind: "row", key: CALLS_KEY, of: "calls", count: calls.length, open: params.calls });
    if (params.calls) for (const call of calls) out.push({ kind: "row", key: call.key, of: "call", call });
    return out;
  }, [systems, calls, opened, params.calls]);

  // The column stands there when it tells the rows apart; otherwise the last
  // line says why the routes are not known.
  const routes = systems.some((r) => r.routes.length > 0 || r.routesKnown);
  const columns = routes ? WITH_ROUTES : NO_ROUTES;

  /** act is what a click on a line and Enter do. */
  const act = (line: Line, element: Element | null) => {
    if (line.of === "system") {
      const next = new Set(opened);
      if (!next.delete(line.key)) next.add(line.key);
      setOpened(next);
    } else if (line.of === "calls") onParams({ calls: !params.calls, key: line.key });
    else if (line.of === "route") openRoute(line.route.id);
    else openEditor(element);
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (!(e.target instanceof HTMLElement) || e.target.getAttribute("role") !== "listbox") return;
    const line = lines.find((l) => l.key === params.key);
    if (line === undefined || e.key !== "Enter") return;
    e.preventDefault();
    act(line, document.getElementById(optionId(line.key)));
  };
  const open = kind.rows.filter((r) => ["code", "deployment", "ci"].includes(r.group) && r.notEncryptedCalls > 0).length;
  const systemRow = (r: OutsideRow, isOpen: boolean, on: boolean): ReactNode => {
    const mixed = mixedText(r);
    return (
      <div className={cn(rowClass(on), columns)}>
        <span className="flex min-w-0 items-center gap-1.5 pr-3">
          <Fold open={isOpen} />
          <span className="truncate font-mono text-[12.5px]" title={r.host}>
            {r.host}
          </span>
        </span>
        <span className="flex min-w-0 items-center gap-1 pr-3">
          <span className={cn("truncate", r.encryption === "encrypted" || r.encryption === "not_known" ? "text-muted-foreground" : "font-medium")}>{encryptionText(r.encryption, r.places)}</span>
          {mixed !== null && <Notes texts={[mixed]} active={on} />}
        </span>
        <span className="flex min-w-0 items-center gap-1.5 pr-3">
          <FilePlace file={r.file} line={r.line} ide={r.ide} status={ide} place={r.key} code={codeOf(r.places[0])} />
          {r.places.length > 1 && <span className="flex-none text-xs text-muted-foreground">+{r.places.length - 1}</span>}
        </span>
        {routes && <span className="truncate pr-3 text-muted-foreground">{routesText(r)}</span>}
        {r.inferred !== null && <InferredMark id={r.inferred.assumption} assumptions={kind.assumptions} why={r.places.length === 1 ? r.places[0]?.why : null} active={on} />}
      </div>
    );
  };
  const placeRow = (p: OutsidePlace | OutsideCall, on: boolean, encryption: string, id: string): ReactNode => (
    <div className={cn(rowClass(on), columns)}>
      <span className="truncate pr-3 pl-5 font-mono text-xs" title={callText(p)}>
        {callText(p)}
      </span>
      <span className="truncate pr-3 text-muted-foreground" title={"from" in p && p.from !== null ? `The value stands in ${p.from}.` : undefined}>
        {encryption}
        {"from" in p && p.from !== null && ` · ${p.from}`}
      </span>
      <span className="flex min-w-0 pr-3">
        <FilePlace file={p.file} line={p.line} ide={p.ide} status={ide} place={id} code={codeOf(p)} />
      </span>
      {routes && <span />}
      {"inferred" in p && p.inferred !== null && <InferredMark id={p.inferred.assumption} assumptions={kind.assumptions} why={p.why} active={on} />}
    </div>
  );
  const label = (l: Line): string => {
    switch (l.of) {
      case "system":
        return `${l.row.host}, ${encryptionText(l.row.encryption, l.row.places)}, ${l.row.file} line ${String(l.row.line)}, ${l.open ? "open" : "closed"}`;
      case "place":
        return `${callText(l.place)}, ${l.place.file} line ${String(l.place.line)}`;
      case "route":
        return `Route ${l.route.method} ${l.route.path}`;
      case "calls":
        return `Address not known, ${String(l.count)}, ${l.open ? "open" : "closed"}`;
      case "call":
        return `${callText(l.call)}, address not known, ${l.call.file} line ${String(l.call.line)}`;
    }
  };
  const line = (l: Line, on: boolean): ReactNode => {
    switch (l.of) {
      case "system":
        return systemRow(l.row, l.open, on);
      case "place":
        return placeRow(l.place, on, encryptionText(l.place.encryption, [l.place]), l.key);
      case "route":
        return (
          <div className={cn(rowClass(on), "grid-cols-[minmax(0,1fr)]")}>
            <a href={routeHash(l.route.id)} className="truncate pl-5 text-xs outline-none hover:underline" tabIndex={-1}>
              Reached from{" "}
              <span className="font-mono">
                {l.route.method} {l.route.path}
              </span>
            </a>
          </div>
        );
      case "calls":
        return (
          <div className={cn(rowClass(on), "grid-cols-[minmax(0,1fr)] bg-muted")} data-testid="security-calls-toggle">
            <span className="flex min-w-0 items-center gap-1.5">
              <Fold open={l.open} />
              <b className="flex-none font-medium">Address not known {formatCount(l.count)}</b>
              <span className="min-w-0 truncate text-muted-foreground">Graphvein couldn't read which systems these calls go to, or whether they are encrypted.</span>
            </span>
          </div>
        );
      case "call":
        return placeRow(l.call, on, l.call.helper ? "Set by the callers of this function" : "", l.key);
    }
  };
  const plain = entry === null && params.group === "code" && !params.notEncrypted;
  return (
    <Frame
      toolbar={
        <>
          <GroupChips kind={kind} params={params.notEncrypted ? { ...params, group: "code" } : params} entry={entry} onParams={(p) => { onParams({ ...p, notEncrypted: false }); }} />
          {(open > 0 || params.notEncrypted) && (
            <button type="button" aria-pressed={params.notEncrypted} className={cn(chipClass(params.notEncrypted), "ml-auto")} onClick={() => { onParams({ notEncrypted: !params.notEncrypted, group: "code", entry: null, key: null }); }} data-testid="security-not-encrypted">
              Not encrypted <b className="font-semibold tabular-nums">{formatCount(open)}</b>
            </button>
          )}
        </>
      }
      said={<Said assumptions={assumptions} notes={notes} total={systems.length} noun={SYSTEMS} />}
      columns={columns}
      names={["System", "Encryption", "Called from", ...(routes ? ["Reached from"] : []), ""]}
      footer={
        <>
          <span>{kind.about}</span>
          <WhatWasRead kind={kind} says="Some requests and routes were not read." />
        </>
      }
      onKeyDown={onKeyDown}
    >
      {systems.length === 0 && calls.length > 0 && (
        <p className="m-0 flex-none border-b px-[13px] py-2 text-[13px] text-muted-foreground" data-testid="security-no-systems">
          No call to a fixed outside address seen.
        </p>
      )}
      <VirtualList<Line>
        items={lines}
        rowHeight={ROW}
        headerHeight={HEADING}
        selectedKey={params.key}
        onSelect={(key) => { onParams({ key }); }}
        optionId={optionId}
        optionLabel={label}
        ariaLabel="Outside systems"
        className="focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
        renderRow={(l, on) => (
          <div
            className="h-full"
            data-testid={l.of === "system" ? "security-row" : `security-${l.of}`}
            onClick={(e) => {
              // The list chooses the row at a click, which would put this
              // page's address back over the route's.
              if (l.of === "route") e.stopPropagation();
              if (onRow(e)) act(l, e.currentTarget);
            }}
          >
            {line(l, on)}
          </div>
        )}
        renderHeader={() => null}
        empty={<NoRows text={loading ? "Reading the calls in tests…" : plain ? `${upper(kind.text)}.` : "No row matches this filter."} onClear={plain ? undefined : () => { onParams({ group: "code", notEncrypted: false, entry: null, key: null }); }} />}
      />
    </Frame>
  );
}

/** shownCallers are the routes of the table: those without a caller, or those
 * for which it is not known. */
export function shownCallers(kind: CallerKind, params: SecurityParams): UncalledRow[] {
  return kind.rows.filter((r) => r.known !== params.notKnown);
}

const CALLERS = "grid-cols-[minmax(0,1.6fr)_minmax(0,1.2fr)_minmax(0,1.4fr)]";
const ONE_REASON = "grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]";

export function CallerTable({ kind, params, ide, onParams }: PlaceTableProps<CallerKind> & { ide: IdeStatus }) {
  const rows = useMemo(() => shownCallers(kind, params), [kind, params]);
  const items = useMemo(() => rows.map((r) => ({ kind: "row" as const, key: r.key, row: r })), [rows]);
  const notes = kind.notes.map((n) => ({ ...n, count: rows.filter((r) => r.notes.includes(n.id)).length })).filter((n) => n.count > 0);
  // The reasons stand above the rows; a row names its own when they differ.
  const several = notes.length > 1;
  const columns = several ? CALLERS : ONE_REASON;
  const chip = (notKnown: boolean, name: string, n: number) => (
    <button type="button" aria-pressed={params.notKnown === notKnown} className={chipClass(params.notKnown === notKnown)} onClick={() => { onParams({ notKnown, key: null }); }} data-testid={notKnown ? "security-callers-unknown" : "security-callers-none"}>
      {name} <b className="font-semibold tabular-nums">{formatCount(n)}</b>
    </button>
  );
  return (
    <Frame
      toolbar={
        <span role="group" aria-label="Callers" className="contents">
          {chip(false, "No caller found", kind.count)}
          {chip(true, "Not known", kind.notKnown)}
        </span>
      }
      said={
        notes.length > 0 && (
          <ul className="m-0 grid flex-none list-none gap-0.5 border-b px-[13px] py-1.5 text-[12.5px] leading-[18px] text-muted-foreground" data-testid="security-said">
            {notes.map((n) => (
              <li key={n.id}>
                <b className="font-medium text-foreground">{counted(n.count, ROUTES)}:</b> {`${n.text.charAt(0).toLowerCase()}${n.text.slice(1)}`}
              </li>
            ))}
          </ul>
        )
      }
      columns={columns}
      names={["Route", ...(several ? ["Callers"] : []), "File"]}
      footer={<span>{kind.about}</span>}
      onKeyDown={(e) => {
        if (e.key !== "Enter" || params.key === null || !(e.target instanceof HTMLElement) || e.target.getAttribute("role") !== "listbox") return;
        e.preventDefault();
        openRoute(params.key);
      }}
    >
      <VirtualList<(typeof items)[number]>
        items={items}
        rowHeight={ROW}
        headerHeight={HEADING}
        selectedKey={params.key}
        onSelect={(key) => { onParams({ key }); }}
        optionId={optionId}
        optionLabel={({ row: r }) => `${r.method} ${r.path}, ${callerText(r)}, ${r.file} line ${String(r.line)}`}
        ariaLabel="Routes without a caller"
        className="focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
        renderRow={({ row: r }, on) => (
          <div
            className="h-full"
            data-testid="security-row"
            onClick={(e) => {
              if (!onRow(e)) return;
              // Choosing the row would put this page's address back.
              e.stopPropagation();
              openRoute(r.key);
            }}
          >
            <div className={cn(rowClass(on), columns)}>
              <span className="truncate pr-3 font-mono text-[12.5px]" title={`${r.method} ${r.path}`}>
                {r.method} {r.path}
              </span>
              {several && (
                <span className="truncate pr-3 text-muted-foreground" title={callerText(r)}>
                  {callerText(r)}
                </span>
              )}
              <FilePlace file={r.file} line={r.line} ide={r.ide} status={ide} place={r.key} code={{ node: r.key, of: `${r.method} ${r.path}` }} />
            </div>
          </div>
        )}
        renderHeader={() => null}
        empty={
          kind.notKnown > 0 && !params.notKnown ? (
            <NoRows text={`None seen. For ${counted(kind.notKnown, ROUTES)} Graphvein couldn't tell.`} action="Show them" onClear={() => { onParams({ notKnown: true, key: null }); }} />
          ) : (
            <NoRows text={kind.count + kind.notKnown === 0 ? `${upper(kind.text)}.` : "None."} />
          )
        }
      />
    </Frame>
  );
}
