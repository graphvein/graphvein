// "Middleware 10 · 67 more may run first" on the operation page: what the
// code registers before the handler (row SM-35), closed, with where each is
// registered; and the security dependencies a FastAPI route declares. What
// the code declares; Graphvein doesn't test it.

import type { BeforeHandler, ShapeStep } from "@/api/routeShape";
import { PlaceNames } from "@/components/Places";
import type { Place } from "@/lib/assumptions";
import { codeName } from "@/lib/words";
import { authLines, type AuthLine } from "@/sections/explorer/model";
import { Count, FoldRow, Title } from "@/sections/explorer/FoldRow";
import { formatCount } from "@/lib/count";

const at = (s: ShapeStep): Place => ({ file: s.file, line: s.line, name: s.function });

/** CAUSE_TITLE heads the causes whose own sentence names one middleware;
 * the others are grouped under the server's sentence. */
const CAUSE_TITLE: Record<string, string> = {
  earlier_router: "Routers registered earlier, which may answer first",
  earlier_handler: "Route handlers registered earlier, which may answer first",
  receives_router: "Functions that receive the app or router and may register middleware on it",
};

/** mayRunGroups groups what may run first by why, in the server's order. */
export function mayRunGroups(list: BeforeHandler["may_run"]): { title: string; places: Place[] }[] {
  const by = new Map<string, Place[]>();
  for (const m of list) {
    const title = CAUSE_TITLE[m.cause] ?? m.text;
    by.set(title, [...(by.get(title) ?? []), at(m)]);
  }
  return [...by.entries()].map(([title, places]) => ({ title, places }));
}

/** beforeText is the header's count: "10 · 67 more may run first". */
export function beforeText(runs: number, mayRun: number): string {
  if (mayRun === 0) return String(runs);
  return runs === 0 ? `${String(mayRun)} may run first` : `${String(runs)} · ${formatCount(mayRun)} more may run first`;
}

function Group({ title, places }: { title: string; places: readonly Place[] }) {
  return (
    <div data-testid="middleware-group">
      <div>
        {title} · <Count n={places.length} />
      </div>
      <PlaceNames places={places} className="pl-3" />
    </div>
  );
}

const DECLARES = "What the code declares. Graphvein doesn't test it.";

/** SECURITY are the attributes of a FastAPI route's security. */
const SECURITY = new Set(["security_dependencies", "security_dependencies_unknown"]);
/** BEFORE are the attributes the middleware before the handler replaces. */
const BEFORE = new Set(["middleware", "mounted_middleware", "mounted_middleware_unknown"]);

function Written({ lines, heading = false }: { lines: readonly AuthLine[]; heading?: boolean }) {
  return lines.map((l) => (
    <div key={l.attribute} data-testid="middleware-group" data-attribute={l.attribute}>
      {(lines.length > 1 || heading) && (
        <div>
          {l.title} · <Count n={l.entries.length} />
        </div>
      )}
      <ul className="m-0 list-none p-0 pl-3">
        {l.entries.map((e, i) => (
          <li key={i} className="leading-5 [overflow-wrap:anywhere]">
            <span className="font-mono text-[12px] text-foreground/80" title={e.text}>
              {codeName(e.text)}
            </span>
            {e.detail !== null && <span> · {e.detail}</span>}
          </li>
        ))}
      </ul>
    </div>
  ));
}

function NoneRead({ title }: { title: string }) {
  return (
    <p className="m-0 border-t py-2.5 pl-5 text-[12.5px] text-muted-foreground" title="This doesn't mean that the route is public." data-testid="middleware-none">
      <span className="text-foreground/80">{title}</span>: none read by Graphvein.
    </p>
  );
}

/** MiddlewareSection is the operation's middleware and, apart from it, its
 * security dependencies. */
export function MiddlewareSection({ auth, before }: { auth: Record<string, unknown>; before: BeforeHandler | null }) {
  const all = authLines({ auth });
  const security = all.filter((l) => SECURITY.has(l.attribute) && l.entries.length > 0);
  // The server's list of what runs before the handler holds the route's own
  // middleware too, so the attributes it is made from are not shown again.
  const written = all.filter((l) => !SECURITY.has(l.attribute) && l.entries.length > 0 && !(before !== null && BEFORE.has(l.attribute)));
  const runs = before?.runs ?? [];
  const mayRun = before?.may_run ?? [];
  const known = written.filter((l) => !l.unknown).reduce((n, l) => n + l.entries.length, runs.length);
  const maybe = written.filter((l) => l.unknown).reduce((n, l) => n + l.entries.length, mayRun.length);
  const read = before !== null || all.some((l) => !SECURITY.has(l.attribute));
  return (
    <>
      {security.length > 0 && (
        <section aria-label="Security dependencies" data-testid="security-dependencies" className="border-t py-1">
          <FoldRow
            id="section:security-dependencies"
            open={false}
            remember
            level="section"
            title={<Title>Security dependencies</Title>}
            info={
              <>
                <Count n={security.reduce((n, l) => n + l.entries.length, 0)} />
                <span className="min-w-0 truncate">{security.flatMap((l) => l.entries.map((e) => codeName(e.text.replace(/^declares /, "")))).join(", ")}</span>
              </>
            }
          >
            <div className="grid grid-cols-[minmax(0,1fr)] gap-2 text-[12.5px] text-muted-foreground">
              <Written lines={security} />
              <p className="m-0 text-[12px]">{DECLARES}</p>
            </div>
          </FoldRow>
        </section>
      )}
      {known + maybe > 0 ? (
        <section aria-label="Middleware" data-testid="middleware" className="border-t py-1">
          <FoldRow id="section:middleware" open={false} remember level="section" title={<Title>Middleware</Title>} info={<span className="min-w-0 truncate tabular-nums">{beforeText(known, maybe)}</span>}>
            <div className="grid grid-cols-[minmax(0,1fr)] gap-2 text-[12.5px] text-muted-foreground">
              {runs.length > 0 && <Group title="Runs before the handler" places={runs.map(at)} />}
              <Written lines={written} heading />
              {mayRunGroups(mayRun).map((g) => (
                <Group key={g.title} title={g.title} places={g.places} />
              ))}
              <p className="m-0 text-[12px]">{DECLARES}</p>
            </div>
          </FoldRow>
        </section>
      ) : (
        read && <NoneRead title="Middleware" />
      )}
    </>
  );
}
