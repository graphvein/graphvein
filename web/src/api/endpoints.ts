// Types, hand-written guards and requests for the API section endpoints
// (docs/cli/serve.md "API section endpoints", ADR 0042):
//   GET /api/v0/api/endpoints  coverage counts and the endpoint list (D2)
//   GET /api/v0/api/endpoint   one endpoint with handler and callers (D3)
//   GET /api/v0/api/calls      the calls of some raw statuses (D4)
// Field names mirror the JSON. Statuses stay raw strings here; the UI maps
// them to categories in categories.ts, where only "linked" is linked.

import { parseOwner as parseServiceOwner, parseServiceCounts, type ServiceCount, type ServiceOwner } from "@/api/services";
import { ApiError, fetchJSON } from "@/api/client";
import { parseLoginBrief, parseLoginCheck, type LoginBrief, type LoginCheck } from "@/api/loginCheck";
import { parseRouteModelTables, type RouteModelTable } from "@/api/modelTables";
import { parseCallProject, parseProjectEndpoint, type CallProject, type ProjectEndpoint } from "@/api/project";
import { parseBeforeHandler, parseRouteShape, parseRouteShapeSummary, type BeforeHandler, type RouteShape, type RouteShapeSummary } from "@/api/routeShape";
import { parseShapeDifferences, type ShapeDifferences } from "@/api/shapeDifferences";
import { API_VERSION } from "@/api/status";
import { parseUncalled, type Uncalled } from "@/api/uncalled";
import { formatCount } from "@/lib/count";

/** The call transports, fixed by node kind on the server: HTTP routes,
 * Tauri IPC commands, Next.js server actions (T024b) and the remote
 * procedures of every framework (ADR 0104). */
export type Transport = "http" | "tauri_ipc" | "server_action" | "rpc";

export const TRANSPORTS: readonly Transport[] = ["http", "tauri_ipc", "server_action", "rpc"];

/** isTransport reports a transport name this UI knows. */
export function isTransport(value: string): value is Transport {
  return value === "http" || value === "tauri_ipc" || value === "server_action" || value === "rpc";
}

/** EntryTransport is a transport whose callers are not modelled (T104,
 * ADR 0103, row EF-22): CLI commands and MCP tools, invoked from outside
 * the repository. Their summaries are kept apart from the call transports
 * (EndpointsResponse.entry_transports), so no view counts their callers. */
export type EntryTransport = "cli" | "mcp";

export const ENTRY_TRANSPORTS: readonly EntryTransport[] = ["cli", "mcp"];

/** AnyTransport is every transport the server lists. */
export type AnyTransport = Transport | EntryTransport;

function isEntryTransport(value: string): value is EntryTransport {
  return value === "cli" || value === "mcp";
}

/** The scopes the server accepts. The UI offers production (default) and
 * all ("Include tests"); test exists for completeness. */
export type Scope = "production" | "test" | "all" | "with_documentation";

/** ApiFormatError reports a response that does not have the documented
 * shape. fetch functions turn it into an ApiError of kind "format". */
export class ApiFormatError extends Error {
  constructor(message: string) {
    super(`malformed API response: ${message}`);
    this.name = "ApiFormatError";
  }
}

/** PrecisionLabel is Graphvein's precision label (T020, ADR 0066). */
export type PrecisionLabel = "precise" | "best_effort";

/** ScopeLabel is the label the server attaches to the facts of one fact
 * family ({label, row, reason} in docs/cli/serve.md). The UI never
 * computes one: it shows what the server sent, or nothing. */
export interface ScopeLabel {
  label: PrecisionLabel;
  /** The rule table row that decided it ("PL-F2", or "D"). */
  row: string | null;
  /** Why the label is best_effort (default_branch, external_indexer,
   * extractor_mismatch, scope_unknown, ...); null when precise. */
  reason: string | null;
  /** The facts of a precise label's records its row does not cover (no
   * oracle compares them): shown unverified beside the chip (T023 GR10:
   * Go routes' handler, middleware, conditional and scope). */
  unverified?: readonly string[];
}

/** FileLabel is a file's label as /source and the change items serve it:
 * Graphvein's own label, or for an external run the producer's own value
 * in reported (never shown as Graphvein's). */
export interface FileLabel {
  language: string | null;
  precision: PrecisionLabel | null;
  reason: string | null;
  /** The rule row behind the label (PL-L1, D); null when the server names
   * none (a refused run, an invalid stored label, an older server). */
  row: string | null;
  reported: string | null;
}

function precisionLabel(value: unknown): PrecisionLabel | null {
  return value === "precise" || value === "best_effort" ? value : null;
}

/**
 * parseScopeLabel reads a scope label. Absent or null is no label (an
 * older server, or a view the server does not label); a label word this
 * UI does not know is also no label, so a newer server can never make the
 * UI claim more than it understands.
 */
export function parseScopeLabel(value: unknown, path: string): ScopeLabel | null {
  if (value === undefined || value === null) return null;
  const obj = object(value, path);
  const label = precisionLabel(obj.label);
  if (label === null) return null;
  const unverified = Array.isArray(obj.unverified) ? obj.unverified.filter((x): x is string => typeof x === "string") : [];
  const out: ScopeLabel = { label, row: strOrNull(obj, "row", path), reason: obj.reason === undefined ? null : strOrNull(obj, "reason", path) };
  if (unverified.length > 0) out.unverified = unverified;
  return out;
}

/** parseFileLabel reads the five file label fields of obj (absent fields
 * read as null: an older server). */
export function parseFileLabel(obj: JSONObject, path: string): FileLabel {
  const opt = (key: string) => (obj[key] === undefined ? null : strOrNull(obj, key, path));
  return {
    language: opt("language"),
    precision: precisionLabel(opt("precision")),
    reason: opt("precision_reason"),
    row: opt("precision_row"),
    reported: opt("reported_precision"),
  };
}

export interface IndexRun {
  finished_at: string;
  indexer: { name: string; version: string };
  contract_version: number;
}

export interface StatusCounts {
  [status: string]: number;
}

export interface CallCounts {
  total: number;
  /** The statuses every view counts with: under serve --project the
   * project-scope statuses (project_by_status: calls the link pass decided
   * across repositories read linked_across or ambiguous_across; T022
   * MR-UI), else the repository's. */
  by_status: StatusCounts;
  /** The repository's own statuses (the server's by_status), the
   * secondary text in project mode; null outside it. */
  repository_by_status: StatusCounts | null;
  linked_without_edge: number;
  edges_from_unlinked: number;
  unknown_scope: number;
}

export interface RootCounts {
  root: string;
  manifest: string | null;
  total: number;
  /** As CallCounts.by_status: project scope under serve --project. */
  by_status: StatusCounts;
  repository_by_status: StatusCounts | null;
}

interface EndpointRowBase {
  id: string;
  name: string;
  framework: string | null;
  file: string;
  line: number | null;
  /** The raw scope attribute: null when absent, "test", or anything an
   * external indexer wrote. */
  scope: unknown;
  caller_count: number;
  /** T022 B9 (serve --project, HTTP routes): calls of other members
   * linked to the route; null on a single-repository server. */
  project_caller_count: number | null;
  /** T022 review (serve --project, HTTP routes): calls of other members
   * the link pass left ambiguous (or incomplete) with this route among the
   * candidates: "possibly called", never callers; null on a
   * single-repository server. */
  project_possible_caller_count: number | null;
  /** T124 (row DS-A1): in production scope, the callers in documentation
   * examples the caller count leaves out; null when the server sends none
   * (another scope, or an older server). */
  documentation_caller_count: number | null;
  flags: string[];
  /** The key of the service or folder the row belongs to (ADR 0116);
   * absent while the routes are not split by service. */
  service?: string;
  /** What tells a route from another one with its method and path: its
   * application folder, or its file (row RS-21). */
  place?: string;
  /** ADR 0131: the login check, your marks applied; absent where the server
   * reads none (Tauri commands, server actions, an older server). */
  login_check?: LoginBrief;
}

/** RoutePrefixUnknown is the path a route row shows when the route has no
 * full path but a path whose prefix the code does not fix (T033 row UP-29;
 * a Next.js basePath not read, NX-R4): `path` is the known part with "…"
 * for the unknown prefix ("…/api/hosts/{host}/logs/stream"), never a full
 * path. */
