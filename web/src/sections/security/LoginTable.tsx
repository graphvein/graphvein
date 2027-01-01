// The table of the login checks (A2, A3): every route with its state, the
// tables it writes to and, once a row is chosen, its evidence in a panel over
// the table, so that nothing moves.

import { X } from "lucide-react";
import { useMemo, useRef, type KeyboardEvent } from "react";

import { httpClient, type ApiClient } from "@/api/endpoints";
import { httpLoginClient, LOGIN_STATES, restsOn, type AccessRow, type LoginAssumption, type LoginClient } from "@/api/loginCheck";
import type { FirstEntry } from "@/api/security";
import { MarkerIcon, Tip } from "@/components/markers/Markers";
import { VirtualList } from "@/components/VirtualList";
import { useEndpointDetail } from "@/hooks/useEndpointDetail";
import { formatCount } from "@/lib/count";
import { ABSENT_GLYPH } from "@/lib/markers";
import { PeekPopover } from "@/components/PeekPopover";
import { ChipLinksProvider } from "@/sections/explorer/chipLinks";
import { cn } from "@/lib/utils";
import { codeName, counted } from "@/lib/words";
import { AssumedLine, StateIcon } from "@/sections/api/login/LoginControls";
import { BUTTON, LoginDetails } from "@/sections/api/login/LoginSection";
import { assumedTitle, nounOf, STATE_MARKER, STATE_SHORT, STATE_TITLE } from "@/sections/api/login/loginText";
import { apiHash, DEFAULT_PARAMS } from "@/sections/api/params";
import { IdeButton, Method, PathText, WrappedPath } from "@/sections/api/parts";
import { chipClass, EntryChip, Frame, NoRows, ROW, rowClass } from "@/sections/security/parts";
import type { SecurityParams } from "@/sections/security/params";
import { furtherText, onlyBehind, openOnPurpose, sortedRoutes } from "@/sections/security/words";

const optionId = (key: string) => `security-route-${encodeURIComponent(key)}`;

/** The columns: the last two are absent when they would say nothing. */
function columnsOf(writes: boolean, further: boolean): string {
  if (writes) return further ? "grid-cols-[70px_minmax(0,1.5fr)_minmax(0,1fr)_minmax(0,1.4fr)_minmax(0,1.3fr)]" : "grid-cols-[70px_minmax(0,1.9fr)_minmax(0,1.1fr)_minmax(0,1.9fr)]";
  return further ? "grid-cols-[70px_minmax(0,2fr)_minmax(0,1.2fr)_minmax(0,2fr)]" : "grid-cols-[70px_minmax(0,2.4fr)_minmax(0,1.6fr)]";
}

const KIND_WORD: Record<string, string> = { server_action: "ACTION", rpc_procedure: "RPC" };

function keeps(r: AccessRow, p: SecurityParams, keys: ReadonlySet<string> | null): boolean {
  if (keys !== null) return keys.has(r.key);
  if (p.state !== null && r.state !== p.state) return false;
  if (p.writes && r.tables.length === 0) return false;
  if (p.leaveOpen && openOnPurpose(r)) return false;
  if (p.behind && !onlyBehind(r)) return false;
  return p.q.trim() === "" || `${r.method} ${r.path}`.toLowerCase().includes(p.q.trim().toLowerCase());
}

/** shownRoutes are the rows of the table with its filter: those of an entry
 * of the first list, else those of the filter. */
export function shownRoutes(rows: readonly AccessRow[], params: SecurityParams, entry: FirstEntry | null): AccessRow[] {
  const keys = entry === null ? null : new Set(entry.keys);
  return sortedRoutes(rows).filter((r) => keeps(r, params, keys));
}

/** Check is the state's cell: a check that was seen by its name, the others
 * in words, with the reason in the icon's tooltip. */
