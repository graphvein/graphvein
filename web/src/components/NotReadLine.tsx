// What was found and not read, said where a page is incomplete because of it
// (ADR 0095, ADR 0147). The server writes one line per kind (libraries for
// HTTP routes, database tables, background jobs ...) and names the pages that
// show it, so this file holds no wording of its own about a kind. One kind is
// one sentence; several are one closed line that opens into theirs.

import { ChevronRight, CircleHelp } from "lucide-react";
import { useId } from "react";

import type { FrameworksNotRead, NotReadLine } from "@/api/architecture";
import { useFold } from "@/components/fold";
import { cn } from "@/lib/utils";
import { formatCount } from "@/lib/count";

/** The places that show lines. The Overview has two: a card for the
 * interfaces and everything else, and one for the data. */
export type NotReadPlace = "api" | "schema" | "architecture" | "overview" | "overview-data";

/** notReadLines are the lines a place shows; an unknown list gives none. */
export function notReadLines(n: FrameworksNotRead | null | undefined, place: NotReadPlace): NotReadLine[] {
  if (n === null || n === undefined || !n.known) return [];
  switch (place) {
    case "architecture":
      return n.lines;
    case "overview":
      return n.lines.filter((l) => !l.pages.includes("schema"));
    case "overview-data":
      return n.lines.filter((l) => l.pages.includes("schema"));
    default:
      return n.lines.filter((l) => l.pages.includes(place));
  }
}

/** OWN_ROUTERS is the line of the routes that go through the project's own
 * router. It names files, not libraries, and hides the most: where routes are
 * listed it stands open, as a sentence of its own. */
export const OWN_ROUTERS = "own_routers";

/** GENERATED is the line of the generated clients that aren't in the
 * repository: no library either, and a sentence of its own. */
export const GENERATED = "generated_clients";

/** PREFIX starts every line of libraries; the closed line says it for all. */
const PREFIX = "Found, not read: ";

/** SHOWN is the number of names on the closed line. */
const SHOWN = 5;

/** notReadSummary is the closed line: the first names and how many more. A
 * library of which some was read stands with what wasn't: "Effect (6 commands,
 * 4 tools)". */
export function notReadSummary(lines: NotReadLine[]): string {
  const shown = lines.filter((l) => l.id !== OWN_ROUTERS && l.id !== GENERATED);
  const parts = new Map<string, string[]>();
  for (const p of shown.flatMap((l) => l.parts ?? [])) {
    const at = p.lastIndexOf(": ");
    parts.set(p.slice(0, at), [...(parts.get(p.slice(0, at)) ?? []), p.slice(at + 2)]);
  }
  const names = [...new Set(shown.flatMap((l) => l.names))].map((n) => (parts.has(n) ? `${n} (${parts.get(n)?.join(", ") ?? ""})` : n));
  const more = names.length - SHOWN;
  return `${PREFIX}${names.slice(0, more > 1 ? SHOWN : names.length).join(", ")}${more > 1 ? ` and ${formatCount(more)} more` : ""}`;
}

/** madeBefore reports an index of an older extractor, which names no library
 * that isn't read. */
export function madeBefore(value: FrameworksNotRead | null | undefined): boolean {
  return value?.known === false && value.reason === "before_pass";
}

/** NotReadNote is a place's lines, or nothing. */
export function NotReadNote({ value, place, className }: { value: FrameworksNotRead | null | undefined; place: NotReadPlace; className?: string }) {
  const all = notReadLines(value, place);
  const sentences = all.filter((l) => l.id === GENERATED || (l.id === OWN_ROUTERS && place !== "architecture"));
  const lines = all.filter((l) => !sentences.includes(l));
  const [open, setOpen] = useFold(`not-read-${place}`);
  const list = useId();
  const icon = <CircleHelp aria-hidden="true" className="mt-[3px] size-3.5 flex-none" />;
  if (madeBefore(value) && (place === "api" || place === "schema" || place === "overview-data")) {
    return (
      <p className={cn("m-0 flex gap-1.5 text-[12.5px] text-muted-foreground", className)} data-testid={`not-read-${place}`}>
        {icon}
        <span className="min-w-0">An older version of Graphvein made this index, so it doesn&apos;t say which libraries aren&apos;t read. Re-index to see them.</span>
      </p>
    );
  }
  if (all.length === 0) return null;
  const sentence = (l: NotReadLine) => (
    <p key={l.id} className="m-0 flex gap-1.5" data-line={l.id}>
      {icon}
      <span className="min-w-0 [overflow-wrap:anywhere]">
        {l.text} {l.means}
      </span>
    </p>
  );
  if (lines.length <= 1) {
    return (
      <div className={cn("grid gap-0.5 text-[12.5px] text-muted-foreground", className)} data-testid={`not-read-${place}`}>
        {[...sentences, ...lines].map(sentence)}
      </div>
    );
  }
  return (
    <div className={cn("text-[12.5px] text-muted-foreground", className)} data-testid={`not-read-${place}`}>
      {sentences.map(sentence)}
      <button
        type="button"
        aria-expanded={open}
        aria-controls={list}
        className="flex max-w-full gap-1.5 rounded-sm text-left hover:text-foreground"
        onClick={() => {
          setOpen(!open);
        }}
      >
        {icon}
        <span className="min-w-0 [overflow-wrap:anywhere]">{notReadSummary(lines)}</span>
        <ChevronRight aria-hidden="true" className={cn("mt-[3px] size-3.5 flex-none transition-transform", open && "rotate-90")} />
      </button>
      {open && (
        <ul id={list} className="m-0 mt-1 grid list-none gap-1 p-0 pl-5">
          {lines.map((l) => (
            <li key={l.id} data-line={l.id} className="[overflow-wrap:anywhere]">
              <b className="font-medium text-foreground">{l.title}:</b> {l.text.replace(PREFIX, "")} {l.means}
            </li>
          ))}
          <li>
            <a href="#/unread" className="underline underline-offset-2 hover:text-foreground">
              Couldn&apos;t read
            </a>
          </li>
        </ul>
      )}
    </div>
  );
}
