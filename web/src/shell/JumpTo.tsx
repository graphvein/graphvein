// Jump to (T040): the Ctrl+K / Cmd+K palette and the "Jump to…" box at the
// top of the sidebar. One search over the stored names and paths (GET
// /api/v0/search), grouped by kind in the server's order, plus the
// workspace's other entries ("Switch to <name>", GET /api/v0/workspace).
// Files and symbols open in the editor (the server-built link); routes,
// tables, Explorer operations and decision records open their section. In project mode
// every member is searched, the current member first, and opening another
// member's result switches the member. No result is never worded as proof
// of absence (row JS-14).
//
// The palette has two sides, "Routes & symbols" and "Text in files" (ADR
// 0127). The second finds lines of the indexed files (GET
// /api/v0/search/text): it searches on Enter, never while typing, and again
// when an option changes. Shift+Enter switches; each side keeps what it
// found. On both sides a side panel shows the file of the selected row
// (FilePanel.tsx).
//
// An editor link opens through the app's one first-click chooser
// (components/EditorLink.tsx, developer decision 2026-11-25): while
// neither this browser nor graphvein.yaml chose an editor, opening a file
// or symbol shows the chooser anchored to its row instead. The pick is
// stored like any other; the link for the picked editor is then asked of
// the server (the same search with editor=, the same item found again,
// within PENDING_MS) and opened; picking the editor the links already use
// opens the row's link at once.

import { Dialog, Popover } from "radix-ui";
import { ArrowLeftRight, BookOpenText, Boxes, Braces, FileText, Info, Route, Scale, Search, Table2, TextSearch, Waypoints, type LucideIcon } from "lucide-react";
import { useCallback, useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";

import { useApiRequest } from "@/hooks/useApiRequest";

import { SEARCH_KINDS, fetchSearch, type SearchAnswer, type SearchFetcher, type SearchItem, type SearchKind } from "@/api/search";
import { fetchTextSearch, type TextFetcher } from "@/api/searchText";
import type { SourcePageFetcher } from "@/api/source";
import type { IdeStatus } from "@/api/endpoints";
import { EditorChooserContent, PENDING_MS, editorNav } from "@/components/EditorLink";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";
import { RepoBadge } from "@/components/RepoBadge";
import { useEditor, withEditor } from "@/hooks/useEditor";
import { chooserNeeded, linkStatus } from "@/lib/ide";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { Method } from "@/sections/api/parts";
import {
  KIND_LABEL,
  KIND_SECTION,
  addRecent,
  buildGroups,
  chipOrder,
  flatRows,
  highlight,
  itemKey,
  matchWorkspace,
  move,
  nextGroup,
  NO_EDITOR_LINK,
  noResultText,
  panelRow,
  readPanel,
  shownLabel,
  readRecent,
  recentForIndex,
  recentKey,
  searchedText,
  servedIndex,
  targetOf,
  type JumpGroup,
  type JumpRow,
  type KindFilter,
  writePanel,
  writeRecent,
} from "@/shell/jumpModel";
import { FilePanel, type PanelTarget } from "@/shell/FilePanel";
import { CHIP, CHIP_ON, EditorButton, PanelButton, Place, ScopeChips, TextControls, TextResults } from "@/shell/TextResults";
import { NO_OPTIONS, countText, failureText, nextFile, patternOf, reachText, resultText, sameSearch, textRows, type TextAsked, type TextOptions } from "@/shell/textModel";
import { useTextSearch } from "@/shell/useTextSearch";
import type { WorkspaceEntry } from "@/api/workspace";
import { useProject } from "@/shell/project";
import { useWorkspace } from "@/shell/workspace/WorkspaceRoot";

/** goToHash opens a section's route (outside the component, so the
 * React compiler does not see a global written during render). */
function goToHash(hash: string): void {
  window.location.hash = hash;
}

/** isMac says whether the shortcut is Cmd+K rather than Ctrl+K. */
function isMac(): boolean {
  return typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
}

/** SHORTCUT_TEXT is the key the box and the footer name. */
export function shortcutText(): string {
  return isMac() ? "⌘ K" : "Ctrl K";
}

/** isJumpShortcut says whether a key event is Ctrl+K or Cmd+K. */
export function isJumpShortcut(e: { key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; shiftKey: boolean }): boolean {
  return (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k";
}

/** useJumpShortcut opens the palette on Ctrl+K / Cmd+K anywhere on the
 * page (and closes it when open). */
export function useJumpShortcut(toggle: () => void): void {
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (!isJumpShortcut(e)) return;
      e.preventDefault();
      toggle();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
  }, [toggle]);
}

function Kbd({ children }: { children: ReactNode }) {
  return <kbd className="inline-flex h-[18px] flex-none items-center rounded-[4px] border bg-background px-1 font-mono text-[11px] text-muted-foreground">{children}</kbd>;
}

/** JumpToButton is the "Jump to…" box of the sidebar; the rail shows its
 * icon. */
export function JumpToButton({ onOpen, rail = false }: { onOpen: () => void; rail?: boolean }) {
  const key = shortcutText();
  if (rail) {
    return (
      <button type="button" onClick={onOpen} aria-label={`Jump to (${key})`} title={`Jump to (${key})`} className="grid size-9 place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground" data-testid="jump-to-button">
        <Search aria-hidden="true" className="size-4" />
      </button>
    );
  }
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-keyshortcuts={isMac() ? "Meta+K" : "Control+K"}
      className="mb-2 flex h-8 w-full items-center gap-2 rounded-md border bg-background px-2 text-left text-sm text-muted-foreground shadow-xs hover:border-ring/50 hover:text-foreground"
      data-testid="jump-to-button"
    >
      <Search aria-hidden="true" className="size-4 flex-none" />
      <span className="min-w-0 flex-1 truncate">Jump to…</span>
      <Kbd>{key}</Kbd>
    </button>
  );
}

