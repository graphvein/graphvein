// The side panel of the jump-to palette (ADR 0127): the whole file of the
// selected row, scrolled to its line, with every match marked. The text and
// the matches come from the source endpoint (ADR 0044), a page of lines at a
// time as they come into view: its rules decide what is read, and passwords
// and tokens are "*". Only the lines in view are in the page, so a long file
// scrolls like a short one.

import { EyeOff, X } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { ApiError } from "@/api/client";
import type { TextPattern, TextRange } from "@/api/searchText";
import { PAGE_LINES, fetchSourcePage, isKnownState, type SourcePageFetcher, type SourceResponse } from "@/api/source";
import { pieces } from "@/shell/textModel";
import { HIDDEN_NOTE } from "@/components/CodePeek";
import { cn } from "@/lib/utils";

/** PanelTarget is what the panel shows. */
export interface PanelTarget {
  repository: string;
  /** The stored node the source endpoint is asked with: the file's, or a
   * declaration in it. */
  id: string;
  file: string;
  /** The line to go to; null shows the start of the file. */
  line: number | null;
  /** The text whose matches are marked; null marks none. */
  mark: TextPattern | null;
  /** The line was found in the file as it is now (a text match), not taken
   * from the index: a match has to stand on it. */
  found: boolean;
}

/** LINE_HEIGHT is the height of a line in pixels. */
const LINE_HEIGHT = 21;
/** OVERSCAN lines are drawn above and below the view. */
const OVERSCAN = 12;
/** PAD is the room above the first and below the last line. */
const PAD = 6;
/** TAB_SIZE is how many characters a tab stands for. */
const TAB_SIZE = 4;

/** pagesFor are the first lines of the pages that lines from to to are on. */
export function pagesFor(from: number, to: number): number[] {
  const out: number[] = [];
  for (let p = Math.floor((Math.max(1, from) - 1) / PAGE_LINES); p * PAGE_LINES < to; p++) out.push(p * PAGE_LINES + 1);
  return out;
}

/** columns is the width of a text in characters of a fixed-width font. */
export function columns(text: string): number {
  let n = 0;
  for (const c of text) n += c === "\t" ? TAB_SIZE - (n % TAB_SIZE) : (c.codePointAt(0) ?? 0) >= 0x1100 ? 2 : 1;
  return n;
}

/** HeldFile is what was read of one file for one text to mark. */
interface HeldFile {
  key: string;
  total: number;
  lines: ReadonlyMap<number, string>;
  marks: ReadonlyMap<number, readonly TextRange[]>;
  cut: ReadonlySet<number>;
  hidden: boolean;
  state: string;
  width: number;
  /** Grows when the file changed between two pages and is read anew. */
  round: number;
}

function hold(held: HeldFile | null, key: string, r: SourceResponse): HeldFile {
  const s = r.source;
  const total = s.file.line_count ?? 0;
  // The file changed between two pages: what was read before is not its text.
  const same = held !== null && held.key === key;
  const before = same && held.total === total && held.state === s.state ? held : null;
  const lines = new Map(before?.lines);
  const first = s.first_line ?? 1;
  let width = before?.width ?? 0;
  s.lines.forEach((l, i) => {
    lines.set(first + i, l);
    width = Math.max(width, columns(l));
  });
  return { key, total, lines, marks: new Map([...(before?.marks ?? []), ...s.marks.map((m) => [m.line, m.ranges] as const)]), cut: new Set([...(before?.cut ?? []), ...s.cut_lines]), hidden: s.hidden || before?.hidden === true, state: s.state, width, round: same ? held.round + (before === null ? 1 : 0) : 0 };
}

/** noteOf is the line above the code when the file is not what the row was
 * made from. */
function noteOf(t: PanelTarget, held: HeldFile | null): string | null {
  if (held === null || held.lines.size === 0) return null;
  if (t.found) return t.line !== null && (t.line > held.total || (held.lines.has(t.line) && !held.marks.has(t.line))) ? "This file changed after the search." : null;
  return held.state === "changed" ? "This file changed since the index. The line may have moved." : null;
}

function emptyText(state: string, file: string): string {
  switch (state) {
    case "missing":
      return `${file} is not there any more.`;
    case "too_large":
      return `${file} is larger than 4 MB and is not shown.`;
    case "binary":
      return `${file} is not a text file any more.`;
    case "not_regular":
      return `${file} is a symbolic link or not a regular file and is not read.`;
    case "unreadable":
      return `${file} could not be read.`;
    case "not_indexed":
      return `${file} is not in the index.`;
    default:
      return isKnownState(state) ? "This row has no place in a file." : `${file} cannot be shown (${state}).`;
  }
}

