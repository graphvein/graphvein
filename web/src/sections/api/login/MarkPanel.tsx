// The panel of a mark (ADR 0131): which function or route it is about, the
// routes whose answer changes and the lines of graphvein.yaml, then Save.
// Undo shows the same.

import { useEffect, useEffectEvent, useId, useRef, useState } from "react";

import type { LoginClient, LoginMark, LoginStep, MarkPreview } from "@/api/loginCheck";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { cn } from "@/lib/utils";
import { changeGroups, placeOf, runsInHandler } from "@/sections/api/login/loginText";
import { Method } from "@/sections/api/parts";
import { DiffBlock } from "@/sections/explorer/tryit/Modal";

interface Func {
  name: string;
  file: string;
}

/** MarkTask is what the panel was opened for. */
export type MarkTask =
  | { kind: "mark"; func: Func }
  | { kind: "unmark"; func: Func }
  | { kind: "choose"; steps: LoginStep[] }
  | { kind: "open"; route: string }
  | { kind: "close"; route: string };

/** REASON_DELAY is how long the preview waits for the next key. */
const REASON_DELAY = 400;

function markOf(task: MarkTask, chosen: Func | null, reason: string): LoginMark | null {
  switch (task.kind) {
    case "mark":
    case "unmark":
      return { op: task.kind, function: task.func.name, file: task.func.file };
    case "choose":
      return chosen === null ? null : { op: "mark", function: chosen.name, file: chosen.file };
    case "open":
      return { op: "open", route: task.route, reason };
    case "close":
      return { op: "close", route: task.route };
  }
}

function Changes({ op, p }: { op: LoginMark["op"]; p: MarkPreview }) {
  const groups = changeGroups(op, p.changes);
  return (
    <div className="grid gap-2" data-testid="mark-preview">
      {groups.length === 0 && <p className="m-0">No route changes: another check already decides these routes.</p>}
      {groups.map((g) => (
        <div key={g.title} className="grid gap-1" data-testid="mark-changes">
          <p className="m-0" role="status">
            {g.title}
          </p>
          <ul className="m-0 max-h-[132px] list-none divide-y overflow-auto rounded-md border bg-background p-0">
            {g.routes.map((r) => (
              <li key={`${r.id} ${r.path}`} className="flex items-baseline gap-2 px-2.5 py-1">
                <span className="w-[54px] flex-none">
                  <Method method={r.method} />
                </span>
                <span className="min-w-0 font-mono text-[12.5px] [overflow-wrap:anywhere]">{r.path}</span>
              </li>
            ))}
          </ul>
        </div>
      ))}
      <div className="grid gap-1">
        <p className="m-0 text-muted-foreground">Change to {p.file}</p>
        <DiffBlock diff={p.diff} />
      </div>
    </div>
  );
}

