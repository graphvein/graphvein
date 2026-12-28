// The parts of "Text in files" in the jump-to palette (ADR 0127): the kinds
// of files, the options beside the search box, and the matching lines by
// file. The palette (JumpTo.tsx) holds the state and the keys.

import { Braces, CaseSensitive, Clock, FolderSearch, PanelRight, Regex, Route, Table2, Terminal, type LucideIcon } from "lucide-react";
import { useLayoutEffect, useState, type ReactNode, type RefObject } from "react";

import type { IdeLink, IdeStatus } from "@/api/endpoints";
import { TEXT_SCOPES, type TextPlace, type TextRange } from "@/api/searchText";
import { EditorLink } from "@/components/EditorLink";
import { IdeCaveat, IdeMark } from "@/components/IdeParts";
import { RepoBadge } from "@/components/RepoBadge";
import { useEditor } from "@/hooks/useEditor";
import { formatCount } from "@/lib/count";
import { presentIde } from "@/lib/ide";
import { cn } from "@/lib/utils";
import { Method } from "@/sections/api/parts";
import { SCOPE_LABEL, countText, fitLine, limitText, moreText, nothingText, notSearched, pieces, type TextOptions, type TextRow } from "@/shell/textModel";
import { TEXT_PAGE, type Found } from "@/shell/useTextSearch";

/** CHIP is a kind chip of either side; below 1100 px it is tighter, so that
 * a row of them fits beside the switch. */
export const CHIP = "inline-flex h-7 flex-none items-center gap-1.5 rounded-full border px-2.5 text-[13px] whitespace-nowrap max-[1099px]:gap-1 max-[1099px]:px-1.5 max-[1099px]:text-[12px]";
export const CHIP_ON = "border-brand/50 bg-brand-soft font-medium text-brand-text";

/** ROW_BUTTON is a button at the right of a row. */
export const ROW_BUTTON = "grid h-[22px] w-[26px] flex-none place-items-center rounded-[5px] border bg-background text-muted-foreground hover:text-foreground [&_svg]:size-3.5";

/** PanelButton opens or closes the side panel. */
export function PanelButton({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  const name = open ? "Close the preview (←)" : "Show the file here (→)";
  return (
    <button
      type="button"
      title={name}
      aria-label={name}
      aria-pressed={open}
      onClick={(e) => {
        e.stopPropagation();
        onToggle();
      }}
      className={cn(ROW_BUTTON, open && "border-brand/50 bg-brand-soft text-brand-text hover:text-brand-text")}
      data-testid="panel-toggle"
    >
      <PanelRight aria-hidden="true" />
    </button>
  );
}

/** EditorButton is the editor's logo as a link to a line, with the app's
 * tooltip and first-click chooser (EditorLink). instead replaces what a
 * click does. Without a link it is an empty place of the same size. */
export function EditorButton({ link, status, place, returnFocus, instead }: { link: IdeLink | null; status: IdeStatus | null; place: string; returnFocus: () => void; instead?: () => void }) {
  const editor = useEditor();
  const view = presentIde(status, link, editor, "This row has no line to open");
  if (view.href === null) return <span className="w-[26px] flex-none" title={view.title} data-testid="row-no-editor" />;
  return (
    <EditorLink
      href={view.href}
      place={place}
      label={view.text}
      detail={view.title}
      aria-label={view.name}
      tabIndex={-1}
      returnFocus={returnFocus}
      onClick={(e) => {
        e.stopPropagation();
        if (instead === undefined) return;
        e.preventDefault();
        instead();
      }}
      className={cn(ROW_BUTTON, "relative")}
      data-testid="row-editor"
    >
      <IdeMark view={view} />
      {view.caveat !== null && (
        <span className="absolute -top-1 -right-1 rounded-full bg-background [&_svg]:size-2.5">
          <IdeCaveat view={view} />
        </span>
      )}
    </EditorLink>
  );
}

const PLACE_ICON: Readonly<Record<string, LucideIcon>> = { route: Route, api_operation: Route, server_action: Route, table: Table2, cli_command: Terminal, mcp_tool: Terminal };

/** Place names the function, route or declaration around a line. Cut names
 * and paths lose their start, never their end. */
export function Place({ place, className }: { place: TextPlace; className?: string }) {
  const Icon = PLACE_ICON[place.kind] ?? Braces;
  const http = place.path !== null && place.method !== null;
  const text = place.path ?? place.name;
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5", className)} title={`${place.kind.replace(/_/g, " ")} ${http ? `${place.method ?? ""} ` : ""}${text}`}>
      <Icon aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />
      {http && <Method method={place.method} className="flex-none" />}
      <span className={cn("min-w-0 truncate [direction:rtl]", http && "font-mono")}>
        <bdi>{text}</bdi>
      </span>
      {place.test && <span className="flex-none rounded-[4px] border px-1 text-[11px] text-muted-foreground">test</span>}
    </span>
  );
}