const KIND_ICON: Record<SearchKind | "workspace", LucideIcon> = {
  route: Route,
  operation: BookOpenText,
  table: Table2,
  symbol: Braces,
  file: FileText,
  decision: Scale,
  workspace: ArrowLeftRight,
};

/** The palette list keeps one height in every state (no layout shift). */
const LIST_HEIGHT = "h-[min(420px,calc(100vh-260px))]";

/** SEARCH_DELAY_MS waits for typing to pause before a request. */
export const SEARCH_DELAY_MS = 120;

/** Items per kind: a few for every kind, many for one chosen kind. */
const LIMIT_ALL = 8;
/** NO_ENTRIES is the workspace list of a server without one. */
const NO_ENTRIES: readonly WorkspaceEntry[] = [];
const LIMIT_ONE = 50;

function Highlighted({ text, query, className }: { text: string; query: string; className?: string }) {
  return (
    <span className={cn("min-w-0 truncate", className)}>
      {highlight(text, query).map((s, i) =>
        s.match ? (
          <mark key={i} className="rounded-[2px] bg-brand-soft px-0 text-brand-text">
            {s.text}
          </mark>
        ) : (
          <span key={i}>{s.text}</span>
        ),
      )}
    </span>
  );
}

function Where({ file, line, narrow = false }: { file: string; line: number | null; narrow?: boolean }) {
  // Right to left, so a long path loses its start, never its file name.
  return (
    <span className={cn("ml-auto min-w-0 flex-none truncate text-left font-mono text-[12px] text-muted-foreground [direction:rtl]", narrow ? "max-w-[32%]" : "max-w-[45%]")} title={line === null ? file : `${file}:${String(line)}`}>
      <bdi>
        {file}
        {line !== null ? `:${String(line)}` : ""}
      </bdi>
    </span>
  );
}

/** RowActions are the buttons of the selected row; every row keeps their
 * room, so nothing moves when the selection does. */
function RowActions({ narrow, children }: { narrow: boolean; children?: ReactNode }) {
  return <span className={cn("flex flex-none items-center justify-end gap-1.5 text-[12px] text-muted-foreground", narrow ? "w-[58px]" : "w-[112px]")}>{children}</span>;
}

interface RowViewProps {
  row: JumpRow;
  index: number;
  query: string;
  project: boolean;
  selected: boolean;
  id: string;
  /** The editor links' status in the row's answer. */
  status: IdeStatus | null;
  /** The side panel is open: the list has half the width. */
  panel: boolean;
  /** The row names a file the panel can show. */
  hasFile: boolean;
  onPanel: () => void;
  onPick: (editor: boolean) => void;
  onHover: () => void;
  returnFocus: () => void;
  chooser?: ReactNode;
}

function RowView({ row, index, query, project, selected, id, status, panel, onPanel, onPick, onHover, returnFocus, chooser, hasFile }: RowViewProps) {
  const Icon = KIND_ICON[row.type === "workspace" ? "workspace" : row.item.kind];
  // scroll-mb: the last row of the list ("Search in all files") covers what
  // is behind it.
  const base = cn("flex h-9 scroll-mt-8 scroll-mb-11 cursor-pointer items-center gap-2.5 border-l-2 px-4 text-[13.5px]", selected ? "border-brand bg-brand-soft/70" : "border-transparent");
  if (row.type === "workspace") {
    const e = row.entry;
    return (
      <li id={id} role="option" aria-selected={selected} className={base} onMouseMove={onHover} onClick={() => { onPick(false); }} data-testid="jump-row" data-kind="workspace" data-index={index}>
        {e.kind === "project" ? <Boxes aria-hidden="true" className="size-4 flex-none text-muted-foreground" /> : <Icon aria-hidden="true" className="size-4 flex-none text-muted-foreground" />}
        <span className="min-w-0 truncate">
          Switch to <Highlighted text={e.name} query={query} className="font-medium" />
        </span>
        <span className="text-[12px] text-muted-foreground">{e.kind === "project" ? "project" : "repository"}</span>
        <Where file={e.path} line={null} narrow={panel} />
        <RowActions narrow={panel} />
      </li>
    );
  }
  const it = row.item;
  const t = targetOf(row);
  const mono = it.kind === "route" || it.kind === "operation" || it.kind === "file";
  const li = (
    <li
      id={id}
      role="option"
      aria-selected={selected}
      aria-disabled={t.kind === "none" ? true : undefined}
      className={base}
      onMouseMove={onHover}
      onClick={(e) => {
        onPick(e.ctrlKey || e.metaKey);
      }}
      data-testid="jump-row"
      data-kind={it.kind}
      data-repository={it.repository}
      data-index={index}
    >
      <Icon aria-hidden="true" className="size-4 flex-none text-muted-foreground" />
      {(it.kind === "route" || it.kind === "operation") && <Method method={it.method} className="w-[52px] flex-none text-[12px]" />}
      {it.number !== null && <Highlighted text={it.number} query={query} className="flex-none font-mono text-[12px] text-muted-foreground" />}
      <Highlighted text={shownLabel(it)} query={query} className={cn(mono && "font-mono text-[13px]")} />
      {it.kind === "symbol" && it.node_kind !== null && <span className="flex-none text-[12px] text-muted-foreground">{it.node_kind.replace(/^rpc_/, "").replace(/_/g, " ")}</span>}
      {it.kind === "table" && it.source !== null && <span className="flex-none text-[12px] text-muted-foreground">{it.source}</span>}
      {it.test === true && <span className="flex-none rounded-[4px] border px-1 text-[11px] text-muted-foreground">test</span>}
      {project && <RepoBadge repository={it.repository} />}
      {/* A file's label is its path already. */}
      {it.kind === "file" ? <span className="ml-auto" /> : <Where file={it.file} line={it.line} narrow={panel} />}
      <RowActions narrow={panel}>
        {selected && (
          <>
            {t.kind !== "editor" && !panel && <span aria-hidden="true">{t.kind === "none" ? "no link" : "→ open"}</span>}
            {hasFile && <PanelButton open={panel} onToggle={onPanel} />}
            {it.ide !== null && (
              <EditorButton
                link={it.ide}
                status={status}
                place={row.key}
                returnFocus={returnFocus}
                // The row's own way: remembered, the palette closed, the
                // chooser beside the row.
                instead={() => {
                  onPick(true);
                }}
              />
            )}
          </>
        )}
      </RowActions>
    </li>
  );
  if (chooser === undefined) return li;
  // The editor chooser of this row, anchored to it (the row stays as is).
  return (
    <Popover.Root
      open
      onOpenChange={(o) => {
        if (!o) onPick(false);
      }}
    >
      <Popover.Anchor asChild>{li}</Popover.Anchor>
      {chooser}
    </Popover.Root>
  );
}