export interface RoutePrefixUnknown {
  path: string;
  reason: string;
  /** "prefix unknown: <why>", as the server words the reason. */
  reason_text: string;
  /** The unresolved mount the entry comes from; null for a generated
   * server or a Next.js basePath. */
  hop: string | null;
  /** How many unknown-prefix paths the route has. */
  count: number;
  /** The ids of the assumptions the shown path rests on; their texts stand once
   * in the transport's path_assumptions. */
  assumptions: string[];
}

export interface HttpEndpointRow extends EndpointRowBase {
  transport: "http";
  method: string | null;
  path: string | null;
  /** Full paths only: 0 for a route whose prefix is unknown. */
  path_count: number;
  /** Set when path is null and the route has an unknown-prefix path. */
  prefix_unknown: RoutePrefixUnknown | null;
  pattern: string | null;
  documented: boolean;
  /** T029 SM: the compact request/response shape; null when the route
   * has no stored shape (every section not read). */
  shape: RouteShapeSummary | null;
}

export interface TauriEndpointRow extends EndpointRowBase {
  transport: "tauri_ipc";
  command: string | null;
  registry: string | null;
  cfg_gated: boolean;
  test_only: boolean;
  unreachable: boolean;
  plugin: string | null;
  handler: string | null;
}

/** ActionEndpointRow is one server action (T024b, ADR 0077): action is
 * the export or binding name (null for an anonymous inline action). */
export interface ActionEndpointRow extends EndpointRowBase {
  transport: "server_action";
  action: string | null;
  action_scope: string | null;
  form: string | null;
  handler: string | null;
}

/** ProcedureEndpointRow is one remote procedure (ADR 0104): path is what a
 * client calls it by; framework names its framework ("trpc"). */
export interface ProcedureEndpointRow extends EndpointRowBase {
  transport: "rpc";
  path: string | null;
  paths: string[];
  /** query, mutation or subscription. */
  procedure_type: string | null;
  /** rooted, or unrooted when nothing that serves it was found. */
  status: string | null;
  handler: string | null;
}

export type EndpointRow = HttpEndpointRow | TauriEndpointRow | ActionEndpointRow | ProcedureEndpointRow;

export interface TransportSummary {
  transport: Transport;
  frameworks: string[];
  endpoint_count: number;
  never_called: number;
  calls: CallCounts;
  roots: RootCounts[];
  openapi: { specs: number; documented_endpoints: number } | null;
  endpoints: EndpointRow[];
  /** T020: the labels of the transport's endpoints and of its calls;
   * null when the server sends none. */
  precision: ScopeLabel | null;
  callers_precision: ScopeLabel | null;
  /** T022 B9 (serve --project, HTTP): calls of the scope and root that a
   * project link connects to another member's route; null on a
   * single-repository server. */
  project_linked_calls: number | null;
  /** T022 B8 (serve --project, HTTP): routes with neither a caller in
   * the repository nor a project link; null on a single-repository
   * server. never_called keeps its single-repository meaning. */
  never_called_in_project: number | null;
  /** T022 review (serve --project, HTTP): routes without a caller or
   * link that ambiguous or incomplete calls of other members may reach
   * ("possibly called (ambiguous across repositories)"); excluded from
   * never_called_in_project. null on a single-repository server. */
  possibly_called_in_project: number | null;
  /** What was found and not read when no endpoint is listed (row FN-S13):
   * the list is then "not read", never "none found". Absent: nothing. */
  not_read?: NotReadHere;
  /** What the rows' paths with an unknown prefix rest on, each text once. */
  path_assumptions?: { id: string; text: string }[];
}

/** NotReadHere is what a list leaves out: the names of what was found, the
 * sentence, and the cause of "Couldn't read" that has the files. */
export interface NotReadHere {
  names: string[];
  text: string;
  cause: string;
}

/** parseNotReadHere reads not_read; undefined when it is absent. */
export function parseNotReadHere(value: unknown, path: string): NotReadHere | undefined {
  if (value === undefined || value === null) return undefined;
  const o = object(value, path);
  return { names: strings(o.names, `${path}.names`), text: str(o, "text", path), cause: str(o, "cause", path) };
}

/** CliEndpointRow is one CLI command (row EF-23): command is null for a
 * program's root; path is the command names below the program. */
export interface CliEndpointRow {
  transport: "cli";
  id: string;
  name: string;
  command: string | null;
  path: string[];
  program: string | null;
  /** null when the aliases are not known (not stored, row EF-1). */
  aliases: string[] | null;
  /** The handler kind: function, inline, none, unproven, executable. */
  handler: string | null;
  handler_id: string | null;
  framework: string | null;
  version_basis: string | null;
  file: string;
  line: number | null;
  scope: unknown;
  flags: string[];
  /** The key of the service or folder the row belongs to (ADR 0116);
   * absent while the routes are not split by service. */
  service?: string;
  /** T104 tiers (row EF-31): "fact" (no tier sent: fact) or "inferred";
   * an inferred row holds only under the assumptions it names. */
  tier: EntryTier;
  assumes: string[];
  /** EA-2: the library release read ("<module>@<release>"). */
  version_read: string | null;
  /** EA-2: every library release the row read when it read more than one
   * (a tool a command's handler starts: the SDK's and the command
   * library's; row EF-15); empty otherwise. */
  releases_read: EntryLibraryRelease[];
  /** Row EF-17: an inferred row's evidence band and adjudicated count
   * (null for a fact row, or from an older server). */
  evidence: EntryEvidence | null;
  adjudicated: number | null;
  /** Row EF-18: a fact row's inferred details (an answer of both tiers),
   * null when it has none. */
  refinement: EntryRefinement | null;
  /** Row EF-18: in an inferred answer, the refinement of a fact record
   * names that record (its own id); null for an inferred-only row. */
  refines: string | null;
}

/** EntryRefinement is the inferred details of a fact CLI command or MCP
 * tool (row EF-18): what the inferred tier states beyond the fact record
 * (adds: stored attributes with the inferred tier's values; removes:
 * attributes it leaves out), the assumptions, band and confidence they
 * rest on, and the handler and flags of the record as the inferred tier
 * states it. The fact record's own parts are unchanged. */
export interface EntryRefinement {
  assumes: string[];
  version_read: string | null;
  releases_read: EntryLibraryRelease[];
  evidence: EntryEvidence | null;
  adjudicated: number | null;
  confidence: number | null;
  adds: Record<string, unknown>;
  removes: string[];
  handler: string | null;
  handler_id: string | null;
  flags: string[];
  /** The key of the service or folder the row belongs to (ADR 0116);
   * absent while the routes are not split by service. */
  service?: string;
  /** The assumption texts (the detail answer only). */
  assumptions: EntryAssumption[];
  evidence_label: string | null;
}

/** EntryLibraryRelease is one library release an inferred record read
 * under EA-2 (row EF-15, `releases_read`). */
export interface EntryLibraryRelease {
  library: string;
  release: string;
}

/** parseReleases reads `releases_read` (absent from an older server or a
 * record that read one release). */
export function parseReleases(value: unknown, path: string): EntryLibraryRelease[] {
  if (value === undefined || value === null) return [];
  return array(value, path).map((v, i) => {
    const o = object(v, `${path}[${String(i)}]`);
    return { library: str(o, "library", `${path}[${String(i)}]`), release: str(o, "release", `${path}[${String(i)}]`) };
  });
}

/** EntryTier is the tier of a CLI command or MCP tool. */
export type EntryTier = "fact" | "inferred";

/** EntryEvidence is an inferred record's evidence band (row EF-17,
 * developer decision 2026-12-08), strongest first. */
export type EntryEvidence = "checked" | "limited" | "unchecked";

/** EVIDENCE_ORDER lists the bands strongest first; the API page groups
 * inferred rows by band in this order (the weakest last). */
export const EVIDENCE_ORDER: EntryEvidence[] = ["checked", "limited", "unchecked"];

/** evidenceLabel is the band in words, as the server's
 * entry.EvidenceLabel writes it: "checked on N claims", "limited
 * evidence: checked on N claims", "not yet checked on real code". */
export function evidenceLabel(evidence: EntryEvidence | null, adjudicated: number | null): string {
  const n = adjudicated ?? 0;
  const claims = n === 1 ? "claim" : "claims";
  if (evidence === "limited") return `limited evidence: checked on ${formatCount(n)} ${claims}`;
  if (evidence === null) return "evidence not recorded";
  if (n <= 0) return "not yet checked on real code";
  return `checked on ${formatCount(n)} ${claims}`;
}

/** EntryAssumption is one assumption with the text users see. */
export interface EntryAssumption {
  id: string;
  text: string;
}

