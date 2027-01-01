// The tables of passwords and tokens (A4) and of published ports. A row names
// the value and its place, and opens the code there, in which the server has
// masked every value.

import { Info } from "lucide-react";
import { useMemo, type KeyboardEvent, type ReactNode } from "react";

import type { IdeStatus } from "@/api/endpoints";
import type { FirstEntry, KindHead, PasswordRow, PortRow, SecurityOverview, SharedNote } from "@/api/security";
import { Tip } from "@/components/markers/Markers";
import { VirtualList } from "@/components/VirtualList";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { chipClass, EntryChip, FilePlace, Frame, HEADING, InferredMark, LowCount, NoRows, onRow, openCode, ROW, rowClass, Said, WhatWasRead } from "@/sections/security/parts";
import { PLACE_GROUPS, type PlaceGroup, type SecurityParams } from "@/sections/security/params";
import { formText, openedText, PORTS_FOOTER, portText, variablesText, whereText } from "@/sections/security/words";

const GROUP_LABEL: Record<PlaceGroup, string> = { code: "Code and deployment", example: "Examples", documentation: "Documentation", test: "Tests" };

const GROUPS: Record<PlaceGroup, readonly string[]> = { code: ["code", "deployment", "ci"], example: ["example"], documentation: ["documentation"], test: ["test"] };

interface Place {
  key: string;
  group: string;
  notes: string[];
}

export interface PlaceTableProps<K> {
  kind: K;
  overview: SecurityOverview;
  params: SecurityParams;
  /** The rows of tests are on their way. */
  loading: boolean;
  onParams: (p: Partial<SecurityParams>) => void;
}

export const optionId = (key: string) => `security-${encodeURIComponent(key)}`;

/** Notes are a row's own explanations, whole in the tooltip of one icon. */
export function Notes({ texts, active }: { texts: readonly string[]; active: boolean }) {
  if (texts.length === 0) return null;
  const text = texts.join("\n");
  return (
    <Tip content={text}>
      <span role="img" aria-label={text} className={cn("inline-flex size-[18px] flex-none items-center justify-center", active ? "text-foreground" : "text-muted-foreground group-hover/mrow:text-foreground")}>
        <Info aria-hidden="true" className="size-3.5" />
      </span>
    </Tip>
  );
}

export type Item<R> = { kind: "row"; key: string; row: R } | { kind: "header"; key: string; title: string; text: string };

/** shownPlaces are the rows of a table with its filter. */
export function shownPlaces<R extends Place>(rows: readonly R[], params: SecurityParams, entry: FirstEntry | null): R[] {
  const keys = entry === null ? null : new Set(entry.keys);
  return rows.filter((r) => (keys === null ? GROUPS[params.group].includes(r.group) : keys.has(r.key)));
}

/** useShown are the rows of the filter with the explanations and assumptions
 * counted over them, so that a number above the rows is that of the rows. */
export function useShown<R extends Place & { inferred?: PasswordRow["inferred"] }>(rows: readonly R[], kind: KindHead, params: SecurityParams, entry: FirstEntry | null) {
  return useMemo(() => {
    const shown = shownPlaces(rows, params, entry);
    const counted = <N extends SharedNote>(list: readonly N[], has: (r: R, id: string) => boolean) => list.map((n) => ({ ...n, count: shown.filter((r) => has(r, n.id)).length })).filter((n) => n.count > 0);
    return { shown, notes: counted(kind.notes, (r, id) => r.notes.includes(id)), assumptions: counted(kind.assumptions, (r, id) => r.inferred?.assumption === id) };
  }, [rows, kind, params, entry]);
}

export function GroupChips({ kind, params, entry, onParams }: { kind: KindHead; params: SecurityParams; entry: FirstEntry | null; onParams: (p: Partial<SecurityParams>) => void }) {
  const of = (g: PlaceGroup) => GROUPS[g].reduce((n, x) => n + (kind.groups[x] ?? 0), 0);
  return (
    <>
      {entry !== null && <EntryChip entry={entry} onClear={() => { onParams({ entry: null, key: null }); }} />}
      <span role="group" aria-label="Where" className="contents">
        {PLACE_GROUPS.filter((g) => g === "code" || of(g) > 0 || g === params.group).map((g) => {
          const on = entry === null && params.group === g;
          return (
            <button key={g} type="button" aria-pressed={on} className={chipClass(on)} onClick={() => { onParams({ group: g, entry: null, key: null }); }} data-testid={`security-group-${g}`}>
              {GROUP_LABEL[g]} <b className="font-semibold tabular-nums">{formatCount(of(g))}</b>
            </button>
          );
        })}
      </span>
    </>
  );
}