function Check({ r, active }: { r: AccessRow; active: boolean }) {
  const [check] = r.checks;
  const on = restsOn(r);
  const name = r.state === "seen" && check !== undefined ? codeName(check.name) : r.state === "declared" ? (r.declared?.function ?? null) : null;
  const more = [r.why === null ? "" : `Why: ${r.why}`, openOnPurpose(r) ? "The route is open on purpose." : ""].filter((x) => x !== "").join(" ");
  return (
    <span className="flex min-w-0 items-center gap-1.5 pr-3">
      <MarkerIcon hit={{ kind: STATE_MARKER[r.state], text: `${STATE_TITLE[r.state]}${name === null ? "" : `: ${name}`}`, ...(more === "" ? {} : { note: more }) }} active={active} />
      <span className={cn("truncate", name !== null && "font-mono text-[12.5px]", r.state === "none_seen" && "font-medium")} title={check?.name}>
        {name ?? STATE_SHORT[r.state]}
      </span>
      {on.length > 0 && <MarkerIcon hit={{ kind: "login_assumed", text: assumedTitle(on) }} active={active} />}
    </span>
  );
}

function Writes({ r }: { r: AccessRow }) {
  const names = r.tables.map((t) => t.name).join(", ");
  const noun = nounOf([r.kind]).one;
  if (names === "") {
    return r.tablesComplete ? (
      <span className="text-muted-foreground" title="No table seen">
        {ABSENT_GLYPH}
      </span>
    ) : (
      <Tip content={r.tablesUnread ?? `Graphvein couldn't read every write of this ${noun}.`}>
        <span className="truncate text-muted-foreground">{r.tablesUnread === null ? "Not read" : "Not known"}</span>
      </Tip>
    );
  }
  return (
    <span className="flex min-w-0 items-baseline pr-3">
      <span className="truncate font-mono text-[12.5px]" title={names}>
        {names}
      </span>
      {!r.tablesComplete && (
        <Tip content={r.tablesUnread === null ? `Graphvein couldn't read every write of this ${noun}, so it may write to more tables.` : `${r.tablesUnread} It may write to more tables.`}>
          <span className="flex-none pl-1.5 text-xs text-muted-foreground">or more</span>
        </Tip>
      )}
    </span>
  );
}

function Panel({ row, apiClient, loginClient, onChanged, onClose }: { row: AccessRow; apiClient: ApiClient; loginClient: LoginClient; onChanged: () => void; onClose: () => void }) {
  // The row has all the evidence; the route's own answer adds the editor's
  // link of its handler, whose place is kept until it is here.
  const detail = useEndpointDetail(apiClient, row.id, "production", null, 0).state;
  const close = useRef<HTMLButtonElement>(null);
  const handler = row.handler.slice(row.handler.lastIndexOf("#") + 1);
  return (
    <aside className="absolute top-[47px] right-0 bottom-0 z-20 flex w-[428px] max-w-full flex-col border-l bg-card shadow-[-8px_0_24px_rgba(0,0,0,.10)]" aria-label={`${row.method} ${row.path}`} data-testid="security-panel">
      <header className="flex min-h-[46px] flex-none items-center gap-2 border-b px-4 py-1.5">
        <Method method={row.method === "" ? (KIND_WORD[row.kind] ?? null) : row.method} className="text-xs" />
        <h2 className="m-0 min-w-0 flex-1 font-mono text-[14px] font-semibold [overflow-wrap:anywhere]">
          <PathText path={row.path} />
        </h2>
        <button ref={close} type="button" aria-label="Close" className="grid size-7 flex-none place-items-center rounded-md outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring" onClick={onClose} data-testid="security-panel-close">
          <X aria-hidden="true" className="size-4" />
        </button>
      </header>
      <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] content-start gap-2.5 overflow-auto px-4 py-3 text-[13px]">
        <p className="m-0 flex items-center gap-1.5 text-[14px] font-semibold" data-testid="security-panel-state">
          <StateIcon state={row.state} className="size-4" />
          {STATE_TITLE[row.state]}
        </p>
        <ChipLinksProvider value={detail.kind === "ok" ? { status: detail.data.ide, links: detail.data.shape_links } : null}>
        <LoginDetails
          key={row.key}
          check={row}
          client={loginClient}
          onChanged={onChanged}
          focusBack={() => {
            close.current?.focus();
          }}
          rows={
            <>
              <div className="text-muted-foreground">Handler</div>
              <div className="min-h-6 min-w-0 [overflow-wrap:anywhere]" data-testid="security-panel-handler">
                {handler !== "" && <span className="font-mono text-[12.5px]">{decoded(handler)} </span>}
                <span className="text-muted-foreground">
                  <WrappedPath file={row.file} line={row.line} />
                </span>
                <span className="ml-1 inline-flex h-6 w-14 items-center align-middle">
                  <PeekPopover id={row.handler === "" ? row.id : row.handler} of={handler === "" ? `${row.method} ${row.path}` : decoded(handler)} />
                  {detail.kind === "ok" && <IdeButton ide={detail.data.endpoint.ide} status={detail.data.ide} place={row.id} />}
                </span>
              </div>
            </>
          }
          actions={
            <a href={apiHash({ ...DEFAULT_PARAMS, sel: row.id, tab: "overview" })} className={cn(BUTTON, "inline-flex items-center")} data-testid="security-open-route">
              Open the {nounOf([row.kind]).one}
            </a>
          }
        />
        </ChipLinksProvider>
      </div>
    </aside>
  );
}

