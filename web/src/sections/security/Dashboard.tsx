// The first view of the Security section (A1): what to look at first, in the
// server's order, and the counts. Everything leads to a table with just the
// rows it stands for. It gives no score and never says that all is well.

import { ChevronRight, Info } from "lucide-react";
import type { ReactNode } from "react";

import type { LoginState } from "@/api/loginCheck";
import type { KindHead, LoginNumbers, SecurityOverview } from "@/api/security";
import { CodeText } from "@/components/CodeText";
import { Tip } from "@/components/markers/Markers";
import { formatCount } from "@/lib/count";
import { MARKERS, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { plainText } from "@/lib/words";
import { StateIcon } from "@/sections/api/login/LoginControls";
import { STATE_TITLE } from "@/sections/api/login/loginText";
import { InferredMark, KindIcon } from "@/sections/security/parts";
import { securityHash, type SecurityView } from "@/sections/security/params";
import { entryHash, entryMarker, FIRST_ORDER, nothingText, VIEW_TITLE, writesText } from "@/sections/security/words";

const LINK = "outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset";

/** countId is the count of a table: the focus returns to it. */
export const countId = (view: SecurityView) => `security-count-${view}`;

function FirstList({ o }: { o: SecurityOverview }) {
  const notes = new Map([...(o.passwords?.notes ?? []), ...(o.outside?.notes ?? []), ...(o.ports?.notes ?? [])].map((n) => [n.id, n.text]));
  const assumptions = [...(o.passwords?.assumptions ?? []), ...(o.outside?.assumptions ?? [])];
  return (
    <section aria-labelledby="security-first" className="min-w-0 overflow-hidden rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]" data-testid="security-first">
      <h2 id="security-first" className="m-0 flex h-12 items-center gap-1.5 px-4 text-[14.5px] font-semibold">
        What to look at first
        <Tip content={FIRST_ORDER}>
          <span role="img" aria-label={FIRST_ORDER} tabIndex={0} className="rounded-full text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <Info aria-hidden="true" className="size-3.5" />
          </span>
        </Tip>
      </h2>
      {o.first.length === 0 ? (
        <div className="grid gap-1.5 border-t px-4 py-5 text-[13.5px]" data-testid="security-nothing">
          <p className="m-0 font-medium">Nothing to list from these checks</p>
          <p className="m-0 max-w-[560px] leading-[1.45] text-muted-foreground">{nothingText(o)}</p>
        </div>
      ) : (
        <ul className="m-0 list-none p-0">
          {o.first.map((e) => {
            const kind: MarkerKind = entryMarker(e);
            const note = e.notes.map((n) => notes.get(n) ?? "").filter((x) => x !== "").join("\n");
            return (
              <li key={e.id} className="group/mrow relative border-t" data-testid="security-first-entry">
                <a href={entryHash(e, o.login?.numbers ?? null)} className={cn("flex items-start gap-3 px-4 py-3", LINK)}>
                  <KindIcon kind={kind} className={cn("mt-0.5 size-[17px]", MARKERS[kind].tone === "absent" && "text-login-none")} />
                  <span className="grid min-w-0 flex-1 gap-1">
                    <span className="flex min-w-0 items-center gap-1 text-[13.5px] leading-5 font-medium">
                      <span className="min-w-0 [overflow-wrap:anywhere]">{e.title}</span>
                      {e.inferred !== null && <InferredMark id={e.inferred.assumption} assumptions={assumptions} />}
                    </span>
                    <span className="truncate text-[12.5px] leading-[18px] text-muted-foreground" title={plainText(e.detail)}>
                      <CodeText text={e.detail} className="bg-transparent px-0" />
                    </span>
                  </span>
                  {note !== "" && (
                    <Tip content={note}>
                      <span role="img" aria-label={note} className="mt-0.5 flex-none text-muted-foreground">
                        <Info aria-hidden="true" className="size-3.5" />
                      </span>
                    </Tip>
                  )}
                  <ChevronRight aria-hidden="true" className="mt-0.5 size-4 flex-none text-muted-foreground" />
                </a>
              </li>
            );
          })}
        </ul>
      )}
      {o.firstMore > 0 && (
        <p className="m-0 border-t px-4 py-2 text-[12.5px] text-muted-foreground" data-testid="security-first-more">
          {formatCount(o.firstMore)} more in the tables
        </p>
      )}
    </section>
  );
}

const BAR: Record<LoginState, string> = { none_seen: "bg-login-none", not_known: "bg-muted-foreground", seen: "bg-muted-foreground/35", declared: "bg-dynamic-bar" };

function Bar({ n }: { n: LoginNumbers }) {
  const parts: [LoginState, number][] = [["none_seen", n.noneSeen], ["not_known", n.notKnown], ["seen", n.seen], ["declared", n.declared]];
  return (
    <div className="my-3 flex h-2.5 gap-0.5 overflow-hidden rounded-full" aria-hidden="true" data-testid="security-bar">
      {parts.filter(([, x]) => x > 0).map(([s, x]) => (
        <span key={s} className={cn("min-w-1", BAR[s])} style={{ flexGrow: x, flexBasis: 0 }} data-state={s} />
      ))}
    </div>
  );
}

function StateLine({ state, n, children }: { state: LoginState; n: number; children?: ReactNode }) {
  return (
    <div className={cn("relative -mx-2 flex min-h-9 items-center gap-2 rounded-md px-2 text-[13.5px]", "hover:bg-accent")} data-testid={`security-state-line-${state}`}>
      <StateIcon state={state} className="size-[17px]" />
      <span className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2">
        <a href={securityHash({ view: "routes", state })} className="outline-none after:absolute after:inset-0 after:rounded-md focus-visible:after:ring-2 focus-visible:after:ring-ring">
          {STATE_TITLE[state]}
        </a>
        {children}
      </span>
      <b className="flex-none text-[15px] font-semibold tabular-nums">{formatCount(n)}</b>
    </div>
  );
}

function Sub({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} className="relative z-10 rounded-[4px] text-[12.5px] text-muted-foreground outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
      {children}
    </a>
  );
}

