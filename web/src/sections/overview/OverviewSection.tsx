// The Overview (T064, design record T061 D1 variant A): the home page at
// #/overview, opened by "#/" and the sidebar's logo. It answers "what is
// this repository" from the answers the other sections already request
// (no new endpoint): the status, /architecture, /api/endpoints, the shell's
// schema summary and /unread/causes.
//
// Precision (T061 D1): "none found in the indexed files", never "none in
// this repository"; "not read yet" for a tool found but not read; no number
// the endpoints do not serve (no file total, no language line: open
// questions 1 and 2 left them out). A part that has not answered shows a
// skeleton, a failed one says so; nothing is shown as zero meanwhile.

import { ArrowRight } from "lucide-react";
import { useState, type ReactNode } from "react";

import { httpArchitectureClient, type ArchitectureClient, type ArchitectureResponse } from "@/api/architecture";
import { callNoun, endpointNoun, linkedCount, linkedPercent, neverCalledLabel, neverScoped, transportLabel } from "@/api/categories";
import { httpClient, type ApiClient, type EndpointsResponse, type EntrySummary, type TransportSummary } from "@/api/endpoints";
import { fetchOverviewPage, type OverviewPageFetcher } from "@/api/overviewPage";
import type { SchemaSummary } from "@/api/schema";
import { httpSecurityClient, type SecurityClient } from "@/api/security";
import type { SourceClient } from "@/api/source";
import { fetchUnread, type Cause, type UnreadFetcher } from "@/api/unread";
import { madeBefore, NotReadNote } from "@/components/NotReadLine";
import { ParseFailedNotice } from "@/components/ParseFailedNotice";
import { Skeleton } from "@/components/ui/skeleton";
import { useAgentContent } from "@/hooks/useAgentContent";
import { useApiRequest, useKept, type RequestResult, type RequestState } from "@/hooks/useApiRequest";
import type { StatusView } from "@/hooks/useStatus";
import { formatCount } from "@/lib/count";
import { parseOverviewView, readOverviewView, writeOverviewView, type OverviewView } from "@/lib/overviewView";
import { formatShortTime } from "@/lib/time";
import { frameworkName, frameworksBeside } from "@/lib/frameworks";
import { cn } from "@/lib/utils";
import { helpHash, parseHashQuery, replaceHash, useHash } from "@/router";
import { filesWhere, isEmptyTransport, noneFoundSentence } from "@/sections/api/coverage";
import { Card, More, Pending } from "@/sections/overview/cards";
import { PartsCard } from "@/sections/overview/PartsCard";
import { AgentPage } from "@/sections/overview/agent/AgentPage";
import { OverviewTabs, PANEL_ID, tabId } from "@/sections/overview/agent/OverviewTabs";
import { schemaEntryTag } from "@/sections/schema/entry";
import { noneTitle } from "@/sections/schema/EmptyStates";
import { refusalReason, toolLabel } from "@/sections/schema/tools";
import { unreadHash } from "@/sections/unread/model";
import { LabelBanner } from "@/shell/LabelControl";
import { useProject } from "@/shell/project";

function plural(n: number, one: string, many: string): string {
  return `${formatCount(n)} ${n === 1 ? one : many}`;
}

function Big({ value, text, tone, title, note }: { value: string; text: string; tone?: "linked" | undefined; title?: string | undefined; note?: string | null }) {
  return (
    <div className="grid min-w-0 content-start gap-0.5" title={title}>
      <b className={cn("text-[24px] leading-none font-semibold tabular-nums", tone === "linked" && "text-fresh")}>{value}</b>
      <span className="text-muted-foreground">{text}</span>
      {note !== undefined && note !== null && <span className="text-xs text-muted-foreground">{note}</span>}
    </div>
  );
}

/** callsNote is the line under a transport's call total that says how
 * many of them are inside a recognized wrapper ("14 through wrappers"),
 * which the Parts rows name apart (T096 B); null when none is. */
export function callsNote(t: TransportSummary): string | null {
  const wrapped = t.calls.by_status.wrapper ?? 0;
  return wrapped > 0 ? `${formatCount(wrapped)} through wrappers` : null;
}

