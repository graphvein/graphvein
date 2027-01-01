// "Security" (T167): what the code and the deployment files declare. A
// dashboard first, the tables behind its counts. The order and the numbers are
// the server's (GET /api/v0/security); the routes of the login checks come from
// GET /api/v0/access and fail or load apart from the rest.

import { ChevronRight } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import type { ApiClient, IdeStatus } from "@/api/endpoints";
import type { LoginClient } from "@/api/loginCheck";
import type { ExportClient } from "@/api/export";
import { httpSecurityClient, type PasswordRow, type PortRow, type SecurityClient, type SecurityOverview } from "@/api/security";
import { ExportButton } from "@/components/export/ExportButton";
import type { ShownRows } from "@/components/export/ExportDialog";
import { TEXT_BUTTON } from "@/components/Places";
import { Tip } from "@/components/markers/Markers";
import { Skeleton } from "@/components/ui/skeleton";
import { TooltipProvider } from "@/components/ui/tooltip";
import { useApiRequest, useKept } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";
import type { StatusView } from "@/hooks/useStatus";
import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { counted } from "@/lib/words";
import { replaceHash, useHash } from "@/router";
import { countId, Dashboard } from "@/sections/security/Dashboard";
import { LoginTable, shownRoutes } from "@/sections/security/LoginTable";
import { parseSecurityParams, securityHash, type SecurityParams, type SecurityView } from "@/sections/security/params";
import { CallerTable, OutsideTable, shownCallers, shownOutside, SYSTEMS } from "@/sections/security/OutsideTables";
import { PasswordTable, PortTable, shownPlaces } from "@/sections/security/PlaceTables";
import { ABOUT_PAGE, CONFIG_NOT_READ, routesNotRead, VIEW_TITLE } from "@/sections/security/words";

const TITLE = "m-0 text-[22px] leading-tight font-semibold tracking-[-0.01em]";

const NO_IDE: IdeStatus = { available: false, error: null, label: null, editor: null, source: null };

/** kindsOf are the tables of an answer, in the order of the page. */
function kindsOf(o: SecurityOverview): { view: SecurityView; count: number }[] {
  return [
    ...(o.login === null ? [] : [{ view: "routes" as const, count: o.login.count }]),
    ...(o.passwords === null ? [] : [{ view: "passwords" as const, count: o.passwords.count }]),
    ...(o.outside === null ? [] : [{ view: "outside" as const, count: o.outside.count }]),
    ...(o.ports === null ? [] : [{ view: "ports" as const, count: o.ports.count }]),
    ...(o.uncalled === null ? [] : [{ view: "callers" as const, count: o.uncalled.count }]),
  ];
}

function Tabs({ kinds, view }: { kinds: { view: SecurityView; count: number }[]; view: SecurityView }) {
  return (
    <nav aria-label="Tables" className="flex flex-none overflow-x-auto border-b text-[13.5px]" data-testid="security-tabs">
      {kinds.map((k) => (
        <a
          key={k.view}
          href={securityHash({ view: k.view })}
          aria-current={k.view === view ? "page" : undefined}
          className={cn("grid h-10 flex-none place-items-center px-2.5 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset", k.view === view ? "font-semibold shadow-[inset_0_-2px_0_hsl(var(--brand))]" : "text-muted-foreground hover:text-foreground")}
        >
          {/* The bold text sets the width at rest too, so the tabs don't move. */}
          <span aria-hidden="true" className="invisible col-start-1 row-start-1 font-semibold">
            {VIEW_TITLE[k.view]} {formatCount(k.count)}
          </span>
          <span className="col-start-1 row-start-1">
            {VIEW_TITLE[k.view]} {formatCount(k.count)}
          </span>
        </a>
      ))}
    </nav>
  );
}

const NOT_KNOWN: Record<string, string> = {
  not_indexed: "This repository is not indexed yet. Run an index to see what its code declares.",
  before_pass: "The last index run was made by a version of Graphvein that did not read these facts. Re-index to fill this page.",
  external_indexer: "This index was made by another indexer, which does not give these facts.",
};

