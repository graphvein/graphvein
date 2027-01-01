// What a statement of the agent's page refers to: one row per reference, and
// the code or the lines of the document behind the chosen one. The server
// chose every line shown here from the stored page; nothing in a page's text
// leads to a request.

import { Box, Braces, Cable, Database, EyeOff, FileText, Globe, Route, SquareTerminal, X, type LucideIcon } from "lucide-react";
import { useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { GONE, CURRENT, type OverviewPage, type PageDocument, type PageRef, type PageStatement } from "@/api/overviewPage";
import type { SourceClient } from "@/api/source";
import { CodePeek } from "@/components/CodePeek";
import { RowActions } from "@/components/RowPair";
import { MarkerIcon } from "@/components/markers/Markers";
import { PathTail } from "@/components/PathTail";
import { cn } from "@/lib/utils";
import { counted } from "@/lib/words";
import { IdeButton } from "@/sections/api/parts";

export const REFERENCE = { one: "reference", many: "references" };

/** The kinds of references the server names, with their word and icon. */
const KINDS: Partial<Record<string, { word: string; Icon: LucideIcon }>> = {
  part: { word: "part", Icon: Box },
  link: { word: "connection", Icon: Cable },
  route: { word: "route", Icon: Route },
  command: { word: "command", Icon: SquareTerminal },
  table: { word: "table", Icon: Database },
  outside: { word: "outside system", Icon: Globe },
  code: { word: "code", Icon: Braces },
  not_read: { word: "not read", Icon: EyeOff },
  document: { word: "document", Icon: FileText },
};

/** refWord says what a reference is; a kind this UI does not know keeps the
 * server's word. */
export function refWord(r: PageRef): string {
  return r.word ?? KINDS[r.kind]?.word ?? r.kind.replaceAll("_", " ");
}

/** refName is the name a row shows: a document's file name, since its path
 * stands below. */
function refName(r: PageRef): string {
  return r.kind === "document" ? (r.name.split("/").pop() ?? r.name) : r.name;
}

/** The lines of context a reference's code is first asked for with: they
 * fill the panel, so that nobody has to ask for more to read a function. */
const CONTEXT = 24;

interface RowProps {
  r: PageRef;
  ide: OverviewPage["ide"];
  on: boolean;
  tabStop: boolean;
  onPick: () => void;
  register: (el: HTMLButtonElement | null) => void;
}

function Row({ r, ide, on, tabStop, onPick, register }: RowProps) {
  const Icon = KINDS[r.kind]?.Icon ?? Braces;
  const gone = r.state === GONE;
  return (
    <li className={cn("group/mrow flex min-w-0 items-center gap-1 rounded-md pr-1", on ? "bg-brand-soft" : "hover:bg-accent")} data-testid="reference" data-state={r.state}>
      <button type="button" ref={register} tabIndex={tabStop ? 0 : -1} aria-current={on} onClick={onPick} className="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset">
        <Icon aria-hidden="true" className="size-4 flex-none text-muted-foreground" />
        <span className="grid min-w-0 flex-1">
          <span className="flex min-w-0 items-baseline gap-2">
            <b className={cn("min-w-0 truncate font-mono text-[12.5px] font-semibold", gone && "text-muted-foreground")}>{refName(r)}</b>
            <span className="flex-none text-xs text-muted-foreground">{refWord(r)}</span>
          </span>
          {r.file !== null && (r.line !== null ? <PathTail file={r.file} line={r.line} className="text-xs text-muted-foreground" /> : <span className="truncate font-mono text-xs text-muted-foreground">{r.file}</span>)}
        </span>
      </button>
      {r.state !== CURRENT && r.reason !== null && <MarkerIcon hit={{ kind: "agent_text_changed", text: r.reason }} active={on} focusable />}
      {r.file !== null && !gone && (
        <RowActions active={on}>
          <IdeButton ide={r.ide} status={ide} place={`${r.file}:${String(r.line ?? 1)}`} />
        </RowActions>
      )}
    </li>
  );
}

/** ReferenceList is the rows. Up and Down move between them and choose. */
function ReferenceList({ refs, ide, chosen, onChoose, className }: { refs: readonly PageRef[]; ide: OverviewPage["ide"]; chosen: number | null; onChoose: (i: number) => void; className?: string }) {
  const rows = useRef<(HTMLButtonElement | null)[]>([]);
  const onKeyDown = (event: KeyboardEvent<HTMLUListElement>) => {
    const step = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (step === 0) return;
    event.preventDefault();
    const from = rows.current.findIndex((el) => el === document.activeElement);
    const next = Math.max(0, Math.min(refs.length - 1, (from === -1 ? (chosen ?? 0) : from) + step));
    if (next !== chosen) onChoose(next);
    rows.current[next]?.focus();
  };
  return (
    <ul onKeyDown={onKeyDown} className={cn("m-0 grid flex-none list-none gap-px p-0", className)}>
      {refs.map((r, i) => (
        <Row
          key={i}
          r={r}
          ide={ide}
          on={i === chosen}
          tabStop={i === (chosen ?? 0)}
          onPick={() => {
            onChoose(i);
          }}
          register={(el) => {
            rows.current[i] = el;
          }}
        />
      ))}
    </ul>
  );
}

/** DocumentLines shows lines of a document as characters: Markdown, HTML and
 * addresses in it are not interpreted. */
function DocumentLines({ d }: { d: PageDocument }) {
  return (
    <div tabIndex={0} role="region" aria-label={`Lines ${String(d.first_line)} to ${String(d.first_line + d.lines.length - 1)} of ${d.file}`} className="min-h-0 flex-1 overflow-auto rounded-md border bg-code-bg py-1 font-mono text-[12px] leading-[19px] outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset" data-testid="document-lines">
      {d.lines.map((t, i) => (
        <div key={i} className="grid grid-cols-[46px_minmax(0,1fr)] pr-2.5">
          <span aria-hidden="true" className="pr-2.5 text-right text-muted-foreground select-none">
            {d.first_line + i}
          </span>
          <span className="min-w-0 [overflow-wrap:anywhere] whitespace-pre-wrap">{t === "" ? " " : t}</span>
        </div>
      ))}
    </div>
  );
}

/** withoutCode says why a reference has no lines to show. */
export function withoutCode(r: PageRef, ide: OverviewPage["ide"]): string {
  if (r.state !== CURRENT && r.reason !== null) return r.reason;
  switch (r.kind) {
    case "document":
      return ide.available ? "Graphvein cannot show the lines of this document." : "The files of this repository are not on this computer, so the document is not shown.";
    case "link":
      return "This connection between two parts has no single line of code. Architecture shows the calls behind it.";
    case "not_read":
      return "Graphvein does not read this. Couldn't read lists what it left out.";
  }
  return `Graphvein has no single line of code for this ${refWord(r)}.`;
}

/** ReferenceCode is the code or the lines behind one reference. */
function ReferenceCode({ r, page, source }: { r: PageRef; page: OverviewPage; source?: SourceClient | undefined }) {
  const run = page.index?.finished_at ?? "none";
  const lines = r.document === null ? undefined : page.documents[r.document];
  if (lines !== undefined) return <DocumentLines d={lines} />;
  // Code that is gone has no node; code that changed is shown as it is now.
  if (r.node !== null) return <CodePeek key={`${r.node}\n${run}`} id={r.node} client={source} expectedRun={run} bare startContext={CONTEXT} className="min-h-0 flex-1 bg-transparent [&>[role=note]]:mx-0 [&>[role=note]]:mt-0 [&>[role=note]]:mb-2" />;
  return (
    <p className="m-0 rounded-md border bg-code-bg px-3 py-2.5 text-[13px] text-muted-foreground" data-testid="reference-without-code">
      {withoutCode(r, page.ide)}
    </p>
  );
}

/** ReferenceFacts is what Graphvein reads about a reference. It stands below
 * the code, so that the code stays where it is when another one is chosen. */
function ReferenceFacts({ r }: { r: PageRef }) {
  if (r.facts.length === 0) return null;
  return (
    <p className="m-0 flex-none text-xs text-muted-foreground [overflow-wrap:anywhere]" data-testid="reference-facts">
      {r.facts.join(" · ")}
    </p>
  );
}

export interface ReferencesProps {
  page: OverviewPage;
  statement: PageStatement;
  /** The element id the statement's number controls. */
  id: string;
  source?: SourceClient | undefined;
}

/** SideReferences is the panel beside the statements: the references above,
 * the code of the chosen one below. */
export function SideReferences({ page, statement, id, source, onClose }: ReferencesProps & { onClose: () => void }): ReactNode {
  const [chosen, setChosen] = useState(0);
  const at = Math.min(chosen, statement.refs.length - 1);
  const r = statement.refs[at];
  return (
    <aside id={id} aria-label="References" className="flex min-h-0 min-w-0 flex-col gap-2 rounded-xl border bg-card p-3" data-testid="references">
      <div className="flex flex-none items-center">
        <h2 className="m-0 flex-1 text-[13px] font-semibold">{counted(statement.refs.length, REFERENCE)}</h2>
        <button type="button" aria-label="Close" onClick={onClose} className="rounded p-1 text-muted-foreground outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring">
          <X aria-hidden="true" className="size-4" />
        </button>
      </div>
      <ReferenceList refs={statement.refs} ide={page.ide} chosen={at} onChoose={setChosen} />
      {r !== undefined && <ReferenceCode r={r} page={page} source={source} />}
      {r !== undefined && <ReferenceFacts r={r} />}
    </aside>
  );
}

/** ReferencesBelow is the list under a statement in a narrow window. The
 * code opens under the list when a row is chosen, at once for a single
 * reference. */
export function ReferencesBelow({ page, statement, id, source }: ReferencesProps): ReactNode {
  const [chosen, setChosen] = useState<number | null>(statement.refs.length === 1 ? 0 : null);
  const r = chosen === null ? undefined : statement.refs[chosen];
  return (
    <div id={id} role="group" aria-label="References" className="ml-7 grid gap-1 rounded-lg border p-1" data-testid="references">
      <ReferenceList refs={statement.refs} ide={page.ide} chosen={chosen} onChoose={setChosen} />
      {r !== undefined && (
        <div className="flex max-h-[320px] min-h-0 flex-col gap-1.5">
          <ReferenceCode r={r} page={page} source={source} />
          <ReferenceFacts r={r} />
        </div>
      )}
    </div>
  );
}