/** callsTitle explains the wrapper part of the total, or nothing. */
export function callsTitle(t: TransportSummary): string | undefined {
  const wrapped = t.calls.by_status.wrapper ?? 0;
  if (wrapped === 0) return undefined;
  return `${formatCount(t.calls.total)} ${callNoun(t.transport, t.calls.total, t.frameworks)} in all, as on the API page: ${formatCount(t.calls.total - wrapped)} ${callNoun(t.transport, t.calls.total - wrapped, t.frameworks)} and ${formatCount(wrapped)} inside a recognized wrapper that forward its parameter (their requests are the wrapper's call sites). The Parts rows name the two apart.`;
}

/** The word before the noun where the transport's label would repeat it. */
const KIND_WORD: Partial<Record<TransportSummary["transport"], string>> = { rpc: "", server_action: "server " };

function TransportNumbers({ t, scope }: { t: TransportSummary; scope: string }) {
  const never = neverScoped(t);
  const linked = linkedCount(t.calls.by_status);
  const pct = linkedPercent(linked, t.calls.total);
  const frameworks = frameworksBeside(t.transport, t.frameworks).map((f) => ` · ${f}`).join("");
  return (
    <div className="flex flex-wrap gap-x-8 gap-y-3" data-testid={`overview-transport-${t.transport}`}>
      <Big value={formatCount(t.endpoint_count)} text={`${KIND_WORD[t.transport] ?? `${transportLabel(t.transport, t.frameworks)} `}${endpointNoun(t.transport, t.endpoint_count, t.frameworks)}${frameworks}`} />
      <Big value={formatCount(t.calls.total)} text={callNoun(t.transport, t.calls.total, t.frameworks)} note={callsNote(t)} title={callsTitle(t)} />
      <Big value={formatCount(linked)} text={`linked to ${t.transport === "http" ? "a route" : t.transport === "server_action" ? "an action" : `a ${endpointNoun(t.transport, 1, t.frameworks)}`}${pct === null ? "" : ` (${String(pct)} %)`}`} tone={linked > 0 ? "linked" : undefined} />
      <Big value={formatCount(never.count)} text={`${endpointNoun(t.transport, never.count, t.frameworks)} with ${neverCalledLabel(scope, undefined, never.project).toLowerCase()}`} />
    </div>
  );
}

/** entryLine is "program gh with 3 commands (cobra)" or "2 MCP tools
 * (fastmcp, mcp_python)" (row EF-41): fact records and the fact rows'
 * frameworks only; the inferred ones follow as "+ M inferred (assumptions
 * shown)", or alone when there is no fact record (T104 D2). A program's
 * root command is the program, not one of its commands: the program is
 * named ("program gh with N commands"; "P programs with N commands" for
 * several), and N counts the commands below it (T104 review RG, D5; the
 * API's program_count, row EF-23). */