/** ScopeChips are the kinds of files with their counts. */
export function ScopeChips({ found, options, onOptions }: { found: Found | null; options: TextOptions; onOptions: (o: TextOptions) => void }) {
  const a = found?.answer ?? null;
  return (
    <>
      {TEXT_SCOPES.map((s) => {
        const on = options.scope === s;
        const n = a?.by_scope[s].lines ?? null;
        return (
          <button
            key={s}
            type="button"
            aria-pressed={on}
            onClick={() => {
              if (!on) onOptions({ ...options, scope: s });
            }}
            className={cn(CHIP, on ? CHIP_ON : "hover:bg-accent", n === 0 && !on && "text-muted-foreground")}
            data-testid="text-scope"
            data-scope={s}
          >
            {SCOPE_LABEL[s]}
            <span className={cn("tabular-nums", n === null && "invisible")}>{n === null ? "0" : countText(n, a)}</span>
          </button>
        );
      })}
    </>
  );
}

/** TextControls are the options at the right of the search box: case,
 * expression and folder, off at rest. */
export function TextControls({ options, onOptions, onDone }: { options: TextOptions; onOptions: (o: TextOptions) => void; onDone: () => void }) {
  const [folder, setFolder] = useState(options.path !== "");
  const [typed, setTyped] = useState(options.path);
  const setPath = (path: string) => {
    if (path !== options.path) onOptions({ ...options, path });
  };
  const button = (on: boolean) => cn("grid size-7 flex-none place-items-center rounded-md border border-transparent text-muted-foreground hover:bg-accent hover:text-foreground [&_svg]:size-[18px]", on && "border-brand/50 bg-brand-soft text-brand-text hover:bg-brand-soft hover:text-brand-text");
  return (
    <>
      {folder && (
        <span className="flex h-7 w-[min(250px,34%)] flex-none items-center gap-1.5 rounded-md border bg-background px-2 text-[13px]">
          <span className="text-muted-foreground">in</span>
          <input
            autoFocus
            value={typed}
            onChange={(e) => {
              setTyped(e.target.value);
            }}
            onKeyDown={(e) => {
              if (e.key !== "Enter") return;
              e.preventDefault();
              setPath(typed.trim());
              onDone();
            }}
            onBlur={() => {
              setPath(typed.trim());
            }}
            placeholder="web/src or **/*.ts"
            aria-label="Folder, file or pattern to search in"
            spellCheck={false}
            className="min-w-0 flex-1 bg-transparent font-mono text-[12.5px] outline-none placeholder:text-muted-foreground/70"
            data-testid="text-path"
          />
        </span>
      )}
      <span className="flex flex-none items-center gap-0.5">
        <button type="button" title="Match upper and lower case" aria-label="Match upper and lower case" aria-pressed={options.caseSensitive} onClick={() => { onOptions({ ...options, caseSensitive: !options.caseSensitive }); }} className={button(options.caseSensitive)} data-testid="text-case">
          <CaseSensitive aria-hidden="true" />
        </button>
        <button type="button" title="Regular expression" aria-label="Regular expression" aria-pressed={options.regexp} onClick={() => { onOptions({ ...options, regexp: !options.regexp }); }} className={button(options.regexp)} data-testid="text-regexp">
          <Regex aria-hidden="true" />
        </button>
        <button
          type="button"
          title="Search only in a folder or file"
          aria-label="Search only in a folder or file"
          aria-pressed={folder}
          // The field's blur must not come first: closing it drops the folder.
          onMouseDown={(e) => {
            e.preventDefault();
          }}
          onClick={() => {
            setFolder(!folder);
            if (!folder) return;
            setTyped("");
            setPath("");
            onDone();
          }}
          className={button(folder)}
          data-testid="text-folder"
        >
          <FolderSearch aria-hidden="true" />
        </button>
      </span>
    </>
  );
}

