// What was found and not read (ADR 0147): the server's lines, each on the
// pages it names, one sentence for one kind and a closed line for several.
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { parseNotRead, type FrameworksNotRead } from "@/api/architecture";
import { NotReadNote, notReadLines, notReadSummary, type NotReadPlace } from "@/components/NotReadLine";
import apiSource from "@/sections/api/ApiSection.tsx?raw";
import architectureSource from "@/sections/architecture/ArchitectureSection.tsx?raw";
import overviewSource from "@/sections/overview/OverviewSection.tsx?raw";
import schemaSource from "@/sections/schema/SchemaSection.tsx?raw";
import servlets from "../../../internal/server/testdata/servlets-not-read.golden.json";
import golden from "../../../internal/server/testdata/architecture-frameworks-not-read.golden.json";

const production = parseNotRead(structuredClone(golden.production), "production");
const code = parseNotRead(structuredClone(servlets.production), "servlets");

const ids = (n: FrameworksNotRead, place: NotReadPlace) => notReadLines(n, place).map((l) => l.id);

beforeEach(() => {
  window.localStorage.clear();
});

describe("NotReadNote", () => {
  it("shows each kind on the pages the server names, and all of them on Architecture and the Overview", () => {
    expect(ids(production, "architecture")).toEqual(production.lines.map((l) => l.id));
    expect([...ids(production, "overview"), ...ids(production, "overview-data")].sort()).toEqual(production.lines.map((l) => l.id).sort());
    expect(ids(production, "api")).toEqual(["http_routes", "rpc"]);
    expect(ids(production, "schema")).toEqual(["orm"]);
  });

  it("says one kind in one sentence, in the server's words", () => {
    render(<NotReadNote value={code} place="api" />);
    expect(screen.getByTestId("not-read-api").textContent).toBe("Found, not read: Servlets (4 files), JSP pages (2 files). Their routes are not listed.");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that an older index names no unread library, where one is missed", () => {
    const old = { ...production, known: false, reason: "before_pass", lines: [], frameworks: [] };
    const text = "An older version of Graphvein made this index, so it doesn't say which libraries aren't read. Re-index to see them.";
    for (const place of ["api", "schema", "overview-data"] as const) {
      const view = render(<NotReadNote value={old} place={place} />);
      expect(view.container.textContent).toBe(text);
      view.unmount();
    }
    expect(render(<NotReadNote value={old} place="architecture" />).container.textContent).toBe("");
    expect(render(<NotReadNote value={{ ...old, reason: "external_indexer" }} place="api" />).container.textContent).toBe("");
  });

  it("keeps the generated clients that are missing open on the API page", () => {
    const line = { id: "generated_clients", title: "Generated clients", text: "The client that orval generates in web/src/api isn't in the repository.", means: "Its calls are missing.", names: ["web/src/api"], files: 1, pages: ["api"] };
    const view = render(<NotReadNote value={{ ...production, lines: [line, ...production.lines] }} place="api" />);
    expect(view.container.querySelector('p[data-line="generated_clients"]')?.textContent).toBe(`${line.text} ${line.means}`);
    expect(screen.getByRole("button").textContent).not.toContain("web/src/api");
  });

  it("closes several kinds to one line of names, opens to a sentence each, and remembers it", () => {
    const view = render(<NotReadNote value={production} place="api" />);
    const button = screen.getByRole("button");
    expect(button.getAttribute("aria-expanded")).toBe("false");
    expect(button.textContent).toMatch(/^Found, not read: (.+, ){4}.+ and \d+ more$/);
    expect(view.container.querySelectorAll("li")).toHaveLength(0);
    fireEvent.click(button);
    for (const l of notReadLines(production, "api")) {
      expect(view.container.querySelector(`[data-line="${l.id}"]`)?.textContent).toBe(`${l.title}: ${l.text.replace("Found, not read: ", "")} ${l.means}`);
    }
    view.unmount();
    render(<NotReadNote value={production} place="api" />);
    expect(screen.getByRole("button").getAttribute("aria-expanded")).toBe("true");
  });

  it("keeps the routes behind the project's own router open where routes are listed", () => {
    const line = { id: "own_routers", title: "Custom routers", text: "web/router.go registers routes for 120 calls in 14 files.", means: "They are not listed.", names: ["web/router.go"], files: 14, pages: ["api"] };
    const value = { ...production, lines: [line, ...production.lines] };
    const api = render(<NotReadNote value={value} place="api" />);
    expect(api.container.querySelector('p[data-line="own_routers"]')?.textContent).toBe("web/router.go registers routes for 120 calls in 14 files. They are not listed.");
    expect(screen.getByRole("button").textContent).not.toContain("web/router.go");
    api.unmount();
    const map = render(<NotReadNote value={value} place="architecture" />);
    expect(map.container.querySelector("p")).toBeNull();
    fireEvent.click(screen.getByRole("button"));
    expect(map.container.querySelector('[data-line="own_routers"]')).not.toBeNull();
  });

  it("names every one when only one more would be left", () => {
    const line = (names: string[]) => ({ id: "x", title: "X", text: "", means: "", names, files: 0, pages: [] });
    expect(notReadSummary([line(["a", "b", "c", "d", "e", "f"])])).toBe("Found, not read: a, b, c, d, e, f");
    expect(notReadSummary([{ ...line(["Effect"]), parts: ["Effect: 6 commands"] }, { ...line(["Effect", "Electron"]), parts: ["Effect: 4 tools"] }])).toBe("Found, not read: Effect (6 commands, 4 tools), Electron");
    expect(notReadSummary([line(["a", "b", "c"]), line(["c", "d", "e", "f", "g"])])).toBe("Found, not read: a, b, c, d, e and 2 more");
  });

  it("shows nothing when the list is not known, absent or empty", () => {
    expect(ids({ ...production, known: false }, "architecture")).toEqual([]);
    expect(notReadLines(undefined, "api")).toEqual([]);
    expect(parseNotRead(undefined, "x")).toEqual({ known: false, reason: "not_served", frameworks: [], lines: [] });
    expect(parseNotRead({ known: false, reason: "external_indexer", frameworks: golden.production.frameworks, lines: golden.production.lines }, "x").lines).toEqual([]);
    const { container } = render(<NotReadNote value={null} place="api" />);
    expect(container.innerHTML).toBe("");
  });

  it("stands on every page whose list it completes", () => {
    expect(apiSource).toContain('place="api"');
    expect(schemaSource).toContain('place="schema"');
    expect(architectureSource).toContain('place="architecture"');
    expect(overviewSource).toContain('place="overview"');
    expect(overviewSource).toContain('place="overview-data"');
  });
});