export function entryLine(t: EntrySummary): string {
  const noun = (k: number) => (t.transport === "cli" ? (k === 1 ? "command-line command" : "command-line commands") : k === 1 ? "MCP tool" : "MCP tools");
  const fw = new Set<string>();
  for (const r of t.endpoints) {
    if (r.tier !== "fact") continue;
    const f = r.transport === "cli" ? r.framework : r.library;
    if (f !== null) fw.add(frameworkName(f));
  }
  const frameworks = fw.size > 0 ? ` (${[...fw].sort().join(", ")})` : "";
  if (t.transport === "cli") {
    const roots = (tier: "fact" | "inferred") => t.endpoints.filter((r) => r.transport === "cli" && r.tier === tier && r.path.length === 0);
    const factRoots = roots("fact");
    const inferredRoots = roots("inferred");
    const n = t.fact_count - factRoots.length;
    const m = t.inferred_count - inferredRoots.length;
    const cmds = (k: number) => (k === 1 ? "command" : "commands");
    const programs = (list: typeof factRoots) => {
      const names = [...new Set(list.map((r) => (r.transport === "cli" ? r.program : null)).filter((p): p is string => p !== null))].sort();
      if (list.length === 1 && names.length === 1) return `program ${names[0] ?? ""}`;
      return `${formatCount(list.length)} programs`;
    };
    if (t.fact_count === 0 && t.inferred_count > 0) {
      // A program with no inferred command below its root is named alone
      // ("program mmdc (inferred, assumptions shown)"), never "with 0".
      if (inferredRoots.length > 0 && m === 0) return `${programs(inferredRoots)} (inferred, assumptions shown)`;
      const head = inferredRoots.length > 0 ? `${programs(inferredRoots)} with ` : "";
      return `${head}${formatCount(m)} inferred ${head === "" ? noun(m) : cmds(m)} (assumptions shown)`;
    }
    const programWord = inferredRoots.length === 1 ? "program" : "programs";
    const extra = inferredRoots.length > 0 ? `, ${formatCount(inferredRoots.length)} inferred ${programWord}` : "";
    const added = m === 0 && inferredRoots.length > 0 ? `${formatCount(inferredRoots.length)} inferred ${programWord}` : `${formatCount(m)} inferred${extra}`;
    const inferred = t.inferred_count > 0 ? ` + ${added} (assumptions shown)` : "";
    if (factRoots.length === 0) return `${formatCount(n)} ${noun(n)}${frameworks}${refinedText(t)}${inferred}`;
    return `${programs(factRoots)} with ${formatCount(n)} ${cmds(n)}${frameworks}${refinedText(t)}${inferred}`;
  }
  const n = t.fact_count;
  if (n === 0 && t.inferred_count > 0) return `${formatCount(t.inferred_count)} inferred ${noun(t.inferred_count)} (assumptions shown)`;
  const inferred = t.inferred_count > 0 ? ` + ${formatCount(t.inferred_count)} inferred (assumptions shown)` : "";
  return `${formatCount(n)} ${noun(n)}${frameworks}${refinedText(t)}${inferred}`;
}

/** refinedText is ", R with inferred details" when fact records have
 * inferred details (row EF-18): they are facts, counted above; their
 * details hold only under assumptions and are shown on the API page. */
function refinedText(t: EntrySummary): string {
  return t.refined_count > 0 ? `, ${formatCount(t.refined_count)} with inferred details` : "";
}

/** ENTRY_CALLERS is the one line under the CLI and MCP numbers: their
 * callers are not modelled, so there is no linked or never-called number
 * (row EF-41). */
export const ENTRY_CALLERS = "Invoked from outside the repository (shell, MCP client); callers not modelled.";

/** EntryNumbers lists the CLI commands and MCP tools found, or nothing
 * when there are none (T104 EF). */
function EntryNumbers({ entries, lines }: { entries: EntrySummary[]; lines: boolean }) {
  const found = entries.filter((t) => t.fact_count > 0 || t.inferred_count > 0);
  // Row EF-129: commands or tools that were found and not read are said, here
  // when the card has no lines of what was not read (an earlier index).
  const missing = (lines ? [] : entries.filter((t) => t.not_read !== null)).map((t) => (
    <p key={t.transport} className="m-0 text-muted-foreground [overflow-wrap:anywhere]" data-testid={`overview-entry-not-read-${t.transport}`}>
      {t.not_read?.text}
    </p>
  ));
  if (found.length === 0) return missing.length === 0 ? null : <div className="grid gap-1">{missing}</div>;
  return (
    <div className="grid gap-1" data-testid="overview-entry-points">
      {found.map((t) => (
        <p key={t.transport} className="m-0" data-testid={`overview-entry-${t.transport}`}>
          {entryLine(t)}
        </p>
      ))}
      {missing}
      <p className="m-0 text-muted-foreground">{ENTRY_CALLERS}</p>
    </div>
  );
}

/** rootKey normalises a root or component directory for comparison. */
function rootKey(dir: string): string {
  const d = dir.replace(/\/+$/, "");
  return d === "" || d === "." ? "." : d;
}

/** hiddenRootLines name the calls of roots whose component the default map
 * hides (langflow's docs: their calls count in the totals above but have
 * no card on the map). */
export function hiddenRootLines(t: TransportSummary, arch: ArchitectureResponse | null): string[] {
  if (arch === null) return [];
  const out: string[] = [];
  for (const r of t.roots) {
    if (r.total === 0) continue;
    const c = arch.components.find((x) => rootKey(x.directory) === rootKey(r.root));
    if (c === undefined || c.visibility !== "hidden") continue;
    out.push(`${plural(r.total, callNoun(t.transport, 1, t.frameworks), callNoun(t.transport, 2, t.frameworks))} from ${c.directory === "." || c.directory === "" ? "./" : `${c.directory}/`}, hidden on the map (${c.hidden_by ?? "configured"})`);
  }
  return out;
}

