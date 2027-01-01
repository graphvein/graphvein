// The login check in the endpoint list: the filter with its counts, the
// legend's entry and the count in the transport's strip.

import { LOGIN_STATES, type LoginAssumption, type LoginState } from "@/api/loginCheck";
import { AssumptionLine } from "@/components/Assumptions";
import { MarkerLegend } from "@/components/markers/Markers";
import { MARKERS } from "@/lib/markers";
import { cn } from "@/lib/utils";
import type { LoginCounts, LoginFilter } from "@/sections/api/login/loginFilter";
import { assumedWords, assumptionOf, BEHIND, nounOf, STATE_MARKER, STATE_SHORT, STATE_TITLE } from "@/sections/api/login/loginText";
import { formatCount } from "@/lib/count";

const ICON_TONE = { neutral: "text-foreground", inferred: "text-dynamic", absent: "text-login-none" } as const;

/** StateIcon is a state's marker in its full colour, for a legend, a chip
 * or a heading that says the words beside it. */
export function StateIcon({ state, className }: { state: LoginState; className?: string }) {
  const d = MARKERS[STATE_MARKER[state]];
  return <d.Icon aria-hidden="true" className={cn("size-3.5 flex-none", ICON_TONE[d.tone], className)} />;
}

/** Assumed is what the routes' login checks rest on, by route. */
export type Assumed = ReadonlyMap<string, readonly LoginAssumption[]> | "failed";

export const NOT_ASSUMED: Assumed = new Map<string, readonly LoginAssumption[]>();

export interface LoginControl {
  assumed: Assumed;
  filter: LoginFilter;
  onFilter: (f: LoginFilter) => void;
}

/** LoginSelect is the filter of the list by login check. */
export function LoginSelect({ counts, control }: { counts: LoginCounts; control: LoginControl }) {
  const { filter, onFilter } = control;
  const on = filter.state !== null;
  return (
    <label
      className={cn(
        "inline-flex h-[30px] flex-none items-center rounded-md border border-input pl-2 text-[13px] whitespace-nowrap text-muted-foreground has-[select:focus-visible]:ring-2 has-[select:focus-visible]:ring-ring",
        on && "border-brand/50 bg-brand-soft",
      )}
    >
      Login check
      <select
        data-testid="login-filter"
        // The width of the short values: the long one would give the filter a
        // line of its own, and is cut here with its text as the tooltip.
        className="h-full max-w-[118px] cursor-pointer bg-transparent pr-0.5 pl-1 text-[13px] font-medium text-ellipsis text-foreground outline-none"
        title={filter.behind === true ? BEHIND : undefined}
        value={filter.behind === true ? "behind" : (filter.state ?? "")}
        onChange={(e) => {
          if (e.target.value === "behind") {
            onFilter({ state: "none_seen", leaveOpen: false, behind: true });
            return;
          }
          const state = LOGIN_STATES.find((s) => s === e.target.value) ?? null;
          onFilter({ state, leaveOpen: state === "none_seen" && filter.leaveOpen });
        }}
      >
        <option value="">All {formatCount(counts.total)}</option>
        {LOGIN_STATES.filter((s) => s !== "declared" || counts.by.declared > 0 || filter.state === "declared").flatMap((s) => [
          <option key={s} value={s}>
            {s === "declared" ? "Declared" : STATE_SHORT[s]} {counts.by[s]}
          </option>,
          // Part of the state before it, so it stands right after it.
          ...(s === "none_seen" && (counts.behind > 0 || filter.behind === true)
            ? [
                <option key="behind" value="behind">
                  {BEHIND} {counts.behind}
                </option>,
              ]
            : []),
        ])}
      </select>
    </label>
  );
}

/** OpenSwitch leaves the routes opened on purpose out of "None seen"; it
 * stands under the filter while that state is chosen and there are some. */
export function OpenSwitch({ counts, control }: { counts: LoginCounts; control: LoginControl }) {
  const { filter, onFilter } = control;
  if (filter.state !== "none_seen" || filter.behind === true || counts.open === 0) return null;
  return (
    <label className="flex w-full cursor-pointer items-center gap-2 px-1 text-[12.5px] text-muted-foreground" data-testid="login-leave-open">
      <input
        type="checkbox"
        checked={filter.leaveOpen}
        onChange={(e) => {
          onFilter({ state: "none_seen", leaveOpen: e.target.checked });
        }}
      />
      Leave out the {counts.open} {counts.open === 1 ? "route" : "routes"} opened on purpose
    </label>
  );
}

/** LoginLegend is the legend's entry: each state the rows show once, with
 * its count; what the state means is the tooltip. */
export function LoginLegend({ counts }: { counts: LoginCounts }) {
  const states = LOGIN_STATES.filter((s) => counts.by[s] > 0);
  if (states.length === 0) return null;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2.5 text-xs" data-testid="login-legend">
      <span>Login check:</span>
      <MarkerLegend className="gap-x-2.5 text-xs" items={states.map((s) => ({ kind: STATE_MARKER[s], count: String(counts.by[s]), text: `${String(counts.by[s])} ${STATE_SHORT[s].toLowerCase()}` }))} />
    </span>
  );
}

/** AssumedLine says once, above the list, what its login checks rest on
 * and how many routes that covers; each row keeps the marker. rows are the
 * shown routes, assumed "failed" when it couldn't be read. */
export function AssumedLine({ rows, assumed }: { rows: readonly string[]; assumed: Assumed }) {
  const box = "flex-none border-b px-3 py-1.5";
  if (assumed === "failed") {
    return (
      <p className={cn(box, "m-0 text-[12.5px] text-muted-foreground")} role="note" data-testid="login-assumed-failed">
        Some login checks may rest on an assumption. Graphvein couldn&apos;t load which ones; reload the page to try again.
      </p>
    );
  }
  const items = rows.map((id) => (assumed.get(id) ?? []).map((a) => assumptionOf(a).id));
  const all = [...new Map(rows.flatMap((id) => (assumed.get(id) ?? []).map(assumptionOf)).map((a) => [a.id, a])).values()];
  const noun = nounOf(rows.filter((id) => assumed.has(id)));
  return all.length === 0 ? null : <AssumptionLine place="login-check" items={items} all={all} noun={noun} words={assumedWords(noun)} className={box} />;
}

/** LoginChip is the count of routes without a login check seen in the
 * transport's strip; it switches the list's filter. */
export function LoginChip({ counts, active, onToggle, className, wordsClass }: { counts: LoginCounts; active: boolean; onToggle: () => void; className: string; wordsClass: string }) {
  if (counts.total === 0) return null;
  const n = counts.by.none_seen;
  const words = STATE_TITLE.none_seen.toLowerCase();
  return (
    <button
      type="button"
      disabled={n === 0 && !active}
      aria-pressed={active}
      title={`${formatCount(n)} ${words}. ${active ? "Show all again." : "Show only these."}`}
      className={cn(className, n > 0 || active ? "cursor-pointer hover:bg-accent" : "cursor-default opacity-60", active && "border-brand bg-brand-soft")}
      onClick={onToggle}
      data-testid="login-chip"
    >
      <StateIcon state="none_seen" className="size-3" />
      <b className="font-semibold text-foreground tabular-nums">{n}</b>
      <span className={wordsClass}>{words}</span>
      {n > 0 && <span aria-hidden="true">›</span>}
    </button>
  );
}
