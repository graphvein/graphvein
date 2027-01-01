// The first look at a repository's decision records (T170, B1-0): how many
// there are and how they stand, the newest, the proposed, and the code most
// of them name.

import type { DecisionList, DecisionRecord, DecisionsClient } from "@/api/decisions";
import { PeekPopover } from "@/components/PeekPopover";
import { RowActions } from "@/components/RowPair";
import { MarkerIcon, MarkerLegend } from "@/components/markers/Markers";
import { useApiRequest } from "@/hooks/useApiRequest";
import { useEditor } from "@/hooks/useEditor";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { apiHash, parseApiParams } from "@/sections/api/params";
import { IdeButton } from "@/sections/api/parts";
import { LeftOut } from "@/sections/decisions/LeftOut";
import { dateOf, foldersWords, GROUP_DOT, GROUP_WORD, groupCounts, newest, proposed, titleOf } from "@/sections/decisions/model";

const SHOWN = 7;
const heading = "m-0 text-[13px] font-semibold";

function Short({ words, list, more = 0, onPick, onAll }: { words: string; list: readonly DecisionRecord[]; more?: number; onPick: (path: string) => void; onAll?: () => void }) {
  if (list.length === 0) return null;
  return (
    <section aria-label={words} className="grid min-w-0 content-start gap-0.5">
      <h2 className={cn(heading, "pb-1")}>{words}</h2>
      {list.map((r) => (
        <button key={r.path} type="button" onClick={() => { onPick(r.path); }} className="-mx-1.5 flex min-w-0 cursor-pointer items-baseline gap-2 rounded-md px-1.5 py-1 text-left text-[13px] outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring">
          {r.number !== null && <span className="flex-none font-mono text-xs text-muted-foreground">{r.number}</span>}
          <span className="min-w-0 flex-1 truncate" title={titleOf(r)}>{titleOf(r)}</span>
          <span className="flex-none text-xs text-muted-foreground tabular-nums">{dateOf(r)}</span>
        </button>
      ))}
      {more > 0 && onAll !== undefined && (
        <button type="button" onClick={onAll} className="w-fit cursor-pointer rounded-[4px] py-1 text-[13px] text-brand-text outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
          Show all {formatCount(list.length + more)}
        </button>
      )}
    </section>
  );
}

/** MostNamed lists the code that at least two records name. */
function MostNamed({ client, run }: { client: DecisionsClient; run: string }) {
  const { requestEditor } = useEditor();
  const { state } = useApiRequest(JSON.stringify(["decisions-named", run, requestEditor ?? null]), (signal) => client.named(requestEditor ?? undefined, { signal }), requestEditor === undefined);
  if (state.kind !== "ok" || state.data.ide === null) return null;
  const { ide } = state.data;
  const named = state.data.named.filter((n) => n.records > 1);
  if (named.length === 0) return null;
  const inferred = named.filter((n) => n.inferred > 0).length;
  return (
    <section aria-label="Code named by most records" className="grid max-w-[620px] min-w-0 content-start gap-0.5" data-testid="most-named">
      <div className="flex flex-wrap items-center gap-x-3 pb-1">
        <h2 className={heading}>Code named by most records</h2>
        {inferred > 0 && <MarkerLegend items={[{ kind: "assumption", count: "", text: `${formatCount(inferred)} of ${formatCount(named.length)} partly inferred`, title: "Some records name this code without its full path or address. Graphvein found one match in this repository and assumes that the record means it." }]} />}
      </div>
      {named.map((n) => (
        <div key={n.id} className="group/mrow flex min-w-0 items-center gap-2 py-0.5 text-[13px]">
          {n.kind === "route" ? (
            <a href={apiHash({ ...parseApiParams(""), sel: n.id })} className="min-w-0 flex-1 truncate rounded-[4px] font-mono text-[12.5px] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring" title={n.label}>{n.label}</a>
          ) : (
            <span className="min-w-0 flex-1 truncate font-mono text-[12.5px]" title={n.label}>{n.label}</span>
          )}
          <span className="flex w-[18px] flex-none">{n.inferred > 0 && <MarkerIcon focusable hit={{ kind: "assumption", text: `Inferred for ${formatCount(n.inferred)} of these ${formatCount(n.records)} records: ${n.inferred === 1 ? "it names" : "they name"} this code without its full path or address.` }} />}</span>
          <span className="flex-none text-xs text-muted-foreground tabular-nums">{formatCount(n.records)} records</span>
          <RowActions>
            <PeekPopover id={n.id} of={n.label} />
            <IdeButton ide={n.ide} status={ide} place={`${n.file}:${String(n.line ?? "")}`} />
          </RowActions>
        </div>
      ))}
    </section>
  );
}

export function FirstLook({ d, client, run, onPick, onProposed }: { d: DecisionList; client: DecisionsClient; run: string; onPick: (path: string) => void; onProposed: () => void }) {
  const total = d.records.length;
  const open = proposed(d.records);
  return (
    <div className="grid min-h-0 grid-cols-[minmax(0,1fr)] content-start gap-6 overflow-y-auto px-6 py-5" data-testid="first-look">
      <section aria-label="Decision records" className="grid gap-2.5">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <b className="text-[30px] leading-none font-semibold tabular-nums">{formatCount(total)}</b>
          <span className="min-w-0 text-[14px] [overflow-wrap:anywhere]" title={d.folders.map((f) => f.folder).join("\n")}>
            {total === 1 ? "record" : "records"} in {foldersWords(d.folders)}
          </span>
        </div>
        <div aria-hidden="true" className="flex h-2.5 overflow-hidden rounded-full bg-muted" data-testid="status-bar">
          {groupCounts(d.records).map(([g, n]) => (
            <span key={g} title={`${GROUP_WORD[g]}: ${formatCount(n)}`} className={cn(GROUP_DOT[g], "min-w-[3px]", g === "not_read" && "rounded-r-full")} style={{ width: `${String((n / total) * 100)}%` }} />
          ))}
        </div>
        <LeftOut d={d} client={client} run={run} />
      </section>
      <div className="grid grid-cols-2 gap-7 max-[1100px]:grid-cols-1">
        <Short words="Newest" list={newest(d.records, SHOWN)} onPick={onPick} />
        <Short words="Proposed" list={open.slice(0, SHOWN)} more={open.length - SHOWN} onPick={onPick} onAll={onProposed} />
      </div>
      <MostNamed client={client} run={run} />
    </div>
  );
}
