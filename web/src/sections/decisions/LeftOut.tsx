// The files of record folders that are not in the list (row DL-7): one closed
// line, then each cause with its number, then the files. What may be a record
// and was not read comes first; templates and overviews change nothing for the
// reader and come last.

import { ChevronRight } from "lucide-react";
import { useState } from "react";

import type { DecisionFolder, DecisionList, DecisionsClient, LeftOut as File } from "@/api/decisions";
import { useFold } from "@/components/fold";
import { useApiRequest } from "@/hooks/useApiRequest";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";

const FIRST = 5;

interface Cause {
  /** The file may be a record: it was not read. */
  unread?: boolean;
  one: string;
  many: string;
}

/** CAUSES in the order they are shown, the ones that change a result first. */
const CAUSES: Record<string, Cause> = {
  other_format: { unread: true, one: "has a format Graphvein does not read. It reads Markdown and AsciiDoc.", many: "have a format Graphvein does not read. It reads Markdown and AsciiDoc." },
  too_large: { unread: true, one: "is larger than 512 KB, the limit for a record.", many: "are larger than 512 KB, the limit for a record." },
  time_limit: { unread: true, one: "was not reached within the time limit of one minute.", many: "were not reached within the time limit of one minute." },
  document: { one: "states no status. A file with a status is listed as a decision.", many: "state no status. A file with a status is listed as a decision." },
  translation: { one: "is a translation of another record.", many: "are translations of other records." },
  template: { one: "is a template for new records.", many: "are templates for new records." },
  index: { one: "is an overview of a folder.", many: "are overviews of a folder." },
  test_data: { one: "is test data.", many: "are test data." },
};
const OTHER: Cause = { one: "is not listed for another reason.", many: "are not listed for another reason." };

/** placeOf is the one folder all files belong to, or null. */
function placeOf(files: readonly File[], folders: readonly DecisionFolder[]): string | null {
  const found = new Set(
    files.map((f) => {
      const known = folders.map((x) => x.folder).filter((x) => f.path.startsWith(`${x}/`));
      return known.sort((a, b) => b.length - a.length)[0] ?? f.path.slice(0, Math.max(0, f.path.lastIndexOf("/")));
    }),
  );
  const [only] = found;
  return found.size === 1 && only !== undefined && only !== "" ? only : null;
}

/** leftOutWords is the closed line. */
export function leftOutWords(files: readonly File[], folders: readonly DecisionFolder[]): string {
  const unread = files.filter((f) => CAUSES[f.reason]?.unread === true).length;
  const others = files.length - unread;
  const start = (n: number) => `${formatCount(n)} ${n === 1 ? "file" : "files"} in ${placeOf(files, folders) ?? "folders for decision records"}`;
  const none = (n: number) => (n === 1 ? "is not a decision record" : "are not decision records");
  if (unread === 0) return `${start(others)} ${none(others)}`;
  return `${start(unread)} ${unread === 1 ? "was" : "were"} not read${others === 0 ? "" : `, ${formatCount(others)} ${none(others)}`}`;
}

function CauseFiles({ cause, files }: { cause: Cause; files: readonly File[] }) {
  const [all, setAll] = useState(false);
  return (
    <div className="grid min-w-0 gap-0.5">
      <p className="m-0" data-testid="left-out-cause">
        {formatCount(files.length)} {files.length === 1 ? cause.one : cause.many}
      </p>
      <ul className="m-0 grid min-w-0 list-none gap-px p-0 pl-3">
        {(all ? files : files.slice(0, FIRST)).map((f) => (
          <li key={f.path} className="min-w-0 truncate font-mono text-[12.5px] text-muted-foreground" title={f.path}>{f.path}</li>
        ))}
      </ul>
      {!all && files.length > FIRST && (
        <button type="button" onClick={() => { setAll(true); }} className="ml-3 w-fit cursor-pointer rounded-[4px] text-brand-text outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
          Show all {formatCount(files.length)}
        </button>
      )}
    </div>
  );
}

/** LeftOut asks for the files only when there are some. */
export function LeftOut({ d, client, run }: { d: DecisionList; client: DecisionsClient; run: string }) {
  const [open, setOpen] = useFold("decisions.left_out");
  const { state } = useApiRequest(d.leftOutTotal === 0 ? null : JSON.stringify(["decisions-left-out", run]), (signal) => client.leftOut({ signal }));
  if (d.leftOutTotal === 0 || state.kind !== "ok" || state.data.length === 0) return null;
  const files = state.data;
  const causes = [...Object.keys(CAUSES), ""].flatMap((reason): [string, File[]][] => {
    const own = files.filter((f) => (reason === "" ? CAUSES[f.reason] === undefined : f.reason === reason));
    return own.length === 0 ? [] : [[reason, own]];
  });
  return (
    <section aria-label="Files that are not listed" className="grid min-w-0 grid-cols-[minmax(0,1fr)] text-[13px]">
      <button type="button" aria-expanded={open} onClick={() => { setOpen(!open); }} className="-mx-1 flex h-7 min-w-0 cursor-pointer items-center gap-1.5 rounded-md px-1 text-left text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring" data-testid="left-out-line">
        <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none", open && "rotate-90")} />
        <span className="min-w-0 truncate">{leftOutWords(files, d.folders)}</span>
      </button>
      {open && (
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2.5 rounded-lg border px-3 py-2" data-testid="left-out-list">
          {causes.map(([reason, own]) => (
            <CauseFiles key={reason} cause={CAUSES[reason] ?? OTHER} files={own} />
          ))}
        </div>
      )}
    </section>
  );
}