function LoginCounts({ k }: { k: NonNullable<SecurityOverview["login"]> }) {
  const n = k.numbers;
  const writes = writesText(n);
  return (
    <div className="px-4 pt-3.5 pb-2.5" data-testid="security-login-counts">
      <h2 className="m-0 flex items-baseline gap-2 text-[14px] font-semibold">
        <a id={countId("routes")} href={securityHash({ view: "routes" })} className="rounded-[4px] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
          {VIEW_TITLE.routes}
        </a>
        {k.count > 0 && <span className="text-[13px] font-normal text-muted-foreground">{k.text}</span>}
      </h2>
      {k.count === 0 ? (
        <p className="m-0 mt-1.5 text-[13px] text-muted-foreground">{k.text}</p>
      ) : (
        <>
          <Bar n={n} />
          <StateLine state="none_seen" n={n.noneSeen}>
            {writes !== null && (n.writes > 0 ? <Sub href={securityHash({ view: "routes", state: "none_seen", writes: true })}>{writes}</Sub> : <span className="text-[12.5px] text-muted-foreground">{writes}</span>)}
            {n.onlyBehind > 0 && <Sub href={securityHash({ view: "routes", state: "none_seen", behind: true })}>{formatCount(n.onlyBehind)} called only behind a check</Sub>}
            {n.openOnPurpose > 0 && <span className="text-[12.5px] text-muted-foreground">{formatCount(n.openOnPurpose)} opened on purpose</span>}
          </StateLine>
          <StateLine state="not_known" n={n.notKnown} />
          <StateLine state="seen" n={n.seen} />
          {n.declared > 0 && <StateLine state="declared" n={n.declared} />}
        </>
      )}
    </div>
  );
}

function CountLine({ view, kind, k }: { view: SecurityView; kind: MarkerKind; k: KindHead }) {
  return (
    <a id={countId(view)} href={securityHash({ view })} className={cn("flex min-h-[57px] items-center gap-3 border-t px-4 py-2", LINK)} data-testid={countId(view)}>
      <KindIcon kind={kind} className="text-muted-foreground" />
      <span className="grid min-w-0 flex-1 gap-0.5">
        <span className="text-[13.5px] leading-5 font-medium">{VIEW_TITLE[view]}</span>
        <span className="text-[12.5px] leading-[18px] text-muted-foreground">{k.text}</span>
      </span>
      <b className="flex-none text-[17px] font-semibold tabular-nums">{formatCount(k.count)}</b>
    </a>
  );
}

export function Dashboard({ o }: { o: SecurityOverview }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)_372px] items-start gap-3.5 max-[1100px]:grid-cols-[minmax(0,1fr)]" data-testid="security-dashboard">
      <FirstList o={o} />
      <section aria-label="Counts" className="min-w-0 overflow-hidden rounded-xl border bg-card shadow-[0_1px_2px_rgba(0,0,0,.04)]" data-testid="security-counts">
        {o.login !== null && <LoginCounts k={o.login} />}
        {o.passwords !== null && <CountLine view="passwords" kind="password_place" k={o.passwords} />}
        {o.outside !== null && <CountLine view="outside" kind="outside_system" k={o.outside} />}
        {o.ports !== null && <CountLine view="ports" kind="published_port" k={o.ports} />}
        {o.uncalled !== null && <CountLine view="callers" kind="uncalled_route" k={o.uncalled} />}
      </section>
    </div>
  );
}
