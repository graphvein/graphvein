// The map of a large repository (T145): blocks, groups, texts and the
// choice of a layout. ELK is replaced by a grid.
import type { ElkNode } from "elkjs/lib/elk-api";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ArchitectureResponse } from "@/api/architecture";
import { ElkClient, ElkTimeoutError, type WorkerLike } from "@/sections/api/flow/elk";
import { chooseLayout, type LayoutRunner } from "@/sections/architecture/chooseLayout";
import { cardName, detailAt, LARGE_CARDS, largeMap, librariesUsed, libraryBand, mapText, nameLines } from "@/sections/architecture/large";
import { buildMap, DEFAULT_SHOW, focusOf, type MapModel } from "@/sections/architecture/model";
import { failureText } from "@/sections/architecture/MapView";
import { archGolden } from "@/test/architectureFixtures";
import hitboxGraph from "@/test/hitboxGraph.json";

const workerModule = (await import("elkjs/lib/elk-worker.js")) as unknown as { default: { Worker: new () => Omit<WorkerLike, "terminate"> } };

function realClient(): ElkClient {
  return new ElkClient(() => {
    const w = new workerModule.default.Worker() as WorkerLike;
    w.terminate = () => undefined;
    return w;
  });
}

/** A repository of 16 cards: app calls lib-a's neighbours and three hosts,
 * worker one host; the rest have no line. */
function big(): ArchitectureResponse {
  const base = archGolden("components");
  const [first] = base.components;
  if (first === undefined) throw new Error("fixture changed");
  const component = (id: string, visibility = "card") => ({ ...first, id, directory: id, name: `@acme/${id}`, visibility, hidden_by: null, kinds: ["package"], inferred_kinds: [], markers: [], ingress: [] });
  const [link] = base.links;
  if (link === undefined) throw new Error("fixture changed");
  const system = (host: string, callers: string[]) => ({ id: `ext:${host}`, host, calls: callers.length, facts: callers.length, inferred: 0, declared: 0, row: "CE9", callers: callers.map((c) => ({ component: c, calls: 1, facts: 1, inferred: 0, weakest: 1 })) });
  return {
    ...base,
    components: ["app", "worker", "alone-with-a-long-name", "tool", "p5", "p6", "p7", "p8", "p9", "p10", "p11"].map((id) => component(id)).concat(component("shared", "folded"), component("unused", "folded")),
    databases: [],
    links: [
      { ...link, id: "l1", source: "app", target: "worker", family: "http" },
      { ...link, id: "l2", source: "tool", target: "shared", family: "in_process" },
    ],
    external_systems: [system("a.example.com", ["app"]), system("b.example.com", ["app"]), system("c.example.com", ["app", "worker"]), system("d.example.com", [])],
    not_proven: [],
  };
}

const whole = () => buildMap(big(), DEFAULT_SHOW, null);
const node = (m: MapModel, id: string) => m.nodes.find((n) => n.id === id);

const grid = {
  layout: vi.fn((g: ElkNode): Promise<ElkNode> => {
    const children = (g.children ?? []).map((c, i) => ({ ...c, x: (i % 4) * 400, y: Math.floor(i / 4) * 300 }));
    const at = new Map(children.map((c) => [c.id, c]));
    const edges = (g.edges ?? []).map((e) => {
      const p = (id: string | undefined) => ({ x: at.get(id ?? "")?.x ?? 0, y: at.get(id ?? "")?.y ?? 0 });
      return { ...e, sections: [{ id: e.id, startPoint: p(e.sources[0]), endPoint: p(e.targets[0]) }] };
    });
    return Promise.resolve({ ...g, children, edges });
  }),
};

beforeEach(() => {
  window.localStorage.clear();
  grid.layout.mockClear();
});

describe("a large map", () => {
  it("leaves a map of few cards as it is", () => {
    const m = buildMap(archGolden("components"), DEFAULT_SHOW, null);
    expect(m.cards).toBeLessThanOrEqual(LARGE_CARDS);
    expect(largeMap(m, false)).toBe(m);
  });

  it("groups external systems by the components that call them, one line per component and block", () => {
    const m = largeMap(whole(), false);
    const blocks = m.nodes.flatMap((n) => (n.type === "extblock" ? [n.members.map((x) => x.host)] : []));
    expect(blocks).toEqual([["a.example.com", "b.example.com"], ["c.example.com"], ["d.example.com"]]);
    const lines = m.edges.filter((e) => e.type === "external").map((e) => [e.source, e.hosts, e.external?.calls]);
    expect(lines).toEqual([
      ["c:app", ["ext:a.example.com", "ext:b.example.com"], 2],
      ["c:app", ["ext:c.example.com"], 1],
      ["c:worker", ["ext:c.example.com"], 1],
    ]);
  });

  it("says why a card has no line: linked to nothing, to libraries only, or called by hidden parts", () => {
    const groups = largeMap(whole(), false).nodes.flatMap((n) => (n.type === "loose" ? [[n.title, n.members] as const] : []));
    expect(groups.map(([t]) => t)).toEqual(["Not linked to other parts", "Linked to libraries only", "Called by hidden parts only"]);
    expect(groups[1]?.[1]).toEqual(["c:tool"]);
    expect(groups[0]?.[1]).not.toContain("c:app");
  });

  it("draws the libraries only while they are open, and still counts them", () => {
    const m = whole();
    expect(libraryBand(m)?.libraries).toBe(2);
    expect(librariesUsed(big())).toBe(1);
    expect(node(largeMap(m, false), "band")).toBeUndefined();
    const open = largeMap(m, true);
    expect(node(open, "band")).toBeDefined();
    expect(open.edges.some((e) => e.band === "card")).toBe(true);
  });

  it("lights the callers of a selected system and the systems of a selected part", () => {
    const m = largeMap(whole(), false);
    expect([...(focusOf(m, { node: "ext:c.example.com", edge: null })?.nodes ?? [])]).toEqual(expect.arrayContaining(["c:app", "c:worker"]));
    expect([...(focusOf(m, { node: "c:app", edge: null })?.nodes ?? [])]).toEqual(expect.arrayContaining(["ext:a.example.com", "ext:c.example.com"]));
  });
});

