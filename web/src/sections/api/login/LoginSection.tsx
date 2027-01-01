// The login check in a route's page (ADR 0131): one closed line with the
// marker, the state and the check's place or the short reason, so that the
// handler stays the page's main content. It opens to the evidence and to
// the marks "Mark as a login check" and "Mark as open on purpose"; whether
// it is open is remembered in this browser.

import { useEffect, useRef, useState, type ReactNode } from "react";

import { fileNode, httpLoginClient, type LoginCaller, type LoginCheck, type LoginCheckStep, type LoginClient, type LoginFront, type LoginStep } from "@/api/loginCheck";
import { PeekPopover } from "@/components/PeekPopover";
import { PlacePair } from "@/components/PlacePair";
import { RowActions } from "@/components/RowPair";
import { SideSection } from "@/components/SideSection";
import { CodeText } from "@/components/CodeText";
import { MarkerIcon } from "@/components/markers/Markers";
import { cn } from "@/lib/utils";
import { StateIcon } from "@/sections/api/login/LoginControls";
import { MarkPanel, type MarkTask } from "@/sections/api/login/MarkPanel";
import { answersText, apartText, declaredStep, FRONT_ASSUMES, furtherOf, nameOf, OPEN_BY_YOU, placeOf, restText, runsInHandler, runsText, sharedBy, STATE_TITLE, tablesText, worksOnlyIf } from "@/sections/api/login/loginText";
import { IdeButton, WrappedPath } from "@/sections/api/parts";
import { chipLinkKey, usePlaceIde } from "@/sections/explorer/chipLinks";
import { formatCount } from "@/lib/count";

/** LOGIN_FOLD is the section's id among the remembered folds. */
export const LOGIN_FOLD = "api:login-check";

// Set when a mark was saved: the page loads again, and the section that
// comes back takes the keyboard focus the closed panel had.
let focusNext = false;

export const BUTTON = "h-7 rounded-md border border-input bg-background px-2.5 text-[12.5px] font-medium outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring";

const GRID = "grid grid-cols-[96px_minmax(0,1fr)] items-baseline gap-x-3.5 gap-y-[5px]";

function K({ children }: { children: ReactNode }) {
  return <div className="text-muted-foreground">{children}</div>;
}

function V({ children, testId }: { children: ReactNode; testId?: string }) {
  return (
    <div className="min-w-0 [overflow-wrap:anywhere]" data-testid={testId}>
      {children}
    </div>
  );
}

function Name({ children, title }: { children: ReactNode; title?: string }) {
  return (
    <span className="font-mono text-[12.5px]" title={title}>
      {children}
    </span>
  );
}

/** LoginPlace is file:line with the pair. Code that is no function of its own,
 * such as one written in place, has the editor's logo only. */
function LoginPlace({ file, line, node, of }: { file: string; line: number; node: string | null; of: string }) {
  const at = usePlaceIde(file, line);
  return (
    <span className="inline-flex max-w-full items-center gap-1 align-middle">
      <span className="min-w-0">
        <WrappedPath file={file} line={line} />
      </span>
      {at !== null && <PlacePair place={{ file, line, ide: at.ide, ...(node === null ? {} : { source: node, ownLines: true }) }} ide={at.status} of={of} peek={node === null ? null : undefined} />}
      {at === null && node !== null && <PeekPopover id={node} of={of} />}
    </span>
  );
}

/** RegisteredAt is the place that makes a check run, with its line in the
 * file and the editor's logo. */
function RegisteredAt({ c }: { c: LoginCheckStep }) {
  const at = usePlaceIde(c.file, c.line);
  const source = fileNode(c.file);
  const of = `${c.file}:${String(c.line)}`;
  return (
    <span className="inline-flex max-w-full items-center gap-1 align-middle">
      <span className="min-w-0">
        <WrappedPath file={c.file} line={c.line} />
      </span>
      {at === null ? <PeekPopover id={source} line={c.line} of={of} /> : <PlacePair place={{ file: c.file, line: c.line, ide: at.ide, source }} ide={at.status} />}
    </span>
  );
}