/** McpEndpointRow is one MCP tool (row EF-25); read_only and destructive
 * are null when not known (never false). */
export interface McpEndpointRow {
  transport: "mcp";
  id: string;
  name: string;
  tool: string | null;
  title: string | null;
  read_only: boolean | null;
  destructive: boolean | null;
  served_names: string[] | null;
  handler: string | null;
  handler_id: string | null;
  library: string | null;
  version_basis: string | null;
  file: string;
  line: number | null;
  scope: unknown;
  flags: string[];
  /** The key of the service or folder the row belongs to (ADR 0116);
   * absent while the routes are not split by service. */
  service?: string;
  tier: EntryTier;
  assumes: string[];
  version_read: string | null;
  releases_read: EntryLibraryRelease[];
  evidence: EntryEvidence | null;
  adjudicated: number | null;
  refinement: EntryRefinement | null;
  refines: string | null;
}

/** EntrySummary is a CLI or MCP transport (T104 rows EF-20..EF-22):
 * endpoints and frameworks only; calls_modelled is false and there is no
 * caller or never-called number. */
export interface EntrySummary {
  transport: EntryTransport;
  /** The frameworks of every listed row (both tiers): factFrameworks
   * names those of the fact rows. */
  frameworks: string[];
  /** The rows listed (both tiers, the page asks tier=all). */
  endpoint_count: number;
  /** CLI: how many listed rows are a program's root (row EF-23); null for
   * MCP and from an older server. */
  program_count: number | null;
  /** Records in scope by tier (row EF-31); from an older server without
   * tiers every row is a fact. */
  fact_count: number;
  inferred_count: number;
  /** Row EF-18: the fact records with inferred details (counted in
   * fact_count, never in inferred_count); 0 from an older server. */
  refined_count: number;
  endpoints: (CliEndpointRow | McpEndpointRow)[];
  precision: ScopeLabel | null;
  /** Row EF-36: the server's sentence when the repository also holds code
   * in languages no merged family reads for this transport (the list
   * covers the read languages only); null otherwise. */
  partial: string | null;
  /** Row EF-36: the families that read the transport (`go`) and those of
   * the repository's other code that do not, for a mixed repository;
   * empty otherwise (and from an older server). A zero is then "none in
   * Go", never a bare "none". */
  languages_read: string[];
  languages_not_read: string[];
  /** Rows EF-129 and FN-S13: the commands or tools found and not read;
   * null when there are none. The transport is then never "none found". */
  not_read: NotReadHere | null;
}

export interface EndpointsResponse {
  api_version: number;
  repository: string;
  index: IndexRun | null;
  scope: string;
  root: string | null;
  /** The call transports (HTTP, Tauri IPC, server actions). */
  transports: TransportSummary[];
  /** The services and folders the listed HTTP routes belong to, with
   * their evidence; absent unless two known services own one (ADR 0116). */
  services?: ServiceCount[];
  /** CLI commands and MCP tools (T104); empty from an older server. */
  entry_transports: EntrySummary[];
  /** The text of every assumption the inferred rows name (row EF-32). */
  assumptions: EntryAssumption[];
  /** The standing premise of every CLI and MCP record, fact and inferred
   * (row EF-38: EP-1), stated once; null when the answer holds neither
   * transport, or from an older server. */
  premise: EntryAssumption | null;
}

export interface Span {
  start_line: number;
  start_column: number;
  end_line: number;
  end_column: number;
}

export interface IdeLink {
  link: string;
  line: number;
  column: number;
  exact: boolean;
  /** The link names the line only: the editor's column could not be
   * vouched for (IntelliJ IDEA expands a tab before the node to its own
   * tab size, or the file changed since indexing). Absent in the response
   * means false. */
  line_only: boolean;
  /** Why a link converted from unchanged source is still not exact:
   * "tab_size_unknown" (line only after a tab) or "column_unit_assumed"
   * (Cursor's unit is assumed from VS Code). Null when the response has
   * none: an inexact link then comes from a changed file. Other strings are
   * kept and shown as an unknown caveat. The server omits the field when
   * there is none; null is read the same. */
  caveat: string | null;
}

/** A stored node as the server presents it: attributes verbatim, plus an
 * IDE link, the state of its file now, and for calls the source root. */
export interface PresentedNode {
  identity: string;
  kind: string;
  level: number;
  name: string;
  qualified_name: string;
  file: string;
  span: Span | null;
  content_hash: string;
  attributes: Record<string, unknown>;
  ide: IdeLink | null;
  /** "unchanged", "changed", "missing", or null for synthetic nodes; any
   * other value is kept raw and treated as not unchanged. */
  file_state: string | null;
  source_root: string | null;
}

export interface EdgeRef {
  kind: string;
  provenance: string;
  confidence: number;
  /** The match tier (http callers only), else null. */
  match: string | null;
}

export interface Owner {
  id: string;
  kind: string;
  qualified_name: string;
}

export interface Reason {
  code: string;
  text: string;
  detail: string | null;
}

export interface Caller {
  node: PresentedNode;
  owner: Owner | null;
  edges: EdgeRef[];
  reasons: Reason[];
  /** What the call sends compared with what the route reads (T029 W4);
   * null when nothing was compared. */
  shape_differences: ShapeDifferences | null;
  /** Ids of the caller_assumptions the link rests on. */
  assumes?: string[];
}

/** One assumption the callers' links rest on, stated once: short is the
 * sentence for a list that shows the places beside it. */
export interface CallerAssumption {
  id: string;
  rule: string;
  text: string;
  short: string | null;
  places: string[];
}

function parseCallerAssumptions(value: unknown, path: string): CallerAssumption[] {
  if (value === undefined) return [];
  return array(value, path).map((v, i) => {
    const p = `${path}[${String(i)}]`;
    const o = object(v, p);
    return { id: str(o, "id", p), rule: str(o, "rule", p), text: str(o, "text", p), short: o.short === undefined ? null : str(o, "short", p), places: o.places === undefined ? [] : strings(o.places, `${p}.places`) };
  });
}

export interface NearMiss {
  node: PresentedNode;
  owner: Owner | null;
  relation: string;
  candidate_count: number;
  /** False when candidate_count is a lower bound (a capped list without a
   * stored tie size). An absent field counts as false: the UI then says
   * "at least N", which is never wrong. */
  candidate_count_exact: boolean;
  reasons: Reason[];
}

export interface IdeStatus {
  available: boolean;
  error: string | null;
  /** The configured or preset button label (ADR 0044), or null when the
   * template is the user's own; older servers omit it (null). */
  label?: string | null;
  /** The preset whose format built the links, or null for a custom
   * repository template (ADR 0050); older servers omit it (null). */
  editor?: string | null;
  /** Which precedence rule chose the editor: "request" (the editor
   * parameter), "repository" (graphvein.yaml) or "builtin" (Graphvein's
   * default); null when an older server omits it. Other values are kept
   * as sent and shown as unknown. */
  source?: string | null;
}

export interface HandlerInfo {
  state: string;
  expression: string | null;
  node: PresentedNode | null;
  edge: EdgeRef | null;
  /** place is where a procedure's function stands that has no node of its
   * own and is written apart from the procedure (Effect RPC). */
  place?: { file: string; line: number } | null;
}

export interface OperationLink {
  node: PresentedNode;
  edge: EdgeRef;
}

/** RouteOutside is a call to an outside system that a route leads to. */
export interface RouteOutside {
  host: string;
  file: string;
  line: number;
  method: string;
  path: string;
  encryption: string;
  /** What it rests on; null for a fact. */
  why: string | null;
  /** The stored call. */
  id: string | null;
  ide: IdeLink | null;
}