/** InterfacesCard is the routes and calls per transport (/api/endpoints):
 * the numbers of each transport that has any, then one line for those with
 * none found. */
export function InterfacesCard({ request, arch }: { request: RequestResult<EndpointsResponse>; arch: ArchitectureResponse | null }) {
  if (request.state.kind !== "ok") {
    return (
      <Card title="Interfaces" testId="overview-interfaces">
        <Pending request={request} what="The routes and calls" />
      </Card>
    );
  }
  const r = request.state.data;
  // The API page's wording (T065): "none found" once, where it holds.
  const full = r.transports.filter((t) => !isEmptyTransport(t));
  const empty = r.transports.filter(isEmptyTransport);
  // A repository without remote procedures says nothing about them.
  const unfound = empty.filter((t) => t.transport !== "rpc" && t.not_read === undefined);
  const notDrawn = arch?.not_drawn ?? {};
  const inCode: string[] = [];
  if ((notDrawn.calls ?? 0) > 0) inCode.push(plural(notDrawn.calls ?? 0, "call", "calls"));
  if ((notDrawn.imports ?? 0) > 0) inCode.push(plural(notDrawn.imports ?? 0, "import", "imports"));
  return (
    <Card title="Interfaces" testId="overview-interfaces">
      {full.length === 0 ? (
        <>
          <p className="m-0" data-testid="overview-no-interfaces">
            {noneFoundSentence(
              r.transports.filter((t) => t.not_read === undefined).map((t) => t.transport),
              r.scope,
              false,
            )}
          </p>
          <EntryNumbers entries={r.entry_transports} lines={arch?.frameworks_not_read.known === true} />
          <NotReadNote value={arch?.frameworks_not_read} place="overview" />
          {inCode.length > 0 && <p className="m-0 text-muted-foreground">In-code calls are counted, not drawn: {inCode.join(" and ")} inside components.</p>}
          <More href="#/architecture">Open the map</More>
        </>
      ) : (
        <>
          {full.map((t) => (
            <div key={t.transport} className="grid gap-2">
              <TransportNumbers t={t} scope={r.scope} />
              {hiddenRootLines(t, arch).map((line) => (
                <p key={line} className="m-0 text-muted-foreground">
                  {line}
                </p>
              ))}
            </div>
          ))}
          <EntryNumbers entries={r.entry_transports} lines={arch?.frameworks_not_read.known === true} />
          <NotReadNote value={arch?.frameworks_not_read} place="overview" />
          <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-2.5 text-muted-foreground">
            <span data-testid="overview-none-found">{unfound.length > 0 ? `${unfound.map((t) => transportLabel(t.transport, t.frameworks)).join(", ")}: none found ${filesWhere(r.scope)}` : ""}</span>
            <More href="#/api">Open the API</More>
          </div>
        </>
      )}
    </Card>
  );
}

/** DataCard is the schema state (the shell's /schema/summary answer):
 * sets and model groups, or "none found" with what that does not mean, or
 * why it is not known. */
