// The assumptions a stored calls_route link rests on, shown wherever a
// link is drawn or listed (T033): an origin nothing proves to be
// the server (row LF-1) and the unknown-prefix assumptions UP-V1 (the
// route is served below a prefix the code does not fix) and UP-V2 (the
// call's unknown base is that prefix). A link with assumptions is never
// shown as a plain link.

import { entryAssumptionLabel, isEntryAssumption } from "@/lib/entryAssumptions";
import { cn } from "@/lib/utils";

/** LinkAssumptionItem is one assumption: "origin" or a row id, and its
 * text as the server states it. */
export interface LinkAssumptionItem {
  id: string;
  text: string;
}

/** distinctAssumptions merges lists, each assumption once, in order. */
export function distinctAssumptions(lists: readonly (readonly LinkAssumptionItem[])[]): LinkAssumptionItem[] {
  const out: LinkAssumptionItem[] = [];
  const seen = new Set<string>();
  for (const list of lists) {
    for (const a of list) {
      const key = `${a.id}\u0000${a.text}`;
      if (!seen.has(key)) {
        seen.add(key);
        out.push(a);
      }
    }
  }
  return out;
}

/** DECLARED_IDS are the assumptions of answers given in "Help Graphvein
 * read more" (ADR 0108): each marker links to its question, where the
 * answer is changed or removed (row HR-36). */
const DECLARED_IDS = new Set(["user_declared_route_prefix", "user_declared_env_base", "user_declared_wrapper", "user_declared_external_base", "user_declared_example_base", "user_declared_request_helper", "user_declared_service_base"]);

/** assumptionWord is the short word an assumption is listed under. */
export function assumptionWord(a: LinkAssumptionItem): string {
  if (a.id === "origin") return "origin assumed";
  // A call through a function graphvein.yaml declares an HTTP client
  // wrapper (ADR 0097); the text names the declaration.
  if (a.id === "user_declared_wrapper") return "declared wrapper";
  // Declarations of "Help Graphvein read more" (ADR 0108): a declared
  // route prefix or environment base; the text names the declaration.
  if (a.id === "user_declared_route_prefix" || a.id === "user_declared_env_base") return "declared by you";
  // Server-side calls (rows SI-D, SI-D2, clients.request_helpers): a
  // declared external base, example address or request helper.
  if (a.id === "user_declared_external_base" || a.id === "user_declared_example_base" || a.id === "user_declared_request_helper" || a.id === "user_declared_service_base") return "declared by you";
  if (a.id === "user_declared_route_prefix_shadowing") return "siblings not checked";
  // A call in a versioned documentation copy (T096 D, row VD-L1); the
  // text names the copy and its version.
  if (a.id === "versioned_docs") return "versioned docs";
  // An inferred CLI command or MCP tool (T104 tiers): its plain label.
  if (isEntryAssumption(a.id)) return entryAssumptionLabel(a.id);
  return a.id;
}

/** LinkAssumptions lists a link's assumptions ("assumes UP-V1 · UP-V2"),
 * each with its full text as the tooltip and for screen readers; nothing
 * when the list is empty. */
export function LinkAssumptions({ list, className }: { list: readonly LinkAssumptionItem[]; className?: string }) {
  if (list.length === 0) return null;
  return (
    <span className={cn("text-[11.5px] text-muted-foreground", className)} data-testid="link-assumptions">
      assumes{" "}
      {list.map((a, i) => (
        <span key={`${a.id}-${String(i)}`}>
          {i > 0 && " · "}
          <abbr title={a.text} aria-label={`${assumptionWord(a)}: ${a.text}`} className="font-medium text-dynamic no-underline">
            {assumptionWord(a)}
          </abbr>
          {DECLARED_IDS.has(a.id) && (
            <>
              {" "}
              <a href="#/unread" className="text-brand-text underline decoration-brand-text/35 underline-offset-[3px]" data-testid="declared-change">
                change or remove
              </a>
            </>
          )}
        </span>
      ))}
    </span>
  );
}
