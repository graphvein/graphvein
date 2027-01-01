// The page of an index that an earlier version of Graphvein made and this one
// can't read before a re-index upgrades it: it stands in for every view, with
// the one thing to do and, while it runs, its stages.

import { Database } from "lucide-react";

import { Button } from "@/components/ui/button";
import { PhaseList } from "@/shell/ReindexControl";
import type { ReindexModel } from "@/shell/reindexModel";

/** OLDER_INDEX is what such an index is called everywhere in the app. */
export const OLDER_INDEX = "Made by an earlier version of Graphvein";

export function OlderIndexScreen({ name, reindex }: { name: string; reindex: { model: ReindexModel; start: () => void } }) {
  const { slot, startBlocked } = reindex.model;
  const job = slot.kind === "running" ? slot.job : null;
  const busy = slot.kind === "running" || slot.kind === "pending" || slot.kind === "checking" || slot.kind === "elsewhere";
  return (
    <section className="grid max-w-[760px] gap-3 rounded-lg border px-4 py-3.5 text-[13px]" data-testid="older-index" aria-labelledby="older-index-title">
      <h2 id="older-index-title" className="m-0 text-[15px] font-semibold">
        {OLDER_INDEX}
      </h2>
      <p className="m-0">
        Re-index <b className="font-semibold">{name}</b> to use it with this version. The change history is kept.
      </p>
      {busy ? (
        <div role="status" className="grid gap-2">
          <p className="m-0 font-medium">{slot.kind === "elsewhere" ? "Another process is indexing" : "Re-indexing"}</p>
          {job !== null && <PhaseList job={job} />}
        </div>
      ) : (
        <div>
          <Button size="sm" onClick={reindex.start} disabled={startBlocked !== null} title={startBlocked ?? undefined}>
            <Database aria-hidden="true" />
            Re-index
          </Button>
        </div>
      )}
      {slot.kind === "failed" && <p className="m-0 text-unmatched">The re-index failed: {slot.job.error?.message ?? "the server gave no reason"}</p>}
      {slot.kind === "not_started" && <p className="m-0 text-unmatched">The re-index did not start: {slot.error.message}</p>}
    </section>
  );
}
