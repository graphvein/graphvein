// Rows CK10 and CK11 (developer decision 2026-12-09): a component whose
// CLI commands or MCP tools are all inferred names the kind as inferred,
// dashed with the assumption chip, apart from its fact kinds and counts.
import { describe, expect, it } from "vitest";

import { inferredKindTitle } from "@/sections/architecture/Cards";
import { inferredOnly } from "@/sections/architecture/kindText";
import { archGolden } from "@/test/architectureFixtures";

describe("inferred component kinds (CK10, CK11)", () => {
  it("parses the server's inferred kinds and keeps them out of the kinds", () => {
    const a = archGolden("entry-inferred");
    const go = a.components.find((c) => c.id === "go");
    const py = a.components.find((c) => c.id === "py");
    expect(go?.kinds).toEqual(["binary"]);
    expect(go?.inferred_kinds.map((k) => [k.kind, k.row, k.tier, k.text, k.evidence_label])).toEqual([
      ["cli", "CK10", "inferred", "2 commands, all inferred", "not yet checked on real code"],
    ]);
    expect(go?.inferred_kinds[0]?.assumptions.map((x) => x.id)).toEqual(["EA-2", "EA-3", "EA-6"]);
    expect(py?.inferred_kinds.map((k) => [k.kind, k.text, k.evidence])).toEqual([["mcp_server", "1 tool, all inferred", "checked"]]);
    // A binary with an inferred CLI keeps its fact card; only its
    // inferred line is dashed.
    expect(go !== undefined && inferredOnly(go)).toBe(false);
  });

  it("fact components are unchanged: no inferred kind", () => {
    const a = archGolden("entry");
    expect(a.components.flatMap((c) => c.inferred_kinds)).toEqual([]);
    expect(a.components.find((c) => c.id === "go")?.kinds).toContain("cli");
  });

  it("a package whose only role is inferred is drawn as an inferred card", () => {
    const go = archGolden("entry-inferred").components.find((c) => c.id === "go");
    if (go === undefined) throw new Error("no go component");
    expect(inferredOnly({ ...go, kinds: ["package"] })).toBe(true);
    expect(inferredOnly({ ...go, kinds: ["package"], inferred_kinds: [] })).toBe(false);
    const k = go.inferred_kinds[0];
    if (k === undefined) throw new Error("no inferred kind");
    expect(inferredKindTitle(k)).toContain("EA-6: Nothing outside the repository changes the program's arguments");
    expect(inferredKindTitle(k)).toContain("Not part of the fact kinds or counts.");
  });
});