/** Line is a matching line, cut so that its first match is in view. */
function Line({ text, ranges, room }: { text: string; ranges: readonly TextRange[]; room: number }) {
  const fit = fitLine(text, ranges, room);
  return (
    <>
      {pieces(fit.text, fit.ranges).map((p, i) =>
        p.match ? (
          <mark key={i} className="rounded-[3px] bg-brand-soft text-brand-text shadow-[0_0_0_1px_hsl(var(--brand)/.35)]">
            {p.text}
          </mark>
        ) : (
          p.text
        ),
      )}
    </>
  );
}

function FileHead({ row, project, every }: { row: TextRow; project: boolean; every: boolean }) {
  const f = row.file;
  const at = f.file.lastIndexOf("/") + 1;
  return (
    <li role="presentation" className="sticky top-0 z-10 flex h-[30px] items-center gap-2 bg-popover px-4 pt-1.5 text-[12.5px]" data-testid="text-file">
      <span className="min-w-0 truncate font-mono [direction:rtl]" title={f.file}>
        <bdi>
          <span className="text-muted-foreground">{f.file.slice(0, at)}</span>
          <span className="font-medium">{f.file.slice(at)}</span>
        </bdi>
      </span>
      <span className="flex-none text-[11.5px] text-muted-foreground tabular-nums">{formatCount(f.lines)}</span>
      {every && f.scope !== "production" && <span className="flex-none rounded-[4px] border px-1 text-[11px] text-muted-foreground">{f.scope}</span>}
      {f.changed && <span className="flex-none text-[11.5px] text-muted-foreground">changed since the index</span>}
      {project && <RepoBadge repository={f.repository} />}
      <span className="h-px flex-1 bg-border" />
    </li>
  );
}

/** useRoom measures how many characters of a line are in view, from the
 * first line's cell and the width of the font; 0 before it is known. */