export interface EndpointDetail {
  api_version: number;
  repository: string;
  index: IndexRun | null;
  scope: string;
  root: string | null;
  ide: IdeStatus;
  endpoint: PresentedNode;
  transport: Transport;
  handler: HandlerInfo;
  openapi: { specs: number; operations: OperationLink[] } | null;
  callers: Caller[];
  /** Each assumption once; callers name them in assumes. */
  caller_assumptions?: CallerAssumption[];
  near_misses: NearMiss[];
  near_misses_incomplete: number;
  /** Production scope only: the callers in documentation examples the
   * list leaves out, and how to see them; null when there is none. */
  documentation_callers: { count: number; how: string } | null;
  /** ADR 0114: what a route's missing caller means, with the evidence;
   * null when it has a caller or the server sends none. */
  uncalled: Uncalled | null;
  /** T020: the endpoint family's and its calls' labels; null when the
   * server sends none. */
  precision: ScopeLabel | null;
  callers_precision: ScopeLabel | null;
  /** T022 B9 (serve --project, HTTP routes): the cross-repository links
   * into the route; null on a single-repository server. */
  project: ProjectEndpoint | null;
  /** T029 SM (HTTP routes): the validated request/response shape; null
   * when none is stored (every section not read) or it was invalid, in
   * which case shape_error says why. */
  shape: RouteShape | null;
  /** The middleware registered before the handler (SM-35). */
  before_handler: BeforeHandler | null;
  shape_error: string | null;
  /** T029: the editor link of each "file:line" a shape chip shows, built
   * by the server like a node's ide link; empty when the server sends
   * none (no link, editor links unavailable, or an older server). */
  shape_links: Record<string, IdeLink>;
  /** The service the endpoint's file belongs to, or its folder (ADR
   * 0116); absent while the routes are not split by service. */
  service?: ServiceOwner;
  /** ADR 0131: the login check with its evidence; absent like the row's. */
  login_check?: LoginCheck;
  /** The calls to outside systems that the route leads to. */
  outside_systems?: RouteOutside[];
  /** That owner while the routes are not split by service but lie in
   * several application folders: shown only to offer naming it. */
  nameableService?: ServiceOwner;
  /** T029 (MT-28): the shape's models that are also database tables;
   * null without a shape (or from an older server). */
  model_tables: RouteModelTable[] | null;
  /** HTTP routes: the route is a registration whose path the Go linker
   * withholds (couldn't-read row CR-44, the list's flag path_withheld);
   * false when absent (or from an older server). */
  path_withheld: boolean;
  /** "Shares code with" (rows EF-34, EF-35); null from an older server. */
  shares_code: SharesCode | null;
}

/** SharesCode is the endpoint's "shares code with" section: the other
 * entry points whose handlers reach the same repository functions within
 * the chain depth (a lower bound). */
export interface SharesCode {
  depth: number;
  capped: boolean;
  note: string;
  entries: ShareEntry[];
}

/** ShareEntry is one entry point sharing code, with the first shared
 * function and the steps from both sides (handler edge included). */
export interface ShareEntry {
  id: string;
  kind: string;
  transport: string;
  name: string;
  file: string;
  line: number | null;
  /** The pair's tier: inferred ("may share") when any step or either
   * end's record is inferred (row EF-35). */
  tier: EntryTier;
  /** The listed entry point's own record tier: only an inferred record
   * is drawn as one (italic, dashed). */
  entry_tier: EntryTier;
  confidence: number | null;
  /** The endpoint's own assumptions (stated once in the section's
   * header) and the listed entry point's (its chip), kept apart. */
  self_assumptions: EntryAssumption[];
  entry_assumptions: EntryAssumption[];
  shared: { id: string; name: string; file: string; line: number | null };
  steps_from_this: number;
  steps_from_other: number;
}

/** parseSharesCode reads shares_code; null when absent. */
export function parseSharesCode(value: unknown, path: string): SharesCode | null {
  if (value === undefined || value === null) return null;
  const o = object(value, path);
  return {
    depth: count(o, "depth", path),
    capped: o.capped === true,
    note: str(o, "note", path),
    entries: array(o.entries, `${path}.entries`).map((v, i) => {
      const p = `${path}.entries[${String(i)}]`;
      const e = object(v, p);
      const sh = object(e.shared, `${p}.shared`);
      const conf = e.confidence;
      return {
        id: str(e, "id", p),
        kind: str(e, "kind", p),
        transport: str(e, "transport", p),
        name: str(e, "name", p),
        file: str(e, "file", p),
        line: intOrNull(e, "line", p),
        tier: e.tier === "fact" ? ("fact" as const) : ("inferred" as const),
        entry_tier: (e.entry_tier ?? e.tier) === "fact" ? ("fact" as const) : ("inferred" as const),
        confidence: typeof conf === "number" ? conf : null,
        self_assumptions: e.self_assumptions === undefined || e.self_assumptions === null ? [] : parseAssumptionList(e.self_assumptions, `${p}.self_assumptions`),
        entry_assumptions: e.entry_assumptions === undefined || e.entry_assumptions === null ? [] : parseAssumptionList(e.entry_assumptions, `${p}.entry_assumptions`),
        shared: { id: str(sh, "id", `${p}.shared`), name: str(sh, "name", `${p}.shared`), file: str(sh, "file", `${p}.shared`), line: intOrNull(sh, "line", `${p}.shared`) },
        steps_from_this: count(e, "steps_from_this", p),
        steps_from_other: count(e, "steps_from_other", p),
      };
    }),
  };
}

export interface GapCall {
  node: PresentedNode;
  owner: Owner | null;
  targets: string[];
  reasons: Reason[];
  /** The routes that fit the part of the address that is read, at most ten;
   * none is linked. A name is empty in an index of an earlier version. */
  possible_routes?: { id: string; name: string }[];
  /** T022 B9 (serve --project, HTTP calls): the call's project links and
   * link pass outcomes; null on a single-repository server. */
  project: CallProject | null;
}

export interface CallsResponse {
  api_version: number;
  repository: string;
  index: IndexRun | null;
  scope: string;
  transport: Transport;
  statuses: string[];
  root: string | null;
  ide: IdeStatus;
  total: number;
  calls: GapCall[];
}

// Guards. Each throws ApiFormatError naming the path of the first field
// that does not have the documented type.

export type JSONObject = Record<string, unknown>;

function isObject(value: unknown): value is JSONObject {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** PlaceLinks are the editor links of the places the assumptions of an
 * answer's links rest on, by "file:line" (place_links), with the ide status
 * of the answer that built them; null when it has none. */
export type PlaceLinks = { status: IdeStatus; links: Record<string, IdeLink> } | null;

/** parsePlaceLinks reads an answer's place_links and ide. */
export function parsePlaceLinks(obj: JSONObject, path: string): PlaceLinks {
  if (obj.place_links === undefined || obj.place_links === null) return null;
  return { status: parseIdeStatus(obj.ide, `${path}.ide`), links: parseShapeLinks(obj.place_links, `${path}.place_links`) };
}

/** Shared with source.ts. */
export function object(value: unknown, path: string): JSONObject {
  if (!isObject(value)) throw new ApiFormatError(`${path} is not an object`);
  return value;
}

/** Shared with source.ts. */
export function array(value: unknown, path: string): unknown[] {
  if (!Array.isArray(value)) throw new ApiFormatError(`${path} is not a list`);
  return value;
}

/** Shared with source.ts. */
export function str(obj: JSONObject, key: string, path: string): string {
  const value = obj[key];
  if (typeof value !== "string") throw new ApiFormatError(`${path}.${key} is not a string`);
  return value;
}

/** Shared with source.ts. */
export function strOrNull(obj: JSONObject, key: string, path: string): string | null {
  const value = obj[key];
  if (value === null) return null;
  if (typeof value !== "string") throw new ApiFormatError(`${path}.${key} is not a string or null`);
  return value;
}

function num(obj: JSONObject, key: string, path: string): number {
  const value = obj[key];
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new ApiFormatError(`${path}.${key} is not a number`);
  }
  return value;
}

export function count(obj: JSONObject, key: string, path: string): number {
  const value = num(obj, key, path);
  if (!Number.isInteger(value) || value < 0) throw new ApiFormatError(`${path}.${key} is not a count`);
  return value;
}

/** Shared with source.ts. */
export function intOrNull(obj: JSONObject, key: string, path: string): number | null {
  const value = obj[key];
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isInteger(value)) {
    throw new ApiFormatError(`${path}.${key} is not an integer or null`);
  }
  return value;
}

/** Shared with source.ts. */
export function bool(obj: JSONObject, key: string, path: string): boolean {
  const value = obj[key];
  if (typeof value !== "boolean") throw new ApiFormatError(`${path}.${key} is not a boolean`);
  return value;
}

function strings(value: unknown, path: string): string[] {
  const list = array(value, path);
  if (!list.every((s) => typeof s === "string")) throw new ApiFormatError(`${path} is not a list of strings`);
  return list;
}

function statusCounts(value: unknown, path: string): StatusCounts {
  const obj = object(value, path);
  const out: StatusCounts = {};
  for (const [key, n] of Object.entries(obj)) {
    if (typeof n !== "number" || !Number.isInteger(n) || n < 0) {
      throw new ApiFormatError(`${path}[${JSON.stringify(key)}] is not a count`);
    }
    out[key] = n;
  }
  return out;
}

