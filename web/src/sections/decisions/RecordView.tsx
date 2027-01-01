// One decision record (T170, B1-1, B1-4, B1-5): what the file states about
// itself, the code it names, then its text. The head stays in place, the
// rest scrolls.

import { Box, ChevronRight, FileText, Route as RouteIcon, X, type LucideIcon } from "lucide-react";
import { useCallback, useState } from "react";

import type { DecisionDetail, DecisionRecord, DecisionsClient, Mention, MentionTarget, RecordRef } from "@/api/decisions";
import type { IdeStatus } from "@/api/endpoints";
import { httpSourceClient, type SourceClient } from "@/api/source";
import { PeekPopover } from "@/components/PeekPopover";
import { CodePeek } from "@/components/CodePeek";
import { DeclaredMark } from "@/components/DeclaredLink";
import { RowActions } from "@/components/RowPair";
import { useFold } from "@/components/fold";
import { MarkerIcon } from "@/components/markers/Markers";
import { Skeleton } from "@/components/ui/skeleton";
import { useApiRequest } from "@/hooks/useApiRequest";
import { useEditor } from "@/hooks/useEditor";
import { MARKERS } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { apiHash, parseApiParams } from "@/sections/api/params";
import { IdeButton } from "@/sections/api/parts";
import { RecordText, type Opener } from "@/sections/decisions/RecordText";
import { dateOf, dateTitle, declaredTitle, GROUP_DOT, groupOf, refTitle, shownText, statusTitle, statusWords, titleOf } from "@/sections/decisions/model";
import { formatCount } from "@/lib/count";

const KIND: Record<string, { Icon: LucideIcon; word: string }> = { file: { Icon: FileText, word: "File" }, route: { Icon: RouteIcon, word: "Route" }, service: { Icon: Box, word: "Service" } };

const textButton = "w-fit cursor-pointer rounded-[4px] text-left text-brand-text outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring";

interface Named {
  kind: string;
  target: MentionTarget;
  mention: Mention;
}

/** namedCode lists each file, route and service once. A name that is stated
 * and also inferred counts as stated. */
function namedCode(mentions: readonly Mention[]): Named[] {
  const out = new Map<string, Named>();
  for (const m of mentions) {
    if (m.kind === "record") continue;
    for (const t of m.targets) {
      const before = out.get(t.id);
      if (before === undefined || (before.mention.provenance !== "fact" && m.provenance === "fact")) out.set(t.id, { kind: m.kind, target: t, mention: m });
    }
  }
  return [...out.values()];
}

function notFound(mentions: readonly Mention[]): Mention[] {
  const missing = new Map<string, Mention>();
  for (const m of mentions) if (m.targets.length === 0 && m.reason !== null && !missing.has(m.written)) missing.set(m.written, m);
  return [...missing.values()];
}

const Assumption = MARKERS.assumption.Icon;

/** assumed counts the names that rest on each assumption: its sentence stands
 * once above the list, a row carries the marker. */
function assumed(code: readonly Named[]): [string, number][] {
  const n = new Map<string, number>();
  for (const c of code) if (c.mention.assumption !== null) n.set(c.mention.assumption, (n.get(c.mention.assumption) ?? 0) + 1);
  return [...n].sort();
}

/** byReason groups the names that were not found: one sentence for all names
 * it holds for. */
function byReason(missing: readonly Mention[]): [string, Mention[]][] {
  const out = new Map<string, Mention[]>();
  for (const m of missing) out.set(m.reason ?? "", [...(out.get(m.reason ?? "") ?? []), m]);
  return [...out];
}

/** namesWords is the closed line: "Names 7 files", "Names 2 files, 1 route". */
function namesWords(code: readonly Named[]): string {
  const parts = Object.entries(KIND).flatMap(([kind, k]) => {
    const n = code.filter((c) => c.kind === kind).length;
    return n === 0 ? [] : [`${formatCount(n)} ${k.word.toLowerCase()}${n === 1 ? "" : "s"}`];
  });
  return `Names ${parts.join(", ")}`;
}

function NamedRow({ n, status, assumptions, onPeek }: { n: Named; status: IdeStatus; assumptions: Record<string, string>; onPeek: (id: string) => void }) {
  const kind = KIND[n.kind] ?? { Icon: FileText, word: n.kind };
  const { target: t, mention: m } = n;
  const why = m.assumption === null ? undefined : assumptions[m.assumption];
  const name = cn(textButton, "min-w-0 truncate font-mono text-[12.5px] text-foreground");
  const title = `${kind.word}, named in line ${String(m.line)}`;
  return (
    <li className="group/mrow flex h-7 min-w-0 items-center gap-2 rounded-md px-2 text-[13px] hover:bg-accent" data-testid="named-code">
      <kind.Icon role="img" aria-label={kind.word} className="size-4 flex-none text-muted-foreground" />
      {n.kind === "route" ? (
        <a href={apiHash({ ...parseApiParams(""), sel: t.id })} className={name} title={title}>
          {t.label}
        </a>
      ) : (
        <button type="button" className={name} title={title} onClick={() => { onPeek(t.id); }}>
          {t.label}
        </button>
      )}
      <span className="flex-1" />
      {why !== undefined && <MarkerIcon hit={{ kind: "assumption", text: `Inferred. ${why}` }} focusable />}
      <RowActions>
        <PeekPopover id={t.id} of={t.label} />
        <IdeButton ide={t.ide} status={status} place={`${t.file}:${String(t.line ?? "")}`} />
      </RowActions>
    </li>
  );
}

