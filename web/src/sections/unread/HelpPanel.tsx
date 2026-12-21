// "Help Graphvein read more" (ADR 0108, claim contract help-read-more,
// variant A): one ranked list of questions at the top of "What Graphvein
// couldn't read", with kind filters; each question opens an inline step box
// (answer -> preview -> confirm) of a fixed height, so moving between steps
// never shifts the page. Answers are chosen from the presets the server
// found while indexing (none pre-selected), or typed in "Other" with an
// example from this repository; "Skip / not sure" writes nothing. The
// confirm writes through the guarded edits; the records it changes are
// labelled "declared by you" at the next index run. The panel is
// collapsible; the choice is remembered in this browser.

import { useEffect, useId, useMemo, useState } from "react";

import { KindChip, MarkerIcon, MarkerLegend, MarkerSlots } from "@/components/markers/Markers";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { fetchQuestions, httpQuestionsClient, type AnswerRequest, type KindId, type Preview, type Question, type QuestionsAnswer, type QuestionsClient, type QuestionsFetcher, type Suggested } from "@/api/questions";
import { formatCount } from "@/lib/count";
import { confidenceNumber } from "@/lib/labels";
import { countWords, markerColumns, markerCounts, MARKERS, type MarkerDef, type MarkerHit, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { apiHash, parseApiParams } from "@/sections/api/params";

/** HELP_PANEL_KEY stores the panel's open or closed choice ("open",
 * "closed"); absent means the default (open when there are questions). */
export const HELP_PANEL_KEY = "graphvein.help-panel.v1";

/** TOP is how many questions the open panel lists before "Show all". */
const TOP = 5;

/** COMBOBOX_AT: more presets than this get a search field. */
const COMBOBOX_AT = 7;

let memoryChoice: "open" | "closed" | null = null;

export function readPanelChoice(): "open" | "closed" | null {
  try {
    const v = window.localStorage.getItem(HELP_PANEL_KEY);
    return v === "open" || v === "closed" ? v : null;
  } catch {
    return memoryChoice;
  }
}

function writePanelChoice(v: "open" | "closed") {
  memoryChoice = v;
  try {
    window.localStorage.setItem(HELP_PANEL_KEY, v);
  } catch {
    // Blocked storage keeps the choice for this page only.
  }
}

/** KIND_MARKER is each kind's icon in the shared marker table (T117):
 * and colour in its kind chip on a question row and in the filters (the
 * legend), and the key in the header. */
const KIND_MARKER: Record<KindId, MarkerKind> = {
  route_prefix: "help_route_prefix",
  client_wrapper: "help_client_wrapper",
  env_base: "help_env_base",
  unplaced_outbound: "help_unplaced_outbound",
  ignore_folder: "help_ignore_folder",
};

/** KIND_WORD is each kind's word in the list and the filters, the word of
 * its kind chip in the marker table (developer decision 2026-12-14). */
const KIND_WORD = Object.fromEntries(Object.entries(KIND_MARKER).map(([k, m]) => [k, (MARKERS[m] as MarkerDef).word ?? MARKERS[m].plain])) as Record<KindId, string>;

/** KindIcon is a kind's icon in a fixed 14 px box, not focusable (it sits
 * in buttons), its words beside it or in the accessible name. */
function KindIcon({ kind, className }: { kind: KindId; className?: string }) {
  const d = MARKERS[KIND_MARKER[kind]];
  return <d.Icon aria-hidden="true" className={cn("size-3.5 flex-none", className)} />;
}

/** Code renders a text whose `quoted` parts are code (question texts name
 * functions, hops and variables that way). */
export function Code({ text }: { text: string }) {
  const parts = text.split("`");
  if (parts.length % 2 === 0) return <>{text}</>;
  return (
    <>
      {parts.map((part, i) =>
        i % 2 === 1 ? (
          <code key={i} className="rounded bg-muted px-1 font-mono text-[0.92em]">
            {part}
          </code>
        ) : (
          part
        ),
      )}
    </>
  );
}

/** unusedWords is why a declaration is not used: a "declared but not
 * placed: <reason>" as the server words it (row HR-43), else "not used". */
function unusedWords(reason: string | null): string {
  if (reason === null) return "not used";
  return reason.startsWith("declared but not placed") ? reason : `not used: ${reason}`;
}

/** declaredHits is a question's "declared by you" marker (none when it is
 * open). */
function declaredHits(q: Question): MarkerHit[] {
  if (q.declared === null) return [];
  const where = `graphvein.yaml line ${String(q.declared.line)}: ${q.declared.value}`;
  if (!q.declared.used) return [{ kind: "declared_unused", text: `Declared by you, ${unusedWords(q.declared.reason)} (${where})` }];
  return [{ kind: "declared", text: `Declared by you (${where}). Change or remove it here.` }];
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
      return links > 0 ? `makes ${plural(links, "link", "links")} exact` : `${plural(n("calls"), "call", "calls")} build on it`;
    }
    case "client_wrapper":
      return `adds up to ${plural(n("calls_added"), "call", "calls")}`;
    case "unplaced_outbound":
      return unplacedGainWords(p, plural);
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

/** summaryLine is the collapsed panel's one line. */
export function summaryLine(a: QuestionsAnswer): string {
  const open = a.questions.items.filter((q) => q.declared === null).length;
  if (a.questions.items.length === 0) return "Nothing to ask: every unknown here needs code Graphvein cannot read yet";
  if (open === 0) return `every question is answered (${formatCount(a.questions.items.length)} declared by you)`;
  let s = `${formatCount(open)} ${open === 1 ? "question" : "questions"}`;
  if (a.gain.reads_more > 0) s += ` · answers add or change up to ${formatCount(a.gain.reads_more)} ${a.gain.reads_more === 1 ? "link or record" : "links and records"}`;
  if (a.gain.left_out > 0) s += ` · leaving out folders removes ${formatCount(a.gain.left_out)} ${a.gain.left_out === 1 ? "record" : "records"}`;
  return s;
}

/** partWords words a preview count's key ("calls_added") for its count:
 * "call added" for one, "calls added" otherwise. */
export function partWords(key: string, n: number): string {
  const words = key.split("_");
  if (n === 1 && words[0] !== undefined && words[0].endsWith("s")) words[0] = words[0].slice(0, -1);
  return words.join(" ");
}

function where(e: { file: string; line: number | null }): string {
  return e.line === null ? e.file : `${e.file}:${String(e.line)}`;
}

type Step = { kind: "answer" } | { kind: "preview"; preview: Preview } | { kind: "done"; preview: Preview; reindex: boolean } | { kind: "failed"; message: string };

/** StepBox answers one question inline: answer, preview, confirm. Its
 * height is fixed so the page never moves between steps. */
type Mode = "answer" | "change" | "remove";

function StepBox({ q, mode, client, onDone, onClose }: { q: Question; mode: Mode; client: QuestionsClient; onDone: () => void; onClose: () => void }) {
  const id = useId();
  const [choice, setChoice] = useState<string | null>(null);
  const [other, setOther] = useState("");
  const [filter, setFilter] = useState("");
  const [checked, setChecked] = useState<{ value: string; text: string } | null>(null);
  const [step, setStep] = useState<Step>({ kind: "answer" });
  const [busy, setBusy] = useState(false);
  const presets = useMemo(() => {
    const f = filter.trim().toLowerCase();
    return f === "" ? q.presets : q.presets.filter((p) => p.label.toLowerCase().includes(f) || p.value.toLowerCase().includes(f));
  }, [q.presets, filter]);

  // Row HR-36: a removal goes straight to its preview.
  useEffect(() => {
    if (mode !== "remove") return;
    const controller = new AbortController();
    client.preview({ kind: q.kind, key: q.key, action: "remove" }, { signal: controller.signal }).then(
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
  }, [mode, q.kind, q.key, client]);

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

  const stepNo = step.kind === "answer" ? 1 : step.kind === "preview" ? 2 : 3;
  return (
    <div className="mt-1.5 grid h-[300px] grid-rows-[auto_1fr_auto] overflow-hidden rounded-md border bg-background" data-testid="help-steps" data-step={step.kind}>
      <ol className="m-0 flex list-none gap-3 border-b px-3 py-1.5 text-[12.5px] text-muted-foreground" aria-label="Steps">
        {(mode === "remove" ? ["Remove", "Preview", "Removed"] : [mode === "change" ? "Change answer" : "Answer", "Preview", "Declared"]).map((s, i) => (
          <li key={s} aria-current={stepNo === i + 1 ? "step" : undefined} className={cn(stepNo === i + 1 && "font-semibold text-foreground")}>
            {i + 1} {s}
          </li>
        ))}
      </ol>
      <div className="min-h-0 overflow-auto px-3 py-2 text-[13px]">
        {step.kind === "answer" && mode === "remove" && <p className="m-0 text-muted-foreground">Previewing the removal…</p>}
        {step.kind === "answer" && mode !== "remove" && (
          <fieldset className="m-0 grid gap-1.5 border-0 p-0">
            <legend className="sr-only">{q.question}</legend>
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
                  {p.evidence.length > 0 && <span className="text-[12px] text-muted-foreground">{p.evidence.map((e) => where(e)).join(" · ")}</span>}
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
                      <Code text={q.answer.hint} />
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
              <p key={n} className="m-0 text-[12px] text-muted-foreground">{n}</p>
            ))}
            {q.suggested !== null && <SuggestedLine s={q.suggested} />}
          </fieldset>
        )}
        {(step.kind === "preview" || step.kind === "done") && <PreviewView p={step.preview} />}
        {step.kind === "done" && (
          <p className="m-0 mt-2 font-medium" role="status" data-testid="help-done">
            {step.preview.source === "remove" ? `Removed from ${step.preview.file}: the question is open again.` : `Written to ${step.preview.file}.`} {step.reindex ? (step.preview.source === "remove" ? "The records lose the declaration at the next index run." : "It applies at the next index run: re-index to see the records labelled declared by you.") : ""}
          </p>
        )}
        {step.kind === "failed" && <p className="m-0 text-destructive" role="alert">{step.message}</p>}
      </div>
      <div className="flex flex-wrap items-center gap-2 border-t px-3 py-1.5">
        {step.kind === "answer" && mode !== "remove" && (
          <button type="button" disabled={request() === null || busy} onClick={preview} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="help-preview">
            Preview
          </button>
        )}
        {step.kind === "preview" && (
          <>
            {mode !== "remove" && (
              <button type="button" onClick={() => { setStep({ kind: "answer" }); }} className="h-7 rounded-md border px-3 text-[13px]">
                Back
              </button>
            )}
            <button type="button" disabled={step.preview.text === null || busy} onClick={() => { confirm(step.preview); }} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="help-confirm">
              {mode === "remove" ? `Remove from ${step.preview.file}` : `Confirm and write ${step.preview.file}`}
            </button>
          </>
        )}
        {step.kind === "failed" && (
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

function PreviewView({ p }: { p: Preview }) {
  const parts = Object.entries(p.summary).filter(([, v]) => v > 0);
  return (
    <div className="grid gap-1.5" data-testid="help-preview-view">
      {p.refused !== null && <p className="m-0 text-destructive">Not written: {p.refused}</p>}
      {p.note !== null && <p className="m-0 text-dynamic" data-testid="help-note">{p.note}</p>}
      {p.source === "remove" && <p className="m-0 font-medium">Removing the declaration: {p.value}</p>}
      <p className="m-0">
        <span className="font-medium">{p.class === "exact" ? "Exact preview" : "Estimated preview (exact after the next index run)"}</span>
        {parts.length > 0 ? `: ${parts.map(([k, v]) => `${formatCount(v)} ${partWords(k, v)}`).join(", ")}` : ": no link changes"}
      </p>
      {p.items.items.length > 0 && (
        <ul className="m-0 grid list-none gap-0.5 p-0 text-[12.5px]">
          {p.items.items.slice(0, 5).map((it) => (
            <li key={`${it.record}${it.name}${String(it.line)}`}>
              <span className="font-mono">{it.name}</span> <span className="text-muted-foreground">{where(it)}</span>{" "}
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
                    <MarkerIcon hit={{ kind: "declared", text: "Declared by you: this link rests on your answer." }} active />
                  </span>
                </TooltipProvider>
              )}
            </li>
          ))}
          {p.items.total > 5 && <li className="text-muted-foreground">and {formatCount(p.items.total - 5)} more</li>}
        </ul>
      )}
      {p.diff !== "" && <pre className="m-0 max-h-[96px] overflow-auto rounded border bg-muted/40 p-1.5 text-[11.5px] leading-snug" data-testid="help-diff">{p.diff}</pre>}
      <p className="m-0 text-[12px] text-muted-foreground">Checked: {p.checks.join("; ")}. Not checked: {p.not_checked.join("; ")}.</p>
    </div>
  );
}

function QuestionRow({ q, columns, active, onAnswer, client, onDone, onClose }: { q: Question; columns: readonly MarkerKind[]; active: Mode | null; onAnswer: (m: Mode) => void; client: QuestionsClient; onDone: () => void; onClose: () => void }) {
  const canChange = q.presets.length > 0 || q.answer.other;
  return (
    <li id={questionAnchor(q)} className="group/mrow scroll-mt-3 border-b border-dashed py-2 last:border-b-0" data-testid="help-question" data-kind={q.kind} data-answered={q.declared !== null ? "true" : "false"}>
      <div className="flex min-w-0 flex-wrap items-start gap-x-2 gap-y-1 text-[13px]">
        <span className="flex w-[150px] flex-none" title={MARKERS[KIND_MARKER[q.kind]].full} data-testid="help-kind-chip">
          <KindChip kind={KIND_MARKER[q.kind]} />
        </span>
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <Code text={q.question} />
        </span>
        <MarkerSlots columns={columns} hits={declaredHits(q)} active={active !== null} className="mt-[1px]" />
        {q.declared === null && (
          <button type="button" aria-expanded={active !== null} onClick={() => { onAnswer("answer"); }} className="h-7 rounded-md border bg-background px-2.5 text-[13px] font-medium hover:bg-accent" data-testid="help-answer">
            {active !== null ? "Close" : "Answer"}
          </button>
        )}
        {q.declared !== null && canChange && (
          <button type="button" aria-expanded={active === "change"} onClick={() => { onAnswer("change"); }} className="h-7 rounded-md border bg-background px-2.5 text-[13px] hover:bg-accent" data-testid="help-change">
            Change answer
          </button>
        )}
        {q.declared !== null && (
          <button type="button" aria-expanded={active === "remove"} onClick={() => { onAnswer("remove"); }} className="h-7 rounded-md border bg-background px-2.5 text-[13px] hover:bg-accent" data-testid="help-remove">
            Remove declaration
          </button>
        )}
      </div>
      <div className="mt-0.5 text-[12.5px] text-muted-foreground">
        {q.declared !== null && (
          <span data-testid="help-answered">
            Answered: {q.declared.value}
            {!q.declared.used && <span className="text-destructive">{` · ${unusedWords(q.declared.reason)}`}</span>} ·{" "}
          </span>
        )}
        {q.evidence.slice(0, 2).map((e) => where(e)).join(" · ")}
        {q.declared === null && ` · ${gainWords(q)}`}
      </div>
      {active !== null && <StepBox key={active} q={q} mode={active} client={client} onDone={onDone} onClose={onClose} />}
    </li>
  );
}

/** questionAnchor is a question row's element id, which the
 * "declared by you" markers of other views link to. */
export function questionAnchor(q: { kind: string; key: string }): string {
  return `help-${q.kind}-${q.key.replace(/[^A-Za-z0-9_-]/g, "_")}`;
}

function Environments({ a }: { a: QuestionsAnswer }) {
  const env = a.environments;
  if (env.files.length === 0) return null;
  return (
    <details className="rounded-md border px-3 py-1.5" data-testid="help-environments">
      <summary className="cursor-pointer text-[13px] font-medium">
        Environments <span className="font-normal text-muted-foreground">· {env.files.length} {env.files.length === 1 ? "file" : "files"} · links use {env.use}</span>
      </summary>
      <div className="mt-1.5 grid gap-1.5 text-[12.5px]">
        <p className="m-0 text-muted-foreground">
          {env.files.map((f) => `${f.label}: ${f.file}${f.example ? " (example)" : ""}${f.state !== "read" ? ` (${f.state === "changed" ? "changed since this index, not read" : "not found"})` : ""}${f.not_listed > 0 ? `, ${String(f.not_listed)} more ${f.not_listed === 1 ? "variable" : "variables"} not read` : ""}`).join(" · ")}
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
                  <td className="py-0.5 tabular-nums">{r.used_by > 0 ? `${String(r.used_by)} calls` : "–"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </details>
  );
}

/** HelpPanel is the panel; fetcher and client are replaced in tests. */
export function HelpPanel({ run, fetcher = fetchQuestions, client = httpQuestionsClient }: { run: string; fetcher?: QuestionsFetcher; client?: QuestionsClient }) {
  const [reload, setReload] = useState(0);
  // The last answer stays shown while a reload runs, so the panel keeps
  // its place.
  const [a, setAnswer] = useState<QuestionsAnswer | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    fetcher({ signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) setAnswer(data);
      },
      () => {
        // The page's own request reports a failed load.
      },
    );
    return () => {
      controller.abort();
    };
  }, [run, reload, fetcher]);
  const [choice, setChoiceState] = useState(readPanelChoice);
  const [kind, setKind] = useState<KindId | "all">("all");
  const [all, setAll] = useState(false);
  const [active, setActive] = useState<{ key: string; mode: Mode } | null>(null);
  const panelId = useId();

  if (a === null) {
    // One line while loading, the height of the collapsed panel.
    return <div className="h-[42px] animate-pulse rounded-[calc(var(--radius)+2px)] border bg-muted/40" data-testid="help-panel-loading" />;
  }
  if (!a.available) return null;
  const openCount = a.questions.items.filter((q) => q.declared === null).length;
  const none = a.questions.items.length === 0;
  const open = !none && (choice === null ? openCount > 0 : choice === "open");
  const shown = a.questions.items.filter((q) => kind === "all" || q.kind === kind);
  const list = all ? shown : shown.slice(0, TOP);
  const key = (q: Question) => `${q.kind}\u0000${q.key}`;
  // The "declared by you" markers: one slot per kind the list uses, and
  // their legend (plain words with counts) under the filters.
  const hits = shown.map(declaredHits);
  const columns = markerColumns(hits);
  const counts = markerCounts(hits);
  const legend = columns.map((k) => ({ kind: k, count: countWords(counts.get(k) ?? 0, shown.length, (counts.get(k) ?? 0) === shown.length && shown.length > 1) }));

  return (
    <section className="rounded-[calc(var(--radius)+2px)] border bg-card" data-testid="help-panel" data-open={open ? "true" : "false"}>
      <h2 className="m-0 text-[15px]">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={panelId}
          disabled={none}
          onClick={() => {
            const next = open ? "closed" : "open";
            writePanelChoice(next);
            setChoiceState(next);
          }}
          className={cn("flex min-h-[42px] w-full flex-wrap items-center gap-x-2 gap-y-1 px-4 py-2 text-left focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none", none && "cursor-default")}
          data-testid="help-toggle"
        >
          {!none && <span aria-hidden="true" className="w-3 text-muted-foreground">{open ? "▾" : "▸"}</span>}
          <span className={cn("font-semibold", none && "font-normal text-muted-foreground")}>Help Graphvein read more</span>
          <span className={cn("text-[13px] font-normal", none ? "text-muted-foreground" : "text-muted-foreground")} data-testid="help-summary">
            · {summaryLine(a)}
          </span>
          <span className="flex-1" />
          {a.kinds
            .filter((k) => k.count > 0)
            .map((k) => (
              <span key={k.id} className="inline-flex items-center gap-1 text-[12px] font-normal text-muted-foreground tabular-nums" data-testid="help-kind-count">
                <KindIcon kind={k.id} className="text-foreground" />
                {MARKERS[KIND_MARKER[k.id]].plain} · {k.count}
              </span>
            ))}
        </button>
      </h2>
      {open && (
        <div id={panelId} className="grid gap-2 border-t px-4 py-2.5">
          <div className="flex flex-wrap gap-1.5" role="group" aria-label="Filter questions by kind">
            {[{ id: "all" as const, label: "All", count: a.questions.items.length }, ...a.kinds.filter((k) => a.questions.items.some((q) => q.kind === k.id)).map((k) => ({ id: k.id, label: KIND_WORD[k.id], count: a.questions.items.filter((q) => q.kind === k.id).length }))].map((f) => (
              <button
                key={f.id}
                type="button"
                aria-pressed={kind === f.id}
                onClick={() => {
                  setKind(f.id);
                }}
                className={cn(
                  "inline-flex h-7 items-center gap-1 rounded-full border px-2.5 text-[12.5px] focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                  f.id === "all" ? (kind === f.id ? "border-brand-text/50 bg-brand-soft text-brand-text" : "bg-background") : cn((MARKERS[KIND_MARKER[f.id]] as MarkerDef).chip, "font-medium"),
                  f.id !== "all" && kind === f.id && "ring-2 ring-current/60",
                )}
                data-testid="help-filter"
              >
                {f.id !== "all" && <KindIcon kind={f.id} />}
                {f.label} <span className="tabular-nums">{f.count}</span>
              </button>
            ))}
          </div>
          {a.settings?.state === "changed" && (
            <p className="m-0 text-[12.5px] text-dynamic">graphvein.yaml changed since this index ({a.settings.changed_keys.join(", ")}): re-index to apply the declarations.</p>
          )}
          {legend.length > 0 && <MarkerLegend items={legend} />}
          <ol className="m-0 grid list-none p-0">
            {list.map((q) => (
              <QuestionRow
                key={key(q)}
                q={q}
                columns={columns}
                active={active?.key === key(q) ? active.mode : null}
                client={client}
                onAnswer={(mode) => {
                  setActive(active?.key === key(q) && active.mode === mode ? null : { key: key(q), mode });
                }}
                onDone={() => {
                  setReload((r) => r + 1);
                }}
                onClose={() => {
                  setActive(null);
                }}
              />
            ))}
          </ol>
          {shown.length > TOP && (
            <button type="button" onClick={() => { setAll(!all); }} className="justify-self-start text-[12.5px] font-medium text-brand-text underline decoration-brand-text/35 underline-offset-[3px]" data-testid="help-show-all">
              {all ? "Show the first 5" : `Show all ${formatCount(shown.length)}`}
            </button>
          )}
          <Environments a={a} />
        </div>
      )}
    </section>
  );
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