/** Shared with source.ts. */
export function version(obj: JSONObject, path: string): number {
  const v = num(obj, "api_version", path);
  if (v !== API_VERSION) {
    throw new ApiFormatError(
      `the server speaks API version ${String(v)}; this UI reads version ${String(API_VERSION)}`,
    );
  }
  return v;
}

function transport(obj: JSONObject, key: string, path: string): Transport {
  const value = str(obj, key, path);
  if (!isTransport(value)) {
    throw new ApiFormatError(`${path}.${key} is not a known transport: ${value}`);
  }
  return value;
}

/** Shared with source.ts. */
export function parseIndex(value: unknown, path: string): IndexRun | null {
  if (value === null) return null;
  const obj = object(value, path);
  const indexer = object(obj.indexer, `${path}.indexer`);
  return {
    finished_at: str(obj, "finished_at", path),
    indexer: { name: str(indexer, "name", `${path}.indexer`), version: str(indexer, "version", `${path}.indexer`) },
    contract_version: num(obj, "contract_version", path),
  };
}

function parseCallCounts(value: unknown, path: string): CallCounts {
  const obj = object(value, path);
  const scoped = scopedStatus(obj, path);
  return {
    total: count(obj, "total", path),
    ...scoped,
    linked_without_edge: count(obj, "linked_without_edge", path),
    edges_from_unlinked: count(obj, "edges_from_unlinked", path),
    unknown_scope: count(obj, "unknown_scope", path),
  };
}

function parseRoot(value: unknown, path: string): RootCounts {
  const obj = object(value, path);
  return {
    root: str(obj, "root", path),
    manifest: strOrNull(obj, "manifest", path),
    total: count(obj, "total", path),
    ...scopedStatus(obj, path),
  };
}

/** scopedStatus reads by_status and, under serve --project,
 * project_by_status: the project's counts become by_status (what every
 * view reads) and the repository's are kept as repository_by_status. */
function scopedStatus(obj: JSONObject, path: string): { by_status: StatusCounts; repository_by_status: StatusCounts | null } {
  const own = statusCounts(obj.by_status, `${path}.by_status`);
  if (obj.project_by_status === undefined || obj.project_by_status === null) return { by_status: own, repository_by_status: null };
  return { by_status: statusCounts(obj.project_by_status, `${path}.project_by_status`), repository_by_status: own };
}

/** parsePrefixUnknown reads a route row's prefix_unknown (absent or null
 * when the row shows a full path or the route has none). */
export function parsePrefixUnknown(value: unknown, path: string): RoutePrefixUnknown | null {
  if (value === undefined || value === null) return null;
  const o = object(value, path);
  return {
    path: str(o, "path", path),
    reason: str(o, "reason", path),
    reason_text: str(o, "reason_text", path),
    hop: strOrNull(o, "hop", path),
    count: count(o, "count", path),
    assumptions: o.assumptions === undefined ? [] : strings(o.assumptions, `${path}.assumptions`),
  };
}

function parseRow(value: unknown, t: Transport, path: string): EndpointRow {
  const obj = object(value, path);
  const base = {
    id: str(obj, "id", path),
    name: str(obj, "name", path),
    framework: strOrNull(obj, "framework", path),
    file: str(obj, "file", path),
    line: intOrNull(obj, "line", path),
    scope: obj.scope ?? null,
    caller_count: count(obj, "caller_count", path),
    project_caller_count: obj.project_caller_count === undefined || obj.project_caller_count === null ? null : count(obj, "project_caller_count", path),
    project_possible_caller_count:
      obj.project_possible_caller_count === undefined || obj.project_possible_caller_count === null ? null : count(obj, "project_possible_caller_count", path),
    documentation_caller_count:
      obj.documentation_caller_count === undefined || obj.documentation_caller_count === null ? null : count(obj, "documentation_caller_count", path),
    flags: strings(obj.flags, `${path}.flags`),
    ...(obj.service === undefined ? {} : { service: str(obj, "service", path) }),
    ...(obj.place === undefined ? {} : { place: str(obj, "place", path) }),
    ...(obj.login_check === undefined || obj.login_check === null ? {} : { login_check: parseLoginBrief(obj.login_check, `${path}.login_check`) }),
  };
  if (t === "http") {
    return {
      ...base,
      transport: "http",
      method: strOrNull(obj, "method", path),
      path: strOrNull(obj, "path", path),
      path_count: count(obj, "path_count", path),
      prefix_unknown: parsePrefixUnknown(obj.prefix_unknown, `${path}.prefix_unknown`),
      pattern: strOrNull(obj, "pattern", path),
      documented: bool(obj, "documented", path),
      shape: parseRouteShapeSummary(obj.shape, `${path}.shape`),
    };
  }
  if (t === "server_action") {
    return {
      ...base,
      transport: "server_action",
      action: strOrNull(obj, "action", path),
      action_scope: strOrNull(obj, "action_scope", path),
      form: strOrNull(obj, "form", path),
      handler: strOrNull(obj, "handler", path),
    };
  }
  if (t === "rpc") {
    return {
      ...base,
      transport: "rpc",
      path: strOrNull(obj, "path", path),
      paths: strings(obj.paths, `${path}.paths`),
      procedure_type: strOrNull(obj, "procedure_type", path),
      status: strOrNull(obj, "status", path),
      handler: strOrNull(obj, "handler", path),
    };
  }
  return {
    ...base,
    transport: "tauri_ipc",
    command: strOrNull(obj, "command", path),
    registry: strOrNull(obj, "registry", path),
    cfg_gated: bool(obj, "cfg_gated", path),
    test_only: bool(obj, "test_only", path),
    unreachable: bool(obj, "unreachable", path),
    plugin: strOrNull(obj, "plugin", path),
    handler: strOrNull(obj, "handler", path),
  };
}

function boolOrNull(obj: JSONObject, key: string, path: string): boolean | null {
  const v = obj[key];
  if (v === undefined || v === null) return null;
  if (typeof v !== "boolean") throw new ApiFormatError(`${path}.${key} is not a boolean or null`);
  return v;
}

function parseEntryRow(value: unknown, t: EntryTransport, path: string): CliEndpointRow | McpEndpointRow {
  const obj = object(value, path);
  const base = {
    id: str(obj, "id", path),
    name: str(obj, "name", path),
    handler: strOrNull(obj, "handler", path),
    handler_id: strOrNull(obj, "handler_id", path),
    version_basis: strOrNull(obj, "version_basis", path),
    file: str(obj, "file", path),
    line: intOrNull(obj, "line", path),
    scope: obj.scope ?? null,
    flags: strings(obj.flags, `${path}.flags`),
    ...(obj.service === undefined ? {} : { service: str(obj, "service", path) }),
    tier: obj.tier === "inferred" || (obj.tier !== undefined && obj.tier !== null && obj.tier !== "fact") ? ("inferred" as const) : ("fact" as const),
    assumes: obj.assumes === undefined || obj.assumes === null ? [] : strings(obj.assumes, `${path}.assumes`),
    version_read: obj.version_read === undefined ? null : strOrNull(obj, "version_read", path),
    releases_read: parseReleases(obj.releases_read, `${path}.releases_read`),
    evidence: parseEvidence(obj.evidence, `${path}.evidence`),
    adjudicated: obj.adjudicated === undefined || obj.adjudicated === null ? null : count(obj, "adjudicated", path),
    refinement: obj.refinement === undefined || obj.refinement === null ? null : parseRefinement(obj.refinement, `${path}.refinement`),
    refines: obj.refines === undefined || obj.refines === null ? null : str(obj, "refines", path),
  };
  if (base.refines !== null && base.refinement === null) {
    // An inferred answer's refinement row (row EF-18): the row is the
    // record as the inferred tier states it; its details are read the same
    // way as a fact row's attached refinement.
    base.refinement = parseRefinement(
      { assumes: obj.assumes, version_read: obj.version_read, releases_read: obj.releases_read, evidence: obj.evidence, adjudicated: obj.adjudicated, confidence: obj.confidence,
        adds: obj.adds, removes: obj.removes, handler: obj.handler, handler_id: obj.handler_id, flags: obj.flags },
      path,
    );
  }
  if (t === "cli") {
    return {
      ...base,
      transport: "cli",
      command: strOrNull(obj, "command", path),
      path: strings(obj.path, `${path}.path`),
      program: strOrNull(obj, "program", path),
      aliases: obj.aliases === null || obj.aliases === undefined ? null : strings(obj.aliases, `${path}.aliases`),
      framework: strOrNull(obj, "framework", path),
    };
  }
  return {
    ...base,
    transport: "mcp",
    tool: strOrNull(obj, "tool", path),
    title: strOrNull(obj, "title", path),
    read_only: boolOrNull(obj, "read_only", path),
    destructive: boolOrNull(obj, "destructive", path),
    served_names: obj.served_names === null || obj.served_names === undefined ? null : strings(obj.served_names, `${path}.served_names`),
    library: strOrNull(obj, "library", path),
  };
}

