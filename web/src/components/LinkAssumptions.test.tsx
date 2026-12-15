import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { assumptionWord, LinkAssumptions } from "@/components/LinkAssumptions";

describe("LinkAssumptions", () => {
  it("names a user-declared wrapper's assumption with its text (ADR 0097)", () => {
    const text = "graphvein.yaml declares fetchData (web/utils/apis.ts) an HTTP client wrapper (clients.wrappers): the source does not prove it sends this request";
    expect(assumptionWord({ id: "user_declared_wrapper", text })).toBe("declared wrapper");
    expect(assumptionWord({ id: "UP-V1", text: "x" })).toBe("UP-V1");
    render(<LinkAssumptions list={[{ id: "user_declared_wrapper", text }]} />);
    const abbr = screen.getByText("declared wrapper");
    expect(abbr.getAttribute("title")).toBe(text);
    // Row HR-36: a declaration links to its question, to change or remove it.
    expect(screen.getByTestId("link-assumptions").textContent).toBe("assumes declared wrapper change or remove");
    expect(screen.getByTestId("declared-change").getAttribute("href")).toBe("#/unread");
  });
  it("names a versioned documentation copy's assumption (T096 D)", () => {
    const text = "this call is in the documentation copy docs/versioned_docs/version-1.9.0 for version 1.9.0 (Docusaurus versioned docs): it is matched against today's routes, which that version's server may not have had";
    expect(assumptionWord({ id: "versioned_docs", text })).toBe("versioned docs");
    render(<LinkAssumptions list={[{ id: "versioned_docs", text }]} />);
    expect(screen.getByText("versioned docs").getAttribute("title")).toBe(text);
  });
  it("names an inferred CLI command's or MCP tool's assumption by its plain label, the full text in the tooltip (T104 tiers)", () => {
    const text = "The committed program starts: its own startup code and the library's checks at startup run without error.";
    expect(assumptionWord({ id: "EA-3", text })).toBe("startup checks pass");
    expect(assumptionWord({ id: "EA-9", text: "x" })).toBe("EA-9");
    render(<LinkAssumptions list={[{ id: "EA-3", text }]} />);
    expect(screen.getByText("startup checks pass").getAttribute("title")).toBe(text);
  });
});