export function MarkPanel({ task, client, onClose, onSaved }: { task: MarkTask; client: LoginClient; onClose: () => void; onSaved: () => void }) {
  const [chosen, setChosen] = useState<Func | null>(null);
  const [reason, setReason] = useState("");
  const [settled, setSettled] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const panel = useRef<HTMLDivElement>(null);
  const id = useId();
  const mark = markOf(task, chosen, settled.trim());
  const request = useApiRequest(mark === null ? null : JSON.stringify(mark), (signal) => (mark === null ? Promise.reject(new Error("nothing to preview")) : client.preview(mark, { signal })));
  const shown = useKept(request.state, "mark");
  useEffect(() => {
    if (reason === settled) return;
    const t = setTimeout(() => {
      setSettled(reason);
    }, REASON_DELAY);
    return () => {
      clearTimeout(t);
    };
  }, [reason, settled]);
  useEffect(() => {
    // The first control of the question, else the panel: its text is read
    // and Tab goes to Save.
    const first = panel.current?.querySelector<HTMLElement>("input");
    (first ?? panel.current)?.focus();
  }, []);
  // The preview makes the panel longer: bring Save into view with it.
  const previewed = shown.kind === "ok";
  useEffect(() => {
    const el = panel.current;
    if (previewed && typeof el?.scrollIntoView === "function") el.scrollIntoView({ block: "nearest" });
  }, [previewed]);
  const escape = useEffectEvent(onClose);
  useEffect(() => {
    const el = panel.current;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.stopPropagation();
      escape();
    };
    el?.addEventListener("keydown", onKey);
    return () => {
      el?.removeEventListener("keydown", onKey);
    };
  }, []);
  // Saved is only what the preview shows: not while a new one is on its way.
  const ready = request.state.kind === "ok" && reason === settled && request.state.data.changes.length > 0 ? request.state.data : null;
  const save = () => {
    if (ready === null) return;
    setBusy(true);
    setFailed(null);
    client.save(ready).then(onSaved, (err: unknown) => {
      setBusy(false);
      setFailed(err instanceof Error ? err.message : String(err));
    });
  };
  const func = task.kind === "mark" || task.kind === "unmark" ? task.func.name : chosen?.name;
  const name = <span className="font-mono text-[12.5px]">{func}</span>;
  return (
    <div ref={panel} tabIndex={-1} role="group" aria-labelledby={`${id}-title`} className="grid gap-2.5 rounded-lg border bg-muted/40 px-3.5 py-3 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-ring" data-testid="mark-panel" data-task={task.kind}>
      <div className="grid gap-0.5">
        <p id={`${id}-title`} className="m-0 font-semibold" data-testid="mark-title">
          {task.kind === "mark" && <>Mark {name} as a login check</>}
          {task.kind === "unmark" && <>Remove the mark from {name}</>}
          {task.kind === "choose" && "Which function checks the login?"}
          {task.kind === "open" && "Mark as open on purpose"}
          {task.kind === "close" && "Remove the mark “open on purpose”"}
        </p>
        {(task.kind === "mark" || task.kind === "choose") && <p className="m-0 text-muted-foreground">It counts for every route that calls it. Graphvein shows it as declared by you and doesn&apos;t test it.</p>}
        {task.kind === "open" && <p className="m-0 text-muted-foreground">The route stays in the list “None seen”, where you can leave out the routes opened on purpose.</p>}
      </div>
      {task.kind === "choose" && (
        <fieldset className="m-0 grid max-h-[190px] gap-2 overflow-auto rounded-md border bg-background px-2.5 py-2" data-testid="mark-choices">
          <legend className="sr-only">Function that checks the login</legend>
          {[false, true].map((inside) => {
            const steps = task.steps.filter((s) => runsInHandler(s) === inside);
            return steps.length === 0 ? null : (
              <div key={String(inside)} className="grid gap-1" role="group" aria-label={inside ? "In the handler" : "Before the handler"} data-testid="mark-group">
                <span className="text-[12.5px] text-muted-foreground">{inside ? "In the handler" : "Before the handler"}</span>
                {steps.map((s) => {
                  const f = s.func;
                  if (f === null) return null;
                  const at = placeOf(s);
                  return (
                    <label key={`${f.file}#${f.name}`} className="flex cursor-pointer items-baseline gap-2">
                      <input
                        type="radio"
                        name={`${id}-function`}
                        checked={chosen?.name === f.name && chosen.file === f.file}
                        onChange={() => {
                          setChosen(f);
                          setFailed(null);
                        }}
                      />
                      <span className="min-w-0 [overflow-wrap:anywhere]">
                        <span className="font-mono text-[12.5px]">{f.name}</span>{" "}
                        <span className="font-mono text-xs text-muted-foreground">
                          {at.file}:{at.line}
                        </span>
                      </span>
                    </label>
                  );
                })}
              </div>
            );
          })}
        </fieldset>
      )}
      {task.kind === "open" && (
        <label className="flex flex-wrap items-center gap-2">
          <span className="text-muted-foreground">Reason (optional)</span>
          <input
            type="text"
            value={reason}
            maxLength={200}
            placeholder="Visitors may send events"
            onChange={(e) => {
              setReason(e.target.value);
            }}
            className="h-7 min-w-[180px] flex-1 rounded-md border border-input bg-background px-2 outline-none focus-visible:ring-2 focus-visible:ring-ring"
            data-testid="mark-reason"
          />
        </label>
      )}
      {mark !== null && shown.kind === "loading" && (
        <p className="m-0 text-muted-foreground" aria-busy="true">
          Finding the routes that change…
        </p>
      )}
      {mark !== null && shown.kind === "ok" && <Changes op={mark.op} p={shown.data} />}
      {(failed !== null || shown.kind === "failed") && (
        <p role="alert" className="m-0 text-unmatched" data-testid="mark-failed">
          {failed ?? (shown.kind === "failed" ? shown.error.message : "")}
        </p>
      )}
      <div className="flex gap-2">
        <button
          type="button"
          disabled={ready === null || busy}
          className={cn("h-7 rounded-md border bg-primary px-3 font-medium text-primary-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50")}
          onClick={save}
          data-testid="mark-save"
        >
          Save
        </button>
        <button type="button" className="h-7 rounded-md border border-input bg-background px-3 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring" onClick={onClose} data-testid="mark-cancel">
          Cancel
        </button>
      </div>
    </div>
  );
}