/** CodeNamed is one closed line above the text, which is what the page is
 * about: what the record names, and how much of it was not found. The choice
 * to keep it open is remembered in this browser. */
function CodeNamed({ d, onPeek }: { d: DecisionDetail; onPeek: (id: string) => void }) {
  const [open, setOpen] = useFold("decisions.code");
  const code = namedCode(d.mentions);
  const missing = notFound(d.mentions);
  const cut = d.names_reason === null ? undefined : d.reasons[d.names_reason];
  if (code.length === 0 && missing.length === 0 && cut === undefined) return null;
  const first = code[0]?.target.label;
  const lost = `${formatCount(missing.length)} ${missing.length === 1 ? "name" : "names"} not found in this repository`;
  const assumptions = assumed(code);
  return (
    <section aria-label="Code this record names" className="grid max-w-[720px] grid-cols-[minmax(0,1fr)]" data-testid="code-named">
      <button type="button" aria-expanded={open} onClick={() => { setOpen(!open); }} className="-mx-1 flex h-7 min-w-0 cursor-pointer items-center gap-1.5 rounded-md px-1 text-left text-[13px] text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring" data-testid="code-line">
        <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none", open && "rotate-90")} />
        {first === undefined ? (
          <span>{missing.length > 0 ? lost : cut}</span>
        ) : (
          <>
            <span className="flex-none">{namesWords(code)} ·</span>
            <span className="min-w-0 truncate font-mono text-[12.5px]">{first}</span>
            {code.length > 1 && <span className="flex-none">and {code.length - 1} more</span>}
            {missing.length > 0 && <span className="flex-none">· {formatCount(missing.length)} not found</span>}
          </>
        )}
      </button>
      {open && (
        <div className="grid grid-cols-[minmax(0,1fr)] gap-1 rounded-lg border p-2" data-testid="code-list">
          {assumptions.map(([id, n]) => (
            <p key={id} className="m-0 flex min-w-0 items-start gap-1.5 px-2 text-[12px] leading-[18px] text-muted-foreground" data-testid="shared-assumption">
              <Assumption aria-hidden="true" className="mt-0.5 size-3.5 flex-none text-dynamic" />
              <span>
                {n} of {formatCount(code.length)} {n === 1 ? "is" : "are"} inferred: {d.assumptions[id] ?? id}
              </span>
            </p>
          ))}
          {code.length > 0 && (
            <ul className="m-0 grid list-none gap-px p-0">
              {code.map((n) => (
                <NamedRow key={n.target.id} n={n} status={d.ide} assumptions={d.assumptions} onPeek={onPeek} />
              ))}
            </ul>
          )}
          {cut !== undefined && <p className="m-0 px-2 text-[13px] text-muted-foreground">{cut}</p>}
          {missing.length > 0 && (
            <div className="grid gap-1 px-2 pt-1 text-[13px]" data-testid="names-not-found">
              <span className="font-medium">{lost}</span>
              {byReason(missing).map(([reason, list]) => (
                <div key={reason} className="grid gap-0.5">
                  <p className="m-0 text-xs text-muted-foreground">
                    {list.length === missing.length ? "" : `${formatCount(list.length)} of ${formatCount(missing.length)}: `}
                    {d.reasons[reason] ?? reason}
                  </p>
                  <ul className="m-0 grid list-none gap-px p-0">
                    {list.map((m) => (
                      <li key={m.written} className="min-w-0 py-0.5 font-mono text-[12.5px] [overflow-wrap:anywhere]" title={`Named in line ${String(m.line)}`}>{m.written}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}

const TEXT_STATE: Record<string, string> = {
  changed: "This file changed since the last index. The text is the current one.",
  missing: "This file no longer exists.",
};

function Refs({ words, refs, records, onPick }: { words: string; refs: readonly RecordRef[]; records: readonly DecisionRecord[]; onPick: (path: string) => void }) {
  if (refs.length === 0) return null;
  return (
    <p className="m-0 text-[13px]" data-testid="record-refs">
      {words}{" "}
      {refs.map((r, i) => (
        <span key={r.id}>
          {i > 0 && ", "}
          <button type="button" className={cn(textButton, "inline")} onClick={() => { onPick(r.path); }}>
            {refTitle(r, records)}
          </button>
        </span>
      ))}
    </p>
  );
}

/** RecordView shows record r; the list's answer fills the head at once, and
 * the rest follows with the record's own answer. */
export function RecordView({ r, records, reasons, ide, client, source = httpSourceClient, run, onPick, onClose }: {
  r: DecisionRecord;
  records: readonly DecisionRecord[];
  reasons: Record<string, string>;
  ide: IdeStatus;
  client: DecisionsClient;
  source?: SourceClient | undefined;
  run: string;
  onPick: (path: string) => void;
  onClose: () => void;
}) {
  const { requestEditor } = useEditor();
  const { state, retry } = useApiRequest(JSON.stringify(["decision", r.path, run, requestEditor ?? null]), (signal) => client.one(r.path, requestEditor ?? undefined, { signal }), requestEditor === undefined);
  const [peek, setPeek] = useState<string | null>(null);
  const d = state.kind === "ok" ? state.data : null;

  const open = useCallback<Opener>(
    (path) => {
      const other = records.find((x) => x.path === path);
      if (other !== undefined) return () => { onPick(other.path); };
      const file = d?.mentions.flatMap((m) => (m.kind === "file" ? m.targets : [])).find((t) => t.file === path);
      return file === undefined ? null : () => { setPeek(file.id); };
    },
    [records, d, onPick],
  );

  const declared = r.status.declared;
  const changed = d?.text?.state ?? null;
  const note = changed === null ? null : (TEXT_STATE[changed] ?? "This file cannot be read now.");
  return (
    <article aria-label={titleOf(r)} className="flex min-h-0 min-w-0 flex-col" data-testid="record">
      <header className="grid flex-none gap-1.5 border-b px-5 py-3">
        <div className="flex items-start gap-2">
          <h2 className="m-0 min-w-0 flex-1 text-[17px] leading-snug font-semibold [overflow-wrap:anywhere]">
            {r.number !== null && <span className="mr-2 font-mono text-[14px] font-normal text-muted-foreground">{r.number}</span>}
            {titleOf(r)}
          </h2>
          <IdeButton ide={r.ide} status={ide} label place={`${r.path}:1`} />
          <button type="button" onClick={onClose} aria-label="Close this record" title="Close this record (Esc)" className="grid size-6 flex-none cursor-pointer place-items-center rounded-md text-muted-foreground outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring">
            <X aria-hidden="true" className="size-4" />
          </button>
        </div>
        <div className="flex min-w-0 flex-wrap items-baseline gap-x-4 gap-y-1 text-[13px] text-muted-foreground">
          <span className="inline-flex min-w-0 items-baseline gap-1.5" title={declared === null ? statusTitle(r, reasons) : undefined} data-testid="record-status">
            <span aria-hidden="true" className={cn("size-2 flex-none rounded-full", GROUP_DOT[groupOf(r)])} />
            <span className={cn("min-w-0 text-foreground [overflow-wrap:anywhere]", r.status_group === "not_read" && "italic")}>{declared === null ? statusWords(r) : "accepted"}</span>
            {declared !== null && <DeclaredMark title={declaredTitle(declared)} className="self-center" />}
          </span>
          {dateOf(r) !== "" && <span title={dateTitle(r, reasons)}>{dateOf(r)}</span>}
          <span className="min-w-0 font-mono text-xs [overflow-wrap:anywhere]">{r.path}</span>
        </div>
        {r.status.more.map((m) => (
          <p key={m} className="m-0 text-[13px] text-muted-foreground [overflow-wrap:anywhere]">{m}</p>
        ))}
        <Refs words="Replaced by" refs={r.replaced_by} records={records} onPick={onPick} />
        <Refs words="Amended by" refs={r.amended_by} records={records} onPick={onPick} />
        <Refs words="Replaces" refs={r.replaces} records={records} onPick={onPick} />
        <Refs words="Amends" refs={r.amends} records={records} onPick={onPick} />
      </header>
      <div tabIndex={0} aria-label="Text of the record" role="region" className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] content-start gap-4 overflow-y-auto px-5 py-3.5 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset" data-testid="record-scroll">
        {state.kind === "loading" && (
          <div className="grid max-w-[720px] gap-2" aria-busy="true">
            <Skeleton className="h-28" />
            <Skeleton className="h-5 w-40" />
            <Skeleton className="h-20" />
          </div>
        )}
        {state.kind === "failed" && (
          <p className="m-0 text-[13px] text-destructive">
            The record could not be loaded: {state.error.message}{" "}
            <button type="button" className={cn(textButton, "inline")} onClick={retry}>Try again</button>
          </p>
        )}
        {d !== null && (
          <>
            {note !== null && <p className="m-0 max-w-[720px] text-[13px] font-medium" data-testid="record-note">{note}</p>}
            <CodeNamed d={d} onPeek={setPeek} />
            {d.text !== null && d.text.text !== "" && <RecordText path={r.path} text={d.text.state === null ? shownText(r, d.text.text) : d.text.text} open={open} />}
            {d.text === null && <p className="m-0 text-[13px] text-muted-foreground">The files of this repository are not on this machine, so the text is not shown.</p>}
            {d.text?.truncated === true && <p className="m-0 text-[13px] text-muted-foreground">The file is longer than 1 MiB. Open it in your editor to read the rest.</p>}
          </>
        )}
      </div>
      {peek !== null && (
        <div className="flex max-h-[45%] min-h-0 flex-none flex-col overflow-auto border-t p-2" data-testid="record-peek">
          <CodePeek id={peek} client={source} onClose={() => { setPeek(null); }} />
        </div>
      )}
    </article>
  );
}
