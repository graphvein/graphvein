// What the map before ADR 0156 said about a component, a database, a link and
// the whole graph stands on the layered map too: on the card, in a tooltip or
// in the panel.
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";

import type { ArchitectureResponse } from "@/api/architecture";
import { ArchitectureSection } from "@/sections/architecture/ArchitectureSection";
import { archGolden, fakeArchClient, projectArchGolden } from "@/test/architectureFixtures";

const SLOW = { timeout: 8000 };

beforeAll(() => {
  class Observer {
    constructor(private readonly cb: ResizeObserverCallback) {}
    observe(target: Element): void {
      this.cb([{ target, contentRect: { width: 1200, height: 700 } } as unknown as ResizeObserverEntry], this);
    }
    unobserve(): void {
      // Nothing is held.
    }
    disconnect(): void {
      // Nothing is held.
    }
  }
  Object.defineProperty(globalThis, "ResizeObserver", { value: Observer, configurable: true });
});

/** open draws an answer at an address and gives the panel with every section
 * open. */
async function open(data: ArchitectureResponse, query: string): Promise<HTMLElement> {
  window.history.replaceState(null, "", `#/architecture${query}`);
  render(<ArchitectureSection status={{ kind: "loading" }} client={{ ...fakeArchClient("components"), overview: () => Promise.resolve(data) }} />);
  const panel = await screen.findByTestId("layer-panel", {}, SLOW);
  for (const b of panel.querySelectorAll<HTMLElement>('button[aria-expanded="false"]')) fireEvent.click(b);
  return panel;
}

/** tips are the marker texts of a card, or the tooltip of an entry. */
const tips = (id: string) => (document.querySelector(`[data-box="${id}"]`)?.getAttribute("data-tip") ?? "") + [...(document.querySelector(`[data-box="${id}"]`)?.querySelectorAll("[data-mark]") ?? [])].map((e) => `${e.getAttribute("data-mark") ?? ""}: ${e.getAttribute("aria-label") ?? ""}`).join("\n");

describe("the details of the map", { timeout: 20_000 }, () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("a component: counts, role with evidence, manifests, deployment with its assumption, ingress, links", async () => {
    const panel = await open(archGolden("synthetic"), "?node=c%3Asvc");
    expect(tips("c:svc")).toContain("deploy: ");
    expect(panel.textContent).toContain("Serves");
    const markers = within(panel).getAllByTestId("marker").map((e) => e.textContent);
    expect(markers.join("\n")).toContain("svc/Dockerfile");
    expect(markers.join("\n")).toContain("is combined with deploy/compose.yml");
    expect(panel.textContent).toContain("Routes");
    expect(within(panel).getAllByRole("button", { name: /^Links/ }).length).toBeGreaterThan(1);
  });

  it("an ingress keeps its router settings as written", async () => {
    const data = archGolden("synthetic");
    const c = data.components.find((x) => x.ingress.length > 0);
    if (c === undefined) throw new Error("fixture");
    const panel = await open(data, `?node=${encodeURIComponent(`c:${c.id}`)}`);
    expect(within(panel).getAllByTestId("ingress")[0]?.textContent).toMatch(/TLS/);
    expect(tips(`c:${c.id}`)).toContain("tls: ");
  });

  it("a manifest that was not read says why", async () => {
    const data = archGolden("components");
    const c = data.components.find((x) => x.state === "unread");
    if (c === undefined) throw new Error("fixture");
    const panel = await open(data, `?node=${encodeURIComponent(`c:${c.id}`)}`);
    const reason = c.manifests.find((m) => m.unread !== null)?.unread ?? "";
    expect(reason).not.toBe("");
    expect(panel.textContent).toContain(reason);
  });

  it("inferred commands keep their assumptions and evidence and stay out of the counts", async () => {
    const panel = await open(archGolden("entry-inferred"), "?node=c%3Ago");
    expect(panel.textContent).toContain("2 commands, all inferred");
    expect(panel.textContent).toMatch(/Evidence: .+ Not part of the counts\./);
    expect(panel.textContent).toContain("The committed program starts");
  });

  it("a database: tables, engine and who uses it, with the uses not tied to a table", async () => {
    const data = archGolden("synthetic");
    const d = data.databases.find((x) => x.accessors.some((a) => a.may_also_use > 0));
    if (d === undefined) throw new Error("fixture");
    const panel = await open(data, `?node=${encodeURIComponent(d.id)}`);
    expect(panel.textContent).toContain("Tables");
    expect(within(panel).getByTestId("cell-Engine").textContent).toContain(d.engine.value);
    expect(panel.textContent).toMatch(/may also use/i);
  });

  it("calls across repositories: the marker, the other repository and the assumption", async () => {
    const data = projectArchGolden("frontend-overview");
    const across = data.project?.across.find((a) => a.linked_across > 0);
    if (across === undefined) throw new Error("fixture");
    const panel = await open(data, `?node=${encodeURIComponent(`c:${across.component}`)}`);
    expect(tips(`c:${across.component}`)).toMatch(/calls? linked to /);
    expect(panel.textContent).toContain("Without the project");
    const other = data.project?.members[0];
    expect(document.querySelector(`[data-box="${other?.id ?? ""}"]`)?.getAttribute("data-role")).toBe("repository");
  });

  it("a stale link says why it is older", async () => {
    const data = projectArchGolden("frontend-overview");
    for (const l of data.links) l.stale_reasons = ["backend was indexed again after the link pass"];
    const id = data.links[0]?.id ?? "";
    const panel = await open(data, `?edge=${encodeURIComponent(id)}`);
    expect(panel.textContent).toContain("indexed again after the link pass");
  });

  it("the whole map: what is not linked, not read and not drawn stands in the panel of the bar", async () => {
    window.history.replaceState(null, "", "#/architecture");
    render(<ArchitectureSection status={{ kind: "loading" }} client={fakeArchClient("synthetic")} />);
    const bar = await screen.findByTestId("layer-bar", {}, SLOW);
    fireEvent.click(within(bar).getByText(/component/));
    const panel = await screen.findByTestId("layer-panel", {}, SLOW);
    for (const t of ["Components", "Links", "Calls not linked", "Not drawn"]) expect(panel.textContent).toContain(t);
  });

  it("an older index says once how many roles need a new one", async () => {
    const data = archGolden("components");
    for (const c of data.components.slice(0, 3)) c.role = { ...c.role, id: "unknown", label: "Role not known", row: "CR-UO", evidence: ["Index again to see the role"] };
    window.history.replaceState(null, "", "#/architecture");
    render(<ArchitectureSection status={{ kind: "loading" }} client={{ ...fakeArchClient("components"), overview: () => Promise.resolve(data) }} />);
    expect((await screen.findByTestId("layer-bar", {}, SLOW)).textContent).toContain("Index again to see 3 roles");
  });

  it("files that failed to parse keep their notice", async () => {
    window.history.replaceState(null, "", "#/architecture");
    render(<ArchitectureSection status={{ kind: "loading" }} client={{ ...fakeArchClient("components"), overview: () => Promise.resolve({ ...archGolden("components"), parse_failed: 3 }) }} />);
    expect((await screen.findAllByText(/3 files/, {}, SLOW)).length).toBeGreaterThan(0);
  });
});