/** keysOf: Enter opens the chosen row's code. */
function keysOf(selected: string | null) {
  return (e: KeyboardEvent) => {
    if (e.key !== "Enter" || selected === null || !(e.target instanceof HTMLElement) || e.target.getAttribute("role") !== "listbox") return;
    e.preventDefault();
    openCode(document.getElementById(optionId(selected)));
  };
}

/** Rows are the table's body: a click on a row opens its code. */
function Rows<R extends { key: string }>({ label, items, params, name, empty, onParams, render }: { label: string; items: Item<R>[]; params: SecurityParams; name: (r: R) => string; empty: ReactNode; onParams: (p: Partial<SecurityParams>) => void; render: (r: R, on: boolean) => ReactNode }) {
  return (
    <VirtualList<Item<R>>
      items={items}
      rowHeight={ROW}
      headerHeight={HEADING}
      selectedKey={params.key}
      onSelect={(key) => { onParams({ key }); }}
      optionId={optionId}
      optionLabel={(i) => (i.kind === "row" ? name(i.row) : i.title)}
      ariaLabel={label}
      className="focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
      renderRow={(i, on) =>
        i.kind === "row" ? (
          <div
            className="h-full"
            data-testid="security-row"
            onClick={(e) => {
              if (onRow(e)) openCode(e.currentTarget);
            }}
          >
            {render(i.row, on)}
          </div>
        ) : null
      }
      renderHeader={(i) =>
        i.kind === "header" ? (
          <div className="flex h-full items-center gap-2 border-b bg-muted px-[13px] text-[12.5px]" title={i.text} data-testid="security-heading">
            <b className="flex-none font-medium">{i.title}</b>
            <span className="min-w-0 truncate text-muted-foreground">{i.text}</span>
          </div>
        ) : null
      }
      empty={empty}
    />
  );
}

const PASSWORDS = "grid-cols-[minmax(0,1.35fr)_minmax(0,1.23fr)_minmax(0,.88fr)_minmax(0,2fr)_18px]";

/** The rows that are listed last, each with the note that says what they are. */
const LAST = [
  { note: "passwords.to_replace", title: "Texts to replace", is: (r: PasswordRow) => r.toReplace },
  { note: "passwords.public", title: "Keys that are public by design", is: (r: PasswordRow) => r.publicByDesign },
] as const;

export function PasswordTable({ kind, overview, ide, params, loading, onParams }: PlaceTableProps<NonNullable<SecurityOverview["passwords"]>> & { ide: IdeStatus }) {
  const entry = overview.first.find((e) => e.id === params.entry) ?? null;
  const { shown, notes, assumptions } = useShown(kind.rows, kind, params, entry);
  const text = (id: string) => kind.notes.find((n) => n.id === id)?.text ?? "";
  const items = useMemo(() => {
    const row = (r: PasswordRow): Item<PasswordRow> => ({ kind: "row", key: r.key, row: r });
    const out = shown.filter((r) => !LAST.some((l) => l.is(r))).map(row);
    for (const l of LAST) {
      const rows = shown.filter(l.is);
      if (rows.length > 0) out.push({ kind: "header", key: l.note, title: `${l.title} ${String(rows.length)}`, text: kind.notes.find((n) => n.id === l.note)?.text ?? "" }, ...rows.map(row));
    }
    return out;
  }, [shown, kind.notes]);
  const own = (r: PasswordRow) => r.notes.filter((n) => !LAST.some((l) => l.note === n)).map((n) => (n === "passwords.not_set" && r.setting !== null ? `The value is used when ${r.setting} is not set.` : text(n)));
  return (
    <Frame
      toolbar={<GroupChips kind={kind} params={params} entry={entry} onParams={onParams} />}
      said={
        <>
          <LowCount kind={kind} />
          <Said assumptions={assumptions} notes={notes.filter((n) => !LAST.some((l) => l.note === n.id))} total={shown.length} />
        </>
      }
      columns={PASSWORDS}
      names={["Name", "What it is", "Where", "File", ""]}
      footer={
        <>
          <span>{kind.about}</span>
          <WhatWasRead kind={kind} />
        </>
      }
      onKeyDown={keysOf(params.key)}
    >
      <Rows
        label="Passwords and tokens"
        items={items}
        params={params}
        onParams={onParams}
        name={(r) => `${r.name === "" ? "no name" : r.name}, ${formText(r)}, ${whereText(r.group)}, ${r.file} line ${String(r.line)}`}
        empty={<NoRows text={loading ? "Reading the places in tests…" : (kind.count === 0 && params.group === "code" && entry === null ? `${kind.text.charAt(0).toUpperCase()}${kind.text.slice(1)}.` : "No row matches this filter.")} onClear={entry === null && params.group === "code" ? undefined : () => { onParams({ group: "code", entry: null, key: null }); }} />}
        render={(r, on) => (
          <div className={cn(rowClass(on), PASSWORDS)}>
            <span className={cn("truncate pr-3 font-mono text-[12.5px]", r.name === "" && "font-sans text-muted-foreground")} title={r.name}>
              {r.name === "" ? "no name" : r.name}
            </span>
            <span className="flex min-w-0 items-center gap-1 pr-3">
              <span className="truncate">{formText(r)}</span>
              <Notes texts={own(r)} active={on} />
            </span>
            <span className="truncate pr-3 text-muted-foreground">{whereText(r.group)}</span>
            <FilePlace file={r.file} line={r.line} ide={r.ide} status={ide} place={r.key} code={{ node: r.source, of: r.name === "" ? `${r.file}:${String(r.line)}` : r.name, line: r.line }} active={on} />
            {r.inferred !== null && <InferredMark id={r.inferred.assumption} assumptions={kind.assumptions} active={on} />}
          </div>
        )}
      />
    </Frame>
  );
}

