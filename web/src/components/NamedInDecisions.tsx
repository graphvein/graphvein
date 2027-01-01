// The closed line "Named in 2 decisions" (T170, B4) on the page of a route or
// a file: the decision records that name it. Nothing stands there when none
// does, or when the index does not say.

import { createContext, useContext } from "react";

import { httpDecisionsClient, type DecisionsClient } from "@/api/decisions";
import { RowActions } from "@/components/RowPair";
import { SideIcon, SideSection } from "@/components/SideSection";
import { useApiRequest } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { IdeButton } from "@/sections/api/parts";
import { decisionsHash, GROUP_DOT, GROUP_WORD, groupOf, statusTitle, titleOf } from "@/sections/decisions/model";

/** DecisionsClientContext replaces the request in tests. */
export const DecisionsClientContext = createContext<DecisionsClient>(httpDecisionsClient);

/** NamedInDecisions shows the records that name a file (its path) or a node
 * (its identity). run is the index run the page shows. */
export function NamedInDecisions({ name, run }: { name: string; run: string }) {
  const client = useContext(DecisionsClientContext);
  const { requestEditor } = useEditor();
  const { state } = useApiRequest(JSON.stringify(["named-in", name, run, requestEditor ?? null]), (signal) => client.list({ names: name, ...withEditor(requestEditor) }, { signal }), requestEditor === undefined);
  if (state.kind !== "ok" || state.data.records.length === 0 || state.data.ide === null) return null;
  const { records, ide, reasons } = state.data;
  const first = records[0] === undefined ? "" : titleOf(records[0]);
  const more = records.length > 1 ? ` and ${formatCount(records.length - 1)} more` : "";
  return (
    <SideSection
      fold="decisions.named-in"
      label="Decisions that name this"
      testId="named-in-decisions"
      icon={<SideIcon kind="named_in_decision" />}
      title={`Named in ${formatCount(records.length)} ${records.length === 1 ? "decision" : "decisions"}`}
      rest={first + more}
      restTitle={first + more}
    >
        <ul className="m-0 grid list-none gap-px p-0">
          {records.map((r) => (
            <li key={r.path} className="group/mrow flex h-7 min-w-0 items-center gap-2">
              {r.number !== null && <span className="flex-none font-mono text-xs text-muted-foreground">{r.number}</span>}
              <a href={decisionsHash({ sel: r.path })} className="min-w-0 flex-1 truncate rounded-[4px] font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring" title={r.path}>
                {titleOf(r)}
              </a>
              <span className="inline-flex flex-none items-center gap-1.5 text-xs text-muted-foreground" title={statusTitle(r, reasons)}>
                <span aria-hidden="true" className={cn("size-2 rounded-full", GROUP_DOT[groupOf(r)])} />
                {GROUP_WORD[groupOf(r)]}
              </span>
              <RowActions>
                <IdeButton ide={r.ide} status={ide} place={`${r.path}:1`} />
              </RowActions>
            </li>
          ))}
        </ul>
    </SideSection>
  );
}
