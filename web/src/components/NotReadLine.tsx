// The "framework found, not read" lines (T084, ADR 0095): one quiet line
// per framework the manifests declare and Graphvein does not read, counts
// only, from the architecture answer's frameworks_not_read. They render in
// the Overview's Interfaces card (HTTP routes, RPC, CLI and MCP) and Data
// card (ORM),
// and on the API page (under its "none found" line, or below the strips
// when routes were found, T096 B). Nothing says the framework is
// used: a declared package may be unused.

import type { FrameworksNotRead, NotReadFramework } from "@/api/architecture";
import { cn } from "@/lib/utils";

/** What a framework of each area would give, in words. */
const AREA_WORDS: Record<string, string> = { http_routes: "routes", rpc: "procedures", orm: "models and tables", cli: "commands", mcp: "tools" };

/** API_AREAS are the areas the Interfaces card and the API page show
 * (T104: command-line frameworks and MCP libraries too). */
export const API_AREAS: readonly string[] = ["http_routes", "rpc", "cli", "mcp"];
/** DATA_AREAS are the areas the Data card shows. */
export const DATA_AREAS: readonly string[] = ["orm"];

/** notReadFrameworks are the known frameworks of the given areas, in the
 * server's order; an unknown list (known false) gives none. */
export function notReadFrameworks(n: FrameworksNotRead | null | undefined, areas: readonly string[]): NotReadFramework[] {
  if (n === null || n === undefined || !n.known) return [];
  return n.frameworks.filter((f) => areas.includes(f.area));
}

/** notReadText is the line: "Hono found in 2 manifests, not read", or
 * "Servlets found in 3 files, not read" for what the code itself shows. */
export function notReadText(f: NotReadFramework): string {
  if (f.evidence === "code") return `${f.framework} found in ${String(f.file_count ?? 0)} ${f.file_count === 1 ? "file" : "files"}, not read`;
  return `${f.framework} found in ${String(f.manifest_count)} ${f.manifest_count === 1 ? "manifest" : "manifests"}, not read`;
}

/** notReadTitle is the tooltip: the manifests by name, what is not shown,
 * and that a declaration is not use. */
export function notReadTitle(f: NotReadFramework): string {
  if (f.evidence === "code") {
    const shown = (f.files ?? []).slice(0, 5);
    const more = (f.file_count ?? 0) - shown.length;
    return `Found in ${shown.join(", ")}${more > 0 ? ` and ${String(more)} more` : ""}. Graphvein doesn't read ${f.framework === "Servlets" ? "servlets, so their routes" : `${f.framework}, so their addresses`} aren't shown.`;
  }
  const what = AREA_WORDS[f.area] ?? "facts";
  return `Declared (${f.packages.join(", ")}) in ${f.manifests.join(", ")}. Graphvein does not read ${f.framework}, so its ${what} are not shown. A declared package may be unused.`;
}

/** NotReadLines renders one line per framework, or nothing. */
export function NotReadLines({ frameworks, className, testId = "not-read-frameworks" }: { frameworks: NotReadFramework[]; className?: string; testId?: string }) {
  if (frameworks.length === 0) return null;
  return (
    <ul className={cn("m-0 grid list-none gap-0.5 p-0 text-muted-foreground", className)} data-testid={testId}>
      {frameworks.map((f) => (
        <li key={`${f.area}:${f.framework}`} title={notReadTitle(f)} data-area={f.area} className="[overflow-wrap:anywhere]">
          {notReadText(f)}
        </li>
      ))}
    </ul>
  );
}