describe("texts", () => {
  it("shortens a scoped name and breaks a long one at its joints", () => {
    expect(cardName("@acme/data-provider")).toBe("data-provider");
    expect(nameLines("alone-with-a-long-name", 200, mapText(27.5)).join("")).toBe("alone-with-a-long-name");
    expect(nameLines("alone-with-a-long-name", 200, mapText(27.5)).length).toBeGreaterThan(1);
  });

  it("leaves a text out where it would read below 10 px", () => {
    const text = mapText(27.5);
    expect(detailAt(0.3, text)).toBe("names");
    expect(detailAt(0.41, text)).toBe("small");
    expect(detailAt(1, text)).toBe("full");
  });
});

describe("chooseLayout", () => {
  const run = (m: MapModel) => chooseLayout(m, grid, { width: 780, height: 687 }, null, (f) => f, () => "");

  it("tries a few layouts once and remembers the choice", async () => {
    const m = largeMap(whole(), false);
    const first = await run(m);
    expect(first.text).not.toBeNull();
    const tries = grid.layout.mock.calls.length;
    expect(tries).toBeGreaterThan(1);
    grid.layout.mockClear();
    const again = await run(m);
    expect(grid.layout).toHaveBeenCalledTimes(1);
    expect([...again.boxes]).toEqual([...first.boxes]);
  });

  it("moves no card when the libraries open", async () => {
    const closed = await run(largeMap(whole(), false));
    grid.layout.mockClear();
    const open = await run(largeMap(whole(), true));
    expect(grid.layout).toHaveBeenCalledTimes(1);
    for (const [id, box] of closed.boxes) expect(open.boxes.get(id), id).toEqual(box);
    expect(open.bandRows).not.toBeNull();
  });

  it("runs ELK once for a map of few cards", async () => {
    const placed = await run(buildMap(archGolden("components"), DEFAULT_SHOW, null));
    expect(grid.layout).toHaveBeenCalledTimes(1);
    expect(placed.text).toBeNull();
  });
});

// ELK runs for real here, which takes seconds on a busy machine.
describe("chooseLayout with a layout that throws", { timeout: 60_000 }, () => {
  const COMPACTION = "elk.layered.compaction.postCompaction.strategy";
  const run = (m: MapModel, runner: LayoutRunner) => chooseLayout(m, runner, { width: 780, height: 687 }, null, (f) => f, () => "");
  /** Runs ELK itself; the graphs named by broken are replaced by one that
   * makes ELK's compaction step throw, with the options asked for. */
  const elk = (broken: (options: Record<string, string>, n: number) => boolean) => {
    const real = realClient();
    let n = 0;
    return {
      layout: vi.fn((g: ElkNode) => {
        const options = g.layoutOptions ?? {};
        return real.layout(broken(options, n++) ? { ...structuredClone(hitboxGraph), layoutOptions: { ...hitboxGraph.layoutOptions, [COMPACTION]: options[COMPACTION] ?? "NONE" } } : g);
      }),
    };
  };

  it("knows the graph ELK's compaction throws on, and that it is drawn without", async () => {
    await expect(realClient().layout(structuredClone(hitboxGraph))).rejects.toThrow(/hitbox/i);
    const without = await realClient().layout({ ...structuredClone(hitboxGraph), layoutOptions: { ...hitboxGraph.layoutOptions, [COMPACTION]: "NONE" } });
    expect(without.children).toHaveLength(16);
  });

  it("keeps the best of the layouts that worked", async () => {
    const m = largeMap(whole(), false);
    const runner = elk((_, n) => n === 6);
    const placed = await run(m, runner);
    expect(runner.layout).toHaveBeenCalledTimes(7);
    expect(placed.boxes.size).toBe(m.nodes.length);
    // The one that worked is the one remembered.
    const again = elk(() => false);
    expect([...(await run(m, again)).boxes]).toEqual([...placed.boxes]);
    expect(again.layout).toHaveBeenCalledTimes(1);
  });

  it("draws the map without compaction when every layout throws", async () => {
    const m = largeMap(whole(), false);
    const placed = await run(m, elk((o) => o[COMPACTION] !== "NONE"));
    expect(placed.boxes.size).toBe(m.nodes.length);
  });

  it("draws the open libraries without compaction when only that layout throws", async () => {
    const m = largeMap(whole(), true);
    const placed = await run(m, elk((o, n) => n >= 7 && o[COMPACTION] !== "NONE"));
    expect(placed.bandRows).not.toBeNull();
  });

  it("fails when even that throws", async () => {
    await expect(run(largeMap(whole(), false), { layout: () => Promise.reject(new Error("Invalid hitboxes")) })).rejects.toThrow();
    for (const err of [new Error("Invalid hitboxes for scanline constraint calculation"), new ElkTimeoutError(10_000)]) expect(failureText(err)).not.toMatch(/hitbox|scanline/i);
  });
});