/** SearchFilesRow is the last row of the names: the way to the text. It
 * stays in view when the list scrolls. */
function SearchFilesRow({ query, selected, index, id, onPick, onHover }: { query: string; selected: boolean; index: number; id: string; onPick: () => void; onHover: () => void }) {
  return (
    <li
      id={id}
      role="option"
      aria-selected={selected}
      data-index={index}
      data-testid="jump-search-files"
      onMouseMove={onHover}
      onClick={onPick}
      className={cn("sticky -bottom-1 z-10 mt-1 flex h-10 cursor-pointer items-center border-t border-l-2 border-t-border bg-popover", selected ? "border-l-brand" : "border-l-transparent")}
    >
      <span className={cn("flex h-full w-full min-w-0 items-center gap-2.5 px-4 text-[13.5px]", selected && "bg-brand-soft/70")}>
        <TextSearch aria-hidden="true" className="size-4 flex-none text-muted-foreground" />
        <span className="min-w-0 truncate">
          Search in all files for <span className="font-medium">&ldquo;{query}&rdquo;</span>
        </span>
        <span className="ml-auto flex-none">
          <Kbd>{selected ? "Enter" : "Shift Enter"}</Kbd>
        </span>
      </span>
    </li>
  );
}

/** SideSwitch chooses between the names and the text. Each count takes the
 * room of its digits, at least that of two, so a side without a count yet
 * and one with a small count are equally wide. */
function SideSwitch({ text, names, lines, onNames, onText }: { text: boolean; names: string | null; lines: string | null; onNames: () => void; onText: () => void }) {
  const side = (on: boolean) => cn("inline-flex h-[30px] items-center gap-1.5 px-3 text-[13px] font-medium whitespace-nowrap max-[1099px]:gap-1 max-[1099px]:px-1.5 max-[1099px]:text-[12px]", on ? "bg-brand text-brand-foreground" : "bg-background text-muted-foreground hover:bg-accent hover:text-foreground");
  const number = "min-w-[2ch] text-left font-normal tabular-nums";
  return (
    <span role="group" aria-label="Search in" className="flex flex-none overflow-hidden rounded-[7px] border border-brand/60" data-testid="jump-sides">
      <button type="button" aria-pressed={!text} title="Search routes, tables, symbols, file names and decision records (Shift+Enter switches)" className={side(!text)} onClick={onNames} data-testid="side-names">
        <Waypoints aria-hidden="true" className="size-3.5" />
        Routes &amp; symbols
        <span className={number}>{names ?? ""}</span>
      </button>
      <button type="button" aria-pressed={text} title="Search the lines inside the files (Shift+Enter switches)" className={cn(side(text), "border-l border-brand/60")} onClick={onText} data-testid="side-text">
        <TextSearch aria-hidden="true" className="size-3.5" />
        Text in files
        <span className={number}>{lines ?? ""}</span>
      </button>
    </span>
  );
}

function KeyHint({ keys, children }: { keys: readonly string[]; children: ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1 whitespace-nowrap">
      {keys.map((k) => (
        <Kbd key={k}>{k}</Kbd>
      ))}{" "}
      {children}
    </span>
  );
}

function GroupHeading({ g }: { g: JumpGroup }) {
  const shown = g.rows.length;
  const notes: string[] = [];
  if (g.kind === "recent") notes.push("in this browser");
  else if (g.kind !== "workspace") notes.push(KIND_SECTION[g.kind]);
  if (g.split.length > 1) notes.push(g.split.map((s) => `${s.repository} ${formatCount(s.total)}`).join(" · "));
  if (g.truncated) notes.push(`${formatCount(shown)} shown, choose the chip to see more`);
  return (
    <li role="presentation" className="flex items-center gap-2 px-4 pt-3 pb-1 text-[11.5px] font-medium tracking-[.04em] text-muted-foreground uppercase">
      <span>{g.label}</span>
      <span className="tabular-nums">{formatCount(g.total)}</span>
      {notes.length > 0 && <span className="normal-case tracking-normal">· {notes.join(" · ")}</span>}
      <span className="h-px flex-1 bg-border" />
    </li>
  );
}

/** JumpToDialog is the palette. served is the repository the status
 * answer names (it keys the recent jumps outside project mode);
 * searchFetcher replaces the request in tests. The workspace entries come
 * from the workspace root (T038), which also switches without a reload. */
export function JumpToDialog({ open, ...rest }: JumpToProps & { open: boolean }) {
  // Closed, however it was, the palette forgets what was typed and found
  // and ends its requests: the next opening starts empty.
  return open ? <Palette {...rest} /> : null;
}

interface JumpToProps {
  onOpenChange: (open: boolean) => void;
  served?: string | undefined;
  searchFetcher?: SearchFetcher;
  textFetcher?: TextFetcher;
  pageFetcher?: SourcePageFetcher;
}

/** NO_REPOSITORIES is the list of absent checkouts before an answer. */
const NO_REPOSITORIES: readonly string[] = [];

