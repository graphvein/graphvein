// The words of the layered map's links and roles, in one place for the
// tooltips, the panel and the bar.

import { databaseTitle } from "@/sections/architecture/model";
import { formatCount } from "@/lib/count";
import type { ArchitectureResponse, Link } from "@/api/architecture";
import { linkAssumptions, plural, sentence, type LineKind, type MapLink, type PartsModel } from "@/sections/architecture/layers/parts";

export const KIND_WORDS: Record<LineKind, string> = { code: "Calls and imports", net: "HTTP and RPC", ipc: "IPC", sql: "Database access", dep: "Declared dependency" };

/** ipcWord names the line of the messages between an app and its pages by the
 * desktop frameworks that send them: "Electron IPC", "Tauri IPC", or "IPC"
 * where both are there or none is known. */
export function ipcWord(links: readonly MapLink[]): string {
  const names = new Set(links.flatMap((l) => (l.kind === "ipc" && l.link !== null ? [protocolOf(l.link)] : [])));
  const [only] = [...names];
  return names.size === 1 && only !== undefined ? only : "IPC";
}

/** linkWord is the short word of a link's kind. */
export function linkWord(l: MapLink): string {
  if (l.kind === "net") return l.link?.family === "rpc" ? "RPC" : "HTTP";
  if (l.kind === "ipc") return ipcWord([l]);
  return l.kind === "sql" ? "Database" : l.kind === "dep" ? "Declared" : "Calls";
}

/** netWords names the network lines of a map by what they are. */
export function netWords(links: readonly MapLink[]): string {
  const families = new Set<string>(links.filter((l) => l.kind === "net").map((l) => (l.link?.family === "rpc" ? "RPC" : "HTTP")));
  return ["HTTP", "RPC"].filter((f) => families.has(f)).join(" and ");
}

const BY_KIND: Record<string, [string, string]> = {
  calls: ["call", "calls"],
  imports: ["import", "imports"],
  calls_route: ["HTTP call", "HTTP calls"],
  calls_procedure: ["RPC call", "RPC calls"],
  invokes_command: ["IPC call", "IPC calls"],
  calls_action: ["server action call", "server action calls"],
  invokes_edge_function: ["edge function call", "edge function calls"],
  reads_table: ["read", "reads"],
  writes_table: ["write", "writes"],
  calls_db_function: ["function call", "function calls"],
};

/** linkCount says what a link counts: "3,431 calls, 1,866 imports". */
export function linkCount(l: MapLink): string {
  if (l.declared !== null) return l.declared.imports > 0 ? plural(l.declared.imports, "import") : "";
  if (l.external !== null) return plural(l.count, "HTTP request");
  const link = l.link;
  if (link === null) return formatCount(l.count);
  if (link.family === "rpc" && link.members.length > 0) return `${plural(l.count, "call")} to ${plural(new Set(link.members.map((m) => m.target)).size, "procedure")}`;
  // The kinds are counted over both directions: named only for a link with
  // one.
  if (l.back > 0) return plural(l.count, "call or import", "calls and imports");
  return Object.entries(link.by_kind)
    .map(([k, n]) => {
      const words: [string, string] = k === "invokes_command" && link.cells.protocol.value === "Electron IPC" ? ["IPC message", "IPC messages"] : (BY_KIND[k] ?? [k.replaceAll("_", " "), k.replaceAll("_", " ")]);
      return plural(n, ...words);
    })
    .join(", ");
}

export const protocolOf = (l: Link): string => l.cells.protocol.value.replace(/^in-process$/, "in process");

export function loginText(l: MapLink): string {
  const cell = l.link?.cells.auth;
  if (cell === undefined || cell.state === "unknown") return "not known";
  return cell.state === "not_applicable" ? "same process" : cell.value;
}

export function tlsText(l: MapLink): string {
  const cell = l.link?.cells.tls;
  if (cell === undefined || cell.state === "unknown") return "not known";
  return cell.state === "not_applicable" ? "same process" : cell.value;
}

/** lineTip is the tooltip of a line: what the bar says once is not repeated
 * on it. */
export function lineTip(m: PartsModel, l: MapLink, back: boolean): string {
  const name = (id: string) => m.byId.get(id)?.label ?? id;
  const head = `${name(l.source)} → ${name(l.target)}`;
  if (l.declared !== null) return [`${head}: ${l.declared.texts.join(", ")}`, l.declared.imports > 0 ? plural(l.declared.imports, "import") : "", ...linkAssumptions(l).map((a) => `Inferred: ${a.text}`)].filter((t) => t !== "").join("\n");
  const out = [`${head}: ${linkCount(l)}${l.back > 0 && l.kind === "code" ? `, ${formatCount(l.back)} back` : ""}`];
  const why = linkAssumptions(l);
  if (l.inferred !== null) out.push(why.length === 1 && why[0] !== undefined ? `Inferred, confidence ${l.inferred}: ${sentence(why[0].text)}` : `Inferred, confidence ${l.inferred}${why.length > 1 ? `: ${plural(why.length, "assumption")}` : ""}`);
  if (l.yours) out.push("Linked by an address you gave.");
  if (l.stale) out.push("Older than the last index of one repository.");
  if (l.link !== null && l.kind !== "code") out.push(`Protocol: ${protocolOf(l.link)}. Login: ${loginText(l)}. TLS: ${tlsText(l)}.`);
  if (back) out.push("Reverse dependency: the main direction is down.");
  return out.join("\n");
}

/** endName names an end of a stored link for a list. */
export function endName(m: PartsModel, id: string): string {
  return m.byId.get(id)?.label ?? id;
}

/** resultName is the name of a database card in an answer. */
export function databaseName(r: ArchitectureResponse, id: string): string {
  const d = r.databases.find((x) => x.id === id);
  return d === undefined ? id : databaseTitle(d);
}/** INFERRED names a kind in the legend, the bar and the role, where no single
 * confidence stands; a link shows its number. */
export const INFERRED = "Inferred";