/** parseRefinement reads the inferred details of a fact record (row
 * EF-18). */
export function parseRefinement(value: unknown, path: string): EntryRefinement {
  const obj = object(value, path);
  return {
    assumes: obj.assumes === undefined || obj.assumes === null ? [] : strings(obj.assumes, `${path}.assumes`),
    version_read: obj.version_read === undefined ? null : strOrNull(obj, "version_read", path),
    releases_read: parseReleases(obj.releases_read, `${path}.releases_read`),
    evidence: parseEvidence(obj.evidence, `${path}.evidence`),
    adjudicated: obj.adjudicated === undefined || obj.adjudicated === null ? null : count(obj, "adjudicated", path),
    confidence: typeof obj.confidence === "number" ? obj.confidence : null,
    adds: obj.adds === undefined || obj.adds === null ? {} : object(obj.adds, `${path}.adds`),
    removes: obj.removes === undefined || obj.removes === null ? [] : strings(obj.removes, `${path}.removes`),
    handler: obj.handler === undefined ? null : strOrNull(obj, "handler", path),
    handler_id: obj.handler_id === undefined ? null : strOrNull(obj, "handler_id", path),
    flags: obj.flags === undefined || obj.flags === null ? [] : strings(obj.flags, `${path}.flags`),
    assumptions: obj.assumptions === undefined || obj.assumptions === null ? [] : parseAssumptionList(obj.assumptions, `${path}.assumptions`),
    evidence_label: typeof obj.evidence_label === "string" ? obj.evidence_label : null,
  };
}

/** parseEvidence reads an evidence band; an unknown band is a format
 * error (the vocabulary is closed, row EF-17). */
function parseEvidence(value: unknown, path: string): EntryEvidence | null {
  if (value === undefined || value === null) return null;
  if (value === "checked" || value === "limited" || value === "unchecked") return value;
  throw new ApiFormatError(`${path} is not an evidence band: ${JSON.stringify(value)}`);
}

/** parseRegistrations reads registrations_not_read, which alone is known of an
 * index of an earlier version. */
function parseRegistrations(value: unknown, path: string): NotReadHere | null {
  if (value === undefined || value === null) return null;
  return { names: [], text: `${str(object(value, path), "text", path)}.`, cause: "source_in_part" };
}

function parseEntrySummary(obj: JSONObject, t: EntryTransport, path: string): EntrySummary {
  if (obj.calls_modelled !== false) throw new ApiFormatError(`${path}.calls_modelled is not false for transport ${t}`);
  const endpoints = array(obj.endpoints, `${path}.endpoints`).map((r, i) => parseEntryRow(r, t, `${path}.endpoints[${String(i)}]`));
  const facts = endpoints.filter((r) => r.tier === "fact").length;
  return {
    transport: t,
    frameworks: strings(obj.frameworks, `${path}.frameworks`),
    endpoint_count: count(obj, "endpoint_count", path),
    program_count: obj.program_count === undefined || obj.program_count === null ? null : count(obj, "program_count", path),
    fact_count: obj.fact_count === undefined || obj.fact_count === null ? facts : count(obj, "fact_count", path),
    inferred_count: obj.inferred_count === undefined || obj.inferred_count === null ? endpoints.length - facts : count(obj, "inferred_count", path),
    refined_count: obj.refined_count === undefined || obj.refined_count === null ? endpoints.filter((r) => r.refinement !== null).length : count(obj, "refined_count", path),
    endpoints,
    precision: parseScopeLabel(obj.precision, `${path}.precision`),
    partial: obj.partial === undefined || obj.partial === null ? null : str(obj, "partial", path),
    languages_read: obj.languages_read === undefined || obj.languages_read === null ? [] : strings(obj.languages_read, `${path}.languages_read`),
    languages_not_read: obj.languages_not_read === undefined || obj.languages_not_read === null ? [] : strings(obj.languages_not_read, `${path}.languages_not_read`),
    not_read: parseNotReadHere(obj.not_read, `${path}.not_read`) ?? parseRegistrations(obj.registrations_not_read, `${path}.registrations_not_read`),
  };
}

function parseTransportSummary(value: unknown, path: string): TransportSummary {
  const obj = object(value, path);
  const t = transport(obj, "transport", path);
  let openapi: TransportSummary["openapi"] = null;
  if (obj.openapi !== null) {
    const o = object(obj.openapi, `${path}.openapi`);
    openapi = { specs: count(o, "specs", `${path}.openapi`), documented_endpoints: count(o, "documented_endpoints", `${path}.openapi`) };
  }
  const notRead = parseNotReadHere(obj.not_read, `${path}.not_read`);
  return {
    ...(notRead !== undefined ? { not_read: notRead } : {}),
    ...(obj.path_assumptions === undefined
      ? {}
      : {
          path_assumptions: array(obj.path_assumptions, `${path}.path_assumptions`).map((a, i) => {
            const at = `${path}.path_assumptions[${String(i)}]`;
            const o = object(a, at);
            return { id: str(o, "id", at), text: str(o, "text", at) };
          }),
        }),
    transport: t,
    frameworks: strings(obj.frameworks, `${path}.frameworks`),
    endpoint_count: count(obj, "endpoint_count", path),
    never_called: count(obj, "never_called", path),
    calls: parseCallCounts(obj.calls, `${path}.calls`),
    roots: array(obj.roots, `${path}.roots`).map((r, i) => parseRoot(r, `${path}.roots[${String(i)}]`)),
    openapi,
    endpoints: array(obj.endpoints, `${path}.endpoints`).map((r, i) =>
      parseRow(r, t, `${path}.endpoints[${String(i)}]`),
    ),
    precision: parseScopeLabel(obj.precision, `${path}.precision`),
    callers_precision: parseScopeLabel(obj.callers_precision, `${path}.callers_precision`),
    project_linked_calls: obj.project_linked_calls === undefined || obj.project_linked_calls === null ? null : count(obj, "project_linked_calls", path),
    never_called_in_project: obj.never_called_in_project === undefined || obj.never_called_in_project === null ? null : count(obj, "never_called_in_project", path),
    possibly_called_in_project:
      obj.possibly_called_in_project === undefined || obj.possibly_called_in_project === null ? null : count(obj, "possibly_called_in_project", path),
  };
}

/** parseEndpoints checks a D2 body. */
export function parseEndpoints(value: unknown): EndpointsResponse {
  const raw = object(value, "endpoints");
  const calls: unknown[] = [];
  const entries: EntrySummary[] = [];
  array(raw.transports, "endpoints.transports").forEach((t, i) => {
    const path = `endpoints.transports[${String(i)}]`;
    const o = object(t, path);
    const name = str(o, "transport", path);
    if (isEntryTransport(name)) entries.push(parseEntrySummary(o, name, path));
    else calls.push(t);
  });
  const assumptions = raw.assumptions === undefined || raw.assumptions === null ? [] : parseAssumptionList(raw.assumptions, "endpoints.assumptions");
  const premise = raw.premise === undefined || raw.premise === null ? null : (parseAssumptionList([raw.premise], "endpoints.premise")[0] ?? null);
  const services = raw.services === undefined || raw.services === null ? {} : { services: parseServiceCounts(raw.services, "endpoints.services") };
  return { ...parseCallEndpoints({ ...raw, transports: calls }), ...services, entry_transports: entries, assumptions, premise };
}

/** parseAssumptionList reads [{id, text}]. */
export function parseAssumptionList(value: unknown, path: string): EntryAssumption[] {
  return array(value, path).map((v, i) => {
    const p = `${path}[${String(i)}]`;
    const o = object(v, p);
    return { id: str(o, "id", p), text: str(o, "text", p) };
  });
}

