// T104: a CLI command or MCP tool is named as the user types it, never by
// its node's internal name ("CLI docs find", "TOOL search_docs").
import { describe, expect, it } from "vitest";

import { kindLabel } from "@/components/CodePeek";
import { entryDisplayName } from "@/lib/entryAssumptions";

describe("entry point names", () => {
  it("names a command by program and path, a tool by its name", () => {
    expect(entryDisplayName({ kind: "cli_command", attributes: { program: "docs-tool", path: ["docs", "find"] } })).toBe("docs-tool docs find");
    expect(entryDisplayName({ kind: "cli_command", attributes: { program: null, path: ["docs", "find"] } })).toBe("docs find");
    expect(entryDisplayName({ kind: "cli_command", attributes: { program: "docs-tool", path: [] } })).toBe("docs-tool");
    expect(entryDisplayName({ kind: "cli_command", attributes: { program: null, path: [] } })).toBe("(program root)");
    expect(entryDisplayName({ kind: "mcp_tool", attributes: { name: "search_docs" } })).toBe("search_docs");
    expect(entryDisplayName({ kind: "route", attributes: {} })).toBeNull();
    expect(kindLabel("mcp_tool")).toBe("MCP tool");
    expect(kindLabel("cli_command")).toBe("CLI command");
  });
});
