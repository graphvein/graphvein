// The places a sentence is about: grouped by file, each a link to the
// editor where the server sent one. Few places stand in the sentence;
// many are behind a button that says how many.

import { Fragment, useId, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import type { Place } from "@/lib/assumptions";
import { codeName } from "@/lib/words";
import { cn } from "@/lib/utils";
import { PlaceLink } from "@/sections/explorer/chipLinks";

/** TEXT_BUTTON is a button inside a sentence. */
export const TEXT_BUTTON =
  "rounded-[4px] text-foreground/80 underline decoration-foreground/30 underline-offset-[3px] outline-none hover:decoration-foreground focus-visible:ring-2 focus-visible:ring-ring";

function shortFile(file: string): string {
  return file.split("/").slice(-2).join("/");
}

/** PlaceNames writes places by file: with names one line per file,
 * "agents/index.js checkBan:187, uaParser:188"; without, one run of text,
 * "agents/v1.js:1337, 1351, routes.js:4". */
export function PlaceNames({ places, className }: { places: readonly Place[]; className?: string }) {
  const files = new Map<string, Place[]>();
  for (const p of places) files.set(p.file, [...(files.get(p.file) ?? []), p]);
  const groups = [...files.entries()];
  const file = (f: string) => (
    <span className="font-mono text-[11.5px] text-muted-foreground" title={f}>
      {shortFile(f)}
    </span>
  );
  if (places.every((p) => p.name === ""))
    return (
      <span className={cn("[overflow-wrap:anywhere]", className)} data-testid="places">
        {groups.map(([f, list], g) => (
          <Fragment key={f}>
            {file(f)}
            {list.map((p, i) => (
              <Fragment key={i}>
                {i > 0 && ", "}
                {p.line > 0 && <PlaceLink file={p.file} line={p.line} colon={i === 0} />}
              </Fragment>
            ))}
            {g < groups.length - 1 && ", "}
          </Fragment>
        ))}
      </span>
    );
  return (
    <span className={cn("grid min-w-0 gap-0.5", className)} data-testid="places">
      {groups.map(([f, list]) => (
        <span key={f} className="min-w-0 leading-5 [overflow-wrap:anywhere]">
          {file(f)}{" "}
          {list.map((p, i) => {
            const name = codeName(p.name);
            return (
              <span key={i} title={`${p.name}\n${p.file}:${String(p.line)}`}>
                <span className={cn("text-foreground/80", name === "inline function" ? "text-[12.5px]" : "font-mono text-[12px]")}>{name}</span>
                {p.line > 0 && <PlaceLink file={p.file} line={p.line} />}
                {i < list.length - 1 && ", "}
              </span>
            );
          })}
        </span>
      ))}
    </span>
  );
}

/** usePlaces is the button that opens a sentence's places, and the list
 * for the line below it. Escape in the list closes it and gives the focus
 * back to the button. */
export function usePlaces(places: readonly Place[], text: string, title?: string): { button: ReactNode; list: ReactNode } {
  const [open, setOpen] = useState(false);
  const region = useId();
  const ref = useRef<HTMLButtonElement>(null);
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || !open) return;
    e.stopPropagation();
    setOpen(false);
    ref.current?.focus();
  };
  return {
    button: (
      <button
        ref={ref}
        type="button"
        aria-expanded={open}
        aria-controls={region}
        title={title}
        onKeyDown={onKeyDown}
        onClick={() => {
          setOpen(!open);
        }}
        className={TEXT_BUTTON}
        data-testid="places-button"
      >
        {text}
      </button>
    ),
    list: (
      <div id={region} hidden={!open} onKeyDown={onKeyDown} className="pt-0.5 pb-1 pl-3">
        {open && <PlaceNames places={places} />}
      </div>
    ),
  };
}