function parseCallEndpoints(value: unknown): Omit<EndpointsResponse, "entry_transports" | "assumptions" | "premise"> {
  const obj = object(value, "endpoints");
  const apiVersion = version(obj, "endpoints");
  return {
    api_version: apiVersion,
    repository: str(obj, "repository", "endpoints"),
    index: parseIndex(obj.index, "endpoints.index"),
    scope: str(obj, "scope", "endpoints"),
    root: strOrNull(obj, "root", "endpoints"),
    transports: array(obj.transports, "endpoints.transports").map((t, i) =>
      parseTransportSummary(t, `endpoints.transports[${String(i)}]`),
    ),
  };
}

function parseSpan(value: unknown, path: string): Span | null {
  if (value === undefined || value === null) return null;
  const obj = object(value, path);
  return {
    start_line: num(obj, "start_line", path),
    start_column: num(obj, "start_column", path),
    end_line: num(obj, "end_line", path),
    end_column: num(obj, "end_column", path),
  };
}

/** parseIde reads an IDE link object; null or absent is no link. Shared
 * with schema.ts (claim, reason and site links). */
export function parseIde(value: unknown, path: string): IdeLink | null {
  if (value === null || value === undefined) return null;
  const obj = object(value, path);
  return {
    link: str(obj, "link", path),
    line: num(obj, "line", path),
    column: num(obj, "column", path),
    exact: bool(obj, "exact", path),
    line_only: obj.line_only === undefined ? false : bool(obj, "line_only", path),
    caveat: obj.caveat === undefined || obj.caveat === null ? null : str(obj, "caveat", path),
  };
}

/** parseShapeLinks reads shape_links: an object of IDE links by
 * "file:line"; absent is none. */
export function parseShapeLinks(value: unknown, path: string): Record<string, IdeLink> {
  const out: Record<string, IdeLink> = {};
  if (value === undefined || value === null) return out;
  for (const [key, v] of Object.entries(object(value, path))) {
    const link = parseIde(v, `${path}[${JSON.stringify(key)}]`);
    if (link !== null) out[key] = link;
  }
  return out;
}

/** Shared with source.ts. */
export function parseNode(value: unknown, path: string): PresentedNode {
  const obj = object(value, path);
  const sourceRoot = obj.source_root;
  if (sourceRoot !== undefined && typeof sourceRoot !== "string") {
    throw new ApiFormatError(`${path}.source_root is not a string`);
  }
  return {
    identity: str(obj, "identity", path),
    kind: str(obj, "kind", path),
    level: num(obj, "level", path),
    name: str(obj, "name", path),
    qualified_name: str(obj, "qualified_name", path),
    file: str(obj, "file", path),
    span: parseSpan(obj.span, `${path}.span`),
    content_hash: str(obj, "content_hash", path),
    attributes: object(obj.attributes, `${path}.attributes`),
    ide: parseIde(obj.ide, `${path}.ide`),
    file_state: strOrNull(obj, "file_state", path),
    source_root: sourceRoot ?? null,
  };
}

export function parseEdge(value: unknown, path: string): EdgeRef {
  const obj = object(value, path);
  const match = obj.match;
  if (match !== undefined && match !== null && typeof match !== "string") {
    throw new ApiFormatError(`${path}.match is not a string or null`);
  }
  return {
    kind: str(obj, "kind", path),
    provenance: str(obj, "provenance", path),
    confidence: num(obj, "confidence", path),
    match: match ?? null,
  };
}

function parseOwner(value: unknown, path: string): Owner | null {
  if (value === null) return null;
  const obj = object(value, path);
  return { id: str(obj, "id", path), kind: str(obj, "kind", path), qualified_name: str(obj, "qualified_name", path) };
}

function parseReasons(value: unknown, path: string): Reason[] {
  return array(value, path).map((r, i) => {
    const p = `${path}[${String(i)}]`;
    const obj = object(r, p);
    return { code: str(obj, "code", p), text: str(obj, "text", p), detail: strOrNull(obj, "detail", p) };
  });
}

function optionalString(obj: Record<string, unknown>, key: string, path: string): string | null {
  const v = obj[key];
  if (v !== undefined && v !== null && typeof v !== "string") {
    throw new ApiFormatError(`${path}.${key} is not a string or null`);
  }
  return v ?? null;
}

/** parseIdeStatus checks an `ide` status object; `label`, `editor` and
 * `source` are optional (older servers omit them). */
export function parseIdeStatus(value: unknown, path: string): IdeStatus {
  const obj = object(value, path);
  return {
    available: bool(obj, "available", path),
    error: strOrNull(obj, "error", path),
    label: optionalString(obj, "label", path),
    editor: optionalString(obj, "editor", path),
    source: optionalString(obj, "source", path),
  };
}

/** parseHandlerPlace reads where a handler without a node of its own stands. */
function parseHandlerPlace(value: unknown, path: string): { file: string; line: number } | null {
  if (value === undefined) return null;
  const obj = object(value, path);
  return { file: str(obj, "file", path), line: count(obj, "line", path) };
}

/** parseEndpointDetail checks a D3 body. */
export function parseEndpointDetail(value: unknown): EndpointDetail {
  const p = "endpoint";
  const obj = object(value, p);
  const apiVersion = version(obj, p);
  const h = object(obj.handler, `${p}.handler`);
  let openapi: EndpointDetail["openapi"] = null;
  if (obj.openapi !== null) {
    const o = object(obj.openapi, `${p}.openapi`);
    openapi = {
      specs: count(o, "specs", `${p}.openapi`),
      operations: array(o.operations, `${p}.openapi.operations`).map((op, i) => {
        const q = `${p}.openapi.operations[${String(i)}]`;
        const opObj = object(op, q);
        return { node: parseNode(opObj.node, `${q}.node`), edge: parseEdge(opObj.edge, `${q}.edge`) };
      }),
    };
  }
  return {
    api_version: apiVersion,
    repository: str(obj, "repository", p),
    index: parseIndex(obj.index, `${p}.index`),
    scope: str(obj, "scope", p),
    root: strOrNull(obj, "root", p),
    ide: parseIdeStatus(obj.ide, `${p}.ide`),
    endpoint: parseNode(obj.endpoint, `${p}.endpoint`),
    transport: transport(obj, "transport", p),
    handler: {
      state: str(h, "state", `${p}.handler`),
      expression: strOrNull(h, "expression", `${p}.handler`),
      node: h.node === null ? null : parseNode(h.node, `${p}.handler.node`),
      edge: h.edge === null ? null : parseEdge(h.edge, `${p}.handler.edge`),
      place: parseHandlerPlace(h.place, `${p}.handler.place`),
    },
    openapi,
    callers: array(obj.callers, `${p}.callers`).map((c, i) => {
      const q = `${p}.callers[${String(i)}]`;
      const co = object(c, q);
      return {
        node: parseNode(co.node, `${q}.node`),
        owner: parseOwner(co.owner, `${q}.owner`),
        edges: array(co.edges, `${q}.edges`).map((e, j) => parseEdge(e, `${q}.edges[${String(j)}]`)),
        reasons: parseReasons(co.reasons, `${q}.reasons`),
        shape_differences: parseShapeDifferences(co.shape_differences, `${q}.shape_differences`),
        ...(co.assumes === undefined ? {} : { assumes: strings(co.assumes, `${q}.assumes`) }),
      };
    }),
    near_misses: array(obj.near_misses, `${p}.near_misses`).map((c, i) => {
      const q = `${p}.near_misses[${String(i)}]`;
      const co = object(c, q);
      return {
        node: parseNode(co.node, `${q}.node`),
        owner: parseOwner(co.owner, `${q}.owner`),
        relation: str(co, "relation", q),
        candidate_count: count(co, "candidate_count", q),
        candidate_count_exact: co.candidate_count_exact === undefined ? false : bool(co, "candidate_count_exact", q),
        reasons: parseReasons(co.reasons, `${q}.reasons`),
      };
    }),
    near_misses_incomplete: count(obj, "near_misses_incomplete", p),
    ...(obj.caller_assumptions === undefined ? {} : { caller_assumptions: parseCallerAssumptions(obj.caller_assumptions, `${p}.caller_assumptions`) }),
    documentation_callers: parseDocumentationCallers(obj.documentation_callers, `${p}.documentation_callers`),
    uncalled: parseUncalled(obj.uncalled, `${p}.uncalled`),
    precision: parseScopeLabel(obj.precision, `${p}.precision`),
    callers_precision: parseScopeLabel(obj.callers_precision, `${p}.callers_precision`),
    project: parseProjectEndpoint(obj.project, `${p}.project`),
    shape: parseRouteShape(obj.shape, `${p}.shape`),
    before_handler: parseBeforeHandler(obj.before_handler, `${p}.before_handler`),
    shape_error: obj.shape_error === undefined ? null : strOrNull(obj, "shape_error", p),
    ...(obj.service === undefined || obj.service === null ? {} : { service: parseServiceOwner(obj.service, `${p}.service`) }),
    ...(obj.nameable_service === undefined || obj.nameable_service === null ? {} : { nameableService: parseServiceOwner(obj.nameable_service, `${p}.nameable_service`) }),
    ...(obj.login_check === undefined || obj.login_check === null ? {} : { login_check: parseLoginCheck(obj.login_check, `${p}.login_check`) }),
    ...(obj.outside_systems === undefined || obj.outside_systems === null
      ? {}
      : {
          outside_systems: array(obj.outside_systems, `${p}.outside_systems`).map((x, i) => {
            const q = `${p}.outside_systems[${String(i)}]`;
            const o = object(x, q);
            return {
              host: str(o, "host", q),
              file: str(o, "file", q),
              line: count(o, "line", q),
              method: typeof o.method === "string" ? o.method : "",
              path: typeof o.path === "string" ? o.path : "",
              encryption: typeof o.encryption === "string" ? o.encryption : "not_known",
              why: o.provenance === "inferred" ? (typeof o.why === "string" ? o.why : "") : null,
              id: typeof o.id === "string" ? o.id : null,
              ide: parseIde(o.ide, `${q}.ide`),
            };
          }),
        }),
    shape_links: parseShapeLinks(obj.shape_links, `${p}.shape_links`),
    model_tables: parseRouteModelTables(obj.model_tables, `${p}.model_tables`),
    path_withheld: obj.path_withheld === true,
    shares_code: parseSharesCode(obj.shares_code, `${p}.shares_code`),
  };
}

