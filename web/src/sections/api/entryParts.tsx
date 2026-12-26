// Shared pieces of the CLI and MCP tools tabs (T104 D2, rows EF-100..):
// the assumption chip (ADR 0078: a short plain label, the full text in
// the tooltip and the accessible name; the technical style shows the id),
// the per-browser choice between the sub-tabs and a combined list, and
// the readers of a row's attributes.

import { useState } from "react";

import type {
  CliEndpointRow,
  EntryAssumption,
  EntryLibraryRelease,
  EntryRefinement,
  EntrySummary,
  McpEndpointRow,
} from "@/api/endpoints";
import { useLabelStyle } from "@/hooks/useLabels";
import { entryAssumptionLabel } from "@/lib/entryAssumptions";
import type { MarkerHit, MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";

/** assumptionTitle is the full text of a row's assumptions: each id and
 * text, the libraries read for EA-2 when it read more than one (row
 * EF-15). */
export function assumptionTitle(
  assumptions: readonly EntryAssumption[],
  releases: readonly EntryLibraryRelease[] = [],
): string {
  const full = assumptions
    .map((a) =>
      a.id === "EA-2" && releases.length > 1
        ? `${a.id}: ${a.text} Libraries read: ${releases.map((r) => `${r.library} ${r.release}`).join(", ")}.`
        : `${a.id}: ${a.text}`,
    )
    .join("\n");
  return `Holds only if:\n${full}`;
}

/** ENTRY_CALLERS_TEXT is said once per tab, in the tooltip of the strip's
 * program line (row EF-101) and on the Help page. */
export const ENTRY_CALLERS_TEXT =
  "callers not modelled: invoked from outside the repository";

/** AssumptionChip is one chip per row: the first assumption's plain
 * label ("if startup checks pass"), "+n" for more; the full texts in the
 * tooltip and the accessible name. */
export function AssumptionChip({
  assumptions,
  releases = [],
  className,
}: {
  assumptions: readonly EntryAssumption[];
  /** The library releases a row read under EA-2 when it read more than
   * one (row EF-15): the tooltip names each library. */
  releases?: readonly EntryLibraryRelease[];
  className?: string;
}) {
  const style = useLabelStyle();
  const first = assumptions[0];
  if (first === undefined) return null;
  const label =
    style === "technical"
      ? assumptions.map((a) => a.id).join(" · ")
      : `if ${entryAssumptionLabel(first.id)}`;
  const more =
    style === "technical" || assumptions.length === 1
      ? null
      : ` +${String(assumptions.length - 1)}`;
  return (
    <span
      className={cn(
        "inline-flex h-5 flex-none items-center gap-1 rounded-full border border-dashed border-dynamic/70 bg-dynamic-soft px-[7px] text-[11.5px] font-medium whitespace-nowrap text-dynamic",
        className,
      )}
      title={assumptionTitle(assumptions, releases)}
      aria-label={`Inferred, holds only if: ${assumptions.map((a) => a.text).join(" ")}`}
      data-testid="assumption-chip"
    >
      {label}
      {more !== null && <b className="font-semibold">{more}</b>}
    </span>
  );
}

/** assumptionsOf gives a row's assumption ids their texts from the
 * answer's list (row EF-32); an id without a text keeps the id. */
export function assumptionsOf(
  ids: readonly string[],
  texts: readonly EntryAssumption[],
): EntryAssumption[] {
  return ids.map(
    (id) =>
      texts.find((a) => a.id === id) ?? {
        id,
        text: "No text for this assumption in this answer.",
      },
  );
}

/** EntryLayout is the per-browser choice (developer decision on the
 * mockup round): the Facts | Inferred sub-tabs (default) or one combined
 * list with the inferred group under the fact rows. */
export type EntryLayout = "tabs" | "combined";

/** ENTRY_LAYOUT_KEY stores the choice; another value reads as tabs. */
export const ENTRY_LAYOUT_KEY = "graphvein.entry-layout.v1";

export function readEntryLayout(): EntryLayout {
  try {
    return window.localStorage.getItem(ENTRY_LAYOUT_KEY) === "combined"
      ? "combined"
      : "tabs";
  } catch {
    return "tabs";
  }
}

function writeEntryLayout(layout: EntryLayout): void {
  try {
    window.localStorage.setItem(ENTRY_LAYOUT_KEY, layout);
  } catch {
    // Blocked storage: the choice lasts for this page.
  }
}

/** useEntryLayout is the remembered layout of the CLI and MCP tabs. */
export function useEntryLayout(): [EntryLayout, (layout: EntryLayout) => void] {
  const [layout, setLayout] = useState<EntryLayout>(readEntryLayout);
  return [
    layout,
    (next: EntryLayout) => {
      writeEntryLayout(next);
      setLayout(next);
    },
  ];
}

/** handlerName is the handler function's name from its identity, or the
 * handler kind in words. */
export function handlerName(row: CliEndpointRow | McpEndpointRow): string {
  if (row.handler === "function" && row.handler_id !== null) {
    const i = row.handler_id.lastIndexOf("#");
    return `${row.handler_id.slice(i + 1)}()`;
  }
  switch (row.handler) {
    case "inline":
      return "inline handler";
    case "none":
      return "no handler";
    case "executable":
      return "separate program";
    case "unproven":
      return "handler not proven";
  }
  return "handler not known";
}

/** FLAG_WORDS are the row flags in words (rows EF-24, EF-26). */
export const FLAG_WORDS: Record<string, string> = {
  hidden: "hidden",
  deprecated: "deprecated",
  not_runnable: "not runnable",
  handler_inline: "inline handler",
  handler_unproven: "handler not proven",
  handler_executable: "separate program",
  version_unknown: "version not known",
  registered_conditionally: "conditional",
  registration_shadowed: "shadowed",
  runtime_changed: "changed at run time",
  runtime_changed_unknown: "may change at run time",
  task: "task",
  served_names_unknown: "served names not known",
  not_served: "not served",
};

/** WARN_FLAGS are drawn in the warning tone. */
export const WARN_FLAGS = new Set([
  "registered_conditionally",
  "registration_shadowed",
  "runtime_changed",
  "runtime_changed_unknown",
  "version_unknown",
  "not_served",
]);

/** FLAG_MARKER is the marker of each row flag (T117: an icon in the
 * row's marker column); a flag without one stays a word on the row. */
export const FLAG_MARKER: Readonly<Record<string, MarkerKind>> = {
  hidden: "hidden",
  deprecated: "deprecated",
  not_runnable: "not_runnable",
  version_unknown: "version_unknown",
  registered_conditionally: "conditional",
  registration_shadowed: "shadowed",
  runtime_changed: "runtime_changed",
  runtime_changed_unknown: "runtime_changed",
  task: "task",
  served_names_unknown: "served_names_unknown",
  not_served: "not_served",
};

/** HANDLER_MARKER is the marker of a handler kind other than a function
 * (a function's name stays text on the row). */
const HANDLER_MARKER: Readonly<Record<string, MarkerKind>> = {
  unproven: "handler_unproven",
  inline: "handler_inline",
  none: "handler_none",
  executable: "handler_executable",
};

/** handlerHit is a row's handler marker, or null for a proven function
 * (its name is shown as text). */
export function handlerHit(row: CliEndpointRow | McpEndpointRow): MarkerHit | null {
  if (row.handler === "function" && row.handler_id !== null) return null;
  const kind = HANDLER_MARKER[row.handler ?? ""];
  return kind !== undefined ? { kind } : { kind: "unknown", text: "Handler not known: the record states no handler kind." };
}

/** entryHits are a CLI or MCP row's markers, in no particular order (the
 * columns order them): the server's hints, the flags that have a marker,
 * the inferred details of a fact record (what they add in the tooltip),
 * an inferred record's assumptions and the handler kind. texts: the
 * answer's assumption texts (an inferred row's tooltip). */
export function entryHits(r: CliEndpointRow | McpEndpointRow, texts: readonly EntryAssumption[]): MarkerHit[] {
  const out: MarkerHit[] = [];
  if (r.transport === "mcp" && r.read_only === true) out.push({ kind: "read_only" });
  if (r.transport === "mcp" && r.destructive !== null) out.push({ kind: r.destructive ? "destructive" : "not_destructive" });
  for (const f of shownFlags(r)) {
    const kind = FLAG_MARKER[f];
    if (kind !== undefined) out.push({ kind });
  }
  if (r.tier !== "fact") {
    out.push({ kind: "assumption", text: assumptionTitle(assumptionsOf(r.assumes, texts), r.releases_read) });
  } else if (r.refinement !== null) {
    out.push({ kind: "refined", text: refinedText(r.refinement) });
  }
  const h = handlerHit(r);
  if (h !== null) out.push(h);
  return out;
}

/** refinedText is the tooltip of a fact row's "inferred details" marker:
 * what the details add and under which assumptions. */
export function refinedText(ref: EntryRefinement): string {
  const labels = ref.assumes.map(entryAssumptionLabel).join(" and ");
  return `Inferred details: more is known if ${labels} (${ref.assumes.join(", ")}): ${refinementWords(ref).join(", ")}. The fact shown here is unchanged; see Inferred.`;
}

/** unmarkedFlags are a row's flags without a marker: they stay words. */
export function unmarkedFlags(row: CliEndpointRow | McpEndpointRow): string[] {
  return shownFlags(row).filter((f) => FLAG_MARKER[f] === undefined);
}

/** shownFlags drops the handler flags the handler column already says. */
export function shownFlags(row: CliEndpointRow | McpEndpointRow): string[] {
  return row.flags.filter((f) => !f.startsWith("handler_"));
}

/** entryMatches is the filter of the CLI and MCP rows: name, file,
 * handler, a command's path and aliases, a tool's name and title. */
export function entryMatches(
  r: CliEndpointRow | McpEndpointRow,
  q: string,
): boolean {
  if (q === "") return true;
  const hay = [
    r.name,
    r.file,
    r.handler_id ?? "",
    r.transport === "cli"
      ? [...r.path, ...(r.aliases ?? [])].join(" ")
      : `${r.tool ?? ""} ${r.title ?? ""}`,
  ]
    .join(" ")
    .toLowerCase();
  return hay.includes(q.toLowerCase());
}

/** entryTypedName is what the user types or sees (row EF-34): a
 * command's program and path (the path alone when the program is not
 * proven), a tool's name; never the node's internal name. */
export function entryTypedName(r: CliEndpointRow | McpEndpointRow): string {
  if (r.transport === "mcp") return r.tool ?? r.name;
  return [r.program ?? "", ...r.path].filter((s) => s !== "").join(" ") || r.name;
}

/** NO_FACT_TIER lists the CLI frameworks and MCP libraries of the
 * languages without a fact tier: TypeScript and JavaScript (developer
 * decision 2026-12-10; ADR 0103 Revision 4) and Python (ADR 0103
 * Revision 5), whose records are all inferred. */
const NO_FACT_TIER = new Set(["commander", "yargs", "mcp_typescript", "click", "typer", "mcp_python", "fastmcp"]);

/** withoutFactTier is true for a record of a language without a fact
 * tier (its framework or library is in NO_FACT_TIER). */
export function withoutFactTier(r: CliEndpointRow | McpEndpointRow): boolean {
  const f = r.transport === "cli" ? r.framework : r.library;
  return f !== null && NO_FACT_TIER.has(f);
}

/** LANGUAGE_NAME names a language family as the API page says it. */
const LANGUAGE_NAME: Record<string, string> = {
  go: "Go",
  python: "Python",
  rust: "Rust",
  typescript: "TypeScript/JavaScript",
};

/** languageList names language families in words ("Go", "Python and
 * Rust"). */
export function languageList(families: readonly string[]): string {
  const names = families.map((f) => LANGUAGE_NAME[f] ?? f);
  if (names.length <= 1) return names.join("");
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1] ?? ""}`;
}

/** EntryNone is how a CLI or MCP transport with no fact record reads
 * (row EF-126): "none found" when every language of the repository that
 * has a family is read, else "none in Go" with the code not read named
 * in the title; "found, not read" when the code registers some that no
 * record holds (row EF-129); never a bare 0. */
export interface EntryNone {
  text: string;
  title: string;
  /** No record at all, inferred included: the tab is drawn dashed like
   * the call transports' "none found" tabs. */
  empty: boolean;
}

/** entryNone is null while the transport has a fact record. */
export function entryNone(s: EntrySummary): EntryNone | null {
  if (s.fact_count > 0) return null;
  const what = s.transport === "cli" ? "CLI command" : "MCP tool";
  const empty = s.inferred_count === 0;
  const inferred = empty
    ? ""
    : ` (${String(s.inferred_count)} inferred, holding only under named assumptions)`;
  if (s.registrations_not_read !== null) {
    return {
      text: empty ? "found, not read" : "no fact",
      title: `${s.registrations_not_read}${inferred}.`,
      empty: false,
    };
  }
  if (s.partial === null) {
    return {
      text: empty ? "none found" : "no fact",
      title: `No ${what} found in the code read${inferred}: Graphvein reads every language of this repository for them.`,
      empty,
    };
  }
  const read = languageList(s.languages_read);
  const unread = languageList(s.languages_not_read);
  return {
    text: `${empty ? "none" : "no fact"} in ${read === "" ? "code read" : read}`,
    title:
      `No ${what} found in ${read === "" ? "the code read" : `${read} code`}${inferred}; ` +
      `${unread === "" ? "other" : unread} code is not read for them, so this is not "none".`,
    empty,
  };
}

/** handlerWords is a handler kind and identity in words, as handlerName
 * says it for a row. */
function handlerWords(kind: unknown, id: unknown): string {
  if (kind === "function" && typeof id === "string") {
    return `handler ${id.slice(id.lastIndexOf("#") + 1)}()`;
  }
  switch (kind) {
    case "inline":
      return "inline handler";
    case "none":
      return "no handler";
    case "executable":
      return "separate program";
    case "unproven":
      return "handler not proven";
  }
  return "handler not known";
}

/** refinementWords says what a fact record's inferred details add (row
 * EF-18), in words: "always registered", "handler runLint()", "no
 * handler", "implicit commands help, completion", ...; the markers of
 * unknown facts the details resolve are said by the facts they add. */
export function refinementWords(r: EntryRefinement): string[] {
  const out: string[] = [];
  const a = r.adds;
  for (const key of Object.keys(a).sort()) {
    const v = a[key];
    switch (key) {
      case "conditional":
        out.push(v === false ? "always registered" : "registered conditionally");
        break;
      case "handler":
        out.push(handlerWords(v, a.handler_identity));
        break;
      case "handler_identity":
        if (!("handler" in a)) out.push(handlerWords("function", v));
        break;
      case "default_commands":
        out.push(
          Array.isArray(v) && v.length > 0
            ? `implicit commands ${v.map(String).join(", ")}`
            : "no implicit commands",
        );
        break;
      case "version_basis":
        out.push(
          r.releases_read.length > 1
            ? `as releases ${r.releases_read.map((x) => `${x.library} ${x.release}`).join(", ")}`
            : r.version_read !== null
              ? `as release ${r.version_read.slice(r.version_read.lastIndexOf("@") + 1)}`
              : "library version read",
        );
        break;
      case "runnable":
        out.push(v === true ? "runnable" : "not runnable");
        break;
      case "aliases":
        out.push(
          Array.isArray(v) && v.length > 0
            ? `aliases ${v.map(String).join(", ")}`
            : "no aliases",
        );
        break;
      case "hidden":
      case "deprecated":
      case "task":
        out.push(v === true ? key : `not ${key}`);
        break;
      case "runtime_changed":
        out.push(v === true ? "changed at run time" : "not changed at run time");
        break;
      default:
        if (!key.endsWith("_unknown")) out.push(`${key.replace(/_/g, " ")}: ${JSON.stringify(v)}`);
    }
  }
  return out;
}