export function DataCard({ summary, arch = null }: { summary: RequestResult<SchemaSummary>; arch?: ArchitectureResponse | null }) {
  if (summary.state.kind !== "ok") {
    return (
      <Card title="Data" testId="overview-data">
        <Pending request={summary} what="The schema summary" />
        <NotReadNote value={arch?.frameworks_not_read} place="overview-data" />
      </Card>
    );
  }
  const s = summary.state.data;
  const models = s.sources_read?.includes("models") === true;
  let body: ReactNode;
  if (s.found === "sets") {
    const parts: string[] = [];
    if (s.sets !== null && s.sets > 0) parts.push(plural(s.sets, "migration set", "migration sets"));
    if (s.model_groups !== null && s.model_groups > 0) parts.push(plural(s.model_groups, "group of model tables", "groups of model tables"));
    const tag = schemaEntryTag(s);
    body = (
      <p className="m-0">
        {parts.length > 0 ? `${parts.join(" and ")} found.` : "Migration sets found."}
        {tag !== null && <span className="text-muted-foreground"> {tag.title}.</span>}
      </p>
    );
  } else if (s.found === "none") {
    const unread = s.unread_tools ?? [];
    // T070: a model source found and refused is "found, not read", as on
    // the Schema page, never "none found".
    const refused = s.refused_sources ?? [];
    body = (
      <>
        {(s.not_read === undefined || refused.length + unread.length > 0) && <p className="m-0">
          {refused.length > 0 ? (
            <b className="font-semibold">{noneTitle(s)}.</b>
          ) : madeBefore(arch?.frameworks_not_read) ? (
            <b className="font-semibold">This index holds no tables.</b>
          ) : (
            <>
              <b className="font-semibold">No migration set{models && " or model table"} that Graphvein reads was found in the indexed files.</b>{" "}
              <span className="text-muted-foreground">This does not mean there is no database.</span>
            </>
          )}
        </p>}
        {refused.length > 0 && (
          <ul className="m-0 grid gap-0.5 pl-5 [overflow-wrap:anywhere]" data-testid="overview-refused">
            {refused.map((r, i) => (
              <li key={i}>
                {toolLabel(r.tool)} models <span className="font-mono">{r.file}</span>: found, not read <span className="text-muted-foreground">({refusalReason(r)})</span>
              </li>
            ))}
          </ul>
        )}
        {unread.length > 0 && (
          <ul className="m-0 grid gap-0.5 pl-5" data-testid="overview-unread-tools">
            {unread.map((t, i) => (
              <li key={i}>
                {toolLabel(t.tool)}
                {t.path !== null && <span className="font-mono"> {t.path}</span>}
                {t.files !== null && ` (${plural(t.files, "file", "files")})`}: found, not read yet
              </li>
            ))}
          </ul>
        )}
      </>
    );
  } else if (s.found === "unknown" && s.unknown_reason === "not_indexed") {
    body = <p className="m-0 text-muted-foreground">Not indexed yet.</p>;
  } else {
    body = <p className="m-0 text-muted-foreground">{schemaEntryTag(s)?.title ?? `Schema state "${s.found}" is not known to this UI`}.</p>;
  }
  return (
    <Card title="Data" testId="overview-data">
      {body}
      <NotReadNote value={arch?.frameworks_not_read} place="overview-data" />
      <More href="#/schema">Schema</More>
    </Card>
  );
}

/** NotReadCauses is what the card shows of the page: its rows in its words. */
interface NotReadCauses {
  lead: string;
  causes: Cause[];
}

/** CARD_CAUSES is how many causes the card names; its link gives the others. */
const CARD_CAUSES = 5;

function UnreadCard({ state, retry }: { state: RequestState<NotReadCauses>; retry: () => void }) {
  const line = (c: Cause) => (
    <li key={c.id}>
      <a href={unreadHash({ cause: c.id })} title={c.about} className={cn("rounded-[3px] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring", c.also && "text-muted-foreground")}>
        {c.title}
      </a>
    </li>
  );
  // In the page's order: "Also not read" stands last.
  const causes = state.kind === "ok" ? [...state.data.causes.filter((c) => !c.also), ...state.data.causes.filter((c) => c.also)] : [];
  const more = causes.length - CARD_CAUSES;
  return (
    <Card title="What Graphvein couldn't read" testId="overview-unread">
      {state.kind === "ok" ? (
        <>
          {!causes.some((c) => !c.also) && <p className="m-0">{state.data.lead}</p>}
          <ul className="m-0 grid list-none gap-1 p-0">{causes.slice(0, CARD_CAUSES).map(line)}</ul>
        </>
      ) : (
        <Pending request={{ state, retry }} what="The list" />
      )}
      <More href="#/unread">{more > 0 ? `and ${formatCount(more)} more` : "Couldn't read"}</More>
    </Card>
  );
}

