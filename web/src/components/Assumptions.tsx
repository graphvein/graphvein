// The one component for assumptions, on every page (developer decision
// 2026-12-23): one muted line above a list, closed, so the list starts
// right below it; the marker on each item that rests on one. See
// lib/assumptions.ts for the words.

import { useId } from "react";

import { CodeText } from "@/components/CodeText";
import { MarkerIcon } from "@/components/markers/Markers";
import { PlaceNames, TEXT_BUTTON, usePlaces } from "@/components/Places";
import { useFold } from "@/components/fold";
import { TooltipProvider } from "@/components/ui/tooltip";
import { assumptionTitle, PLACE, sentence, sharedLine, who, type Assumption, type SharedLine, type SharedWords } from "@/lib/assumptions";
import { counted, plainText, type Noun } from "@/lib/words";
import { cn } from "@/lib/utils";

/** AssumptionMark is the marker of one item, with every assumption the
 * item rests on in its tooltip and name; nothing when it rests on none. focusable: as in
 * MarkerIcon. */
export function AssumptionMark({ list, active = false, focusable }: { list: readonly Assumption[]; active?: boolean; focusable?: boolean | undefined }) {
  if (list.length === 0) return null;
  return (
    <TooltipProvider delayDuration={200}>
      <MarkerIcon hit={{ kind: "assumption", text: assumptionTitle(list) }} active={active} focusable={focusable} />
    </TooltipProvider>
  );
}

function Only({ only }: { only: NonNullable<SharedLine["only"]> }) {
  const [single] = only.places;
  const places = usePlaces(only.places, only.lead ?? counted(only.places.length, PLACE));
  return (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {only.before}
      {only.lead !== null && places.button}
      <CodeText text={only.after} />
      {only.lead === null && only.places.length === 1 && single !== undefined && (
        <>
          {" "}
          <PlaceNames places={[single]} />
        </>
      )}
      {only.lead === null && only.places.length > 1 && <> {places.button}</>}
      {places.list}
    </span>
  );
}

function Item({ a, n, resting, total, noun }: { a: Assumption; n: number; resting: number; total: number; noun: Noun }) {
  const [single] = a.places;
  const places = usePlaces(a.places, a.lead ?? counted(a.places.length, PLACE));
  const text = a.lead !== null ? a.clause.slice(a.lead.length) : sentence(a.clause);
  return (
    <li className="[overflow-wrap:anywhere]" title={a.full === a.clause ? undefined : plainText(`${a.named === true ? a.full : sentence(a.full)}.`)} data-testid="assumption-item">
      {a.lead !== null && places.button}
      <CodeText text={text} />
      {a.lead === null && a.places.length === 1 && single !== undefined && (
        <>
          {" ("}
          <PlaceNames places={[single]} />)
        </>
      )}
      .{a.lead === null && a.places.length > 1 && <> {places.button}</>}
      {n < resting && <span> ({who(n, total, noun).text})</span>}
      {a.declared && (
        <>
          {" "}
          <a href={a.change ?? "#/unread"} className="text-brand-text underline decoration-brand-text/35 underline-offset-[3px]" data-testid="declared-change">
            change or remove
          </a>
        </>
      )}
      {places.list}
    </li>
  );
}

/** AssumptionLine is the line above a list: items are the list's rows,
 * each with the ids of the assumptions it rests on. One short assumption
 * is its own sentence; else the line says how many there are and opens to
 * them. place names the kind of list, for the remembered choice; words are the
 * list's own words for the line. */
export function AssumptionLine({ place, items, all, noun, words, className }: { place: string; items: readonly (readonly string[])[]; all: readonly Assumption[]; noun: Noun; words?: SharedWords; className?: string | undefined }) {
  const [open, setOpen] = useFold(`assumptions:${place}`);
  const region = useId();
  const line = sharedLine(items, all, noun, words);
  if (line === null) return null;
  const count = counted(line.list.length, { one: "assumption", many: "assumptions" });
  return (
    <div className={cn("flex min-w-0 items-start gap-1 text-[12.5px] leading-[18px] text-muted-foreground", className)} data-testid="assumption-line">
      <TooltipProvider delayDuration={200}>
        <MarkerIcon hit={{ kind: "assumption", text: `Graphvein couldn't check ${line.list.length === 1 ? "this assumption" : "these assumptions"} in the code` }} active />
      </TooltipProvider>
      {line.only !== null ? (
        <Only only={line.only} />
      ) : (
        <div className="min-w-0 flex-1">
          {line.text} ·{" "}
          <button
            type="button"
            aria-expanded={open}
            aria-controls={region}
            aria-label={`${open ? "Hide" : "Show"} ${count}`}
            onClick={() => {
              setOpen(!open);
            }}
            className={TEXT_BUTTON}
            data-testid="assumptions-toggle"
          >
            {open ? "Hide" : "Show"}
          </button>
          <ul id={region} hidden={!open} className="mt-0.5 grid list-disc gap-0.5 pb-1 pl-4 marker:text-border">
            {open && line.list.map((x) => <Item key={x.assumption.id} a={x.assumption} n={x.n} resting={line.resting} total={items.length} noun={noun} />)}
          </ul>
        </div>
      )}
    </div>
  );
}
