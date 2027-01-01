// "Decisions" (T170, B1): the decision records of the repository as a list,
// with the first look or the chosen record beside it, each scrolling on its
// own. Everything shown is what a file states (claim contract
// decision-records); a status without one agreed meaning is shown as it is
// written and never sorted under one. The row of the title leaves room for
// further kinds of decisions beside the records.

import { ChevronRight, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";

import { httpDecisionsClient, type DecisionList, type DecisionRecord, type DecisionsClient } from "@/api/decisions";
import type { ExportClient } from "@/api/export";
import type { QuestionsClient } from "@/api/questions";
import type { SourceClient } from "@/api/source";
import { DeclaredMark } from "@/components/DeclaredLink";
import { ExportButton } from "@/components/export/ExportButton";
import { MarkerIcon, Tip } from "@/components/markers/Markers";
import { Skeleton } from "@/components/ui/skeleton";
import { TooltipProvider } from "@/components/ui/tooltip";
import { VirtualList } from "@/components/VirtualList";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";
import type { StatusView } from "@/hooks/useStatus";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { counted } from "@/lib/words";
import { replaceHash, useHash } from "@/router";
import { Highlight } from "@/sections/api/parts";
import { FirstLook } from "@/sections/decisions/FirstLook";
import { FolderQuestion } from "@/sections/decisions/FolderQuestion";
import { codeNamed, codeNamedTitle, commonGroup, dateOf, dateTitle, decisionsHash, declaredFolders, declaredTitle, GROUP_DOT, GROUP_WORD, groupCounts, groupOf, groupTitle, listItems, parseDecisionParams, refTitle, rowWords, statusTitle, statusWords, titleOf, withoutStatus, type DecisionParams, type Group, type Item } from "@/sections/decisions/model";
import { LeftOut } from "@/sections/decisions/LeftOut";
import { RecordView } from "@/sections/decisions/RecordView";

const ROW = 46;
const HEADER = 32;
const optionId = (key: string) => `decision-${encodeURIComponent(key)}`;

/** Row is a record: its title, then its dot with only what the header does
 * not say already. The status in full is in the tooltip and on its page. */
function Row({ r, d, q, common, selected }: { r: DecisionRecord; d: DecisionList; q: string; common: Group | null; selected: boolean }) {
  const n = codeNamed(r);
  const by = r.replaced_by[0];
  const words = by !== undefined ? `Replaced by ${refTitle(by, d.records)}` : rowWords(r, common);
  // A search in the statuses shows what it found.
  const hit = by === undefined && q.trim() !== "" && statusWords(r).toLowerCase().includes(q.trim().toLowerCase());
  const shown = hit ? statusWords(r) : words;
  const status = by === undefined ? statusTitle(r, d.reasons) : `The file itself states: ${statusWords(r)}`;
  const date = dateOf(r);
  return (
    <div className={cn("group/mrow grid h-full cursor-pointer content-center border-b px-3 text-[13px]", selected ? "bg-brand-soft shadow-[inset_3px_0_0_hsl(var(--brand))]" : "hover:bg-accent")} data-testid="decision-row">
      <span className="flex min-w-0 items-center gap-2">
        <Tip content={`${GROUP_WORD[groupOf(r)]}\n${status}`}>
          <span className="-mx-1 grid size-4 flex-none place-items-center" data-testid="row-dot">
            <span aria-hidden="true" className={cn("size-2 rounded-full", GROUP_DOT[groupOf(r)])} />
          </span>
        </Tip>
        {r.number !== null && <span className="flex-none font-mono text-xs text-muted-foreground tabular-nums">{r.number}</span>}
        <b className="min-w-0 flex-1 truncate font-medium" title={titleOf(r)}>
          <Highlight text={titleOf(r)} query={q.trim()} />
        </b>
        <span className="flex h-[18px] w-9 flex-none items-center justify-end text-xs text-muted-foreground tabular-nums">
          {n > 0 && (
            <>
              <MarkerIcon hit={{ kind: "names_code", text: codeNamedTitle(n) }} active={selected} />
              {n}
            </>
          )}
        </span>
      </span>
      {(date !== "" || shown !== null || r.status.declared !== null) && (
        <span className="flex h-[18px] min-w-0 items-center gap-1.5 pl-4 text-xs text-muted-foreground" data-testid="row-status">
          {date !== "" && (
            <span className={cn("tabular-nums", r.date.day === null ? "max-w-[45%] truncate" : "flex-none")} title={dateTitle(r, d.reasons)}>
              {date}
            </span>
          )}
          {date !== "" && shown !== null && <span aria-hidden="true">·</span>}
          {shown !== null && (
            <span className="min-w-0 truncate" title={status}>
              <Highlight text={shown} query={q.trim()} />
            </span>
          )}
          {r.status.declared !== null && <MarkerIcon hit={{ kind: "declared", text: `Declared by you. ${declaredTitle(r.status.declared)}` }} active={selected} />}
        </span>
      )}
    </div>
  );
}

const chip = (on: boolean) =>
  cn("inline-flex h-7 flex-none cursor-pointer items-center gap-1.5 rounded-full border px-2.5 text-[12.5px] whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring", on ? "border-brand bg-brand text-brand-foreground" : "hover:bg-accent");

/** Filters are the list's header and its legend: each dot with its word and
 * the number of records, once. */
function Filters({ records, group, onGroup }: { records: readonly DecisionRecord[]; group: Group | null; onGroup: (g: Group | null) => void }) {
  return (
    <div role="group" aria-label="Status" className="flex flex-wrap gap-1.5">
      <button type="button" aria-pressed={group === null} className={chip(group === null)} onClick={() => { onGroup(null); }}>
        All <b className="font-semibold tabular-nums">{formatCount(records.length)}</b>
      </button>
      {groupCounts(records).map(([g, n]) => (
        <Tip key={g} content={groupTitle(g, records)}>
          <button type="button" aria-pressed={group === g} className={chip(group === g)} onClick={() => { onGroup(group === g ? null : g); }}>
            <span aria-hidden="true" className={cn("size-2 rounded-full", GROUP_DOT[g], group === g && "ring-1 ring-brand-foreground")} />
            {GROUP_WORD[g]} <b className="font-semibold tabular-nums">{formatCount(n)}</b>
          </button>
        </Tip>
      ))}
    </div>
  );
}

const RECORDS = { one: "record", many: "records" };

const heading = <h1 className="m-0 text-[22px] leading-tight font-semibold tracking-[-0.01em]">Decisions</h1>;

const NOT_KNOWN: Record<string, string> = {
  not_indexed: "This repository is not indexed yet.",
  before_pass: "The last index run was made by a version of Graphvein that did not read decision records. Re-index to see them.",
  external_indexer: "This index was made by another indexer, which gives no decision records.",
};

export interface DecisionsSectionProps {
  status: StatusView;
  client?: DecisionsClient | undefined;
  questions?: QuestionsClient | undefined;
  source?: SourceClient | undefined;
  exports?: ExportClient | undefined;
}

export function DecisionsSection({ status, client = httpDecisionsClient, questions, source, exports }: DecisionsSectionProps) {
  const params = parseDecisionParams(useHash());
  const { requestEditor } = useEditor();
  const run = status.kind === "ok" ? (status.status.index.last_run?.finished_at ?? "none") : null;
  const scope = status.kind === "ok" ? status.status.repository : "";
  const request = useApiRequest(run === null ? null : JSON.stringify(["decisions", scope, run, requestEditor ?? null]), (signal) => client.list(withEditor(requestEditor), { signal }), requestEditor === undefined);
  // A new editor or a new run changes the answer, not the page.
  const state = useKept(request.state, scope);

  if (state.kind === "failed") {
    return (
      <div className="grid gap-2">
        {heading}
        <p className="m-0 text-[13px] text-destructive">
          The records could not be loaded: {state.error.message}{" "}
          <button type="button" className="cursor-pointer text-brand-text hover:underline" onClick={request.retry}>Try again</button>
        </p>
      </div>
    );
  }
  if (state.kind !== "ok") {
    return (
      <div className="flex min-h-0 flex-1 flex-col gap-3" aria-busy="true">
        {heading}
        <Skeleton className="h-8 w-[560px] max-w-full" />
        <Skeleton className="min-h-0 flex-1" />
      </div>
    );
  }
  const d = state.data;
  if (!d.known || d.records.length === 0 || d.ide === null) {
    return (
      <div className="grid max-w-[640px] gap-2" data-testid="no-records">
        {heading}
        <p className="m-0 text-[14px] leading-relaxed">
          {d.known ? d.leftOutTotal > 0 ? "No decision records listed." : "No decision records found. Graphvein looks for records in folders such as docs/adr, docs/decisions and docs/rfcs." : (NOT_KNOWN[d.reason ?? ""] ?? "Whether this repository has decision records is not known: the version of its index cannot be read. Re-index to see them.")}
        </p>
        {d.known && <LeftOut d={d} client={client} run={run ?? "none"} />}
      </div>
    );
  }
  return (
    <TooltipProvider delayDuration={200}>
      <Loaded d={d} ide={d.ide} params={params} run={run ?? "none"} scope={scope} client={client} questions={questions} source={source} exports={exports} />
    </TooltipProvider>
  );
}

function Loaded({ d, ide, params, run, scope, client, questions, source, exports }: { d: DecisionList; ide: NonNullable<DecisionList["ide"]>; params: DecisionParams; run: string; scope: string; client: DecisionsClient; questions?: QuestionsClient | undefined; source?: SourceClient | undefined; exports?: ExportClient | undefined }) {
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  const search = useRef<HTMLInputElement>(null);
  const { sel, group, q } = params;
  const items = useMemo(() => listItems(d, { group, q, closed }), [d, group, q, closed]);
  const record = sel === null ? undefined : d.records.find((r) => r.path === sel);

  const update = useCallback((p: Partial<DecisionParams>) => {
    replaceHash(decisionsHash({ ...parseDecisionParams(window.location.hash), ...p }));
  }, []);
  const pick = useCallback((path: string) => {
    update({ sel: path });
  }, [update]);
  // A record another one leads to may be outside the filter: it is shown, and
  // the list keeps what was asked for.
  const toggle = (folder: string, close: boolean) => {
    setClosed((c) => {
      const next = new Set(c);
      if (close) next.add(folder);
      else next.delete(folder);
      return next;
    });
  };

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
      const t = e.target;
      const typing = t instanceof HTMLElement && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
      if (e.key === "/" && !typing && search.current !== null) {
        e.preventDefault();
        search.current.focus();
      } else if (e.key === "Escape" && !typing) update({ sel: null });
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
    };
  }, [update]);

  // Left closes the folder of the chosen record, right opens every folder:
  // the headings are not in the list's own order of rows.
  const onListKey = (e: KeyboardEvent) => {
    if (d.folders.length < 2) return;
    if (e.key === "ArrowLeft" && record !== undefined) toggle(record.folder, true);
    else if (e.key === "ArrowRight" && closed.size > 0) setClosed(new Set());
    else return;
    e.preventDefault();
  };

  const common = useMemo(() => commonGroup(d.records), [d]);
  // A closed folder hides rows, and is no filter.
  const kept = useMemo(() => (group === null && q.trim() === "" ? null : listItems(d, { group, q, closed: new Set() }).flatMap((i) => (i.kind === "row" ? [i.record.path] : []))), [d, group, q]);
  const ask = withoutStatus(d);
  const declared = declaredFolders(d.records);
  const declaredRecords = declared.reduce((n, f) => n + f.records, 0);
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3" data-testid="decisions-page">
      <div className="flex min-h-7 flex-none flex-wrap items-center gap-x-5 gap-y-1.5">
        {heading}
        {ask !== null ? (
          <FolderQuestion key={`${scope}:${ask.folder}`} folder={ask} scope={scope} client={questions} />
        ) : (
          declared[0] !== undefined && (
            <span className="inline-flex min-w-0 flex-wrap items-center gap-x-1.5 text-[13px] text-muted-foreground" data-testid="declared-folders">
              <span>
                {declaredRecords === 1 ? "1 record" : `${formatCount(declaredRecords)} records`} in <code className="font-mono text-[12.5px]">{declared.map((f) => f.folder).join(", ")}</code> {declaredRecords === 1 ? "counts" : "count"} as accepted ·
              </span>
              <DeclaredMark title={declared.map(declaredTitle).join("\n")} />
            </span>
          )
        )}
        <span className="ml-auto flex">
          <ExportButton
            workbook="decisions"
            title="Export decision records"
            all={`All ${counted(d.records.length, RECORDS)}`}
            shown={kept === null ? null : { label: `The ${counted(kept.length, RECORDS)} shown`, rows: { records: kept } }}
            client={exports}
          />
        </span>
      </div>
      <div className="flex flex-none flex-wrap items-center gap-x-3 gap-y-2">
        <label className="flex h-8 w-[300px] items-center gap-2 rounded-md border border-input px-2.5 text-[13px] focus-within:ring-2 focus-within:ring-ring">
          <Search aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />
          <input
            ref={search}
            type="search"
            aria-label="Search titles and statuses"
            placeholder="Search titles and statuses"
            value={q}
            onChange={(e) => { update({ q: e.target.value }); }}
            onKeyDown={(e) => {
              if (e.key !== "ArrowDown") return;
              e.preventDefault();
              document.querySelector<HTMLElement>('[data-decisions-list] [role="listbox"]')?.focus();
            }}
            className="min-w-0 flex-1 bg-transparent outline-none"
          />
        </label>
        <Filters records={d.records} group={group} onGroup={(g) => { update({ group: g }); }} />
      </div>
      <div className="grid min-h-[320px] flex-1 grid-cols-[minmax(360px,42%)_minmax(0,1fr)] grid-rows-[minmax(0,1fr)] overflow-hidden rounded-xl border bg-card max-[1000px]:grid-cols-[320px_minmax(0,1fr)]" data-testid="decisions-split">
        <div className="flex min-h-0 min-w-0 flex-col border-r" data-decisions-list="" onKeyDown={onListKey}>
          <VirtualList<Item>
            items={items}
            rowHeight={ROW}
            headerHeight={HEADER}
            selectedKey={record?.path ?? null}
            onSelect={pick}
            optionId={optionId}
            optionLabel={(i) => (i.kind === "header" ? i.folder : `${i.record.number ?? ""} ${titleOf(i.record)}, ${groupOf(i.record) === "replaced" ? "Replaced, " : ""}${statusWords(i.record)}`.trim())}
            ariaLabel="Decision records"
            className="focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
            renderRow={(i, on) => (i.kind === "row" ? <Row r={i.record} d={d} q={q} common={common} selected={on} /> : null)}
            renderHeader={(i) =>
              i.kind === "header" ? (
                <button type="button" tabIndex={-1} onClick={() => { toggle(i.folder, !i.closed); }} title={i.closed ? "Open this folder" : "Close this folder"} className="pointer-events-auto flex h-full w-full cursor-pointer items-center gap-1.5 border-b bg-muted px-2 text-left" data-testid="decision-folder">
                  <ChevronRight className={cn("size-3.5 flex-none", !i.closed && "rotate-90")} />
                  <span className="min-w-0 flex-1 truncate font-mono text-xs">{i.folder}</span>
                  <span className="flex-none text-xs text-muted-foreground tabular-nums">{i.shown === i.records ? formatCount(i.records) : `${formatCount(i.shown)} of ${formatCount(i.records)}`}</span>
                </button>
              ) : null
            }
            empty={<p className="m-0 px-3 py-4 text-[13px] text-muted-foreground">No record matches.</p>}
          />
        </div>
        {record !== undefined ? (
          <RecordView key={record.path} r={record} records={d.records} reasons={d.reasons} ide={ide} client={client} source={source} run={run} onPick={pick} onClose={() => { update({ sel: null }); }} />
        ) : (
          <FirstLook d={d} client={client} run={run} onPick={pick} onProposed={() => { update({ group: "proposed" }); }} />
        )}
      </div>
    </div>
  );
}
