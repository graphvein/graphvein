// The assumptions an inferred CLI command or MCP tool rests on (T104
// design record D5; internal/extract/entry/assumptions.go). The server
// sends each id with its full text; the UI shows a short plain label
// (ADR 0078: short visible label, the full text in the tooltip and in a
// details line) and never the label without the text nearby.

/** ENTRY_ASSUMPTION_LABEL is the short visible label of each assumption
 * id. An id the UI does not know is shown by its id, with the server's
 * text. */
export const ENTRY_ASSUMPTION_LABEL: Record<string, string> = {
  "EA-1": "no run-time rewriting",
  "EA-2": "library version as read",
  "EA-3": "startup checks pass",
  "EA-4": "middleware passes calls",
  "EA-5": "calls not followed return normally",
  "EA-6": "arguments not rewritten",
  "EA-7": "build and loading change nothing",
  "EA-8": "built list holds these commands",
  "EA-9": "program runs this command",
};

export function entryAssumptionLabel(id: string): string {
  return ENTRY_ASSUMPTION_LABEL[id] ?? id;
}

/** isEntryAssumption reports whether an id is one of the EA list. */
export function isEntryAssumption(id: string): boolean {
  return /^EA-\d+$/.test(id);
}

/** entryDisplayName is what a user types or sees for a CLI command or MCP
 * tool node (as the server's entrypoint.DisplayName): a command's program
 * and path (the path alone when the program is not proven, the program
 * alone for its root), a tool's name; null for any other node, whose own
 * name is already what the views show. The node's name ("CLI docs find",
 * "TOOL search_docs") is internal and never shown for these kinds. */
export function entryDisplayName(node: { kind: string; attributes: Record<string, unknown> }): string | null {
  const a = node.attributes;
  if (node.kind === "cli_command") {
    const program = typeof a.program === "string" ? a.program : "";
    const path = Array.isArray(a.path) ? a.path.filter((s): s is string => typeof s === "string") : [];
    return [program, ...path].filter((s) => s !== "").join(" ") || "(program root)";
  }
  if (node.kind === "mcp_tool") return typeof a.name === "string" && a.name !== "" ? a.name : null;
  return null;
}