function StartHere({ routes }: { routes: boolean }) {
  const line = (href: string, text: string, where: string) => (
    <li className="flex flex-wrap items-baseline gap-x-2">
      <More href={href}>{text}</More>
      <span className="text-muted-foreground">{where}</span>
    </li>
  );
  return (
    <Card title="Start here" testId="overview-start">
      <ul className="m-0 grid list-none gap-1.5 p-0">
        {line("#/architecture", "How the parts connect", "the map")}
        {routes && line("#/api", "Who calls a route", "API › a route › Callers")}
        {line("#/changes", "What a change reaches", "Changes")}
        {line(helpHash("start-here"), "Start here", "the Help guide")}
      </ul>
    </Card>
  );
}

/** SecurityLine is the one line that leads to Security: the first entry of
 * its list. It keeps its place while it is read, and is absent when the index
 * does not hold these facts or the request fails. */
function SecurityLine({ run, client }: { run: string | null; client: SecurityClient }) {
  const { state } = useApiRequest(run === null ? null : JSON.stringify(["overview-security", run]), (signal) => client.overview({}, { signal }));
  if (state.kind === "failed" || (state.kind === "ok" && !state.data.known)) return null;
  return (
    <p className="m-0 h-5 min-w-0 truncate text-[13px] leading-5" data-testid="overview-security">
      {state.kind === "ok" && (
        <a href="#/security" className="text-muted-foreground outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
          <span className="font-medium text-foreground">Security:</span> {state.data.first[0]?.title ?? "see what was read"}
          <ArrowRight aria-hidden="true" className="ml-1 inline size-3.5" />
        </a>
      )}
    </p>
  );
}

export interface OverviewSectionProps {
  status: StatusView;
  /** The shell's schema summary request (one, shared with the sidebar). */
  summary: RequestResult<SchemaSummary>;
  client?: ApiClient | undefined;
  architectureClient?: ArchitectureClient | undefined;
  unreadFetcher?: UnreadFetcher | undefined;
  /** The page the user's agent wrote, and the source its references show. */
  pageFetcher?: OverviewPageFetcher | undefined;
  sourceClient?: SourceClient | undefined;
  securityClient?: SecurityClient | undefined;
}

/** useOverviewView is the view the address names, else the one this browser
 * remembers, else the facts; choosing one writes both. */
function useOverviewView(): { view: OverviewView; linked: boolean; choose: (view: OverviewView) => void } {
  const named = parseOverviewView(parseHashQuery(useHash()).get("view"));
  const [chosen, setChosen] = useState<OverviewView | null>(readOverviewView);
  return {
    view: named ?? chosen ?? "code",
    linked: named === "agent",
    choose: (view) => {
      setChosen(view);
      writeOverviewView(view);
      replaceHash(`#/overview?view=${view}`);
    },
  };
}

/** usePoll counts the status answers after a check of the files: something that can change without an
 * index run is asked for again with each of them. */
function usePoll(status: StatusView): number {
  const [last, setLast] = useState({ status, n: 0 });
  if (status.kind === "ok" && status !== last.status && status.status.freshness.state !== "checking") {
    setLast({ status, n: last.n + 1 });
    return last.n + 1;
  }
  return last.n;
}

/** OverviewSection is the #/overview page. In project mode it is the
 * member's overview (T061 open question 3). */