/** parseCalls checks a D4 body. */
export function parseCalls(value: unknown): CallsResponse {
  const p = "calls";
  const obj = object(value, p);
  const apiVersion = version(obj, p);
  return {
    api_version: apiVersion,
    repository: str(obj, "repository", p),
    index: parseIndex(obj.index, `${p}.index`),
    scope: str(obj, "scope", p),
    transport: transport(obj, "transport", p),
    statuses: strings(obj.statuses, `${p}.statuses`),
    root: strOrNull(obj, "root", p),
    ide: parseIdeStatus(obj.ide, `${p}.ide`),
    total: count(obj, "total", p),
    calls: array(obj.calls, `${p}.calls`).map((c, i) => {
      const q = `${p}.calls[${String(i)}]`;
      const co = object(c, q);
      return {
        node: parseNode(co.node, `${q}.node`),
        owner: parseOwner(co.owner, `${q}.owner`),
        targets: strings(co.targets, `${q}.targets`),
        ...(co.possible_routes === undefined
          ? {}
          : {
              possible_routes: array(co.possible_routes, `${q}.possible_routes`).map((x, j) => {
                const at = `${q}.possible_routes[${String(j)}]`;
                const r = object(x, at);
                return { id: str(r, "id", at), name: str(r, "name", at) };
              }),
            }),
        reasons: parseReasons(co.reasons, `${q}.reasons`),
        project: parseCallProject(co.project, `${q}.project`),
      };
    }),
  };
}

// Requests.

/** The error code the server answers when an index commit landed during
 * the read (503). */
export const INDEX_CHANGED = "index_changed";

export interface Signal {
  signal?: AbortSignal;
}

/** getJSON fetches path and checks it with parse. An index_changed answer
 * is retried once (D6); a second one is returned to the caller as the
 * error, so the UI says so instead of showing a half-read index. */
/** Shared with source.ts. */
export async function getJSON<T>(path: string, parse: (v: unknown) => T, options: Signal): Promise<T> {
  let body: unknown;
  try {
    body = await fetchJSON(path, options);
  } catch (err) {
    if (!(err instanceof ApiError && err.code === INDEX_CHANGED)) throw err;
    body = await fetchJSON(path, options);
  }
  try {
    return parse(body);
  } catch (err) {
    if (err instanceof ApiFormatError) throw new ApiError("format", err.message);
    throw err;
  }
}

function query(params: [string, string | null | undefined][]): string {
  const parts: string[] = [];
  for (const [key, value] of params) {
    if (value === null || value === undefined) continue;
    parts.push(`${key}=${encodeURIComponent(value)}`);
  }
  return parts.length === 0 ? "" : `?${parts.join("&")}`;
}

export interface EndpointsParams {
  scope: Scope;
  root: string | null;
}

export interface EndpointParams {
  id: string;
  scope: Scope;
  root: string | null;
  /** The editor chosen in this browser (ADR 0050); absent: none. */
  editor?: string;
  /** The chain depth of "Shares code with" (row EF-34); absent: the
   * server's default (ui.chain_depth, else 6). */
  depth?: number;
}

export interface CallsParams {
  transport: Transport;
  /** Raw statuses; "" selects calls without a string status. */
  statuses: readonly string[];
  scope: Scope;
  root: string | null;
  /** The editor chosen in this browser (ADR 0050); absent: none. */
  editor?: string;
  /** "project" matches the statuses against the calls' project-scope
   * status (serve --project, the statuses the coverage counts use there;
   * T022 MR-UI); absent: the repository's. */
  statusScope?: "project";
}

/** endpointsPath, endpointPath and callsPath build the request paths. */
export function endpointsPath(p: EndpointsParams): string {
  // tier=all: the CLI and MCP tabs show both tiers, apart (T104 D2);
  // every count the page shows as a fact reads fact_count.
  return `/api/v0/api/endpoints${query([["scope", p.scope], ["transport", "all"], ["root", p.root], ["tier", "all"]])}`;
}

export function endpointPath(p: EndpointParams): string {
  return `/api/v0/api/endpoint${query([["id", p.id], ["scope", p.scope], ["root", p.root], ["editor", p.editor], ["depth", p.depth === undefined ? undefined : String(p.depth)]])}`;
}

/** requestableStatuses splits raw statuses into those /api/v0/api/calls
 * can be asked for and those it cannot: the server splits the decoded
 * status value on ",", so a status that contains a comma would be read as
 * two other statuses (docs/cli/serve.md, internal/server/api.go). The gap
 * sheet says that rows for an unlistable status cannot be listed instead
 * of requesting the wrong ones. */
export function requestableStatuses(statuses: readonly string[]): { requestable: string[]; unlistable: string[] } {
  const requestable: string[] = [];
  const unlistable: string[] = [];
  for (const s of statuses) {
    if (s.includes(",")) unlistable.push(s);
    else requestable.push(s);
  }
  return { requestable, unlistable };
}

export function callsPath(p: CallsParams): string {
  // The server decodes the value and splits it on ",": a status with a
  // comma cannot be requested, so callers leave such statuses out (see
  // requestableStatuses). An empty status stays an empty item.
  const unlistable = requestableStatuses(p.statuses).unlistable;
  if (unlistable.length > 0) {
    throw new Error(`cannot request raw status ${JSON.stringify(unlistable[0])}: it contains a comma`);
  }
  const status = p.statuses.map((s) => encodeURIComponent(s)).join(",");
  return `/api/v0/api/calls${query([["transport", p.transport], ["scope", p.scope], ["root", p.root], ["editor", p.editor], ["status_scope", p.statusScope]])}&status=${status}`;
}

/** ApiClient is what the API section requests; tests pass their own. */
export interface ApiClient {
  endpoints(p: EndpointsParams, options: Signal): Promise<EndpointsResponse>;
  endpoint(p: EndpointParams, options: Signal): Promise<EndpointDetail>;
  calls(p: CallsParams, options: Signal): Promise<CallsResponse>;
}

/** httpClient requests the server that served the page. */
export const httpClient: ApiClient = {
  endpoints: (p, o) => getJSON(endpointsPath(p), parseEndpoints, o),
  endpoint: (p, o) => getJSON(endpointPath(p), parseEndpointDetail, o),
  // A status callsPath refuses becomes a rejected promise, not a throw.
  calls: (p, o) => Promise.resolve().then(() => getJSON(callsPath(p), parseCalls, o)),
};

/** parseDocumentationCallers reads an endpoint's documentation_callers
 * (absent: none left out). */
function parseDocumentationCallers(v: unknown, p: string): { count: number; how: string } | null {
  if (v === undefined || v === null) return null;
  const o = object(v, p);
  return { count: count(o, "count", p), how: str(o, "how", p) };
}
