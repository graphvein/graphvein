// The service filter of the API section (ADR 0116): the rows of one
// service and the counts that follow from those rows alone. A call no
// route matches has no known service, so the filtered summary has no
// linked percentage and no unmatched count.

import { isNeverRow, isPossiblyCalledRow } from "@/api/categories";
import type { EndpointRow, EndpointsResponse, EntrySummary, TransportSummary } from "@/api/endpoints";
import { selects, type ServiceOwner } from "@/api/services";
import { serviceOptions, type ServiceOption } from "@/shell/service";

/** noLinkedCaller is a row counted as having no linked caller: not one an
 * unread use may reach. */
function noLinkedCaller(r: EndpointRow): boolean {
  return isNeverRow(r) && !r.flags.includes("unread_use");
}

/** transportOfService keeps the rows of one service and counts them; null
 * keeps the summary as the server sent it. */
export function transportOfService(t: TransportSummary, service: string | null): TransportSummary {
  if (service === null) return t;
  const endpoints = t.endpoints.filter((r) => selects(service, r.service));
  return {
    ...t,
    endpoints,
    endpoint_count: endpoints.length,
    frameworks: [...new Set(endpoints.flatMap((r) => (r.framework === null ? [] : [r.framework])))].sort(),
    never_called: endpoints.filter((r) => r.caller_count === 0 && !r.flags.includes("unread_use")).length,
    never_called_in_project: t.never_called_in_project === null ? null : endpoints.filter(noLinkedCaller).length,
    possibly_called_in_project: t.possibly_called_in_project === null ? null : endpoints.filter(isPossiblyCalledRow).length,
  };
}

/** entriesOfService is transportOfService for the CLI commands and MCP
 * tools. */
export function entriesOfService(e: EntrySummary, service: string | null): EntrySummary {
  if (service === null) return e;
  const endpoints: EntrySummary["endpoints"] = e.endpoints.filter((r) => selects(service, r.service));
  const facts = endpoints.filter((r) => r.tier === "fact");
  return {
    ...e,
    endpoints,
    endpoint_count: endpoints.length,
    program_count: e.program_count === null ? null : endpoints.filter((r) => r.transport === "cli" && r.command === null).length,
    fact_count: facts.length,
    inferred_count: endpoints.length - facts.length,
    refined_count: facts.filter((r) => r.refinement !== null).length,
  };
}

/** listedServices are the select's entries for the rows of the shown
 * tab, with their row counts; empty while the routes are not split by
 * service. */
export function listedServices(data: EndpointsResponse | null, rows: readonly { service?: string }[]): ServiceOption[] {
  const owners = data?.services ?? [];
  if (owners.length === 0) return [];
  const n = new Map<string, number>();
  for (const r of rows) if (r.service !== undefined) n.set(r.service, (n.get(r.service) ?? 0) + 1);
  const listed: { owner: Pick<ServiceOwner, "key" | "label" | "known">; n: number }[] = owners.map((owner) => ({ owner, n: n.get(owner.key) ?? 0 }));
  for (const [key, count] of n) {
    // A command or tool of a service without a route.
    if (!owners.some((o) => o.key === key)) listed.push({ owner: { key, label: key, known: !key.startsWith("folder:") }, n: count });
  }
  return serviceOptions(listed.filter((x) => x.n > 0));
}

/** listedRows are every row the shown tab lists without the filter: the
 * call transports' endpoints and, on All, the fact commands and tools. */
export function listedRows(data: EndpointsResponse | null, tab: string): { service?: string }[] {
  if (data === null) return [];
  const entries = data.entry_transports.filter((e) => tab === "all" || e.transport === tab).flatMap((e) => (tab === "all" ? e.endpoints.filter((r) => r.tier === "fact") : e.endpoints));
  return [...data.transports.filter((t) => tab === "all" || t.transport === tab).flatMap((t) => t.endpoints), ...entries];
}