export function OverviewSection({ status, summary, client = httpClient, architectureClient = httpArchitectureClient, unreadFetcher = fetchUnread, pageFetcher = fetchOverviewPage, sourceClient, securityClient = httpSecurityClient }: OverviewSectionProps) {
  const project = useProject();
  const okRun = status.kind === "ok" ? (status.status.index.last_run?.finished_at ?? "") : null;
  // Every request waits to know the index run and is made again for a new
  // run; a status withdrawn while it is checked again keeps the answers.
  const [run, setRun] = useState<string | null>(okRun);
  if (okRun !== null && okRun !== run) setRun(okRun);
  const arch = useApiRequest(run === null ? null : JSON.stringify(["overview-architecture", run]), (signal) => architectureClient.overview("production", { signal }));
  const endpoints = useApiRequest(run === null ? null : JSON.stringify(["overview-endpoints", run]), (signal) => client.endpoints({ scope: "production", root: null }, { signal }));
  const member = project?.repository;
  const unread = useApiRequest(run === null ? null : JSON.stringify(["overview-unread", run, member ?? null]), async (signal) => {
    // The card needs the words only, not the lists behind them.
    const a = await unreadFetcher({ scope: "production", limit: 1, asOfRun: true, ...(member !== undefined ? { member } : {}) }, { signal });
    return a.kind === "page" ? a.page : { lead: "", causes: a.members.flatMap((m) => m.causes) };
  });
  // Whether the agent's page may be shown here is asked first and is cheap;
  // the tab stands unless graphvein.yaml rules such text out (T165).
  const agentContent = useAgentContent();
  const { view, linked, choose } = useOverviewView();
  const poll = usePoll(status);
  const pageKey = run === null || !agentContent ? null : JSON.stringify(["overview-page-state", run, member ?? null, poll]);
  const asked = useApiRequest(pageKey, (signal) => pageFetcher({ onlyState: true }, { signal }));
  const pageState = useKept(asked.state, member ?? "");
  const ruledOut = pageState.kind === "ok" && !pageState.data.allowed ? (pageState.data.reason ?? "") : null;
  const wanted: OverviewView = agentContent && ruledOut === null ? view : "code";
  // Until the answer is there the tabs stand only where the agent's page is
  // asked for; the title line keeps its height either way.
  const tabs = agentContent && ruledOut === null && (wanted === "agent" || pageState.kind === "ok" || pageState.kind === "failed");
  const s = status.kind === "ok" ? status.status : null;
  const archData = arch.state.kind === "ok" ? arch.state.data : null;
  const routes = endpoints.state.kind === "ok" && endpoints.state.data.transports.some((t) => t.transport === "http" && t.endpoint_count > 0);
  const pending: RequestState<NotReadCauses> = unread.state.kind === "idle" ? { kind: "loading" } : unread.state;
  return (
    <div className={wanted === "agent" ? "flex min-h-0 flex-1 flex-col gap-3" : "grid gap-3.5"} data-testid="overview-page">
      <div className="flex min-h-9 flex-none flex-wrap items-center gap-x-5 gap-y-2">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h1 className="m-0 text-[22px] leading-tight font-semibold tracking-[-0.01em]" data-testid="overview-title">
            {s !== null ? s.repository : <Skeleton className="inline-block h-6 w-40 align-middle" />}
          </h1>
          {s !== null && (
            <span className="text-[13px] text-muted-foreground" data-testid="overview-run">
              {s.index.last_run !== null ? `indexed ${formatShortTime(s.index.last_run.finished_at)}` : "not indexed yet"}
              {s.extractor.indexed !== null && ` · ${s.extractor.indexed}`}
            </span>
          )}
        </div>
        {tabs && <OverviewTabs view={wanted} onView={choose} />}
      </div>
      {linked && ruledOut !== null && ruledOut !== "" && (
        <p className="m-0 text-[13px] [overflow-wrap:anywhere]" data-testid="overview-ruled-out">
          {ruledOut}
        </p>
      )}
      {wanted === "agent" ? (
        <div id={PANEL_ID} role="tabpanel" aria-labelledby={tabId("agent")} className="flex min-h-0 flex-1 flex-col">
          {run === null ? <Skeleton className="h-28 max-w-[720px]" /> : <AgentPage key={member ?? ""} poll={poll} run={run} member={member ?? null} fetcher={pageFetcher} source={sourceClient} />}
        </div>
      ) : (
        <div {...(tabs ? { id: PANEL_ID, role: "tabpanel", "aria-labelledby": tabId("code") } : {})} className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-3.5">
          {s !== null && <ParseFailedNotice count={s.index.parse_failed ?? 0} className="rounded-md border bg-dynamic-soft px-3 py-2" />}
          <SecurityLine key={member ?? ""} run={run} client={securityClient} />
          <div className="grid grid-cols-[minmax(0,1fr)_minmax(280px,340px)] items-start gap-3.5 max-[1100px]:grid-cols-1">
            <div className="grid min-w-0 gap-3.5">
              <PartsCard request={arch} />
              <InterfacesCard request={endpoints} arch={archData} />
              <DataCard summary={summary} arch={archData} />
            </div>
            <div className="grid min-w-0 gap-3.5">
              <LabelBanner />
              <UnreadCard state={pending} retry={unread.retry} />
              <StartHere routes={routes} />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