function useRoom(list: RefObject<HTMLUListElement | null>, layout: string): number {
  const [room, setRoom] = useState(0);
  useLayoutEffect(() => {
    const el = list.current;
    if (el === null) return;
    const measure = () => {
      const cell = el.querySelector<HTMLElement>("[data-line-cell]");
      const ruler = el.querySelector<HTMLElement>("[data-ruler]")?.getBoundingClientRect().width ?? 0;
      if (cell !== null && ruler > 0) setRoom(Math.floor((cell.clientWidth * 10) / ruler));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [list, layout]);
  return room;
}

/** TextResults is the list's content for an answer. */
export function TextResults({
  found,
  rows,
  selected,
  project,
  listId,
  listRef,
  panel,
  onHover,
  onPick,
  onPanel,
  onOptions,
  onMore,
  returnFocus,
}: {
  found: Found;
  rows: readonly TextRow[];
  selected: number;
  project: boolean;
  listId: string;
  listRef: RefObject<HTMLUListElement | null>;
  panel: boolean;
  onHover: (index: number) => void;
  onPick: (index: number) => void;
  onPanel: () => void;
  onOptions: (change: Partial<TextOptions>) => void;
  onMore: () => void;
  returnFocus: () => void;
}): ReactNode {
  const { answer, asked } = found;
  const room = useRoom(listRef, `${String(panel)}${String(rows.length > 0)}`);
  const limit = limitText(answer);
  const nothing = nothingText(answer, asked);
  const more = moreText(answer, TEXT_PAGE);
  const every = asked.scope === "all";
  return (
    <>
      <li role="presentation" aria-hidden="true" className="invisible absolute font-mono text-[13px]">
        <span data-ruler="">0000000000</span>
      </li>
      {limit !== null && (
        <li role="presentation" className="flex min-h-9 items-center gap-2 bg-muted px-4 py-1.5 text-[13px]" data-testid="text-limit">
          <Clock aria-hidden="true" className="size-4 flex-none text-muted-foreground" />
          <span>
            <b className="font-medium">{limit.bold}</b> {limit.rest}
          </span>
        </li>
      )}
      {notSearched(answer).map((t) => (
        <li key={t} role="presentation" className="px-4 pt-2 text-[12.5px] text-muted-foreground" data-testid="text-not-searched">
          {t}
        </li>
      ))}
      {nothing !== null && (
        <li role="presentation" className="grid gap-1 px-4 pt-3 pb-2 text-[13px]" data-testid="text-nothing">
          <span className="font-medium [overflow-wrap:anywhere]">{nothing.title}</span>
          {nothing.detail !== null && <span className="text-muted-foreground">{nothing.detail}</span>}
          {nothing.elsewhere.length > 0 && (
            <span className="mt-1 flex flex-wrap gap-2">
              {nothing.elsewhere.map((e) => (
                <button
                  key={e.scope}
                  type="button"
                  onClick={() => {
                    onOptions({ scope: e.scope });
                  }}
                  className="h-7 rounded-md border px-2.5 hover:bg-accent"
                  data-testid="text-elsewhere"
                >
                  {e.label}
                </button>
              ))}
            </span>
          )}
        </li>
      )}
      {rows.map((r, i) => {
        const on = i === selected;
        const status = answer.members.find((m) => m.repository === r.file.repository)?.ide ?? null;
        return [
          r.head && <FileHead key={`head ${r.key}`} row={r} project={project} every={every} />,
          <li
            key={r.key}
            id={`${listId}-${String(i)}`}
            role="option"
            aria-selected={on}
            aria-label={`${r.file.file} line ${String(r.match.line)}: ${r.match.text}`}
            onMouseMove={() => {
              onHover(i);
            }}
            onClick={() => {
              onPick(i);
            }}
            className={cn("flex h-7 scroll-mt-[34px] scroll-mb-1 cursor-pointer items-center gap-3 border-l-2 pr-4 pl-3 text-[13px]", on ? "border-brand bg-brand-soft/70" : "border-transparent")}
            data-testid="text-row"
            data-index={i}
          >
            <span className="w-10 flex-none text-right font-mono text-[12px] text-muted-foreground tabular-nums">{r.match.line}</span>
            <span data-line-cell="" className="min-w-0 flex-1 truncate font-mono whitespace-pre">
              <Line text={r.match.text} ranges={r.match.ranges} room={room} />
            </span>
            {!panel && (
              <span className="flex w-[250px] min-w-0 flex-none justify-end text-[12px] text-muted-foreground max-[1099px]:w-[170px]" data-testid="text-place">
                {r.match.in !== null && (r.place || on) && <Place place={r.match.in} />}
              </span>
            )}
            <span className="flex w-[58px] flex-none items-center justify-end gap-1.5">
              {on && (
                <>
                  {r.file.id !== null && <PanelButton open={panel} onToggle={onPanel} />}
                  <EditorButton link={r.match.ide} status={status} place={r.key} returnFocus={returnFocus} />
                </>
              )}
            </span>
          </li>,
        ];
      })}
      {more !== null && (
        <li
          id={`${listId}-${String(rows.length)}`}
          role="option"
          aria-selected={selected === rows.length}
          onMouseMove={() => {
            onHover(rows.length);
          }}
          onClick={onMore}
          className={cn("flex h-9 cursor-pointer items-center border-l-2 pl-[64px] text-[13px] text-brand-text", selected === rows.length ? "border-brand bg-brand-soft/70" : "border-transparent")}
          data-testid="text-more"
          data-index={rows.length}
        >
          {more}
        </li>
      )}
    </>
  );
}
