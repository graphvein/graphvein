// The questions of "What Graphvein couldn't read" (ADR 0108, ADR 0145, claim
// contract help-read-more): one row per question, inside the cause it helps
// with. A question opens an inline step box (answer -> preview -> confirm) of
// a fixed height, so moving between steps never shifts the page. Answers are
// chosen from the presets the server found while indexing (none
// pre-selected), or typed in "Other" with an example from this repository;
// "Skip / not sure" writes nothing. The confirm writes through the guarded
// edits; the records it changes are labelled "declared by you" at the next
// index run.

import { useEffect, useId, useMemo, useState } from "react";

import { CodeText } from "@/components/CodeText";
import { MarkerIcon, MarkerSlots } from "@/components/markers/Markers";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import type { IdeStatus } from "@/api/endpoints";
import type { AnswerRequest, HelperList, HelpersClient, PrefixAnswer, Preview, Question, QuestionsAnswer, QuestionsClient, Suggested } from "@/api/questions";
import type { SourceClient } from "@/api/source";
import { useEditor, withEditor } from "@/hooks/useEditor";
import { formatCount } from "@/lib/count";
import { confidenceNumber } from "@/lib/labels";
import { markerColumns, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { apiHash, parseApiParams } from "@/sections/api/params";
import { PlaceCode, placeName, PlacePair, usePeek, type CodePlace, type Peek } from "@/components/PlacePair";

/** COMBOBOX_AT: more presets than this get a search field. */
const COMBOBOX_AT = 7;

/** unusedWords is why a declaration is not used: a "declared but not
 * placed: <reason>" as the server words it (row HR-43), said as "not used: <reason>". */
function unusedWords(reason: string | null): string {
  if (reason === null) return "not used";
  return `not used: ${reason.replace(/^declared but not placed: /, "")}`;
}

/** canChange says whether an answer has another choice; one that has none
 * can only be removed. */
function canChange(q: Question): boolean {
  return q.kind !== "include_folder" && (q.presets.length > 0 || q.answer.other);
}

/** declaredHits is a question's "declared by you" marker (none when it is
 * open). */
function declaredHits(q: Question): MarkerHit[] {
  if (q.declared === null) return [];
  const where = `graphvein.yaml line ${String(q.declared.line)}: ${q.declared.value}`;
  if (!q.declared.used) return [{ kind: "declared_unused", text: `Declared by you, ${unusedWords(q.declared.reason)} (${where})` }];
  return [{ kind: "declared", text: `Declared by you (${where}). ${canChange(q) ? "Change or remove" : "Remove"} it here.` }];
}

/** More is the "more" button of an answer: the technical rule in the app
 * tooltip, reachable from the keyboard. */
function More({ text }: { text: string }) {
  if (text === "") return null;
  return (
    <TooltipProvider delayDuration={200}>
      <Tooltip>
        <TooltipTrigger asChild>
          <button type="button" className="ml-1 rounded-[4px] text-[12px] font-medium text-brand-text underline decoration-brand-text/35 underline-offset-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring" aria-label={`More: ${text}`} data-testid="help-more">
            more
          </button>
        </TooltipTrigger>
        <TooltipContent side="bottom" sideOffset={6} collisionPadding={8} className="max-w-[360px] text-left leading-[1.45]">
          {text}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

/** gainWords says what an answer adds or changes, in the kind's unit. */
export function gainWords(q: Question): string {
  const p = q.gain.parts;
  const n = (k: string) => p[k] ?? 0;
  const plural = (v: number, one: string, many: string) => `${formatCount(v)} ${v === 1 ? one : many}`;
  switch (q.kind) {
    case "route_prefix": {
      const links = n("links_added") + n("links_changed");
      return `places ${plural(n("routes_placed"), "route", "routes")}${links > 0 ? `, makes ${plural(links, "link", "links")} exact` : ""}`;
    }
    case "env_base": {
      // One question per base (HR-39): a merged question whose first
      // preset is a service or an external one carries that preview's
      // parts, worded like the outside-service question.
      if (p.calls_external !== undefined || p.calls_declared !== undefined || p.calls_examples !== undefined) return unplacedGainWords(p, plural);
      const links = n("links_added") + n("links_changed");
      return links > 0 ? `makes ${plural(links, "link", "links")} exact` : `gives ${plural(n("calls"), "call its", "calls their")} address`;
    }
    case "client_wrapper":
      return `adds up to ${plural(n("calls_added"), "call", "calls")}`;
    case "unplaced_outbound":
      return unplacedGainWords(p, plural);
    case "decision_folder":
      return `counts up to ${plural(n("records_accepted"), "record", "records")} as accepted`;
    case "include_folder":
      return `reads ${plural(n("files_read"), "source file", "source files")}`;
    case "ignore_folder":
      return `leaves out ${plural(n("records_left_out"), "record", "records")} in ${plural(n("files"), "file", "files")}`;
  }
}

/** unplacedGainWords says what an outside-service answer changes, from
 * the parts of its preview (the server computes the gain as the preview
 * of the first preset, so the words and the preview agree). */
function unplacedGainWords(p: Record<string, number>, plural: (v: number, one: string, many: string) => string): string {
  const n = (k: string) => p[k] ?? 0;
  if (p.calls_external !== undefined) return `marks ${plural(n("calls_external"), "call", "calls")} as going to an external service`;
  if (p.calls_examples !== undefined) {
    const links = n("links_added");
    return `reads ${plural(n("calls_examples"), "call", "calls")} as documentation examples${links > 0 ? `, ${plural(links, "link", "links")}` : ""}`;
  }
  if (p.calls_declared !== undefined) {
    const links = n("links_added");
    return `places ${plural(n("calls_declared"), "call", "calls")} on the project's service${links > 0 ? `, ${plural(links, "link", "links")}` : ""}`;
  }
  if (p.requests_followed !== undefined) return `reads ${plural(n("requests_followed"), "request", "requests")} as sent`;
  if (p.call_sites !== undefined) return `follows the URL at up to ${plural(n("call_sites"), "call site", "call sites")}`;
  return `places ${plural(n("calls_relabelled"), "call", "calls")}`;
}

/** partWords words a preview count's key ("calls_added") for its count:
 * "call added" for one, "calls added" otherwise. */
export function partWords(key: string, n: number): string {
  const words = key.split("_");
  if (n === 1 && words[0] !== undefined && words[0].endsWith("s")) words[0] = words[0].slice(0, -1);
  return words.join(" ");
}

/** places names the places a question or an answer rests on. */
function places(evidence: { file: string; line: number | null }[]): string {
  return evidence.map(placeName).join(" · ");
}

/** askedText is the question without the places the line below it names. */
function askedText(q: Question): string {
  return q.evidence.slice(0, 2).reduce((text, e) => text.replace(` (${placeName(e)})`, ""), q.question);
}

/** Looking is what a row needs to show the code of its places. */
export interface Looking {
  ide: IdeStatus;
  /** Shows a place's code beside the list; absent where there is no room for
   * it: the opened answer shows it all the same. */
  peek?: Peek | undefined;
  source?: SourceClient | undefined;
}

const FOLDER_KINDS: readonly string[] = ["include_folder", "ignore_folder", "decision_folder"];

/** FolderFiles names the first files of the folder a question is about. */
function FolderFiles({ files, look }: { files: readonly CodePlace[]; look: Looking }) {
  if (files.length === 0) return null;
  return (
    <div className="mb-2" data-testid="help-folder-files">
      <p className="m-0 text-[12px] text-muted-foreground">{files.length === 1 ? "A file in this folder:" : "Files in this folder:"}</p>
      <ul className="m-0 list-none p-0">
        {files.map((f) => (
          <li key={placeName(f)} className="group/mrow flex h-6 items-center gap-2">
            <span className="min-w-0 flex-1 truncate font-mono text-[12px]" title={f.file}>{f.file}</span>
            <PlacePair place={f} ide={look.ide} peek={look.peek ?? null} inRow />
          </li>
        ))}
      </ul>
    </div>
  );
}

const STEP_BUTTON = "h-6 w-6 flex-none rounded-md outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40";

/** PlaceSwitch goes through the places a question is about; it stands beside
 * the steps, so that the choices keep their room. */
function PlaceSwitch({ places: list, at, onAt, look }: { places: readonly CodePlace[]; at: number; onAt: (at: number) => void; look: Looking }) {
  const place = list[at];
  if (list.length < 2 || place === undefined) return null;
  return (
    <div className="ml-auto flex h-6 min-w-0 items-center gap-1 text-[12px] text-muted-foreground" data-testid="help-code-places">
      <span className="min-w-0 truncate font-mono" title={placeName(place)} dir="rtl"><bdi dir="ltr">{placeName(place)}</bdi></span>
      <button type="button" aria-label="Previous place" disabled={at === 0} onClick={() => { onAt(at - 1); }} className={STEP_BUTTON}>‹</button>
      <span className="flex-none tabular-nums" aria-live="polite">{at + 1} of {formatCount(list.length)}</span>
      <button type="button" aria-label="Next place" disabled={at === list.length - 1} onClick={() => { onAt(at + 1); }} className={STEP_BUTTON}>›</button>
      <PlacePair place={place} ide={look.ide} peek={look.peek ?? null} />
    </div>
  );
}

type Step = { kind: "answer" } | { kind: "preview"; preview: Preview } | { kind: "done"; preview: Preview; reindex: boolean } | { kind: "failed"; message: string };

/** Mode is what the step box does. "include" and "remove" have one possible
 * answer, so they start at its preview. */
export type Mode = "answer" | "change" | "remove" | "include";

/** StepBox answers one question inline: answer, preview, confirm. Its
 * height is fixed so the page never moves between steps. */
export function StepBox({ q, mode, client, look, onDone, onClose }: { q: Question; mode: Mode; client: QuestionsClient; look: Looking; onDone: () => void; onClose: () => void }) {
  const id = useId();
  const [choice, setChoice] = useState<string | null>(null);
  const [other, setOther] = useState("");
  const [prefix, setPrefix] = useState(q.declared?.prefix ?? "");
  const [filter, setFilter] = useState("");
  const [checked, setChecked] = useState<{ value: string; text: string } | null>(null);
  const [step, setStep] = useState<Step>({ kind: "answer" });
  const [busy, setBusy] = useState(false);
  // The place whose lines are shown.
  const [at, setAt] = useState(0);
  const presets = useMemo(() => {
    const f = filter.trim().toLowerCase();
    return f === "" ? q.presets : q.presets.filter((p) => p.label.toLowerCase().includes(f) || p.value.toLowerCase().includes(f));
  }, [q.presets, filter]);

  const direct = mode === "remove" || mode === "include";
  const only = q.presets[0]?.id;
  // Rows HR-36 and HR-53: a removal and a folder to read go straight to
  // their preview.
  useEffect(() => {
    if (mode !== "remove" && (mode !== "include" || only === undefined)) return;
    const controller = new AbortController();
    client.preview(mode === "include" && only !== undefined ? { kind: q.kind, key: q.key, preset: only } : { kind: q.kind, key: q.key, action: "remove" }, { signal: controller.signal }).then(
      (p) => {
        if (!controller.signal.aborted) setStep({ kind: "preview", preview: p });
      },
      (err: unknown) => {
        if (!controller.signal.aborted) setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
      },
    );
    return () => {
      controller.abort();
    };
  }, [mode, only, q.kind, q.key, client]);

  // Row HR-7: a typed value is checked against the index as it is typed.
  useEffect(() => {
    const value = other.trim();
    if (choice !== "other" || value === "") return;
    const controller = new AbortController();
    const t = setTimeout(() => {
      client.preview({ kind: q.kind, key: q.key, value }, { signal: controller.signal }).then(
        (p) => {
          if (p.refused !== null) setChecked({ value, text: `Not accepted: ${p.refused}` });
          else if (p.source === "preset") setChecked({ value, text: "Found in the index: this is one of the answers above." });
          else setChecked({ value, text: "Not found in the index: it is previewed and written as you typed it." });
        },
        () => {
          // A failed check shows nothing; the preview reports the error.
        },
      );
    }, 350);
    return () => {
      clearTimeout(t);
      controller.abort();
    };
  }, [choice, other, q.kind, q.key, client]);

  const check = choice === "other" && checked !== null && checked.value === other.trim() ? checked.text : null;

  const request = (): AnswerRequest | null => {
    if (choice === null) return null;
    if (choice === "other") return other.trim() === "" ? null : { kind: q.kind, key: q.key, value: other.trim() };
    if (q.answer.prefix !== undefined && prefix.trim() !== "") return { kind: q.kind, key: q.key, preset: choice, prefix: prefix.trim() };
    return { kind: q.kind, key: q.key, preset: choice };
  };

  const preview = () => {
    const r = request();
    if (r === null) return;
    setBusy(true);
    client.preview(r, {}).then(
      (p) => {
        setBusy(false);
        setStep({ kind: "preview", preview: p });
      },
      (err: unknown) => {
        setBusy(false);
        setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
      },
    );
  };

  const confirm = (p: Preview) => {
    setBusy(true);
    client.confirm(p).then(
      (r) => {
        setBusy(false);
        setStep({ kind: "done", preview: p, reindex: r.reindex_needed });
        onDone();
      },
      (err: unknown) => {
        setBusy(false);
        setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
      },
    );
  };

  // The row above names the question's first places: an answer that rests on
  // the same ones does not repeat them.
  const asked = places(q.evidence.slice(0, 2));
  const folder = FOLDER_KINDS.includes(q.kind);
  const code = folder ? [] : q.evidence.filter((e) => (e.source ?? "") !== "");
  const files = q.files !== undefined && q.files.length > 0 ? q.files : q.evidence.filter((e) => e.line === null);
  const shown = code[at];
  const asking = step.kind === "answer" && !direct;
  const stepNo = step.kind === "answer" ? 1 : step.kind === "preview" ? 2 : 3;
  return (
    <div className="mt-1.5 flex h-[300px] flex-col overflow-hidden rounded-md border bg-background" data-testid="help-steps" data-step={step.kind}>
      <div className="flex h-8 flex-none items-center gap-3 border-b px-3">
        <ol className="m-0 flex flex-none list-none gap-3 p-0 text-[12.5px] text-muted-foreground" aria-label="Steps">
          {(mode === "remove" ? ["Remove", "Preview", "Removed"] : mode === "include" ? ["Read the folder", "Preview", "Written"] : [mode === "change" ? "Change answer" : "Answer", "Preview", "Declared"]).map((s, i) => (
            <li key={s} aria-current={stepNo === i + 1 ? "step" : undefined} className={cn(stepNo === i + 1 && "font-semibold text-foreground")}>
              {i + 1} {s}
            </li>
          ))}
        </ol>
        {asking && <PlaceSwitch places={code} at={at} onAt={setAt} look={look} />}
      </div>
      {asking && shown !== undefined && (
        <div className="flex-none px-3 pt-2" data-testid="help-code">
          <PlaceCode place={shown} client={look.source} bare startContext={3} className="h-[139px]" />
        </div>
      )}
      <div className="min-h-0 flex-1 overflow-auto px-3 py-2 text-[13px]">
        {folder && !(q.kind === "ignore_folder" && !q.key.endsWith("/")) && (asking || (step.kind === "preview" && mode === "include")) && <FolderFiles files={files} look={look} />}
        {step.kind === "answer" && direct && <p className="m-0 text-muted-foreground">{mode === "remove" ? "Previewing the removal…" : "Previewing the line for .graphveinignore…"}</p>}
        {step.kind === "answer" && !direct && (
          <fieldset className="m-0 grid gap-1.5 border-0 p-0">
            <legend className="sr-only">{q.question}</legend>
            {q.answer.prefix !== undefined && <PrefixField answer={q.answer.prefix} value={prefix} onChange={setPrefix} />}
            {q.presets.length > COMBOBOX_AT && (
              <input
                type="search"
                role="searchbox"
                aria-label={`Search the ${String(q.presets.length)} answers`}
                placeholder={`Search the ${String(q.presets.length)} answers`}
                value={filter}
                onChange={(e) => {
                  setFilter(e.target.value);
                }}
                className="h-7 rounded-md border bg-background px-2 text-[13px]"
              />
            )}
            {presets.map((p) => (
              <label key={p.id} className="flex items-start gap-2" data-testid="help-preset">
                <input type="radio" name={id} value={p.id} checked={choice === p.id} onChange={() => { setChoice(p.id); }} className="mt-1" />
                <span className="grid gap-0.5">
                  <span>{p.label}</span>
                  {p.evidence.length > 0 && places(p.evidence) !== asked && <PresetPlaces places={p.evidence} look={look} />}
                </span>
              </label>
            ))}
            {q.answer.other && (
              <label className="flex items-start gap-2" data-testid="help-other">
                <input type="radio" name={id} value="other" checked={choice === "other"} onChange={() => { setChoice("other"); }} className="mt-1" />
                <span className="grid flex-1 gap-0.5">
                  <span>Other</span>
                  {q.answer.hint !== "" && (
                    <span className="text-[12px] text-muted-foreground" data-testid="help-other-hint">
                      <CodeText text={q.answer.hint} />
                    </span>
                  )}
                  <input
                    type="text"
                    aria-label="Other answer"
                    aria-describedby={`${id}-ex`}
                    value={other}
                    placeholder={q.answer.example}
                    onFocus={() => { setChoice("other"); }}
                    onChange={(e) => { setOther(e.target.value); setChoice("other"); }}
                    className="h-7 max-w-[420px] rounded-md border bg-background px-2 font-mono text-[12.5px]"
                    data-testid="help-other-input"
                  />
                  <span id={`${id}-ex`} className="text-[12px] text-muted-foreground" data-testid="help-other-example">
                    {q.answer.example !== "" && (
                      <>
                        For example <code className="rounded bg-muted px-1 font-mono">{q.answer.example}</code>
                        {q.answer.result !== "" && (
                          <>
                            {" "}
                            → <span className="font-mono">{q.answer.result}</span>
                          </>
                        )}
                      </>
                    )}
                    <More text={q.answer.more} />
                  </span>
                  {check !== null && <span role="status" className="text-[12px] text-dynamic" data-testid="help-other-check">{check}</span>}
                </span>
              </label>
            )}
            {q.hidden.length > 0 && (
              <p className="m-0 text-[12px] text-muted-foreground">
                Not offered: {q.hidden.map((h) => `${h.key} at ${h.file}:${String(h.line)} (${h.text})`).join("; ")}.
              </p>
            )}
            {q.notes.map((n) => (
              <p key={n} className="m-0 text-[12px] text-muted-foreground"><CodeText text={n} /></p>
            ))}
            {q.suggested !== null && <SuggestedLine s={q.suggested} />}
          </fieldset>
        )}
        {(step.kind === "preview" || step.kind === "done") && <PreviewView p={step.preview} />}
        {step.kind === "done" && (
          <p className="m-0 mt-2 font-medium" role="status" data-testid="help-done">
            {step.preview.source === "remove" ? `Removed from ${step.preview.file}: the question is open again.` : `Written to ${step.preview.file}.`} {step.reindex ? (step.preview.source === "remove" ? "Index again to apply the removal." : mode === "include" ? "Index again to read the folder." : "Index again to apply it: what it changes is then marked “declared by you”.") : ""}
          </p>
        )}
        {step.kind === "failed" && <p className="m-0 text-destructive" role="alert">{step.message}</p>}
      </div>
      <div className="flex flex-none flex-wrap items-center gap-2 border-t px-3 py-1.5">
        {step.kind === "answer" && !direct && (
          <button type="button" disabled={request() === null || busy} onClick={preview} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="help-preview">
            Preview
          </button>
        )}
        {step.kind === "preview" && (
          <>
            {!direct && (
              <button type="button" onClick={() => { setStep({ kind: "answer" }); }} className="h-7 rounded-md border px-3 text-[13px]">
                Back
              </button>
            )}
            <button type="button" disabled={step.preview.text === null || busy} onClick={() => { confirm(step.preview); }} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="help-confirm">
              {mode === "remove" ? `Remove from ${step.preview.file}` : `Confirm and write ${step.preview.file}`}
            </button>
          </>
        )}
        {step.kind === "failed" && !direct && (
          <button type="button" onClick={() => { setStep({ kind: "answer" }); }} className="h-7 rounded-md border px-3 text-[13px]">
            Back
          </button>
        )}
        <span className="flex-1" />
        <button type="button" onClick={onClose} className="h-7 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent" data-testid="help-skip">
          {step.kind === "done" ? "Close" : mode === "answer" ? "Skip / not sure" : "Cancel"}
        </button>
      </div>
    </div>
  );
}

/** PrefixField asks for the text a function puts in front of the path. What
 * its request writes there is offered, never filled in by itself. */
function PrefixField({ answer, value, onChange }: { answer: PrefixAnswer; value: string; onChange: (v: string) => void }) {
  const id = useId();
  return (
    <div className="grid gap-0.5 border-b pb-2" data-testid="help-prefix">
      <label htmlFor={id}>Text in front of the path</label>
      <span id={`${id}-hint`} className="text-[12px] text-muted-foreground">
        {answer.hint}
      </span>
      <span className="flex flex-wrap items-center gap-2">
        <input
          id={id}
          type="text"
          aria-describedby={`${id}-hint`}
          value={value}
          onChange={(e) => {
            onChange(e.target.value);
          }}
          className="h-7 w-[260px] max-w-full rounded-md border bg-background px-2 font-mono text-[12.5px]"
          data-testid="help-prefix-input"
        />
        {answer.suggested !== "" && (
          <button
            type="button"
            disabled={value === answer.suggested}
            onClick={() => {
              onChange(answer.suggested);
            }}
            className="h-7 rounded-md border bg-background px-2.5 text-[12.5px] hover:bg-accent disabled:opacity-50"
            data-testid="help-prefix-use"
          >
            Use <code className="font-mono">{answer.suggested}</code>
          </button>
        )}
      </span>
    </div>
  );
}

function PreviewView({ p }: { p: Preview }) {
  const parts = Object.entries(p.summary).filter(([, v]) => v > 0);
  return (
    <div className="grid gap-1.5" data-testid="help-preview-view">
      {p.refused !== null && <p className="m-0 text-destructive">Not written: {p.refused}</p>}
      {p.note !== null && <p className="m-0 text-dynamic" data-testid="help-note">{p.note}</p>}
      {p.source === "remove" && <p className="m-0 font-medium">Removing the declaration: {p.value}</p>}
      <p className="m-0">
        <span className="font-medium">{p.class === "exact" ? "Exact preview" : "Estimate (exact after you index again)"}</span>
        {parts.length > 0 ? `: ${parts.map(([k, v]) => `${formatCount(v)} ${partWords(k, v)}`).join(", ")}` : ": no link changes"}
      </p>
      {p.items.items.length > 0 && (
        <ul className="m-0 grid list-none gap-0.5 p-0 text-[12.5px]">
          {p.items.items.slice(0, 5).map((it) => (
            <li key={`${it.record}${it.name}${String(it.line)}`}>
              <span className="font-mono">{it.name}</span> <span className="text-muted-foreground">{placeName(it)}</span>{" "}
              {it.before !== null && it.after !== null && (
                <span className="text-muted-foreground">
                  {it.before.status}
                  {it.before.confidence !== null ? ` · ${confidenceNumber(it.before.confidence)}` : ""} → {it.after.status}
                  {it.after.confidence !== null ? ` · ${confidenceNumber(it.after.confidence)}` : ""}
                </span>
              )}
              {it.after?.assumes.some((a) => a.startsWith("user_declared")) === true && (
                <TooltipProvider delayDuration={200}>
                  <span className="ml-1 inline-flex align-middle">
                    <MarkerIcon hit={{ kind: "declared", text: "Declared by you: this link depends on your answer." }} active />
                  </span>
                </TooltipProvider>
              )}
            </li>
          ))}
          {p.items.total > 5 && <li className="text-muted-foreground">and {formatCount(p.items.total - 5)} more</li>}
        </ul>
      )}
      {p.diff !== "" && <pre className="m-0 max-h-[96px] overflow-auto rounded border bg-muted/40 p-1.5 text-[11.5px] leading-snug" data-testid="help-diff">{p.diff}</pre>}
      <p className="m-0 text-[12px] text-muted-foreground" data-testid="help-checks">{[p.checks.length > 0 ? `Checked: ${p.checks.join("; ")}.` : "", p.not_checked.length > 0 ? `Not checked: ${p.not_checked.join("; ")}.` : "", p.next].filter((x) => x !== "").join(" ")}</p>
    </div>
  );
}

const ROW_BUTTON = "h-7 flex-none rounded-md border bg-background px-2.5 text-[13px] font-medium outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring";

/** answerText is an answer as it was chosen: the words of its preset. */
function answerText(q: Question, value: string): string {
  return q.presets.find((p) => p.value === value && p.source === "choice")?.label ?? value;
}

/** declaredColumns is the marker column of the answers listed together. */
export function declaredColumns(list: readonly Question[]): readonly MarkerKind[] {
  return markerColumns(list.map(declaredHits));
}

/** PresetPlaces is where an answer to choose was found. */
function PresetPlaces({ places: list, look }: { places: readonly CodePlace[]; look: Looking }) {
  return (
    <span className="flex flex-wrap items-center gap-x-2 text-[12px] text-muted-foreground">
      {list.map((e, i) => (
        <span key={`${placeName(e)}${String(i)}`} className="inline-flex min-w-0 items-center gap-1">
          <span className="[overflow-wrap:anywhere]">{placeName(e)}</span>
          <PlacePair place={e} ide={look.ide} peek={look.peek ?? null} />
        </span>
      ))}
    </span>
  );
}

/** QuestionRow is one question: what it asks, where, and what an answer
 * changes; or the answer given, with "Change" and "Remove". */
export function QuestionRow({ q, columns, active, onAnswer, client, look, onDone, onClose }: { look: Looking; q: Question; columns: readonly MarkerKind[]; active: Mode | null; onAnswer: (m: Mode) => void; client: QuestionsClient; onDone: () => void; onClose: () => void }) {
  const under = q.declared === null ? `${places(q.evidence.slice(0, 2))} · ${gainWords(q)}` : `Your answer: ${answerText(q, q.declared.value)}${q.declared.used ? "" : ` · ${unusedWords(q.declared.reason)}`}${q.evidence.length > 0 ? ` · ${places(q.evidence.slice(0, 2))}` : ""}`;
  // A folder is no place in the code: its files are in the opened answer.
  const first = q.kind === "include_folder" && q.declared === null ? undefined : q.evidence[0];
  return (
    <li id={questionAnchor(q)} className="group/mrow scroll-mt-3 border-t py-2" data-testid="help-question" data-kind={q.kind} data-answered={q.declared !== null ? "true" : "false"}>
      <div className="flex min-w-0 items-start gap-2 text-[13px]">
        <span className="min-w-0 flex-1 pt-px [overflow-wrap:anywhere]">
          <CodeText text={askedText(q)} />
        </span>
        <MarkerSlots columns={columns} hits={declaredHits(q)} active={active !== null} className="mt-1" />
        {q.declared === null && (
          <button type="button" aria-expanded={active !== null} onClick={() => { onAnswer("answer"); }} className={cn(ROW_BUTTON, "min-w-[70px]")} data-testid="help-answer">
            {active !== null ? "Close" : "Answer"}
          </button>
        )}
        {q.declared !== null && canChange(q) && (
          <button type="button" aria-expanded={active === "change"} onClick={() => { onAnswer("change"); }} className={ROW_BUTTON} data-testid="help-change">
            Change
          </button>
        )}
        {q.declared !== null && (
          <button type="button" aria-expanded={active === "remove"} onClick={() => { onAnswer("remove"); }} className={ROW_BUTTON} data-testid="help-remove">
            Remove
          </button>
        )}
      </div>
      <div className="flex min-h-6 items-center gap-2 text-[12.5px] text-muted-foreground">
        <span className="min-w-0 flex-1 truncate" title={under} data-testid={q.declared === null ? "help-place" : "help-answered"}>
          {under}
        </span>
        {first !== undefined && <PlacePair place={first} ide={look.ide} peek={look.peek ?? null} inRow />}
      </div>
      {active !== null && <StepBox key={active} q={q} mode={active} client={client} look={look} onDone={onDone} onClose={onClose} />}
    </li>
  );
}

/** questionAnchor is a question row's element id, which the
 * "declared by you" markers of other views link to. */
export function questionAnchor(q: { kind: string; key: string }): string {
  return `help-${q.kind}-${q.key.replace(/[^A-Za-z0-9_-]/g, "_")}`;
}

/** Environments lists the environment files and the values of the variables
 * addresses are built on, closed at rest. */
export function Environments({ a }: { a: QuestionsAnswer }) {
  const env = a.environments;
  if (env.files.length === 0) return null;
  return (
    <details className="rounded-md border px-3 py-1.5" data-testid="help-environments">
      <summary className="cursor-pointer text-[13px] font-medium">
        Environments <span className="font-normal text-muted-foreground">· {formatCount(env.files.length)} {env.files.length === 1 ? "file" : "files"} · links use {env.use}</span>
      </summary>
      <div className="mt-1.5 grid gap-1.5 text-[12.5px]">
        <p className="m-0 text-muted-foreground">
          {env.files.map((f) => `${f.label}: ${f.file}${f.example ? " (example)" : ""}${f.state !== "read" ? ` (${f.state === "changed" ? "changed since this index, not read" : "not found"})` : ""}${f.not_listed > 0 ? `, ${formatCount(f.not_listed)} more ${f.not_listed === 1 ? "variable" : "variables"} not read` : ""}`).join(" · ")}
        </p>
        {env.rows.length > 0 && (
          <table className="w-full border-collapse text-left">
            <thead>
              <tr className="text-muted-foreground">
                <th className="py-0.5 pr-3 font-medium">Variable</th>
                <th className="py-0.5 pr-3 font-medium">Values per environment</th>
                <th className="py-0.5 font-medium">Used by</th>
              </tr>
            </thead>
            <tbody>
              {env.rows.map((r) => (
                <tr key={r.key} className="border-t align-top">
                  <td className="py-0.5 pr-3 font-mono">{r.key}</td>
                  <td className="py-0.5 pr-3">
                    {r.values.map((v) => (
                      <div key={`${v.file}:${String(v.line)}`}>
                        {v.label}: {v.value !== null ? <span className="font-mono">{v.value}</span> : <span className="text-muted-foreground">{v.hidden}</span>} <span className="text-muted-foreground">({v.file}:{v.line})</span>
                      </div>
                    ))}
                  </td>
                  <td className="py-0.5 tabular-nums">{r.used_by > 0 ? `${r.used_by.toLocaleString("en-US")} calls` : "–"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </details>
  );
}

const NO_EDITOR: IdeStatus = { available: false, error: null, label: null, editor: null, source: null };

/** AddHelper lists the repository's functions, hooks and components to
 * declare one no question asks about (rows HR-48 and HR-49). Choosing one
 * shows its question in place of the list; nothing is typed but the search.
 * The list has the fixed height of the step box, so loading and searching
 * move nothing. */
export function AddHelper({ asked, helpers, client, source, onDone, onClose }: { source?: SourceClient | undefined; asked: ReadonlySet<string>; helpers: HelpersClient; client: QuestionsClient; onDone: () => void; onClose: () => void }) {
  const [search, setSearch] = useState("");
  const [found, setFound] = useState<{ search: string; list: HelperList } | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const [chosen, setChosen] = useState<Question | null>(null);
  const { requestEditor } = useEditor();
  const peek = usePeek(useId());
  const ide = found?.list.ide ?? NO_EDITOR;
  useEffect(() => {
    if (requestEditor === undefined) return;
    const controller = new AbortController();
    const wanted = search.trim();
    const t = setTimeout(
      () => {
        helpers.list(wanted, { signal: controller.signal, ...withEditor(requestEditor) }).then(
          (list) => {
            if (controller.signal.aborted) return;
            setFound({ search: wanted, list });
            setFailed(null);
          },
          () => {
            if (!controller.signal.aborted) setFailed("The functions did not load. Change the search or open the list again.");
          },
        );
      },
      wanted === "" ? 0 : 250,
    );
    return () => {
      clearTimeout(t);
      controller.abort();
    };
  }, [search, helpers, requestEditor]);

  const choose = (id: string) => {
    helpers.question(id, withEditor(requestEditor)).then(
      (q) => {
        peek.show(null);
        setFailed(null);
        setChosen(q);
      },
      (err: unknown) => {
        setFailed(err instanceof Error ? err.message : String(err));
      },
    );
  };

  // A function that a question already asks about is left out until the search
  // names it.
  const items = found === null ? [] : found.list.items.filter((h) => found.search !== "" || !asked.has(h.function));

  if (chosen !== null) {
    const hits = declaredHits(chosen);
    return (
      <div data-testid="help-add-question">
        <ol className="m-0 list-none rounded-md border p-0 px-3">
          <QuestionRow
            q={chosen}
            columns={markerColumns([hits])}
            active={chosen.declared === null ? "answer" : "change"}
            client={client}
            look={{ ide, source }}
            onAnswer={() => {
              setChosen(null);
            }}
            onDone={onDone}
            onClose={() => {
              setChosen(null);
            }}
          />
        </ol>
      </div>
    );
  }
  return (
    <div className="flex h-[300px] flex-col overflow-hidden rounded-md border bg-background" data-testid="help-add-list">
      <div className="grid flex-none gap-1.5 border-b px-3 py-2 text-[13px]">
        <span>Choose the function, hook or component that sends requests for its callers.</span>
        <input
          type="search"
          aria-label="Search functions by name or file"
          placeholder="Search functions by name or file"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
          }}
          className="h-7 rounded-md border bg-background px-2 text-[13px]"
          data-testid="help-add-search"
        />
      </div>
      <div className="min-h-0 flex-1 overflow-auto text-[13px]">
        {failed !== null && (
          <p className="m-0 px-3 py-2 text-destructive" role="alert">
            {failed}
          </p>
        )}
        {found === null && failed === null && <p className="m-0 px-3 py-2 text-muted-foreground">Loading the functions…</p>}
        {found !== null && items.length === 0 && (
          <p className="m-0 px-3 py-2 text-muted-foreground" data-testid="help-add-none">
            {found.search === "" ? (found.list.items.length > 0 ? "The questions here ask about every function that can be added." : "No exported function here takes a parameter and is called outside tests.") : `No function matches "${found.search}". The list has the exported functions that take a parameter and are called outside tests.`}
          </p>
        )}
        {found !== null && (
          <ul className="m-0 list-none p-0">
            {items.map((h) => (
              <li key={h.function} className="group/mrow flex items-center border-b border-dashed pr-3 hover:bg-accent" ref={peek.place !== null && placeName(peek.place) === placeName(h) ? (el) => { if (el !== null && "scrollIntoView" in el) el.scrollIntoView({ block: "nearest" }); } : undefined}>
                <button
                  type="button"
                  disabled={h.read && !h.declared}
                  onClick={() => {
                    choose(h.function);
                  }}
                  className="grid min-w-0 flex-1 gap-0.5 px-3 py-1.5 text-left focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
                  data-testid="help-add-item"
                >
                  <span className="flex min-w-0 items-baseline gap-2">
                    <span className="font-mono font-medium">{h.component ? `<${h.name}>` : h.name}</span>
                    <span className="min-w-0 truncate text-[12px] text-muted-foreground" title={placeName(h)}>
                      {placeName(h)}
                    </span>
                    {h.declared && <span className="ml-auto flex-none text-[12px] text-muted-foreground">declared by you</span>}
                    {!h.declared && !h.read && asked.has(h.function) && <span className="ml-auto flex-none text-[12px] text-muted-foreground">asked here</span>}
                    {h.read && !h.declared && <span className="ml-auto flex-none text-[12px] text-muted-foreground">already read, no answer needed</span>}
                  </span>
                  <span className="truncate text-[12px] text-muted-foreground">
                    {helperUse(h)}
                    {h.example !== "" && (
                      <>
                        , for example with <span className="font-mono">{h.example}</span>
                      </>
                    )}
                  </span>
                </button>
                <PlacePair place={h} ide={ide} peek={peek} inRow />
              </li>
            ))}
          </ul>
        )}
      </div>
      {peek.place !== null && <PlaceCode place={peek.place} client={source} bare startContext={3} panelId={peek.panelId} onClose={peek.close} className="h-[139px] flex-none border-t" />}
      <div className="flex flex-none items-center gap-2 border-t px-3 py-1.5">
        <span className="text-[12px] text-muted-foreground" data-testid="help-add-count">
          {found?.list.truncated === true ? `First ${formatCount(items.length)} shown: search to narrow the list` : ""}
        </span>
        <span className="flex-1" />
        <button type="button" onClick={onClose} className="h-7 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent" data-testid="help-add-close">
          Close
        </button>
      </div>
    </div>
  );
}

function helperUse(h: { component: boolean; callers: number }): string {
  const n = formatCount(h.callers);
  if (h.component) return h.callers === 1 ? `${n} place shows it` : `${n} places show it`;
  return h.callers === 1 ? `${n} place calls it` : `${n} places call it`;
}

/** SuggestedLine names a suggested target route as routes are shown
 * (method, path, file:line) with a link to the route; it is a
 * suggestion, never a link of the call. */
function SuggestedLine({ s }: { s: Suggested }) {
  return (
    <p className="m-0 text-[12px] text-muted-foreground" data-testid="help-suggested">
      The path matches one route of this repository:{" "}
      <a href={apiHash({ ...parseApiParams(""), sel: s.route, tests: false })} className="font-mono text-brand-text hover:underline" title="Open the route">
        {s.path !== "" ? `${s.method} ${s.path}`.trim() : s.file}
      </a>
      {s.path !== "" && <span className="font-mono">{"  "}{s.line > 0 ? `${s.file}:${String(s.line)}` : s.file}</span>} (a suggestion, not a link).
    </p>
  );
}
