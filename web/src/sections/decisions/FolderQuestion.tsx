// The question about a folder in which no record states a status (T170,
// B1-3, rows HR-51 and HR-52), beside the page's title. It is the question of
// "Help Graphvein read more" with the same guarded write: the line for
// graphvein.yaml is shown before it is written.

import { useState } from "react";

import type { DecisionFolder } from "@/api/decisions";
import { httpQuestionsClient, type Preview, type QuestionsClient } from "@/api/questions";
import { formatCount } from "@/lib/count";

/** LEFT_KEY stores the folders whose question was answered with "Leave as it
 * is" in this browser. */
export const LEFT_KEY = "graphvein.decisions.left";

function readLeft(): string[] {
  try {
    const v: unknown = JSON.parse(window.localStorage.getItem(LEFT_KEY) ?? "[]");
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

const button = "h-7 flex-none cursor-pointer rounded-md border border-input bg-background px-2.5 text-[13px] whitespace-nowrap shadow-xs outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default disabled:opacity-60";

type Step = { kind: "ask" } | { kind: "busy" } | { kind: "write"; preview: Preview } | { kind: "written" } | { kind: "failed"; message: string };

/** FolderQuestion asks about folder. scope names the repository, since two
 * may have a folder of the same name. */
export function FolderQuestion({ folder, scope, client = httpQuestionsClient }: { folder: DecisionFolder; scope: string; client?: QuestionsClient | undefined }) {
  const [step, setStep] = useState<Step>({ kind: "ask" });
  const key = `${scope}\n${folder.folder}`;
  const [left, setLeft] = useState(() => readLeft().includes(key));
  if (left) return null;

  const failed = (err: unknown) => {
    setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
  };
  const yes = () => {
    setStep({ kind: "busy" });
    client.preview({ kind: "decision_folder", key: folder.folder, preset: "yes" }, {}).then((p) => {
      setStep(p.text === null ? { kind: "failed", message: p.refused ?? "nothing to write" } : { kind: "write", preview: p });
    }, failed);
  };
  const write = (p: Preview) => {
    setStep({ kind: "busy" });
    client.confirm(p).then(() => {
      setStep({ kind: "written" });
    }, failed);
  };
  const leave = () => {
    setLeft(true);
    try {
      window.localStorage.setItem(LEFT_KEY, JSON.stringify([...readLeft(), key]));
    } catch {
      // Blocked storage: the answer lasts for this page.
    }
  };
  const name = <code className="font-mono text-[12.5px]">{folder.folder}</code>;
  return (
    <div role="group" aria-label="Question about this folder" className="flex min-h-7 min-w-0 flex-wrap items-center gap-2 text-[13px]" data-testid="folder-question" data-step={step.kind}>
      {(step.kind === "ask" || step.kind === "busy") && (
        <>
          <span className="min-w-0">
            None of the {formatCount(folder.records)} records in {name} states a status. Do records in this folder count as accepted?
          </span>
          <button type="button" className={button} disabled={step.kind === "busy"} onClick={yes}>Yes, they do</button>
          <button type="button" className={button} disabled={step.kind === "busy"} onClick={leave}>Leave as it is</button>
        </>
      )}
      {step.kind === "write" && (
        <>
          <span className="min-w-0" title={step.preview.diff}>
            This adds {name} to <code className="font-mono text-[12.5px]">decisions.accepted_folders</code> in graphvein.yaml.
          </span>
          <button type="button" className={button} autoFocus onClick={() => { write(step.preview); }}>Write it</button>
          <button type="button" className={button} onClick={() => { setStep({ kind: "ask" }); }}>Cancel</button>
        </>
      )}
      {step.kind === "written" && <span role="status">Written to graphvein.yaml. Re-index to see these records as accepted.</span>}
      {step.kind === "failed" && (
        <>
          <span role="alert" className="min-w-0 text-destructive">graphvein.yaml was not changed: {step.message}</span>
          <button type="button" className={button} onClick={() => { setStep({ kind: "ask" }); }}>Back</button>
        </>
      )}
    </div>
  );
}
