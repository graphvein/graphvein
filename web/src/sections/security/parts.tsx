// The pieces the tables of the Security section share: the frame with its
// header row, a place that opens the editor, and what is said once above the
// rows.

import { useId, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";

import type { FirstEntry, KindHead, SecurityAssumption, SharedNote } from "@/api/security";
import type { IdeLink, IdeStatus } from "@/api/endpoints";
import { CodeButton } from "@/components/CodeButton";
import { useFold } from "@/components/fold";
import { MarkerIcon } from "@/components/markers/Markers";
import { PeekPopover } from "@/components/PeekPopover";
import { NOT_INDEXED, ROW_ACTIONS } from "@/components/PlacePair";
import { PathTail } from "@/components/PathTail";
import { TEXT_BUTTON } from "@/components/Places";
import { confidenceNumber } from "@/lib/labels";
import { MARKERS } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { counted, type Noun } from "@/lib/words";
import { IdeButton } from "@/sections/api/parts";
import { lowCount, PLACES } from "@/sections/security/words";
import { formatCount } from "@/lib/count";

export const ROW = 34;
export const HEADING = 32;

export const chipClass = (on: boolean) =>
  cn(
    "inline-flex h-7 flex-none cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-[13px] whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring",
    on ? "border-brand bg-brand-soft font-medium text-brand-text" : "hover:bg-accent",
  );

/** rowClass is a table's row at rest, hovered and chosen: only colours
 * change. */
export const rowClass = (on: boolean) => cn("group/mrow grid h-full cursor-pointer items-center border-b px-[13px] text-[13px]", on ? "bg-brand-soft shadow-[inset_3px_0_0_hsl(var(--brand))]" : "hover:bg-accent");

/** Frame is a table's card: the filters, what is said once, the names of the
 * columns, the rows and the last line. onKeyDown gets the keys of the rows. */
export function Frame({ toolbar, said, columns, names, footer, children, onKeyDown }: { toolbar: ReactNode; said?: ReactNode; /** The grid's column template. */ columns: string; names: readonly string[]; footer: ReactNode; children: ReactNode; onKeyDown?: ((e: KeyboardEvent) => void) | undefined }) {
  return (
    <div className="relative flex min-h-[320px] flex-1 flex-col overflow-hidden rounded-xl border bg-card" data-testid="security-table" onKeyDown={onKeyDown}>
      <div className="flex min-h-[46px] flex-none flex-wrap items-center gap-2 border-b px-2 py-2 text-[13px]" data-testid="security-toolbar">
        {toolbar}
      </div>
      {said}
      <div className={cn("grid h-8 flex-none items-center border-b bg-muted px-[13px] text-[12.5px] font-medium text-muted-foreground", columns)} data-testid="security-columns">
        {names.map((n, i) => (
          <span key={i} className="truncate pr-3">
            {n}
          </span>
        ))}
      </div>
      {children}
      <div className="flex min-h-[30px] flex-none flex-wrap items-center gap-x-4 border-t px-[13px] py-1 text-[12.5px] text-muted-foreground" data-testid="security-footer">
        {footer}
      </div>
    </div>
  );
}

/** FilePlace is file:line with the code button and the editor's logo, which
 * appear with the pointer, the focus or the choice in room that is always
 * kept. The server masks every value in the lines. */
export function FilePlace({ file, line, ide, status, place, code, more = 0, active }: { file: string; line: number; ide: IdeLink | null; status: IdeStatus; place: string; /** What the code button shows: a stored node or a file, with the line of the place. */ code: { node: string; of: string; line?: number | undefined }; /** How many further places the row stands for. */ more?: number; active: boolean }) {
  return (
    <span className="flex min-w-0 flex-1 items-center gap-1.5 text-xs text-muted-foreground" title={`${file}:${String(line)}`}>
      <PathTail file={file} line={line} />
      {more > 0 && <span className="flex-none">+{more}</span>}
      <span className={cn("ml-auto inline-flex flex-none items-center gap-0.5 text-foreground", ROW_ACTIONS, active && "opacity-100")} data-testid="row-actions">
        {code.node === "" ? <CodeButton of={code.of} open={false} unavailable={NOT_INDEXED} /> : <PeekPopover id={code.node} of={code.of} line={code.line} unchanged />}
        <IdeButton ide={ide} status={status} place={place} />
      </span>
    </span>
  );
}

/** openCode shows the code of a row element: a click on the row and Enter do
 * what its code button does, or the editor's where no code can be shown. */
export function openCode(row: Element | null): void {
  (row?.querySelector<HTMLElement>('[data-testid="peek-popover-button"]') ?? row?.querySelector<HTMLElement>("a[href], a[aria-haspopup]"))?.click();
}

/** onRow says that a click is on the row itself: not on a button or a link, nor
 * in the code window, which stands elsewhere in the page. */
export function onRow(e: MouseEvent<HTMLElement>): boolean {
  return e.target instanceof Element && e.currentTarget.contains(e.target) && e.target.closest("a, button") === null;
}

function basis(a: SecurityAssumption): string {
  if (a.judged === 0) return `${a.text}\nConfidence ${confidenceNumber(a.confidence)}: not yet checked on public repositories.`;
  return `${a.text}\n${formatCount(a.right)} of ${formatCount(a.judged)} such places checked in public repositories held one (confidence ${confidenceNumber(a.confidence)}).`;
}

/** InferredMark is the mark of a row or an entry that rests on an assumption,
 * with the whole sentence. */
export function InferredMark({ id, assumptions, why, active, focusable }: { id: string; assumptions: readonly SecurityAssumption[]; /** The row's own sentence, with its real names. */ why?: string | null | undefined; active?: boolean; focusable?: boolean }) {
  const a = assumptions.find((x) => x.id === id);
  const text = [why ?? "", a === undefined ? "" : basis(a)].filter((x) => x !== "").join("\n");
  return <MarkerIcon hit={{ kind: "assumption", ...(text === "" ? {} : { text }) }} active={active ?? false} focusable={focusable} />;
}

/** Said is what several rows share, once above them: each assumption with the
 * number of rows it covers, and the explanations behind one closed part. */
export function Said({ assumptions, notes, total, noun = PLACES }: { assumptions: readonly SecurityAssumption[]; notes: readonly SharedNote[]; total: number; noun?: Noun }) {
  const [open, setOpen] = useFold("security:notes");
  const id = useId();
  if (assumptions.length + notes.length === 0) return null;
  const of = (n: number) => (n === total ? counted(n, noun) : `${String(n)} of ${counted(total, noun)}`);
  const button = notes.length > 0 && (
    <button type="button" aria-expanded={open} aria-controls={id} className={cn(TEXT_BUTTON, "ml-auto flex-none")} onClick={() => { setOpen(!open); }} data-testid="security-notes-toggle">
      {open ? "Hide" : "Show"} {counted(notes.length, { one: "explanation", many: "explanations" })}
    </button>
  );
  return (
    <div className="grid flex-none gap-0.5 border-b px-[13px] py-1.5 text-[12.5px] leading-[18px] text-muted-foreground" data-testid="security-said">
      {assumptions.map((a, i) => (
        <div key={a.id} className="flex min-w-0 items-start gap-1.5">
          <InferredMark id={a.id} assumptions={assumptions} active focusable />
          <span className="min-w-0">
            <b className="font-medium text-foreground">{of(a.count)}:</b> {a.text}
          </span>
          {i === 0 && button}
        </div>
      ))}
      {assumptions.length === 0 && <div className="flex">{button}</div>}
      <ul id={id} hidden={!open} className="m-0 grid list-none gap-0.5 p-0 pl-6">
        {open &&
          notes.map((n) => (
            <li key={n.id} data-testid="security-note">
              <b className="font-medium text-foreground">{of(n.count)}:</b> {n.text}
            </li>
          ))}
      </ul>
    </div>
  );
}

/** FILES_SHOWN bounds the files named per cause; the rest is a number. */
const FILES_SHOWN = 8;

/** LowCount says above the rows that files which could not be read may make
 * the count too low. */
export function LowCount({ kind }: { kind: KindHead }) {
  const low = lowCount(kind);
  return low === null ? null : (
    <p className="m-0 flex-none border-b px-[13px] py-1.5 text-[12.5px] leading-[18px]" data-testid="security-low">
      {low}{" "}
      <a href="#/unread" className={TEXT_BUTTON}>
        Couldn&apos;t read
      </a>
    </p>
  );
}

/** WhatWasRead says in the last line which files were not searched to the
 * end: closed a few words, open one sentence per cause with its files. */
export function WhatWasRead({ kind, says = "Some files were not searched in full." }: { kind: KindHead; says?: string }) {
  const [open, setOpen] = useFold("security:read", { remember: false });
  const id = useId();
  if (kind.leftOut.length === 0) return null;
  return (
    <>
      <span className="ml-auto">
        {says}{" "}
        <button type="button" aria-expanded={open} aria-controls={id} className={TEXT_BUTTON} onClick={() => { setOpen(!open); }} data-testid="security-read-toggle">
          {open ? "Hide" : "Show"}
        </button>
      </span>
      <ul id={id} hidden={!open} className="order-first m-0 grid max-h-[180px] w-full list-none gap-1 overflow-auto p-0 pb-1.5" data-testid="security-read">
        {open &&
          kind.leftOut.map((l) => (
            <li key={l.cause}>
              {l.text}
              <span className="block font-mono text-xs empty:hidden [overflow-wrap:anywhere]">
                {l.files.slice(0, FILES_SHOWN).join(", ")}
                {l.files.length > FILES_SHOWN && ` and ${formatCount(l.files.length - FILES_SHOWN)} more`}
              </span>
            </li>
          ))}
      </ul>
    </>
  );
}

/** EntryChip names the entry whose rows are shown, and shows all again. */
export function EntryChip({ entry, onClear }: { entry: FirstEntry; onClear: () => void }) {
  return (
    <button type="button" className={cn(chipClass(true), "max-w-[340px] min-w-0 flex-initial")} title={`${entry.title}. Show all rows.`} onClick={onClear} data-testid="security-entry-chip">
      <span className="min-w-0 truncate">{entry.title}</span>
      <span aria-hidden="true">×</span>
      <span className="sr-only">Show all rows</span>
    </button>
  );
}

/** NoRows is an empty table: a filter that keeps nothing says so and can be
 * taken back; without a row it says what was read. */
export function NoRows({ text, onClear, action = "Clear filter" }: { text: string; onClear?: (() => void) | undefined; action?: string }) {
  return (
    <p className="m-0 px-[13px] py-4 text-[13px] text-muted-foreground" data-testid="security-no-rows">
      {text}{" "}
      {onClear !== undefined && (
        <button type="button" className={TEXT_BUTTON} onClick={onClear}>
          {action}
        </button>
      )}
    </p>
  );
}

/** KindIcon is the marker of a kind from the one table of markers. */
export function KindIcon({ kind, className }: { kind: keyof typeof MARKERS; className?: string }) {
  const Icon = MARKERS[kind].Icon;
  return <Icon aria-hidden="true" className={cn("size-4 flex-none", className)} />;
}