const PORTS = "grid-cols-[minmax(0,.83fr)_minmax(0,.83fr)_minmax(0,1fr)_minmax(0,1.09fr)_minmax(0,1.4fr)]";

/** What the last line of the table says for every row. */
const SAID_BELOW = new Set(["ports.no_address"]);

export function PortTable({ kind, overview, ide, params, loading, onParams }: PlaceTableProps<NonNullable<SecurityOverview["ports"]>> & { ide: IdeStatus }) {
  const entry = overview.first.find((e) => e.id === params.entry) ?? null;
  const { shown, notes } = useShown(kind.rows, kind, params, entry);
  const items = useMemo(() => shown.map((r): Item<PortRow> => ({ kind: "row", key: r.key, row: r })), [shown]);
  const own = (r: PortRow) => {
    const vars = variablesText(r);
    return [...r.notes.filter((n) => !SAID_BELOW.has(n)).map((n) => kind.notes.find((x) => x.id === n)?.text ?? ""), ...(vars === null ? [] : [vars]), ...(r.imageFile === null ? [] : [`The image stands in ${r.imageFile}.`])];
  };
  return (
    <Frame
      toolbar={<GroupChips kind={kind} params={params} entry={entry} onParams={onParams} />}
      said={
        <>
          <LowCount kind={kind} />
          <Said assumptions={[]} notes={notes.filter((n) => !SAID_BELOW.has(n.id))} total={shown.length} />
        </>
      }
      columns={PORTS}
      names={["Published port", "Service", "Image", "Opened on", "File"]}
      footer={
        <>
          <span>{PORTS_FOOTER}</span>
          <span>{kind.about}</span>
          <WhatWasRead kind={kind} />
        </>
      }
      onKeyDown={keysOf(params.key)}
    >
      <Rows
        label="Published ports"
        items={items}
        params={params}
        onParams={onParams}
        name={(r) => `${portText(r)}, ${r.service}, ${openedText(r)}, ${r.file} line ${String(r.line)}`}
        empty={<NoRows text={loading ? "Reading the places in tests…" : kind.count === 0 && params.group === "code" && entry === null ? `${kind.text.charAt(0).toUpperCase()}${kind.text.slice(1)}.` : "No row matches this filter."} onClear={entry === null && params.group === "code" ? undefined : () => { onParams({ group: "code", entry: null, key: null }); }} />}
        render={(r, on) => (
          <div className={cn(rowClass(on), PORTS)}>
            <span className="truncate pr-3 font-mono text-[12.5px]" title={portText(r)}>
              {portText(r)}
            </span>
            <span className="truncate pr-3 font-mono text-[12.5px]" title={r.service}>
              {r.service}
            </span>
            <span className={cn("truncate pr-3 text-xs text-muted-foreground", r.image !== "" && "font-mono")} title={r.image}>
              {r.image !== "" ? r.image : r.built ? "built here" : "not named in this file"}
            </span>
            <span className="flex min-w-0 items-center gap-1 pr-3">
              <span className={cn("truncate", r.opened === "not_known" && "text-muted-foreground")}>{openedText(r)}</span>
              <Notes texts={own(r)} active={on} />
            </span>
            <FilePlace file={r.file} line={r.line} ide={r.ide} status={ide} place={r.key} code={{ node: r.source, of: `${r.service} ${portText(r)}`, line: r.line }} active={on} />
          </div>
        )}
      />
    </Frame>
  );
}