function decoded(s: string): string {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

export interface LoginTableProps {
  rows: readonly AccessRow[];
  entry: FirstEntry | null;
  params: SecurityParams;
  onParams: (p: Partial<SecurityParams>) => void;
  /** Why no route is listed, when routes were found and not read. */
  notRead: string | null;
  onChanged: () => void;
  apiClient?: ApiClient | undefined;
  loginClient?: LoginClient | undefined;
}

export function LoginTable({ rows, entry, params, onParams, notRead, onChanged, apiClient = httpClient, loginClient = httpLoginClient }: LoginTableProps) {
  const box = useRef<HTMLDivElement>(null);
  const shown = useMemo(() => shownRoutes(rows, params, entry), [rows, params, entry]);
  const items = useMemo(() => shown.map((r) => ({ kind: "row" as const, key: r.key, row: r })), [shown]);
  const assumed = useMemo(() => new Map<string, readonly LoginAssumption[]>(rows.map((r) => [r.key, restsOn(r)] as const).filter(([, on]) => on.length > 0)), [rows]);
  const by = (s: AccessRow["state"]) => rows.filter((r) => r.state === s).length;
  const open = rows.filter(openOnPurpose).length;
  const behind = rows.filter(onlyBehind).length;
  const further = shown.some((r) => furtherText(r) !== "");
  // What holds for every route is said once, below the rows.
  const writesRead = rows.length === 0 || rows.some((r) => r.tables.length > 0 || r.tablesComplete);
  const columns = columnsOf(writesRead, further);
  const chosen = params.key === null ? undefined : shown.find((r) => r.key === params.key || r.id === params.key);
  const noun = nounOf(rows.map((r) => r.kind));
  const clear = { state: null, writes: false, leaveOpen: false, behind: false, q: "", entry: null } satisfies Partial<SecurityParams>;
  const filtered = entry !== null || params.state !== null || params.writes || params.leaveOpen || params.behind || params.q !== "";
  const list = () => box.current?.querySelector<HTMLElement>('[role="listbox"]');
  const close = () => {
    onParams({ key: null });
    requestAnimationFrame(() => list()?.focus());
  };
  // Escape closes the panel first; without one it leaves the table, which the
  // section does.
  const onKey = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || e.defaultPrevented || chosen === undefined) return;
    e.preventDefault();
    close();
  };
  const checkbox = (label: string, n: number | null, checked: boolean, change: (on: boolean) => void, testId: string) => (
    <label className="inline-flex flex-none cursor-pointer items-center gap-1.5 whitespace-nowrap">
      <input type="checkbox" className="size-3.5 accent-brand" checked={checked} onChange={(e) => { change(e.target.checked); }} data-testid={testId} />
      {label}
      {n !== null && <span className="text-muted-foreground tabular-nums">{formatCount(n)}</span>}
    </label>
  );
  return (
    <div ref={box} className="flex min-h-0 flex-1 flex-col" onKeyDown={onKey}>
      <Frame
        toolbar={
          <>
            <input
              type="search"
              aria-label="Filter routes"
              placeholder="Filter routes"
              value={params.q}
              onChange={(e) => { onParams({ q: e.target.value, entry: null }); }}
              className="h-[30px] w-[170px] rounded-md border border-input bg-transparent px-2.5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
              data-testid="security-filter"
            />
            {entry !== null && <EntryChip entry={entry} onClear={() => { onParams({ entry: null, key: null }); }} />}
            <span role="group" aria-label="Login check" className="contents">
              {LOGIN_STATES.filter((s) => s !== "declared" || by(s) > 0 || params.state === s).map((s) => {
                const on = entry === null && params.state === s;
                return (
                  <button key={s} type="button" aria-pressed={on} className={chipClass(on)} onClick={() => { onParams({ ...clear, q: params.q, writes: params.writes, state: on ? null : s, key: null }); }} data-testid={`security-state-${s}`}>
                    <StateIcon state={s} />
                    {STATE_SHORT[s]} <b className="font-semibold tabular-nums">{formatCount(by(s))}</b>
                  </button>
                );
              })}
            </span>
            {checkbox("Writes to a table", null, params.writes, (on) => { onParams({ writes: on, entry: null }); }, "security-writes")}
            {(behind > 0 || params.behind) && checkbox("Called only behind a check", behind, params.behind, (on) => { onParams({ behind: on, entry: null }); }, "security-behind")}
            {(open > 0 || params.leaveOpen) && checkbox("Leave out opened on purpose", open, params.leaveOpen, (on) => { onParams({ leaveOpen: on, entry: null }); }, "security-leave-open")}
          </>
        }
        said={<AssumedLine rows={shown.map((r) => r.key)} assumed={assumed} />}
        columns={columns}
        names={["", noun.one === "route" ? "Route" : noun.one.charAt(0).toUpperCase() + noun.one.slice(1), "Login check", ...(writesRead ? ["Writes to"] : []), ...(further ? ["Further check"] : [])]}
        footer={
          <span>
            <b className="font-semibold text-foreground">{formatCount(shown.length)}</b> of {counted(rows.length, noun)} · sorted: none seen first, then not known
            {!writesRead && ` · Graphvein couldn't read which tables these ${noun.many} write to.`}
          </span>
        }
      >
        <VirtualList
          items={items}
          rowHeight={ROW}
          headerHeight={ROW}
          selectedKey={chosen?.key ?? null}
          onSelect={(key) => { onParams({ key }); }}
          optionId={optionId}
          optionLabel={(i) => `${i.row.method} ${i.row.path}, ${STATE_TITLE[i.row.state].toLowerCase()}`.trim()}
          ariaLabel="Login checks"
          className="focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
          renderHeader={() => null}
          renderRow={({ row: r }, on) => (
            <div className={cn(rowClass(on), columns)} data-testid="security-row">
              <Method method={r.method === "" ? (KIND_WORD[r.kind] ?? null) : r.method} />
              <span className="flex min-w-0 items-center pr-3">
                <span className="truncate font-mono text-[12.5px]" title={r.path}>
                  <PathText path={r.path} />
                </span>
                {!r.pathKnown && <MarkerIcon hit={{ kind: "unknown", text: "Graphvein couldn't read what stands in front of this path." }} active={on} />}
              </span>
              <Check r={r} active={on} />
              {writesRead && <Writes r={r} />}
              {further && (
                <span className="truncate font-mono text-[12.5px]" title={furtherText(r)}>
                  {furtherText(r)}
                </span>
              )}
            </div>
          )}
          empty={rows.length === 0 ? <NoRows text={notRead ?? "No routes seen, so there are no login checks to show."} /> : <NoRows text="No row matches this filter." onClear={filtered ? () => { onParams(clear); } : undefined} />}
        />
        {chosen !== undefined && <Panel row={chosen} apiClient={apiClient} loginClient={loginClient} onChanged={onChanged} onClose={close} />}
      </Frame>
    </div>
  );
}