/** SeveralChecks shows the checks of a route that has more than one: how they
 * relate, what they share, then each with what tells it apart. */
function SeveralChecks({ c }: { c: LoginCheck }) {
  const shared = sharedBy(c.checks);
  const own = (x: LoginCheckStep) => (shared.assumptions.length === 0 ? x.assumptions : []);
  return (
    <div className="grid gap-2" data-testid="login-checks">
      <p className="m-0 font-medium" data-testid="login-checks-text">
        {c.checksText ?? `${String(c.checks.length)} checks`}
      </p>
      {(shared.answers !== null || shared.assumptions.length > 0 || shared.function !== null) && (
        <div className={GRID} data-testid="login-shared">
          {shared.answers !== null && (
            <>
              <K>Without login</K>
              <V testId="login-answers">{shared.answers}</V>
            </>
          )}
          {shared.assumptions.length > 0 && (
            <>
              <K>Assumption</K>
              <V testId="login-assumption">
                <CodeText text={worksOnlyIf(shared.assumptions, c.checks.length === 2 ? "Both checks work" : `All ${String(c.checks.length)} checks work`)} />
              </V>
            </>
          )}
          {shared.function !== null && (
            <>
              <K>Function</K>
              <V testId="login-function">
                {shared.function.func !== null && <Name>{shared.function.func.name} </Name>}
                <LoginPlace {...placeOf(shared.function)} node={shared.function.func?.id ?? null} of={shared.function.func?.name ?? nameOf(shared.function)} />
              </V>
            </>
          )}
        </div>
      )}
      <ol className="m-0 grid list-none gap-2 p-0">
        {c.checks.map((x, i) => {
          const apart = apartText(x, shared.answers !== null);
          const ownFunction = shared.function === null && !runsInHandler(x) ? x.defined : null;
          return (
            <li key={i} className="grid grid-cols-[16px_minmax(0,1fr)] items-baseline gap-x-2" data-testid="login-check-entry">
              <span className="text-right text-muted-foreground tabular-nums">{i + 1}</span>
              <div className="min-w-0 [overflow-wrap:anywhere]">
                <div data-testid="login-check-name">
                  <Name title={x.name}>{nameOf(x)}</Name> <RegisteredAt c={x} />
                </div>
                {(apart !== "" || ownFunction !== null) && (
                  <div className="text-muted-foreground" data-testid="login-apart">
                    {apart}
                    {ownFunction !== null && (
                      <>
                        {apart === "" ? "Function at " : " · function at "}
                        <LoginPlace {...ownFunction} node={x.func?.id ?? null} of={x.func?.name ?? nameOf(x)} />
                      </>
                    )}
                  </div>
                )}
                {furtherOf(x).map((f, n) => (
                  <div key={n} className="text-muted-foreground" data-testid="login-further">
                    Further check: <Name>{f.text}</Name>, line {f.line}
                  </div>
                ))}
                {own(x).length > 0 && (
                  <div className="text-muted-foreground" data-testid="login-assumption">
                    <CodeText text={worksOnlyIf(own(x), "Works")} />
                  </div>
                )}
              </div>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

function CheckRows({ c }: { c: LoginCheckStep }) {
  const at = placeOf(c);
  const answers = answersText(c);
  const further = furtherOf(c);
  return (
    <>
      <K>Check</K>
      <V testId="login-check-name">
        <Name title={c.name}>{nameOf(c)}</Name> <LoginPlace file={at.file} line={at.line} node={c.func?.id ?? null} of={nameOf(c)} />
      </V>
      <K>Runs</K>
      <V testId="login-runs">{runsText(c)}</V>
      {answers !== null && (
        <>
          <K>Without login</K>
          <V testId="login-answers">{answers}</V>
        </>
      )}
      {c.alsoAsksFor !== null && (
        <>
          <K>Also asks for</K>
          <V testId="login-also">{c.alsoAsksFor.charAt(0).toUpperCase() + c.alsoAsksFor.slice(1)}</V>
        </>
      )}
      {further.length > 0 && (
        <>
          <K>Further check</K>
          <V testId="login-further">
            {further.map((f, i) => (
              <div key={i}>
                <Name>{f.text}</Name>, line {f.line}
              </div>
            ))}
          </V>
        </>
      )}
      {c.assumptions.length > 0 && (
        <>
          <K>Assumption</K>
          <V testId="login-assumption">
            <CodeText text={worksOnlyIf(c.assumptions)} />
          </V>
        </>
      )}
    </>
  );
}

/** CALLERS_SHOWN bounds the callers that stand open; the rest is one line. */
const CALLERS_SHOWN = 5;

function CallerLine({ c, service }: { c: LoginCaller; /** The callers are of several services. */ service: boolean }) {
  const place = usePlaceIde(c.file, c.line);
  return (
    <li className="group/mrow flex min-w-0 items-center gap-1.5" data-testid="login-caller">
      <span title={STATE_TITLE[c.state]} className="flex-none">
        <StateIcon state={c.state} className="size-3.5" />
        <span className="sr-only">{STATE_TITLE[c.state]}: </span>
      </span>
      <Name>
        {c.method} {c.path}
      </Name>
      <span className="min-w-0 truncate text-xs text-muted-foreground" title={`${c.file}:${String(c.line)}`}>
        {service && c.service !== null ? `${c.service} · ` : ""}
        {c.file}:{c.line}
      </span>
      <RowActions>
        <PeekPopover id={c.id} of={`${c.method} ${c.path}`} repository={c.repository ?? undefined} />
        {place !== null && c.repository === null && <IdeButton ide={place.ide} status={place.status} place={chipLinkKey(c.file, c.line)} />}
      </RowActions>
    </li>
  );
}

/** FrontRows say what stands in front of the route: who calls it, with the
 * callers that have no login check first, and the published port. */
function FrontRows({ f }: { f: LoginFront }) {
  const rest = f.callers.slice(CALLERS_SHOWN);
  const several = new Set(f.callers.map((c) => c.service)).size > 1;
  return (
    <>
      <K>
        <span className="inline-flex items-center gap-1">
          In front
          {f.confidence < 1 && <MarkerIcon hit={{ kind: "login_assumed", text: FRONT_ASSUMES }} active />}
        </span>
      </K>
      <V testId="login-front">
        {f.text.map((t, i) => (
          <div key={i}>{t}</div>
        ))}
        {f.unplaced > 0 && (
          <div className="text-muted-foreground" data-testid="login-front-unplaced">
            {f.unplaced} more {f.unplaced === 1 ? "call" : "calls"} may lead here. Graphvein couldn&apos;t tell for certain.
          </div>
        )}
        {f.callers.length > 0 && (
          <ul className="m-0 mt-1 grid list-none gap-0.5 p-0">
            {f.callers.slice(0, CALLERS_SHOWN).map((c) => (
              <CallerLine key={`${c.repository ?? ""}${c.id}`} c={c} service={several} />
            ))}
          </ul>
        )}
        {rest.length > 0 && (
          <details className="mt-0.5" data-testid="login-callers-more">
            <summary className="cursor-pointer text-muted-foreground">Show {formatCount(rest.length)} more</summary>
            <ul className="m-0 mt-0.5 grid list-none gap-0.5 p-0">
              {rest.map((c) => (
                <CallerLine key={`${c.repository ?? ""}${c.id}`} c={c} service={several} />
              ))}
            </ul>
          </details>
        )}
      </V>
    </>
  );
}

/** candidateOf is the function a reason names, when it runs for the route
 * and can be marked. */
export function candidateOf(c: LoginCheck): LoginStep | null {
  for (const r of c.reasons) {
    const step = r.func === null ? undefined : c.steps.find((s) => s.func !== null && s.func.name === r.func?.name && s.func.file === r.func.file);
    if (step !== undefined) return step;
  }
  return null;
}

/** markable are the functions of the repository that run for the route,
 * each once. */
export function markable(c: LoginCheck): LoginStep[] {
  const seen = new Set<string>();
  return c.steps.filter((s) => {
    if (s.func === null) return false;
    const key = `${s.func.file}#${s.func.name}`;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}

export interface LoginDetailsProps {
  check: LoginCheck;
  client?: LoginClient | undefined;
  /** The page reads the routes again after a mark. Without it nothing can be marked. */
  onChanged?: (() => void) | undefined;
  /** Where the focus goes when the panel of a mark closes and the button that
   * opened it is gone. */
  focusBack?: (() => void) | undefined;
  /** Further rows and actions of a page that has no other place for them. */
  rows?: ReactNode;
  actions?: ReactNode;
}

/** LoginDetails is the evidence of a login check with the marks, for the
 * route's page and for the table of the Security section. */
export function LoginDetails({ check: c, client = httpLoginClient, onChanged, focusBack, rows, actions }: LoginDetailsProps) {
  const [task, setTask] = useState<MarkTask | null>(null);
  const opener = useRef<HTMLElement | null>(null);
  const marked = declaredStep(c);
  const functions = markable(c);
  const candidate = c.state === "not_known" ? candidateOf(c) : null;
  const more = c.reasonCount - c.reasons.length;
  const start = (t: MarkTask) => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setTask(t);
  };
  const close = () => {
    setTask(null);
    const back = opener.current;
    requestAnimationFrame(() => {
      if (back !== null && back.isConnected) back.focus();
      else focusBack?.();
    });
  };
  const several = c.state === "seen" && c.checks.length > 1;
  const undecided = c.state === "none_seen" || c.state === "not_known";
  return (
    <>
      {undecided && c.why !== null && (
        <div className="[overflow-wrap:anywhere]" data-testid="login-why">
          <p className="m-0">
            <span className="text-muted-foreground">Why:</span> {c.why}
          </p>
          {c.state === "not_known" && c.reasons.filter((r) => r.text !== c.why).length > 0 && (
            <ul className="m-0 mt-1 grid list-disc gap-0.5 pl-4 text-muted-foreground" data-testid="login-reasons">
              {c.reasons
                .filter((r) => r.text !== c.why)
                .map((r, i) => (
                  <li key={i}>{r.text}</li>
                ))}
              {more > 0 && (
                <li>
                  {more} more {more === 1 ? "reason" : "reasons"}
                </li>
              )}
            </ul>
          )}
        </div>
      )}
      {several && <SeveralChecks c={c} />}
      <div className={GRID}>
        {c.state === "seen" && !several && c.checks.map((x, i) => <CheckRows key={i} c={x} />)}
        {c.asks.length > 0 && (
          <>
            <K>Asks</K>
            <V testId="login-asks">
              {c.asks.map((t, i) => (
                <div key={i}>{t}</div>
              ))}
            </V>
          </>
        )}
        {c.state === "declared" && c.declared !== null && (
          <>
            <K>Check</K>
            <V testId="login-declared">
              <Name>{c.declared.function}</Name> <LoginPlace {...(marked === null ? { file: c.declared.file, line: c.declared.line } : placeOf(marked))} node={marked?.func?.id ?? null} of={c.declared.function} />
              {c.declared.changed && <div className="text-dynamic">The code of {c.declared.function} has changed since you marked it.</div>}
            </V>
            {marked !== null && (
              <>
                <K>Runs</K>
                <V testId="login-runs">{runsText(marked)}</V>
              </>
            )}
          </>
        )}
        {c.reads.length > 0 && c.state !== "seen" && (
          <>
            <K>Optional</K>
            <V testId="login-reads">
              {c.reads.map((r, i) => (
                <span key={i}>
                  <Name title={r.name}>{nameOf(r)}</Name> <LoginPlace {...placeOf(r)} node={r.func?.id ?? null} of={nameOf(r)} />
                  {i < c.reads.length - 1 ? ", " : " "}
                </span>
              ))}
              {c.reads.length === 1 ? "reads the login and lets requests without one through." : "read the login and let requests without one through."}
            </V>
          </>
        )}
        {c.state === "none_seen" && c.openByYou !== null && (
          <>
            <K>Marked</K>
            <V testId="login-open">
              {OPEN_BY_YOU}
              {c.openByYou.reason !== null && <span className="text-muted-foreground">: {c.openByYou.reason}</span>}
            </V>
          </>
        )}
        {c.front !== null && <FrontRows f={c.front} />}
        <K>Writes to</K>
        <V testId="login-tables">{tablesText(c)}</V>
        {rows}
      </div>
      {(onChanged !== undefined || actions !== undefined) && task === null && (
        <div className="flex flex-wrap gap-2 empty:hidden" data-testid="login-actions">
          {onChanged !== undefined && candidate?.func != null && (
            <button
              type="button"
              className={BUTTON}
              title={`Mark ${candidate.func.name} as a login check`}
              onClick={() => {
                if (candidate.func !== null) start({ kind: "mark", func: candidate.func });
              }}
              data-testid="login-mark"
            >
              Mark as a login check…
            </button>
          )}
          {onChanged !== undefined && undecided && (candidate === null ? functions.length > 0 : functions.length > 1) && (
            <button
              type="button"
              className={BUTTON}
              onClick={() => {
                start({ kind: "choose", steps: functions });
              }}
              data-testid="login-choose"
            >
              Choose the login check…
            </button>
          )}
          {onChanged !== undefined && c.state === "none_seen" && c.openByYou === null && c.kind === "route" && (
            <button
              type="button"
              className={BUTTON}
              onClick={() => {
                start({ kind: "open", route: `${c.method} ${c.path}` });
              }}
              data-testid="login-mark-open"
            >
              Mark as open on purpose
            </button>
          )}
          {onChanged !== undefined && (marked?.func != null || (c.state === "none_seen" && c.openByYou !== null)) && (
            <button
              type="button"
              className={BUTTON}
              onClick={() => {
                if (marked?.func != null) start({ kind: "unmark", func: marked.func });
                else if (c.openByYou !== null) start({ kind: "close", route: c.openByYou.route });
              }}
              data-testid="login-undo"
            >
              Undo
            </button>
          )}
          {actions}
        </div>
      )}
      {onChanged !== undefined && task !== null && (
        <MarkPanel
          task={task}
          client={client}
          onClose={close}
          onSaved={() => {
            setTask(null);
            onChanged();
          }}
        />
      )}
    </>
  );
}

export function LoginSection({ check: c, client = httpLoginClient, onChanged }: Pick<LoginDetailsProps, "check" | "client" | "onChanged">) {
  const line = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!focusNext) return;
    focusNext = false;
    line.current?.focus();
  }, []);
  const rest = restText(c);
  return (
    <SideSection
      fold={LOGIN_FOLD}
      label="Login check"
      testId="login"
      state={c.state}
      icon={<StateIcon state={c.state} className="size-4" />}
      // Who read the state gets its place here, right of the words.
      title={<span data-testid="login-state">{STATE_TITLE[c.state]}</span>}
      rest={
        <>
          {rest.count !== undefined && `${rest.count} · `}
          {rest.name !== null && <span className="font-mono text-[12.5px] text-foreground">{rest.name} </span>}
          <span className={cn(rest.name !== null && "font-mono text-xs")}>{rest.text}</span>
        </>
      }
      restTitle={`${rest.count === undefined ? "" : `${rest.count} · `}${rest.name === null ? "" : `${rest.name} `}${rest.text}`}
      lineRef={line}
    >
      <LoginDetails
        check={c}
        client={client}
        onChanged={
          onChanged === undefined
            ? undefined
            : () => {
                focusNext = true;
                onChanged();
              }
        }
        focusBack={() => {
          line.current?.focus();
        }}
      />
    </SideSection>
  );
}