function failedText(err: unknown): string {
  if (err instanceof ApiError && err.status === 404) return "This entry is not in the index any more. Search again.";
  return `The file could not be loaded: ${err instanceof Error ? err.message : String(err)}`;
}

function Message({ children }: { children: ReactNode }) {
  return (
    <p className="m-0 px-4 py-3 text-[13px] text-muted-foreground" data-testid="panel-message">
      {children}
    </p>
  );
}

/** FilePanel shows target's file. title and actions fill its head; empty is
 * said when the selected row has no file to show. */
export function FilePanel({
  target,
  title,
  actions,
  empty,
  onClose,
  fetcher = fetchSourcePage,
}: {
  target: PanelTarget | null;
  title: ReactNode;
  actions: ReactNode;
  empty: string;
  onClose: () => void;
  fetcher?: SourcePageFetcher | undefined;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [view, setView] = useState({ top: 0, height: 0 });
  const [held, setHeld] = useState<HeldFile | null>(null);
  const [failed, setFailed] = useState<{ key: string; text: string } | null>(null);
  // Pages asked for, per file, so scrolling does not ask twice.
  const asked = useRef<{ key: string; pages: Set<number>; round: number; controller: AbortController } | null>(null);

  const mark = target?.mark ?? null;
  const key = target === null ? null : JSON.stringify([target.repository, target.id, mark]);
  const file = held !== null && held.key === key ? held : null;
  const line = target === null ? null : (target.line ?? 1);

  // The lines to have: those in view, and those around the target.
  const top = Math.max(1, Math.floor((view.top - PAD) / LINE_HEIGHT) + 1 - OVERSCAN);
  const visible = Math.ceil((view.height > 0 ? view.height : 420) / LINE_HEIGHT);
  const bottom = Math.min(file?.total ?? 0, top + visible + 2 * OVERSCAN);
  const wanted = useMemo(() => {
    if (line === null) return [];
    const near = file === null ? [] : pagesFor(top, bottom);
    const goal = file === null || line <= file.total ? pagesFor(file === null ? line : Math.max(1, line - OVERSCAN), file === null ? line : Math.min(file.total, line + visible)) : [];
    return [...new Set([...goal, ...near])];
  }, [file, line, top, bottom, visible]);
  const wantedKey = wanted.join();
  const round = file?.round ?? 0;

  useEffect(() => {
    if (target === null || key === null) return;
    if (asked.current?.key !== key) {
      asked.current?.controller.abort();
      asked.current = { key, pages: new Set(), round: 0, controller: new AbortController() };
    }
    const now = asked.current;
    if (round !== now.round) {
      // Another text than the pages before: only what is held was read.
      now.round = round;
      now.pages = new Set([...now.pages].filter((p) => file?.lines.has(p) === true));
    }
    for (const from of wantedKey === "" ? [] : wantedKey.split(",").map(Number)) {
      if (now.pages.has(from)) continue;
      now.pages.add(from);
      fetcher({ id: target.id, from, repository: target.repository, ...(mark !== null ? { mark } : {}) }, { signal: now.controller.signal }).then(
        (r) => {
          if (now.controller.signal.aborted) return;
          setFailed(null);
          setHeld((h) => hold(h, key, r));
        },
        (err: unknown) => {
          if (now.controller.signal.aborted) return;
          now.pages.delete(from);
          setFailed({ key, text: failedText(err) });
        },
      );
    }
    // key, the pages and the round say what to read; the rest follows from them.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, wantedKey, round, fetcher]);

  useEffect(
    () => () => {
      asked.current?.controller.abort();
      asked.current = null;
    },
    [],
  );

  useLayoutEffect(() => {
    const el = box.current;
    if (el === null) return;
    const measure = () => {
      setView((v) => (v.height === el.clientHeight ? v : { ...v, height: el.clientHeight }));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, []);

  // Go to the target once its line is here, and again for every new target.
  const ready = file !== null && line !== null && (file.lines.has(line) || line > file.total || file.total === 0);
  const goal = key === null ? null : `${key}:${String(line)}`;
  const gone = useRef<string | null>(null);
  useLayoutEffect(() => {
    const el = box.current;
    if (el === null || !ready || goal === null || gone.current === goal) return;
    gone.current = goal;
    const at = Math.min(line, Math.max(1, file.total));
    el.scrollTop = target?.line === null ? 0 : Math.max(0, PAD + (at - 1) * LINE_HEIGHT - el.clientHeight / 3);
    // Sideways only as far as the first match needs.
    const range = file.marks.get(at)?.[0];
    const text = file.lines.get(at) ?? "";
    const char = el.querySelector<HTMLElement>("[data-ruler]")?.getBoundingClientRect().width ?? 0;
    const end = range === undefined ? 0 : 64 + (char / 10) * columns(text.slice(0, range[1]));
    el.scrollLeft = end + 24 > el.clientWidth ? end - el.clientWidth / 2 : 0;
    setView((v) => ({ ...v, top: el.scrollTop }));
  }, [ready, goal, line, file, target]);

  const note = target === null ? null : noteOf(target, file);
  const problem = failed !== null && failed.key === key && file === null ? failed.text : null;
  const shown: ReactNode[] = [];
  if (file !== null) {
    for (let n = top; n <= bottom; n++) {
      const text = file.lines.get(n);
      const on = target?.line === n && note === null;
      shown.push(
        <div key={n} data-line={n} data-on={on ? "true" : undefined} className={cn("absolute left-0 flex w-full items-center gap-3 px-3 whitespace-pre", on && "bg-code-hl")} style={{ height: LINE_HEIGHT, top: PAD + (n - 1) * LINE_HEIGHT }}>
          <span aria-hidden="true" className="w-10 flex-none text-right text-[11.5px] text-muted-foreground tabular-nums select-none">
            {n}
          </span>
          <span className={cn("[tab-size:4]", !on && "text-foreground/80")}>
            {pieces(text ?? "", file.marks.get(n) ?? []).map((p, i) =>
              p.match ? (
                <mark key={i} className="rounded-[2px] bg-code-sp text-foreground" data-testid="panel-mark">
                  {p.text}
                </mark>
              ) : (
                p.text
              ),
            )}
            {file.cut.has(n) && (
              <span className="font-sans text-muted-foreground" title="This line is longer than 4,096 bytes; the rest is not shown">
                {" "}
                … line cut
              </span>
            )}
          </span>
        </div>,
      );
    }
  }

  return (
    <section aria-label={target === null ? "File" : `File ${target.file}`} className="flex h-full min-w-0 flex-col" data-testid="jump-panel" data-file={target?.file}>
      <div className="flex h-9 flex-none items-center gap-1.5 border-b pr-2 pl-3">
        <span className="flex min-w-0 flex-1 items-center" title={target === null ? undefined : `${target.file}${target.line === null ? "" : `:${String(target.line)}`}`}>
          {title}
        </span>
        {file?.hidden === true && (
          <span role="img" title={HIDDEN_NOTE} aria-label={HIDDEN_NOTE} className="grid size-[22px] flex-none place-items-center text-muted-foreground" data-testid="panel-hidden">
            <EyeOff aria-hidden="true" className="size-3.5" />
          </span>
        )}
        {actions}
        <button type="button" title="Close the preview (←)" aria-label="Close the preview" onClick={onClose} className="grid h-[22px] w-[26px] flex-none place-items-center rounded-[5px] text-muted-foreground hover:bg-accent hover:text-foreground" data-testid="panel-close">
          <X aria-hidden="true" className="size-4" />
        </button>
      </div>
      <div className="relative min-h-0 flex-1 bg-code-bg">
        <div
          ref={box}
          role="region"
          aria-label={target === null ? "Lines" : `Lines of ${target.file}`}
          onScroll={(e) => {
            const { scrollTop } = e.currentTarget;
            setView((v) => ({ ...v, top: scrollTop }));
          }}
          className="absolute inset-0 overflow-auto overscroll-contain font-mono text-[12.5px]"
          data-testid="panel-lines"
        >
          <span data-ruler="" aria-hidden="true" className="invisible absolute">
            0000000000
          </span>
          {target === null && <Message>{empty}</Message>}
          {problem !== null && <Message>{problem}</Message>}
          {file !== null && file.lines.size === 0 && <Message>{emptyText(file.state, target?.file ?? "")}</Message>}
          {file !== null && file.lines.size > 0 && (
            <div className="relative" style={{ height: file.total * LINE_HEIGHT + 2 * PAD, minWidth: `max(100%, calc(${String(file.width + 2)}ch + 76px))` }}>
              {shown}
            </div>
          )}
        </div>
        {note !== null && (
          <p role="note" className="absolute inset-x-0 top-0 m-0 flex h-7 items-center border-b bg-muted px-3 text-[12.5px]" data-testid="panel-note">
            {note}
          </p>
        )}
      </div>
    </section>
  );
}
