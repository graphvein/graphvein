// The detail of one CLI command or MCP tool (T104, rows EF-27, EF-33,
// EF-34): GET /api/v0/api/endpoint answers it like a route's, with the
// record's tier and assumptions first and no callers (they are not
// modelled). The call transports' detail stays parseEndpointDetail's.

import {
  ApiFormatError,
  array,
  getJSON,
  endpointPath,
  object,
  parseAssumptionList,
  parseEdge,
  parseIdeStatus,
  parseIndex,
  parseNode,
  parseRefinement,
  parseReleases,
  parseScopeLabel,
  parseShapeLinks,
  parseSharesCode,
  str,
  strOrNull,
  version,
  type EndpointParams,
  type EntryAssumption,
  type EntryLibraryRelease,
  type EntryTier,
  type EntryTransport,
  type HandlerInfo,
  type IdeLink,
  type IdeStatus,
  type IndexRun,
  type PresentedNode,
  type EntryEvidence,
  type EntryRefinement,
  type ScopeLabel,
  type SharesCode,
  type Signal,
} from "@/api/endpoints";

/** EntryDetail is the endpoint answer of a CLI command or MCP tool. */
export interface EntryDetail {
  api_version: number;
  repository: string;
  index: IndexRun | null;
  scope: string;
  ide: IdeStatus;
  transport: EntryTransport;
  /** Row EF-33: the tier first; an inferred record's assumptions with
   * their texts and, for EA-2, the release read. */
  tier: EntryTier;
  assumes: string[];
  version_read: string | null;
  /** EA-2: every library release the record read when it read more than
   * one (row EF-15); the assumptions then hold one EA-2 text per library. */
  releases_read: EntryLibraryRelease[];
  assumptions: EntryAssumption[];
  /** Row EF-17: an inferred record's evidence band, adjudicated count
   * and the band in words (null for a fact, or from an older server). */
  evidence: EntryEvidence | null;
  adjudicated: number | null;
  evidence_label: string | null;
  endpoint: PresentedNode;
  handler: HandlerInfo;
  /** Row EF-18: a fact record's inferred details with their assumption
   * texts, band label and confidence; null for a record without them,
   * and in a fact answer. */
  refinement: EntryRefinement | null;
  /** Row EF-18: the handler the refinement adds, with its inferred edge;
   * null when it adds none. handler stays the fact record's. */
  inferred_handler: HandlerInfo | null;
  shares_code: SharesCode | null;
  /** The editor links of the entries of shares_code, by "file:line". */
  shape_links?: Record<string, IdeLink>;
  precision: ScopeLabel | null;
}

export function parseEntryDetail(value: unknown): EntryDetail {
  const p = "endpoint";
  const obj = object(value, p);
  const t = str(obj, "transport", p);
  if (t !== "cli" && t !== "mcp")
    throw new ApiFormatError(`${p}.transport ${t} is not cli or mcp`);
  if (obj.calls_modelled !== false)
    throw new ApiFormatError(
      `${p}.calls_modelled is not false for transport ${t}`,
    );
  const h = object(obj.handler, `${p}.handler`);
  const ih = obj.inferred_handler === undefined || obj.inferred_handler === null ? null : object(obj.inferred_handler, `${p}.inferred_handler`);
  return {
    api_version: version(obj, p),
    repository: str(obj, "repository", p),
    index: parseIndex(obj.index, `${p}.index`),
    scope: str(obj, "scope", p),
    ide: parseIdeStatus(obj.ide, `${p}.ide`),
    transport: t,
    tier: obj.tier === "fact" || obj.tier === undefined ? "fact" : "inferred",
    assumes:
      obj.assumes === undefined || obj.assumes === null
        ? []
        : array(obj.assumes, `${p}.assumes`).map((v) => String(v)),
    version_read: obj.version_read === undefined ? null : strOrNull(obj, "version_read", p),
    releases_read: parseReleases(obj.releases_read, `${p}.releases_read`),
    assumptions:
      obj.assumptions === undefined || obj.assumptions === null
        ? []
        : parseAssumptionList(obj.assumptions, `${p}.assumptions`),
    evidence:
      obj.evidence === "checked" || obj.evidence === "limited" || obj.evidence === "unchecked"
        ? obj.evidence
        : null,
    adjudicated: typeof obj.adjudicated === "number" ? obj.adjudicated : null,
    evidence_label: typeof obj.evidence_label === "string" ? obj.evidence_label : null,
    endpoint: parseNode(obj.endpoint, `${p}.endpoint`),
    handler: {
      state: str(h, "state", `${p}.handler`),
      expression: strOrNull(h, "expression", `${p}.handler`),
      node: h.node === null ? null : parseNode(h.node, `${p}.handler.node`),
      edge: h.edge === null ? null : parseEdge(h.edge, `${p}.handler.edge`),
    },
    refinement: obj.refinement === undefined || obj.refinement === null ? null : parseRefinement(obj.refinement, `${p}.refinement`),
    inferred_handler:
      ih === null
        ? null
        : {
            state: str(ih, "state", `${p}.inferred_handler`),
            expression: strOrNull(ih, "expression", `${p}.inferred_handler`),
            node: ih.node === null ? null : parseNode(ih.node, `${p}.inferred_handler.node`),
            edge: ih.edge === null ? null : parseEdge(ih.edge, `${p}.inferred_handler.edge`),
          },
    shares_code: parseSharesCode(obj.shares_code, `${p}.shares_code`),
    shape_links: parseShapeLinks(obj.shape_links, `${p}.shape_links`),
    precision: parseScopeLabel(obj.precision, `${p}.precision`),
  };
}

/** EntryClient requests one CLI command or MCP tool; tests pass their own. */
export interface EntryClient {
  entry(p: EndpointParams, options: Signal): Promise<EntryDetail>;
}

export const httpEntryClient: EntryClient = {
  entry: (p, o) => getJSON(endpointPath(p), parseEntryDetail, o),
};

/** lineOf is a node's start line, null without a span. */
export function lineOf(n: PresentedNode): number | null {
  return n.span === null ? null : n.span.start_line;
}