export interface SecuritySectionProps {
  status: StatusView;
  client?: SecurityClient | undefined;
  apiClient?: ApiClient | undefined;
  loginClient?: LoginClient | undefined;
  exportClient?: ExportClient | undefined;
}

export function SecuritySection({ status, client = httpSecurityClient, apiClient, loginClient, exportClient }: SecuritySectionProps) {
  const params = parseSecurityParams(useHash());
  const { view } = params;
  const { requestEditor } = useEditor();
  const run = status.kind === "ok" ? (status.status.index.last_run?.finished_at ?? "none") : null;
  const scope = status.kind === "ok" ? status.status.repository : "";
  // A mark in graphvein.yaml changes the answers without an index run.
  const [marks, setMarks] = useState(0);
  const tests = params.group === "test" && view !== null && view !== "routes" && view !== "callers";
  const request = useApiRequest(run === null ? null : JSON.stringify(["security", scope, run, marks, tests, requestEditor ?? null]), (signal) => client.overview({ tests, ...withEditor(requestEditor) }, { signal }), requestEditor === undefined);
  const state = useKept(request.state, scope);
  const access = useApiRequest(run === null || view !== "routes" ? null : JSON.stringify(["security-routes", scope, run, marks]), (signal) => client.access({ signal }));
  const routes = useKept(access.state, scope);

  // The heading takes the focus when a table opens, the count it came from
  // when the dashboard is back.
  const heading = useRef<HTMLHeadingElement>(null);
  const before = useRef<SecurityView | null>(view);
  useEffect(() => {
    const from = before.current;
    before.current = view;
    if (from === view) return;
    if (view !== null) heading.current?.focus();
    else if (from !== null) document.getElementById(countId(from))?.focus();
  }, [view]);

  const update = useCallback((p: Partial<SecurityParams>) => {
    replaceHash(securityHash({ ...parseSecurityParams(window.location.hash), ...p }));
  }, []);

  const o = state.kind === "ok" && state.data.known ? state.data : null;
  const kinds = o === null ? [] : kindsOf(o);
  const configError = o?.configError ?? null;
  /** The rows of the open table, as the file can have them alone. */
  const shownRows = (): ShownRows | null => {
    if (o === null || view === null) return null;
    const entry = o.first.find((e) => e.id === params.entry) ?? null;
    if (view === "routes") {
      if (routes.kind !== "ok") return null;
      const rows = shownRoutes(routes.data.rows, params, entry);
      return { label: `The ${counted(rows.length, { one: "login check", many: "login checks" })} shown`, rows: { login_checks: rows.map((r) => r.key) } };
    }
    if (view === "outside" && o.outside !== null) {
      const { systems, calls } = shownOutside(o.outside, params, entry);
      return { label: `The ${counted(systems.length, SYSTEMS)} shown`, rows: { outside_systems: systems.map((r) => r.key), calls_not_known: calls.map((c) => c.key) }, tests };
    }
    if (view === "callers" && o.uncalled !== null) {
      const rows = shownCallers(o.uncalled, params);
      return { label: `The ${counted(rows.length, { one: "route", many: "routes" })} shown`, rows: { uncalled_routes: rows.map((r) => r.key) } };
    }
    const kind = view === "passwords" ? o.passwords : o.ports;
    const noun = view === "passwords" ? { one: "password or token", many: "passwords and tokens" } : { one: "port", many: "ports" };
    const rows = kind === null ? [] : shownPlaces<PasswordRow | PortRow>(kind.rows, params, entry);
    return { label: `The ${counted(rows.length, noun)} shown`, rows: { [view]: rows.map((r) => r.key) }, tests };
  };
  const table = () => {
    if (o === null || view === null) return null;
    const failed = (what: string, retry: () => void) => (
      <p className="m-0 text-[13.5px]" role="alert">
        {what} could not be loaded.{" "}
        <button type="button" className={TEXT_BUTTON} onClick={retry}>
          Try again
        </button>
      </p>
    );
    if (view === "routes") {
      if (routes.kind === "failed") return failed("Login checks", access.retry);
      if (routes.kind !== "ok") return <Skeleton className="min-h-[320px] flex-1" />;
      return (
        <LoginTable
          rows={routes.data.rows}
          entry={o.first.find((e) => e.id === params.entry) ?? null}
          params={params}
          onParams={update}
          notRead={o.login === null ? null : routesNotRead(o.login)}
          onChanged={() => { setMarks((n) => n + 1); }}
          apiClient={apiClient}
          loginClient={loginClient}
        />
      );
    }
    const shared = { overview: o, params, ide: o.ide ?? NO_IDE, loading: tests && request.state.kind === "loading", onParams: update };
    if (view === "passwords") return o.passwords === null ? null : <PasswordTable key="passwords" kind={o.passwords} {...shared} />;
    if (view === "outside") return o.outside === null ? null : <OutsideTable key="outside" kind={o.outside} {...shared} />;
    if (view === "callers") return o.uncalled === null ? null : <CallerTable key="callers" kind={o.uncalled} {...shared} />;
    return o.ports === null ? null : <PortTable key="ports" kind={o.ports} {...shared} />;
  };

  return (
    <TooltipProvider delayDuration={200}>
      <div
        className="flex min-h-0 flex-1 flex-col gap-3"
        data-testid="security-page"
        onKeyDown={(e) => {
          // Not the Escape of a dialog or a menu above the page.
          if (e.key === "Escape" && !e.defaultPrevented && view !== null && e.currentTarget.contains(e.target as Node)) window.location.hash = securityHash();
        }}
      >
        <div className="flex min-h-[30px] flex-none flex-wrap items-center gap-x-3 gap-y-1.5">
          <h1 ref={heading} tabIndex={-1} className={cn(TITLE, "flex items-center gap-2 outline-none")}>
            {view === null ? (
              "Security"
            ) : (
              <>
                <a href={securityHash()} className="rounded-[4px] text-brand-text outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
                  Security
                </a>
                <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                {VIEW_TITLE[view]}
              </>
            )}
          </h1>
          {view === null && <p className="m-0 text-[13.5px] text-muted-foreground">{ABOUT_PAGE}</p>}
          <span className="ml-auto flex items-center">
            {o !== null && <ExportButton key={view ?? "all"} workbook="security" title="Export the security overview" all="Login checks, passwords, outside systems, ports and callers" shown={shownRows()} client={exportClient} />}
          </span>
        </div>
        {configError !== null && (
          <p className="m-0 flex-none text-[13px]" role="note" data-testid="security-config-error">
            {CONFIG_NOT_READ}{" "}
            <Tip content={configError}>
              <a href="#/settings" className={TEXT_BUTTON}>
                Settings
              </a>
            </Tip>
          </p>
        )}
        {state.kind === "failed" ? (
          <p className="m-0 text-[13.5px]" role="alert" data-testid="security-failed">
            The security overview could not be loaded: {state.error.message}.{" "}
            <button type="button" className={TEXT_BUTTON} onClick={request.retry}>
              Try again
            </button>
          </p>
        ) : state.kind !== "ok" ? (
          <div className="grid grid-cols-[minmax(0,1fr)_372px] gap-3.5 max-[1100px]:grid-cols-[minmax(0,1fr)]" aria-busy="true" data-testid="security-loading">
            <Skeleton className="h-[314px]" />
            <Skeleton className="h-[527px]" />
          </div>
        ) : o === null ? (
          <p className="m-0 max-w-[640px] text-[14px] leading-relaxed" data-testid="security-not-known">
            {NOT_KNOWN[state.data.reason ?? ""] ?? "Whether these facts are in the index is not known: the version of the index cannot be read. Re-index to fill this page."}
          </p>
        ) : view === null ? (
          <Dashboard o={o} />
        ) : (
          <>
            <Tabs kinds={kinds} view={view} />
            {table()}
          </>
        )}
      </div>
    </TooltipProvider>
  );
}
