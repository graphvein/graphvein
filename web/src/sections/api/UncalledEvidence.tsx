// The evidence under a route's empty callers state (ADR 0114): the
// server's sentence and, folded, the calls and client code behind it. None
// of it is a caller; the reasons are the server's words.

import { VERDICT_LEAD, type Uncalled, type UncalledCall } from "@/api/uncalled";
import { RowPair } from "@/components/RowPair";

function place(c: UncalledCall): string {
  return `${c.repository !== null ? `${c.repository} ` : ""}${c.file}:${String(c.line)}`;
}

function CallItem({ call }: { call: UncalledCall }) {
  const request = [call.method, call.path].filter((p) => p !== null).join(" ");
  return (
    <li className="group/mrow min-w-0">
      <div className="flex min-h-6 items-center gap-1.5">
        <span className="min-w-0 font-mono text-xs break-all">{place(call)}</span>
        <RowPair file={call.file} line={call.line} repository={call.repository ?? undefined} />
      </div>
      <div className="text-xs break-words text-muted-foreground">
        {call.client}
        {request !== "" && (
          <>
            {" "}
            <span className="font-mono">{request}</span>
          </>
        )}
        {call.text !== null && ` ${call.text}`}
      </div>
    </li>
  );
}

function More({ total, shown }: { total: number; shown: number }) {
  return total > shown ? <li className="text-xs text-muted-foreground">{total - shown} more</li> : null;
}

const HEAD = "text-xs font-medium";
const LIST = "m-0 grid list-none gap-1.5 p-0";

/** UncalledEvidence renders the verdict and its folded evidence. */
export function UncalledEvidence({ uncalled: u }: { uncalled: Uncalled }) {
  const none = u.possible_caller_count === 0 && u.unread_clients.length === 0 && u.unknown_address_count === 0;
  return (
    <>
      <span className="text-muted-foreground" data-testid="uncalled-text">
        {u.text.startsWith(VERDICT_LEAD) ? u.text.slice(VERDICT_LEAD.length) : u.text}
      </span>
      {!none && (
        <details className="w-full min-w-0" data-testid="uncalled-evidence">
          <summary className="w-fit cursor-pointer text-[12.5px] font-medium">Show what could not be followed</summary>
          <div className="mt-2 grid gap-3">
            {u.possible_caller_count > 0 && (
              <div className="grid gap-1.5">
                <div className={HEAD}>May call this route</div>
                <ul className={LIST}>
                  {u.possible_callers.map((c, i) => (
                    <CallItem key={i} call={c} />
                  ))}
                  <More total={u.possible_caller_count} shown={u.possible_callers.length} />
                </ul>
              </div>
            )}
            {u.unread_clients.length > 0 && (
              <div className="grid gap-1.5">
                <div className={HEAD}>Client code that is not read</div>
                <ul className={LIST}>
                  {u.unread_clients.map((c, i) => (
                    <li key={i} className="min-w-0 text-xs">
                      {c.repository !== null ? `${c.repository}: ` : ""}
                      {c.label} <span className="font-mono break-all text-muted-foreground">{c.files.join(", ")}</span>
                      {c.file_count > c.files.length && <span className="text-muted-foreground"> and {c.file_count - c.files.length} more files</span>}
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {u.unknown_address_count > 0 && (
              <div className="grid gap-1.5">
                <div className={HEAD}>Calls whose address is not known</div>
                <ul className={LIST}>
                  {u.unknown_address_calls.map((c, i) => (
                    <CallItem key={i} call={c} />
                  ))}
                  <More total={u.unknown_address_count} shown={u.unknown_address_calls.length} />
                </ul>
              </div>
            )}
          </div>
        </details>
      )}
    </>
  );
}
