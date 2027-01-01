import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";

import { parseArchitecture } from "@/api/architecture";
import { LabelProvider } from "@/hooks/useLabels";
import type { StatusView } from "@/hooks/useStatus";
import { ElkClient, type WorkerLike } from "@/sections/api/flow/elk";
import { ArchitectureSection } from "@/sections/architecture/ArchitectureSection";
import { RAISED_LINE_Z } from "@/sections/architecture/Line";
import { parseArchParams } from "@/sections/architecture/params";
import { fakeArchClient } from "@/test/architectureFixtures";

const workerModule = (await import("elkjs/lib/elk-worker.js")) as unknown as { default: { Worker: new () => Omit<WorkerLike, "terminate"> } };
const elk = new ElkClient(() => {
  const w = new workerModule.default.Worker() as WorkerLike;
  w.terminate = () => undefined;
  return w;
});

beforeAll(() => {
  // jsdom does no layout. React Flow measures nodes (offsetWidth/Height,
  // through a ResizeObserver) before it draws lines, and reads the
  // viewport transform through DOMMatrixReadOnly; the same stand-ins as
  // the Flow tab's test, for this file only.
  class Observer {
    private readonly cb: ResizeObserverCallback;
    constructor(cb: ResizeObserverCallback) {
      this.cb = cb;
    }
    observe(target: Element): void {
      const entry = { target, contentRect: { width: 1200, height: 700 } } as unknown as ResizeObserverEntry;
      this.cb([entry], this);
    }
    unobserve(): void {
      // Nothing is held.
    }
    disconnect(): void {
      // Nothing is held.
    }
  }
  Object.defineProperty(globalThis, "ResizeObserver", { value: Observer, configurable: true });
  Object.defineProperties(HTMLElement.prototype, {
    offsetHeight: {
      configurable: true,
      get(this: HTMLElement) {
        return Number.parseFloat(this.style.height) || 1;
      },
    },
    offsetWidth: {
      configurable: true,
      get(this: HTMLElement) {
        return Number.parseFloat(this.style.width) || 1;
      },
    },
  });
  if (!("DOMMatrixReadOnly" in window)) {
    class Matrix {
      m22 = 1;
    }
    Object.defineProperty(window, "DOMMatrixReadOnly", { value: Matrix, configurable: true });
  }
});

/** The address of a chain that starts at a function, not at a component. */
const START = "route:api/items.py#GET%20%2Fitems";

const SLOW = { timeout: 8000 };

const LOADING: StatusView = { kind: "loading" };

function setHash(h: string) {
  window.history.replaceState(null, "", h);
}

function renderSection(name: "components" | "synthetic" | "entry" | "entry-inferred", style?: "technical") {
  const requests: string[] = [];
  const ui = <ArchitectureSection status={LOADING} client={fakeArchClient(name, requests, name === "components" ? "components-all" : name)} elk={elk} />;
  render(style === undefined ? ui : <LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: style, error: null })}>{ui}</LabelProvider>);
  return requests;
}