function Palette({ onOpenChange, served, searchFetcher = fetchSearch, textFetcher = fetchTextSearch, pageFetcher }: JumpToProps) {
  const [query, setQuery] = useState("");
  // The query searched: the typed one once typing pauses.
  const [debounced, setDebounced] = useState("");
  const timer = useRef<number | undefined>(undefined);
  const [filter, setFilter] = useState<KindFilter>("all");
  const [member, setMember] = useState<string>("all");
  const [last, setLast] = useState<SearchAnswer | null>(null);
  const [sel, setSel] = useState<{ key: string; index: number }>({ key: "", index: -1 });
  const [note, setNote] = useState<string | null>(null);
  // The row whose editor chooser is open (its key), and the request for
  // the picked editor's link while it runs.
  const [choosing, setChoosing] = useState<string | null>(null);
  const opening = useRef<AbortController | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const project = useProject();
  const editor = useEditor();
  const listId = useId();
  const listRef = useRef<HTMLUListElement>(null);

  // The workspace list the sidebar reads (T038); a server without one
  // lists none.
  const ws = useWorkspace();
  const wsEntries = ws?.workspace.entries ?? NO_ENTRIES;

  const q = debounced;
  const requestEditor = editor.requestEditor;
  const current = project?.repository ?? null;
  const scope = project === null || current === null ? undefined : member === "all" ? { member: "all" as const, first: current } : { member };
  const limit = filter === "all" ? LIMIT_ALL : LIMIT_ONE;
  const key = q !== "" ? JSON.stringify(["search", q, limit, requestEditor ?? null, scope ?? null]) : null;
  const search = useApiRequest(
    key,
    (signal) =>
      searchFetcher({ q, limit, ...withEditor(requestEditor), ...(scope !== undefined ? { project: scope } : {}) }, { signal }).then((a) => {
        setLast(a);
        return a;
      }),
    requestEditor === undefined,
  );
  const state = search.state;

  const viewed = ws?.entry?.id ?? null;
  // Recent jumps, per browser and per index viewed (the served index and
  // the workspace entry); read on each opening.
  const storeKey = recentKey(servedIndex(project?.project.project ?? null, served), viewed);
  const [stored, setStored] = useState(0);
  // eslint-disable-next-line react-hooks/exhaustive-deps -- stored only marks a write, so the list is read again
  const recent = useMemo(() => readRecent(storeKey), [storeKey, stored]);
  const members = project?.project.members;
  const servedRepositories = useMemo(() => (members !== undefined ? members.map((m) => m.repository) : served !== undefined ? [served] : []), [members, served]);
  const recentShown = useMemo(() => recentForIndex(recent, servedRepositories), [recent, servedRepositories]);
  const remember = (item: SearchItem) => {
    const next = addRecent(recentForIndex(readRecent(storeKey), servedRepositories), item);
    writeRecent(storeKey, next);
    setStored((n) => n + 1);
  };
  // While a new search runs the last answer stays (no flicker, no shift).
  const shownAnswer = q === "" || query.trim() === "" ? null : state.kind === "ok" ? state.data : state.kind === "loading" ? last : null;
  const wsMatches = useMemo(() => matchWorkspace(wsEntries, viewed, query), [wsEntries, viewed, query]);
  const emptyQuery = query.trim() === "";
  const groups = useMemo(() => buildGroups(shownAnswer, filter, wsMatches, emptyQuery ? recentShown : []), [shownAnswer, filter, wsMatches, emptyQuery, recentShown]);
  const rows = useMemo(() => flatRows(groups), [groups]);
  // A new result list selects its first row, or, once it is known that no
  // name fits, the row that searches the files.
  const typed = query.trim();
  const settled = typed === q && state.kind !== "loading";
  const rowsKey = `${typed}\n${rows.map((r) => r.key).join("\n")}`;
  const rowCount = rows.length + (typed !== "" ? 1 : 0);
  const selected = sel.key === rowsKey ? sel.index : rows.length > 0 || (typed !== "" && settled) ? 0 : -1;
  const setSelected = (f: (i: number) => number) => {
    setSel({ key: rowsKey, index: f(selected) });
  };

  // The text side.
  const [side, setSide] = useState<"names" | "text">("names");
  const onText = side === "text";
  const [options, setOptionsState] = useState<TextOptions>(NO_OPTIONS);
  const projectScope = useCallback((m: string) => (current === null ? undefined : m === "all" ? { member: "all" as const, first: current } : { member: m }), [current]);
  const text = useTextSearch(textFetcher, requestEditor, projectScope);
  // A search that failed shows why, not the lines of another one.
  const found = text.failed !== null && !text.failed.more ? null : text.found;
  const lines = useMemo(() => textRows(found?.answer ?? null), [found]);
  const more = found !== null && lines.length > 0 && lines.length < found.answer.total.lines;
  const [lineAsked, setLineSel] = useState(0);
  const lineSel = Math.min(lineAsked, Math.max(0, lines.length - (more ? 0 : 1)));
  // Spaces at the ends of a text count, those of a name do not.
  const asking: TextAsked = { q: query, member, ...options };
  const answered = found !== null && sameSearch(found.asked, asking);
  const searching = text.running !== null && !text.running.more;
  const askText = (change: Partial<TextAsked> = {}) => {
    const next = { ...asking, ...change };
    if (next.q.trim() === "") return;
    setLineSel(0);
    text.ask(next);
  };
  const setOptions = (change: Partial<TextOptions>) => {
    setOptionsState((o) => ({ ...o, ...change }));
    askText(change);
  };
  const focusInput = () => {
    inputRef.current?.focus();
  };
  const showNames = () => {
    text.stop();
    setSide("names");
    setNote(null);
    focusInput();
  };
  const showText = () => {
    setSide("text");
    setNote(null);
    focusInput();
    if (!answered) askText();
  };

  const at = onText ? lineSel : selected;
  // The side panel, with the file of the selected row.
  const [panel, setPanel] = useState(readPanel);
  // The row the pointer selected is under the pointer, and scrolling it fully
  // into view would move every row on hover. It is state, not a mark the next
  // effect reads: the effect of the row before may still wait when the pointer
  // moves.
  const [pointed, setPointed] = useState<{ at: number } | null>(null);
  const kept = useRef(pointed);
  useEffect(() => {
    const byPointer = pointed !== null && pointed !== kept.current && pointed.at === at;
    kept.current = pointed;
    if (at < 0 || byPointer) return;
    const el = listRef.current?.querySelector(`[data-index="${String(at)}"]`);
    if (el instanceof HTMLElement && typeof el.scrollIntoView === "function") el.scrollIntoView({ block: "nearest" });
    // panel: opened below the list, it leaves the list less height.
  }, [at, pointed, side, panel]);

  // Whether the note on what the search did not read is shown.
  const [reachOpen, setReachOpen] = useState(false);
  const openPanel = (o: boolean) => {
    setPanel(o);
    writePanel(o);
    focusInput();
  };
  const togglePanel = () => {
    openPanel(!panel);
  };
  const away = useMemo(() => shownAnswer?.members.filter((m) => !m.checkout).map((m) => m.repository) ?? NO_REPOSITORIES, [shownAnswer]);
  const row = onText ? undefined : rows[selected];
  const line = onText ? lines[lineSel] : undefined;
  let target: PanelTarget | null = null;
  if (line !== undefined && found !== null && line.file.id !== null) {
    target = { repository: line.file.repository, id: line.file.id, file: line.file.file, line: line.match.line, mark: patternOf(found.asked), found: true };
  } else {
    const place = panelRow(row, away);
    if (place !== null) target = { ...place, mark: q === "" ? null : { q, regexp: false, caseSensitive: false }, found: false };
  }
  const statusOf = (it: SearchItem): IdeStatus | null => shownAnswer?.members.find((m) => m.repository === it.repository)?.ide ?? (it.ide === null ? null : linkStatus(it.ide.link, requestEditor));

  const type = (value: string) => {
    setQuery(value);
    setNote(null);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      setDebounced(value.trim());
    }, SEARCH_DELAY_MS);
  };

  const reset = (o: boolean) => {
    onOpenChange(o);
  };
  useEffect(
    () => () => {
      window.clearTimeout(timer.current);
      opening.current?.abort();
      opening.current = null;
    },
    [],
  );

  const close = () => {
    reset(false);
  };

  const pick = (row: JumpRow, toEditor: boolean) => {
    const t = targetOf(row, toEditor);
    switch (t.kind) {
      case "none":
        setNote(t.reason);
        return;
      case "editor":
        if (chooserNeeded(editor)) {
          // Nothing chose an editor: the shared chooser asks first.
          setNote(null);
          setChoosing(row.key);
          return;
        }
        if (row.type === "item") remember(row.item);
        close();
        editorNav.open(t.link);
        return;
      case "workspace":
        close();
        // The workspace root's switch, as the sidebar's: no reload, the
        // target's remembered view restored (T038).
        ws?.switchTo(t.id);
        return;
      case "hash":
        if (row.type === "item") remember(row.item);
        close();
        goToHash(t.hash);
        if (project !== null && t.repository !== project.repository) project.select(t.repository);
        return;
    }
  };

  // The chooser's pick: stored as everywhere, then the row's link for that
  // editor (asked of the server unless the links already use it) opens.
  const pickEditor = (row: JumpRow, link: string, picked: string, keep: boolean) => {
    const before = editor.info.kind === "ok" ? editor.info.repository.editor : null;
    editor.setChoice(picked, keep);
    setChoosing(null);
    if (row.type !== "item") return;
    if (picked === before) {
      remember(row.item);
      close();
      editorNav.open(link);
      return;
    }
    const it = row.item;
    const want = itemKey(it);
    opening.current?.abort();
    const ctl = new AbortController();
    opening.current = ctl;
    const timeout = window.setTimeout(() => {
      ctl.abort();
    }, PENDING_MS);
    setNote(`Opening in ${picked}…`);
    const scope = project === null ? undefined : { member: it.repository };
    searchFetcher({ q: it.label, limit: LIMIT_ALL, editor: picked, ...(scope !== undefined ? { project: scope } : {}) }, { signal: ctl.signal })
      .then((a) => {
        if (ctl.signal.aborted) return;
        const found = a.groups.flatMap((g) => g.items).find((x) => itemKey(x) === want);
        if (found?.ide == null) {
          setNote(`No ${picked} link for this result; open it again`);
          return;
        }
        remember(found);
        close();
        editorNav.open(found.ide.link);
      })
      .catch(() => {
        if (opening.current === ctl) setNote(`The ${picked} link could not be built in time; open it again`);
      })
      .finally(() => {
        window.clearTimeout(timeout);
        if (opening.current === ctl) opening.current = null;
      });
  };

  // The arrow keys belong to the text while it is edited: they open and
  // close the panel only from its end.
  const panelKey = (e: KeyboardEvent<HTMLInputElement>): boolean => {
    const el = e.currentTarget;
    if (e.shiftKey || e.ctrlKey || e.metaKey || e.altKey || el.selectionStart !== el.value.length || el.selectionEnd !== el.value.length) return false;
    if (e.key === "ArrowRight" && !panel) openPanel(true);
    else if (e.key === "ArrowLeft" && panel) openPanel(false);
    else return false;
    e.preventDefault();
    return true;
  };

  const pickLine = (i: number) => {
    if (i === lines.length) {
      text.more();
      return;
    }
    // The row's own link, so that Enter does what a click on the logo does.
    const link = listRef.current?.querySelector<HTMLElement>(`[data-index="${String(i)}"] [data-testid="row-editor"]`);
    if (link instanceof HTMLElement) link.click();
    else setNote(NO_EDITOR_LINK);
  };
  const onTextKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      setNote(null);
      setLineSel(Math.max(0, move(lineSel, e.key === "ArrowDown" ? 1 : -1, lines.length + (more ? 1 : 0))));
    } else if (e.key === "Tab" && lines.length > 0) {
      e.preventDefault();
      setLineSel(Math.max(0, nextFile(lines, lineSel, e.shiftKey ? -1 : 1)));
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (e.shiftKey) showNames();
      else if (!answered) askText();
      else if (!searching && lines.length > 0) pickLine(lineSel);
    }
  };

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    // An input method's own keys (choosing a character) are not ours.
    if (e.nativeEvent.isComposing || panelKey(e)) return;
    // F1 shows what the search did not read: Tab belongs to the rows, and a
    // letter key would be typed.
    if (e.key === "F1" && statusTip !== undefined) {
      e.preventDefault();
      setReachOpen((o) => !o);
      return;
    }
    if (e.key !== "Escape") setReachOpen(false);
    if (onText) {
      onTextKey(e);
      return;
    }
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      setNote(null);
      setSelected((i) => move(i, e.key === "ArrowDown" ? 1 : -1, rowCount));
    } else if (e.key === "Tab" && rows.length > 0) {
      e.preventDefault();
      setNote(null);
      setSelected((i) => nextGroup(groups, i, e.shiftKey ? -1 : 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (e.shiftKey || (selected === rows.length && typed !== "")) {
        showText();
        return;
      }
      if (row !== undefined) pick(row, e.ctrlKey || e.metaKey);
    }
  };

  // Buttons and rows leave the focus in the search box, whose keys the
  // palette lives by; fields and the file's text take it.
  const keepFocus = (e: MouseEvent) => {
    if (!(e.target instanceof Element) || e.target.closest('input, [data-testid="panel-lines"]') !== null) return;
    e.preventDefault();
    focusInput();
  };

  const chips = chipOrder(shownAnswer?.kinds ?? SEARCH_KINDS);
  const total = (k: KindFilter): number | null => {
    if (shownAnswer === null) return null;
    if (k === "all") return Object.values(shownAnswer.totals).reduce((n, v) => n + v, 0);
    return shownAnswer.totals[k] ?? 0;
  };
  const anyItems = groups.some((g) => g.kind !== "workspace" && g.rows.length > 0);
  const activeId = (onText ? lines.length > 0 : selected >= 0) ? `${listId}-${String(at)}` : undefined;
  // The flat index of each group's first row.
  const offsets = groups.reduce<number[]>((acc, g, i) => [...acc, i === 0 ? 0 : (acc[i - 1] ?? 0) + (groups[i - 1]?.rows.length ?? 0)], []);

  const namesTotal = total("all");
  const failed = text.failed;
  let status: string;
  let statusTip: string | undefined;
  if (note !== null) status = note;
  else if (!onText) status = state.kind === "loading" ? "Searching…" : shownAnswer !== null ? searchedText(shownAnswer) : "";
  else if (text.running !== null) status = `Searching for “${text.running.asked.q}”…`;
  else if (failed !== null) status = failed.more ? failureText(failed.message) : "";
  else if (found === null) status = "";
  else if (!answered) status = `Results for “${found.asked.q}”`;
  else {
    status = resultText(found.answer);
    statusTip = reachText(found.answer) || undefined;
  }

  let panelTitle: ReactNode = null;
  let panelEditor: ReactNode = null;
  let panelEmpty = "Select a row to see its file.";
  if (line !== undefined && found !== null) {
    const name = line.file.file.slice(line.file.file.lastIndexOf("/") + 1);
    panelTitle = line.match.in !== null ? <Place place={line.match.in} className="text-[12.5px]" /> : <span className="min-w-0 truncate font-mono text-[12.5px]">{name}</span>;
    panelEditor = <EditorButton link={line.match.ide} status={found.answer.members.find((m) => m.repository === line.file.repository)?.ide ?? null} place={`panel ${line.key}`} returnFocus={focusInput} />;
    if (target === null) panelEmpty = `${line.file.file} cannot be shown: the index has no entry for it.`;
  } else if (row?.type === "item") {
    const it = row.item;
    const Icon = KIND_ICON[it.kind];
    panelTitle = (
      <span className="inline-flex min-w-0 items-center gap-1.5 text-[12.5px]">
        <Icon aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />
        {(it.kind === "route" || it.kind === "operation") && <Method method={it.method} className="flex-none" />}
        <span className={cn("min-w-0 truncate [direction:rtl]", (it.path !== null || it.kind === "file") && "font-mono")}>
          <bdi>{it.label}</bdi>
        </span>
      </span>
    );
    panelEditor = it.ide !== null && (
      <EditorButton
        link={it.ide}
        status={statusOf(it)}
        place={`panel ${row.key}`}
        returnFocus={focusInput}
        instead={() => {
          pick(row, true);
        }}
      />
    );
    if (target === null) panelEmpty = away.includes(it.repository) ? `No checkout of ${it.repository} here, so its files cannot be shown.` : "This row has no file to show.";
  } else if (row !== undefined) panelEmpty = "This row has no file to show.";

  return (
    <Dialog.Root open onOpenChange={reset}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-overlay/40" />
        <Dialog.Content
          aria-describedby={undefined}
          className="fixed top-[9vh] left-1/2 z-50 flex w-[min(1240px,calc(100vw-32px))] -translate-x-1/2 flex-col overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-[0_24px_60px_rgba(0,0,0,.22),0_4px_12px_rgba(0,0,0,.08)] outline-none"
          onMouseDown={keepFocus}
          onEscapeKeyDown={(e) => {
            // From the text back to the names first; the next Esc closes.
            if (!onText) return;
            e.preventDefault();
            showNames();
          }}
          data-testid="jump-to"
        >
          <Dialog.Title className="sr-only">Jump to</Dialog.Title>
          <div className="flex h-[52px] flex-none items-center gap-3 border-b px-4">
            <Search aria-hidden="true" className="size-5 flex-none text-muted-foreground" />
            <input
              ref={inputRef}
              autoFocus
              value={query}
              onChange={(e) => {
                type(e.target.value);
              }}
              onKeyDown={onKey}
              role="combobox"
              aria-expanded="true"
              aria-controls={listId}
              aria-activedescendant={activeId}
              aria-autocomplete="list"
              aria-label={onText ? "Text to find in the files" : "Jump to a route, operation, table, symbol or file"}
              placeholder={onText ? "Text in the files" : "Route, operation, table, symbol or file"}
              spellCheck={false}
              className="min-w-0 flex-1 bg-transparent text-[17px] outline-none placeholder:text-muted-foreground/70"
              data-testid="jump-input"
            />
            {onText && <TextControls options={options} onOptions={setOptions} onDone={focusInput} />}
            <Kbd>Esc</Kbd>
          </div>
          <div className="flex min-h-[47px] flex-wrap items-center gap-x-2 gap-y-1.5 border-b px-4 py-2 max-[1099px]:gap-x-1.5">
            <SideSwitch
              text={onText}
              names={namesTotal === null ? null : formatCount(namesTotal)}
              lines={found === null || !answered || searching ? null : countText(found.answer.total.lines, found.answer)}
              onNames={showNames}
              onText={showText}
            />
            <span aria-hidden="true" className="h-5 w-px flex-none bg-border max-[1099px]:hidden" />
            <div className="flex flex-wrap items-center gap-1.5 max-[1099px]:gap-[3px]" role="group" aria-label={onText ? "Kinds of files" : "Kinds"}>
              {onText ? (
                <ScopeChips found={found} options={options} onOptions={setOptions} />
              ) : (
                chips.map((k) => {
                  const n = total(k);
                  return (
                    <button
                      key={k}
                      type="button"
                      aria-pressed={filter === k}
                      onClick={() => {
                        setFilter(k);
                      }}
                      className={cn(CHIP, filter === k ? CHIP_ON : "hover:bg-accent")}
                      data-testid="jump-chip"
                      data-kind={k}
                    >
                      {k === "all" ? "All" : KIND_LABEL[k]}
                      <span className={cn("tabular-nums", n === null && "invisible")}>{n === null ? "0" : formatCount(n)}</span>
                    </button>
                  );
                })
              )}
            </div>
          </div>
          {project !== null && (
            <div className="flex flex-wrap items-center gap-1.5 border-b px-4 py-2 text-[13px]" role="group" aria-label="Members" data-testid="jump-members">
              <span className="text-muted-foreground">Project {project.project.project}:</span>
              {["all", ...project.project.members.map((m) => m.repository)].map((m) => {
                let n: number | null = null;
                if (onText) n = found === null ? null : m === "all" ? found.answer.total.lines : (found.answer.members.find((x) => x.repository === m)?.total.lines ?? 0);
                else if (shownAnswer !== null) n = Object.values(m === "all" ? shownAnswer.totals : (shownAnswer.members.find((x) => x.repository === m)?.totals ?? {})).reduce((a, b) => a + b, 0);
                return (
                  <button
                    key={m}
                    type="button"
                    aria-pressed={member === m}
                    onClick={() => {
                      setMember(m);
                      if (onText && member !== m) askText({ member: m });
                    }}
                    className={cn("inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5", member === m ? "border-brand/50 bg-brand-soft font-medium text-brand-text" : "hover:bg-accent")}
                    data-testid="jump-member"
                  >
                    {m === "all" ? "All members" : m}
                    {n !== null && (member === "all" || member === m) && <span className="tabular-nums">{onText ? countText(n, found?.answer ?? null) : formatCount(n)}</span>}
                  </button>
                );
              })}
              <span className="text-[12.5px] text-muted-foreground">{project.project.members.length > 1 && !onText ? `${project.repository} first; opening another member's result switches to it` : ""}</span>
            </div>
          )}
          <div className={cn("grid min-w-0", LIST_HEIGHT, panel && "grid-cols-2 max-[1099px]:grid-cols-1 max-[1099px]:grid-rows-[minmax(0,1fr)_minmax(0,190px)]")} data-testid="jump-body">
            <ul ref={listRef} id={listId} role="listbox" aria-label="Results" aria-busy={onText && searching} className={cn("relative h-full min-h-0 min-w-0 overflow-y-auto", onText ? "pb-1" : "py-1")} data-testid="jump-list">
              {onText ? (
                <>
                  {failed !== null && !failed.more && text.running === null && (
                    <li role="presentation" className="px-4 pt-3 text-[13px] text-destructive [overflow-wrap:anywhere]" data-testid="text-failed">
                      {failureText(failed.message)}
                    </li>
                  )}
                  {found === null && searching && (
                    <li role="presentation" className="px-4 pt-3 text-[13px] text-muted-foreground [overflow-wrap:anywhere]" data-testid="text-searching">
                      Searching in all files for &ldquo;{text.running?.asked.q}&rdquo;…
                    </li>
                  )}
                  {found === null && text.running === null && failed === null && (
                    <li role="presentation" className="px-4 pt-3 text-[13px] text-muted-foreground" data-testid="text-empty">
                      Type a text and press Enter to find the lines that contain it.
                    </li>
                  )}
                  {found !== null && (
                    <li role="presentation" className={cn(searching && "pointer-events-none opacity-55")} data-testid="text-results">
                      <ul role="group" aria-label="Lines" className="grid grid-cols-[minmax(0,1fr)]">
                        <TextResults
                          found={found}
                          rows={lines}
                          selected={lineSel}
                          project={project !== null}
                          listId={listId}
                          listRef={listRef}
                          panel={panel}
                          onHover={(i) => {
                            // With the panel open the pointer crosses rows on its way to it.
                            if (panel || i === lineSel) return;
                            setPointed({ at: i });
                            setLineSel(i);
                          }}
                          onPick={(i) => {
                            if (i === lineSel) pickLine(i);
                            else setLineSel(i);
                          }}
                          onPanel={togglePanel}
                          onOptions={setOptions}
                          onMore={text.more}
                          returnFocus={focusInput}
                        />
                      </ul>
                    </li>
                  )}
                </>
              ) : (
                <>
                  {q !== "" && state.kind === "failed" && (
                    <li role="presentation" className="px-4 pt-3 text-[13px] text-destructive" data-testid="jump-failed">
                      The search failed: {state.error.message}
                    </li>
                  )}
                  {q !== "" && shownAnswer !== null && !anyItems && state.kind === "ok" && (
                    <li role="presentation" className="grid gap-1 px-4 pt-3 pb-2 text-[13px]" data-testid="jump-no-result">
                      <span className="font-medium">
                        No {filter === "all" ? "stored name or path" : KIND_LABEL[filter].toLowerCase()} matches &ldquo;{q}&rdquo;.
                      </span>
                      <span className="text-muted-foreground">{noResultText(shownAnswer)}</span>
                    </li>
                  )}
                  {groups.map((g, gi) => (
                    <li key={g.key} role="presentation">
                      <ul role="group" aria-label={g.label} className="grid grid-cols-[minmax(0,1fr)]">
                        <GroupHeading g={g} />
                        {g.unavailable.map((u) => (
                          <li key={u.repository} role="presentation" className="px-4 pb-1 text-[12.5px] text-dynamic">
                            Not searched in {u.repository}: {u.reason}
                          </li>
                        ))}
                        {g.rows.map((r, ri) => {
                          const i = (offsets[gi] ?? 0) + ri;
                          return (
                            <RowView
                              key={r.key}
                              row={r}
                              index={i}
                              query={q}
                              project={project !== null}
                              selected={i === selected}
                              id={`${listId}-${String(i)}`}
                              status={r.type === "item" ? statusOf(r.item) : null}
                              panel={panel}
                              hasFile={panelRow(r, away) !== null}
                              onPanel={togglePanel}
                              returnFocus={focusInput}
                              onPick={(toEditor) => {
                                if (choosing === r.key) {
                                  // The chooser closed without a pick.
                                  setChoosing(null);
                                  return;
                                }
                                // With the panel open the first click shows the row's file.
                                if (panel && i !== selected && !toEditor) setSelected(() => i);
                                else pick(r, toEditor);
                              }}
                              chooser={
                                choosing === r.key && r.type === "item" && r.item.ide !== null ? (
                                  <EditorChooserContent
                                    state={editor}
                                    onPick={(picked, keep) => {
                                      pickEditor(r, r.item.ide?.link ?? "", picked, keep);
                                    }}
                                    onClose={() => {
                                      setChoosing(null);
                                    }}
                                    returnFocus={focusInput}
                                  />
                                ) : undefined
                              }
                              onHover={() => {
                                if (panel || selected === i) return;
                                setPointed({ at: i });
                                setSelected(() => i);
                              }}
                            />
                          );
                        })}
                      </ul>
                    </li>
                  ))}
                  {typed === "" && (
                    <li role="presentation" className="px-4 pt-3 pb-2 text-[13px] text-muted-foreground" data-testid="jump-empty">
                      Type part of a name or path: routes, Explorer operations, tables, symbols (functions, classes, types and more), files and decision records. Names and paths are searched as you type. Shift+Enter searches the text of all files.
                    </li>
                  )}
                  {typed !== "" && (
                    <SearchFilesRow
                      query={typed}
                      index={rows.length}
                      selected={selected === rows.length}
                      id={`${listId}-${String(rows.length)}`}
                      onPick={showText}
                      onHover={() => {
                        if (panel || selected === rows.length) return;
                        setPointed({ at: rows.length });
                        setSelected(() => rows.length);
                      }}
                    />
                  )}
                </>
              )}
            </ul>
            {panel && (
              <div className="min-h-0 min-w-0 border-l max-[1099px]:border-t max-[1099px]:border-l-0">
                <FilePanel
                  target={target}
                  title={panelTitle}
                  actions={panelEditor}
                  empty={panelEmpty}
                  fetcher={pageFetcher}
                  onClose={() => {
                    openPanel(false);
                  }}
                />
              </div>
            )}
          </div>
          <div className="flex min-h-[37px] flex-wrap items-center gap-x-3 gap-y-1 border-t px-4 py-2 text-[12.5px] text-muted-foreground" data-testid="jump-footer">
            <KeyHint keys={["↑", "↓"]}>move</KeyHint>
            <KeyHint keys={["Enter"]}>{onText ? (answered ? "editor" : "search") : "open"}</KeyHint>
            {!onText && <KeyHint keys={[isMac() ? "⌘" : "Ctrl", "Enter"]}>editor</KeyHint>}
            <KeyHint keys={["Tab"]}>{onText ? "next file" : "next kind"}</KeyHint>
            <KeyHint keys={[panel ? "←" : "→"]}>{panel ? "close preview" : "preview"}</KeyHint>
            <KeyHint keys={["Shift", "Enter"]}>{onText ? "routes & symbols" : "text"}</KeyHint>
            <KeyHint keys={["Esc"]}>{onText ? "back" : "close"}</KeyHint>
            <span className="ml-auto inline-flex min-w-0 items-center gap-1.5">
              <span role="status" className="min-w-0 truncate" data-testid="jump-status">
                {status}
              </span>
              {/* The focus stays in the search box, so the note is said here. */}
              <span role="status" className="sr-only" data-testid="text-reach-said">
                {reachOpen ? statusTip : ""}
              </span>
              {statusTip !== undefined && (
                <TooltipProvider delayDuration={200}>
                  <Tooltip open={reachOpen} onOpenChange={setReachOpen}>
                    <TooltipTrigger asChild>
                      <button type="button" aria-label={statusTip} aria-keyshortcuts="F1" className="inline-flex flex-none items-center gap-1 hover:text-foreground" data-testid="text-reach">
                        <Info aria-hidden="true" className="size-3.5" />
                        <Kbd>F1</Kbd>
                      </button>
                    </TooltipTrigger>
                    <TooltipContent collisionPadding={16} className="max-w-[360px] whitespace-pre-line">{statusTip}</TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              )}
            </span>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