describe("ArchitectureSection", { timeout: 20_000 }, () => {
  beforeEach(() => {
    try {
      localStorage.clear();
    } catch {
      // storage blocked: the label default applies
    }
    setHash("#/architecture");
  });

  const box = (id: string) => document.querySelector<HTMLElement>(`[data-box="${id}"]`);
  const drawn = async (id: string) => {
    await waitFor(() => {
      expect(box(id)).not.toBeNull();
    }, SLOW);
    const el = box(id);
    if (el === null) throw new Error(id);
    return el;
  };

  it("draws the layers with the role of each component", async () => {
    const requests = renderSection("components");
    const api = await drawn("c:api");
    expect(requests).toEqual(["overview production"]);
    expect(api.getAttribute("aria-label")).toMatch(/^api, Server, \d+ routes?/);
    // No fact says what web is: one call never makes it a client.
    expect((await drawn("c:web")).dataset["role"]).toBe("unknown");
    expect(screen.getByTestId("arch-crumbs").textContent).toContain("L1Architecture");
    expect(screen.getByTestId("layer-view").getAttribute("data-view")).toBe("components");
    // Documentation is off the map until its switch is on.
    expect(box("c:docs")).toBeNull();
    // A package is an entry with its dependents.
    expect(box("c:shared")).not.toBeNull();
    // The old map and its hidden note are gone.
    expect(screen.queryByTestId("arch-map")).toBeNull();
    expect(screen.queryByTestId("hidden-note")).toBeNull();
  });

  it("selects a package: who uses it, without a request for its chain, and moves nothing", async () => {
    const requests = renderSection("components");
    const entry = await drawn("c:shared");
    const places = () => [...document.querySelectorAll<HTMLElement>("[data-box]")].map((e) => [e.dataset["box"], e.style.left, e.style.top, e.style.width, e.style.height].join(" "));
    const before = places();
    fireEvent.click(entry);
    const panel = await screen.findByTestId("layer-panel", {}, SLOW);
    expect(within(panel).getByTestId("layer-steps").textContent).toContain("web");
    expect(panel.textContent).not.toMatch(/unused/i);
    expect(parseArchParams(window.location.hash).node).toBe("c:shared");
    expect(requests.some((r) => r.startsWith("chain shared"))).toBe(false);
    expect(places()).toEqual(before);
    // Esc closes it.
    fireEvent.keyDown(window, { key: "Escape" });
    expect(parseArchParams(window.location.hash).node).toBeNull();
    await waitFor(() => {
      expect(screen.queryByTestId("layer-panel")).toBeNull();
    });
  });

  it("shows tests with the all scope and leaves packages out with their switch", async () => {
    const requests = renderSection("components");
    await drawn("c:shared");
    fireEvent.click(screen.getByRole("button", { name: /^Tests/ }));
    expect(parseArchParams(window.location.hash).show).toMatchObject({ tests: true, libraries: true });
    await waitFor(() => {
      expect(requests).toContain("overview all");
    }, SLOW);
    await drawn("c:e2e");
    fireEvent.click(screen.getByRole("button", { name: /^Packages/ }));
    expect(window.location.hash).toContain("nolibraries");
    await waitFor(() => {
      expect(box("c:shared")).toBeNull();
    }, SLOW);
  });

  it("selects a link by its number: protocol, login, TLS and evidence", async () => {
    renderSection("synthetic");
    await drawn("c:app");
    const count = await waitFor(() => {
      const c = document.querySelector<HTMLElement>("[data-count][data-kind='ipc'], .gvl-k-ipc[data-count]") ?? [...document.querySelectorAll<HTMLElement>("[data-count]")].find((e) => /IPC/.test(e.getAttribute("aria-label") ?? "")) ?? null;
      if (c === null) throw new Error([...document.querySelectorAll("[data-count]")].map((e) => e.outerHTML.slice(0, 200)).join("\n"));
      return c;
    }, SLOW);
    fireEvent.click(count);
    const panel = await screen.findByTestId("layer-panel", {}, SLOW);
    expect(panel.getAttribute("data-kind")).toBe("link");
    expect(panel.textContent).toContain("Tauri IPC");
    expect(within(panel).getByTestId("evidence").children.length).toBeGreaterThan(0);
  });

  it("opens addresses written before the layered map: a package and a link", async () => {
    setHash("#/architecture?node=lib%3Ashared");
    renderSection("components");
    expect((await screen.findByTestId("layer-panel", {}, SLOW)).textContent).toContain("shared");
    cleanup();
    setHash("#/architecture?edge=e%3Ac%3Aapp%7Cc%3Aui");
    renderSection("synthetic");
    expect((await screen.findByTestId("layer-panel", {}, SLOW)).getAttribute("data-kind")).toBe("link");
  });

  it("shows a deployment file as a marker, and a Compose service as its own card", async () => {
    renderSection("synthetic");
    const svc = await drawn("c:svc");
    expect(svc.querySelector('[data-mark="deploy"]')?.getAttribute("aria-label")).toContain("svc/Dockerfile");
    // Row CR-D2: started from an image, no folder in the repository.
    expect((await drawn("service:docs")).dataset["role"]).toBe("database");
    expect((await drawn("service:proxy")).dataset["role"]).toBe("gateway");
  });

  it("opens a component in place with its rows and selects a row", async () => {
    renderSection("components");
    await drawn("c:crates/app");
    fireEvent.click(screen.getByRole("button", { name: "Open app in place" }));
    expect(parseArchParams(window.location.hash).expanded).toBe("crates/app");
    const drawer = await screen.findByTestId("layer-drawer", {}, SLOW);
    const row = await waitFor(() => {
      const r = drawer.querySelector<HTMLElement>('[data-arch-row]');
      if (r === null) throw new Error(drawer.outerHTML.slice(0, 1500));
      return r;
    }, SLOW);
    fireEvent.click(row);
    expect(parseArchParams(window.location.hash).item).toBe(row.getAttribute("data-arch-row"));
  });

  it("answers the keys: + zooms, 0 fits the map, Enter selects", async () => {
    renderSection("components");
    const api = await drawn("c:api");
    const percent = () => Number.parseInt(screen.getByTestId("layer-percent").textContent, 10);
    const fit = percent();
    const map = screen.getByTestId("layer-map");
    fireEvent.keyDown(map, { key: "+" });
    await waitFor(() => {
      expect(percent()).toBeGreaterThan(fit);
    });
    fireEvent.keyDown(map, { key: "0" });
    await waitFor(() => {
      expect(percent()).toBe(fit);
    });
    fireEvent.keyDown(api, { key: "Enter" });
    expect(parseArchParams(window.location.hash).node).toBe("c:api");
  });

  it("lists every link in the Links tab with the Not proven list", async () => {
    setHash("#/architecture?tab=links");
    renderSection("synthetic");
    const tab = await screen.findByTestId("links-tab", {}, SLOW);
    // Six links, the server action link of TOP-2 of 2026-11-18 (CE7) and
    // the Compose service pay's link (CM-S1), and the remote procedure link
    // (CE10).
    expect(within(tab).getAllByTestId("link-row")).toHaveLength(9);
    // 12 entries, and the database docs and the gateway proxy on the map (row
    // CR-D2): the 5 compose services and the unmapped ingress fold into
    // one collapsed group; db and cache, whose images AE2 ties to database
    // cards, are noted, not listed (AG-C2 fix (a)).
    // Closed at rest: the heading says how many there are.
    const section = within(tab).getByTestId("not-proven-section");
    expect(section.textContent).toBe("Not proven · 12");
    fireEvent.click(within(section).getByRole("button"));
    const list = within(section).getByTestId("not-proven");
    expect(list.children.length).toBe(8);
    const group = within(list).getByTestId("deploy-group");
    expect(group.textContent).toContain("Deploy services not tied to a component (5)");
    expect(within(group).queryByTestId("deploy-group-entries")).toBeNull();
    fireEvent.click(within(group).getByRole("button"));
    expect(within(group).getByTestId("deploy-group-entries").children).toHaveLength(5);
    expect(within(group).getByTestId("deploy-tied").textContent).toMatch(/cache \(deploy\/compose\.yml\).*db \(deploy\/compose\.yml\)/);
    // fix (c): the database card's name, not its raw identity.
    expect(list.textContent).not.toContain("database:");
    expect(list.textContent).toContain("svc may also use sql schema (db): 1 code site not bound to a table");
    fireEvent.click(within(tab).getByRole("button", { name: "Has unknown" }));
    expect(within(tab).getAllByTestId("link-row").length).toBeGreaterThan(0);
  });

  it("draws the chain of a function in place, numbered, with its evidence on top of the inspector", async () => {
    setHash(`#/architecture?chain=${encodeURIComponent(START)}`);
    const requests = renderSection("components");
    const bar = await screen.findByTestId("chain-bar", {}, SLOW);
    await waitFor(() => {
      expect(bar.textContent).toContain("Chain of GET /items · 8 steps");
    }, SLOW);
    expect(requests).toContain(`chain ${START} both`);
    const panel = screen.getByTestId("chain-panel");
    const steps = within(panel).getByTestId("chain-steps");
    expect([...steps.querySelectorAll("[data-step]")].map((e) => e.getAttribute("data-step"))).toEqual(["1", "2", "3", "4", "5", "6", "7", "8"]);
    // Selecting a member here selects it on the map too (the hash).
    act(() => {
      within(steps).getAllByRole("button", { pressed: false })[1]?.click();
    });
    expect(parseArchParams(window.location.hash).at).not.toBeNull();
    // Esc clears the chain.
    fireEvent.keyDown(window, { key: "Escape" });
    expect(parseArchParams(window.location.hash).chain).toBeNull();
  });

  it("a chain line chip is the hit target where it is drawn, above its line", async () => {
    // The chain of a route across two cards and a database (chain.test.ts's
    // chainsynth): its lines between cards carry chips.
    const comp = (id: string) => ({ id, directory: id, name: id, state: "read", visibility: "shown", hidden_by: null, kinds: ["server"], manifests: [], markers: [], rows: [] });
    const synth = parseArchitecture({
      api_version: 0,
      repository: "chainsynth",
      index: null,
      components: [comp("api"), comp("ui")],
      links: [],
      databases: [{ id: "database:models", set: "models", tool: "sqlmodel", tables: 1, engine: null, evidence: [], accessors: [] }],
      stubs: [],
      ghosts: [],
      documents: [],
      not_proven: [],
    });
    const route = "route:api/items.py#GET%20%2Fitems";
    setHash(`#/architecture?chain=${encodeURIComponent(route)}`);
    render(<ArchitectureSection status={LOADING} client={{ ...fakeArchClient("components"), overview: () => Promise.resolve(synth) }} elk={elk} />);
    await waitFor(() => {
      expect(document.querySelector("[data-arch-chain-chip]")).not.toBeNull();
    }, SLOW);
    for (const chip of document.querySelectorAll<HTMLElement>("[data-arch-chain-chip]")) {
      // The label layer has pointer-events: none; without its own value the
      // chip lets its line's wide interaction path under it take the pointer.
      expect(chip.style.pointerEvents).toBe("all");
      expect(Number(chip.style.zIndex)).toBeGreaterThan(RAISED_LINE_Z);
    }
  });

  it("the chain's depth switch (T042): repository default, a remembered choice, the link's depth", async () => {
    setHash(`#/architecture?chain=${encodeURIComponent(START)}`);
    const requests: string[] = [];
    const ui = <ArchitectureSection status={LOADING} client={fakeArchClient("components", requests, "components-all")} elk={elk} />;
    const first = render(<LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: null, impact_depth: null, chain_depth: 8, error: null })}>{ui}</LabelProvider>);
    const sw = await screen.findByTestId("chain-depth", {}, SLOW);
    const group = within(sw).getByRole("radiogroup", { name: "Depth" });
    expect(within(group).getAllByRole("radio").length).toBe(10);
    await waitFor(() => {
      expect(within(group).getByRole("radio", { name: "8" }).getAttribute("aria-checked")).toBe("true");
    }, SLOW);
    expect(requests.filter((r) => r.startsWith("chain-depth"))).toEqual([`chain-depth ${START} 8`]);
    expect(within(sw).getByText("Depth").getAttribute("title")).toContain("ui.chain_depth");
    act(() => {
      within(group).getByRole("radio", { name: "10" }).click();
    });
    await waitFor(() => {
      expect(requests).toContain(`chain-depth ${START} 10`);
    }, SLOW);
    expect(localStorage.getItem("graphvein.chain-depth.v1")).toBe("10");
    expect(parseArchParams(window.location.hash).depth).toBe(10);
    first.unmount();
    // The remembered choice wins over the repository default.
    setHash(`#/architecture?chain=${encodeURIComponent(START)}`);
    requests.length = 0;
    const second = render(<LabelProvider fetcher={() => Promise.resolve({ api_version: 0, labels: null, impact_depth: null, chain_depth: 8, error: null })}>{ui}</LabelProvider>);
    await waitFor(() => {
      expect(requests).toContain(`chain-depth ${START} 10`);
    }, SLOW);
    second.unmount();
    // A link's depth wins for the page and is not stored.
    setHash(`#/architecture?chain=${encodeURIComponent(START)}&depth=2`);
    requests.length = 0;
    render(ui);
    await waitFor(() => {
      expect(requests.filter((r) => r.startsWith("chain-depth"))).toEqual([`chain-depth ${START} 2`]);
    }, SLOW);
    expect(localStorage.getItem("graphvein.chain-depth.v1")).toBe("10");
  });

  it("without a repository default or a choice the chain walks 6 steps", async () => {
    setHash(`#/architecture?chain=${encodeURIComponent(START)}`);
    const requests = renderSection("components");
    await waitFor(() => {
      expect(requests).toContain(`chain-depth ${START} 6`);
    }, SLOW);
  });

  it("a selected component's links open in the Links tab, filtered to its steps", async () => {
    renderSection("components");
    fireEvent.click(await drawn("c:web"));
    const panel = await screen.findByTestId("layer-panel", {}, SLOW);
    fireEvent.click(within(panel).getByRole("button", { name: "Links" }));
    const tab = await screen.findByTestId("links-tab", {}, SLOW);
    expect(within(tab).getByTestId("links-chain-filter").textContent).toContain("web");
    const rows = within(tab).getAllByTestId("link-row");
    expect(rows.length).toBeGreaterThan(0);
    for (const r of rows) expect(r.getAttribute("data-link")).toMatch(/web/);
    expect(within(tab).getByTestId("export-open").getAttribute("aria-label")).toBe("Export links");
  });

  it("adds the contract rows in the technical style", async () => {
    setHash("#/architecture?tab=links");
    renderSection("synthetic", "technical");
    const tab = await screen.findByTestId("links-tab", {}, SLOW);
    await waitFor(() => {
      expect(tab.textContent).toContain("[AP1]");
    }, SLOW);
    expect(tab.textContent).toContain("http CE1");
  });
});
