import { describe, expect, it } from "vitest";

import type { ArchitectureResponse } from "@/api/architecture";
import { cardLook, fitName, placeCounts, textSize } from "@/sections/architecture/layers/paint";
import { buildParts, compact, sharedStart, shortNames, type LineKind, type MapLink, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import { rolesTip } from "@/sections/architecture/layers/LayerBar";
import { callOrder, CARD_CAP, copiesUnder, DECLARED_AT_REST, groupEntries, planLayers, quietAtRest } from "@/sections/architecture/layers/rules";
import { buildScene, fitScene, LEAST_FIT, type Scene } from "@/sections/architecture/layers/scene";
import { stepsOf } from "@/sections/architecture/layers/steps";
import { archGolden, projectArchGolden } from "@/test/architectureFixtures";

const SHOW = { tests: false, docs: false, configured: false, libraries: true, sdk: true };

/** answer is the golden's answer with its first component as the pattern of
 * the ones named here. */
function answer(components: { id: string; role?: string; layer?: string; routes?: number }[]): ArchitectureResponse {
  const r = archGolden("components");
  const pattern = r.components.find((c) => c.id === "api");
  if (pattern === undefined) throw new Error("fixture");
  return {
    ...r,
    components: components.map((c) => ({ ...pattern, id: c.id, directory: c.id, name: c.id, role: { ...pattern.role, id: c.role ?? "server", label: c.role ?? "Server", assumptions: [] }, layer: c.layer ?? "backend", counts: { ...pattern.counts, routes: c.routes ?? 1, client_calls: 0 } })),
    links: [],
    databases: [],
    services: [],
    declared: [],
    ghosts: [],
    external_systems: [],
  };
}

const link = (source: string, target: string, kind: LineKind = "net", count = 1): MapLink => ({ id: `${source}>${target}`, source: `c:${source}`, target: `c:${target}`, kind, count, back: 0, link: null, external: null, declared: null, inferred: null, yours: false, login: false, tls: false, stale: false });

function model(components: Parameters<typeof answer>[0], links: MapLink[]): PartsModel {
  return { ...buildParts(answer(components), SHOW), links };
}

const rowsOf = (m: PartsModel, layer = "backend") => (planLayers(m, true).layers.find((l) => l.id === layer)?.rows ?? []).map((r) => r.map((c) => c.id.slice(2)));
const overlap = (a: { x: number; y: number; w: number; h: number }, b: { x: number; y: number; w: number; h: number }) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

function sceneOf(m: PartsModel, expanded: string | null = null, view = { width: 1110, height: 740 }): Scene {
  const plan = planLayers(m, true);
  const fit = fitScene(m, plan, true, view);
  return buildScene(m, plan, { packages: true, expanded, open: new Set(), zoom: fit.zoom }, fit.wide);
}

describe("the rows of the backend", () => {
  it("put a caller above what it calls", () => {
    const m = model([{ id: "a" }, { id: "b" }, { id: "c" }], [link("a", "b"), link("b", "c")]);
    expect(rowsOf(m)).toEqual([["a"], ["b"], ["c"]]);
  });

  it("are one row while the cards fit it and one call at most joins them", () => {
    const m = model([{ id: "a" }, { id: "b" }, { id: "c" }], [link("a", "b")]);
    expect(rowsOf(m)).toHaveLength(1);
  });

  it("cut a cycle at one link and stay at three at most", () => {
    const depth = callOrder(["a", "b", "c"], [{ source: "a", target: "b" }, { source: "b", target: "c" }, { source: "c", target: "a" }]);
    expect([...depth.values()].sort()).toEqual([0, 1, 2]);
    const ids = ["a", "b", "c", "d", "e", "f"];
    const m = model(ids.map((id) => ({ id })), ids.slice(1).map((id, i) => link(ids[i] ?? "", id)));
    expect(rowsOf(m)).toHaveLength(3);
  });

  it("hold twelve cards: the gateway, then the most links, then the most routes; the others are entries", () => {
    const ids = Array.from({ length: 16 }, (_, i) => ({ id: `s${String(i).padStart(2, "0")}`, routes: i }));
    const m = model([...ids, { id: "zz-gate", role: "gateway", routes: 0 }], [link("s00", "s01"), link("s00", "s02")]);
    const layer = planLayers(m, true).layers.find((l) => l.id === "backend");
    const cards = layer?.rows.flat().map((c) => c.id.slice(2)) ?? [];
    expect(cards).toHaveLength(CARD_CAP);
    expect(cards).toEqual(expect.arrayContaining(["zz-gate", "s00", "s01", "s02", "s15", "s08"]));
    expect(layer?.below.map((id) => id.slice(2)).sort()).toEqual(["s03", "s04", "s05", "s06", "s07"]);
    for (const r of layer?.rows ?? []) expect(r.length).toBeLessThanOrEqual(5);
  });

  it("leave a worker without a route and a stored link to the entries", () => {
    const m = model([{ id: "api" }, { id: "jobs", role: "worker", routes: 0 }], [link("jobs", "api", "code", 9)]);
    const layer = planLayers(m, true).layers.find((l) => l.id === "backend");
    expect(layer?.rows.flat().map((c) => c.id)).toEqual(["c:api"]);
    expect(layer?.aside).toEqual(["c:jobs"]);
  });
});

describe("entries", () => {
  it("whose names start alike are one group from three on", () => {
    const list = ["provider-a", "provider-b", "provider-c", "shared", "ssh", "tail-x"].map((name) => ({ id: name, name }));
    expect(groupEntries(list)).toEqual(["shared", "ssh", "tail-x", { key: "provider-", ids: ["provider-a", "provider-b", "provider-c"] }]);
    // A short list is shown whole.
    expect(groupEntries(list.slice(0, 5))).toHaveLength(5);
  });

  it("fold copies for others by the folder that holds nothing else", () => {
    const parts = [...["templates/next-app", "templates/mono/apps/web", "templates/mono/packages/ui", "packages/kit/examples/a"].map((place) => ({ place, role: "example" })), { place: "packages/kit", role: "package" }];
    expect(parts.slice(0, 4).map((p) => copiesUnder(p.place, parts))).toEqual(["templates", "templates", "templates", "packages/kit/examples"]);
    expect(copiesUnder("a/b/c/fixtures/d", [{ place: "a/b/c/e", role: "tooling" }, { place: "a/b/c/fixtures/d", role: "example" }])).toBeUndefined();
    const list = [...["a", "b", "c"].map((id) => ({ id, name: id, under: "templates/" })), { id: "d", name: "d" }, { id: "e", name: "e", under: "x/" }];
    expect(groupEntries(list)).toEqual(["d", "e", { key: "templates/", ids: ["a", "b", "c"] }]);
  });

  it("take the folder above their name when two are called alike", () => {
    const c = (id: string) => ({ id, directory: id, repository: null });
    const names = shortNames([c("a/types"), c("b/types"), c("libs/core"), c(".")], "shop", (r) => r);
    expect([...names.values()]).toEqual(["a/types", "b/types", "core", "shop"]);
  });
});

describe("declared dependencies", () => {
  it("are lines at rest up to ten, above that on selection", () => {
    const deps = (n: number) => Array.from({ length: n }, (_, i) => link("a", `d${String(i)}`, "dep", 0));
    expect(quietAtRest("components", deps(DECLARED_AT_REST)).size).toBe(0);
    expect(quietAtRest("components", [...deps(DECLARED_AT_REST + 1), link("a", "b")]).size).toBe(DECLARED_AT_REST + 1);
  });
});

describe("the scene", () => {
  const cases: [string, () => PartsModel][] = [
    ["components", () => buildParts(archGolden("components"), SHOW)],
    ["synthetic", () => buildParts(archGolden("synthetic"), SHOW)],
    ["a member of a project", () => buildParts(projectArchGolden("frontend-overview"), SHOW)],
  ];
  it.each(cases)("draws every part of %s once, none over another", (_, make) => {
    const m = make();
    const s = sceneOf(m);
    const inScene = s.boxes.flatMap((b) => (b.type === "group" ? b.members.map((p) => p.id) : b.part !== null ? [b.part.id] : []));
    expect([...inScene].sort()).toEqual(m.parts.map((p) => p.id).sort());
    for (const [i, a] of s.boxes.entries()) for (const b of s.boxes.slice(i + 1)) expect(overlap(a, b), `${a.id} over ${b.id}`).toBe(false);
  });

  it("is the same for the same answer", () => {
    const m = buildParts(archGolden("synthetic"), SHOW);
    expect(sceneOf(m).boxes.map((b) => [b.id, b.x, b.y])).toEqual(sceneOf(m).boxes.map((b) => [b.id, b.x, b.y]));
  });

  it("opening a part moves only what stands below it", () => {
    const m = buildParts(archGolden("synthetic"), SHOW);
    const [closed, open] = [sceneOf(m), sceneOf(m, "c:ui")];
    const drawer = open.boxes.find((b) => b.type === "drawer");
    if (drawer === undefined) throw new Error("not opened");
    for (const b of closed.boxes) {
      const now = open.byId.get(b.id);
      expect(now?.x).toBe(b.x);
      if (b.y < drawer.y) expect(now?.y).toBe(b.y);
      else expect(now?.y).toBeGreaterThanOrEqual(drawer.y + drawer.h);
    }
  });

  it("a line starts and ends at its cards and crosses none of them", () => {
    const m = buildParts(archGolden("synthetic"), SHOW);
    const s = sceneOf(m);
    expect(s.lines.length).toBeGreaterThan(3);
    for (const l of s.lines) {
      for (let i = 1; i < l.points.length; i++) {
        const a: [number, number] = l.points[i - 1] ?? [0, 0];
        const b: [number, number] = l.points[i] ?? [0, 0];
        expect(a[0] === b[0] || a[1] === b[1], `${l.id} is not straight`).toBe(true);
        const seg = { x: Math.min(a[0], b[0]), y: Math.min(a[1], b[1]), w: Math.abs(a[0] - b[0]), h: Math.abs(a[1] - b[1]) };
        for (const box of s.boxes.filter((x) => x.type === "card" && x.id !== l.link.source && x.id !== l.link.target)) expect(overlap(seg, { x: box.x + 1, y: box.y + 1, w: box.w - 2, h: box.h - 2 }), `${l.id} through ${box.id}`).toBe(false);
      }
    }
  });

  it("a line passes a layer of entries at their side", () => {
    const packages = ["p", "q", "r", "s"];
    const m = model([{ id: "app", role: "web_app", layer: "apps" }, { id: "api" }, ...packages.map((id) => ({ id, role: "package", layer: "packages" })), { id: "db", role: "database", layer: "data" }], [link("app", "api"), link("api", "db", "sql", 7), link("app", "db", "sql", 2), ...packages.map((id) => link("api", id, "code"))]);
    const s = sceneOf(m);
    const entries = s.boxes.filter((b) => b.type === "entry");
    expect(entries).toHaveLength(4);
    const down = s.lines.filter((l) => l.link.target === "c:db");
    expect(down).toHaveLength(2);
    for (const l of down) {
      for (let i = 1; i < l.points.length; i++) {
        const a: [number, number] = l.points[i - 1] ?? [0, 0];
        const b: [number, number] = l.points[i] ?? [0, 0];
        for (const e of entries) expect(overlap({ x: Math.min(a[0], b[0]), y: Math.min(a[1], b[1]), w: Math.abs(a[0] - b[0]), h: Math.abs(a[1] - b[1]) }, e), `${l.id} through ${e.id}`).toBe(false);
      }
    }
  });

  it("numbers stand on no card and on no other number", () => {
    const m = buildParts(archGolden("synthetic"), SHOW);
    const s = sceneOf(m);
    const at = placeCounts(s, s.lines.map((line) => ({ line, text: String(line.link.count), icons: 1, first: false })), s.lines, { x: 0, y: 0, zoom: 1 });
    const rects = [...at.values()].map(([x, y, w, h]) => ({ x, y, w, h }));
    expect(rects.length).toBeGreaterThan(0);
    for (const [i, r] of rects.entries()) {
      for (const b of s.boxes) expect(overlap(r, b)).toBe(false);
      for (const o of rects.slice(i + 1)) expect(overlap(r, o)).toBe(false);
    }
  });
});

describe("the findings of the review", () => {
  const many = (n: number, name: (i: number) => string, rest: Partial<Parameters<typeof answer>[0][number]> = {}) => Array.from({ length: n }, (_, i) => ({ id: name(i), ...rest }));
  const segments = (s: Scene) => s.lines.flatMap((l) => l.points.slice(1).map((p, i) => ({ id: l.id, a: l.points[i] ?? p, b: p })));
  const box = (a: [number, number], b: [number, number]) => ({ x: Math.min(a[0], b[0]), y: Math.min(a[1], b[1]), w: Math.abs(a[0] - b[0]), h: Math.abs(a[1] - b[1]) });

  it("packages with the most calls become cards when no line would show a stored call", () => {
    const packs = many(9, (i) => `p${String(i)}`, { role: "package", layer: "packages" });
    const calls = packs.map((p, i) => link("api", p.id, "code", i + 1));
    const cards = (links: MapLink[], more: Parameters<typeof answer>[0] = []) => rowsOf(model([{ id: "api" }, ...more, ...packs], links), "packages").flat().sort();
    expect(cards(calls)).toEqual(["p6", "p7", "p8"]);
    // A drawn call is enough, and packages that no card calls stay entries.
    expect(cards([...calls, link("api", "web")], [{ id: "web" }])).toEqual([]);
    expect(cards([link("p1", "p2", "code", 5)])).toEqual([]);
  });

  it("no line runs through the entries below the cards of its layer", () => {
    const m = model([...many(20, (i) => `s${String(i).padStart(2, "0")}`), { id: "db", role: "database", layer: "data" }, { id: "db2", role: "database", layer: "data" }], [link("s19", "db", "sql", 3), link("s18", "db", "sql", 2), link("s17", "db2", "sql", 1), link("s00", "db", "dep", 0)]);
    const s = sceneOf(m);
    const entries = s.boxes.filter((b) => b.type !== "card");
    expect(entries.length).toBeGreaterThan(0);
    expect(s.lines).toHaveLength(4);
    for (const l of segments(s)) for (const e of entries) expect(overlap(box(l.a, l.b), e), `${l.id} through ${e.id}`).toBe(false);
  });

  it("a start that every name of a layer shares is left out and groups nothing", () => {
    expect(sharedStart(["ts-order", "ts-user", "ts-seat"])).toBe("ts-");
    expect(sharedStart(["api", "api-web"])).toBe("");
    const m = model(many(16, (i) => `ts-s${String(i)}-service`), []);
    expect(m.parts.map((p) => p.name)).toContain("s3-service");
    expect(m.parts[0]?.tip).toContain("ts-s0-service");
    const band = sceneOf(m).bands.find((b) => b.id === "backend");
    expect(band?.tip).toContain('Every name starts with "ts-".');
    expect(sceneOf(m).boxes.filter((b) => b.type === "group")).toHaveLength(0);
  });

  it("two kinds of links between neighbours stand apart", () => {
    const m = model([{ id: "a" }, { id: "b" }], [link("a", "b", "net", 5), { ...link("a", "b", "code", 35), id: "a>b code" }]);
    const heights = sceneOf(m).lines.map((l) => l.points[0]?.[1]);
    expect(new Set(heights).size).toBe(2);
  });

  it("the calls of many cards into one package share one line", () => {
    const m = model([...many(8, (i) => `s${String(i)}`), { id: "common", role: "package", layer: "packages" }], many(8, (i) => `s${String(i)}`).map((c) => link(c.id, "common", "code", 2)));
    const s = sceneOf(m);
    expect(s.lines).toHaveLength(8);
    expect(new Set(s.lines.map((l) => String(l.points.at(-1)))).size).toBe(1);
  });

  it("no number stands on a line that is not its own, and a selection moves none", () => {
    const m = buildParts(archGolden("synthetic"), SHOW);
    const s = sceneOf(m);
    const view = { x: 0, y: 0, zoom: 1 };
    const labels = s.lines.map((line) => ({ line, text: String(line.link.count), icons: 1, first: false }));
    const rest = placeCounts(s, labels, s.lines, view);
    expect(rest.size).toBeGreaterThan(0);
    for (const [id, [x, y, w, h]] of rest) for (const l of segments(s)) if (l.id !== id) expect(overlap({ x, y, w, h }, box(l.a, l.b)), `${id} on ${l.id}`).toBe(false);
    const selected = placeCounts(s, labels.map((l, i) => ({ ...l, first: i === labels.length - 1 })), s.lines, view, rest);
    for (const [id, at] of rest) expect(selected.get(id)).toEqual(at);
  });

  it("inferred roles are marked once where they are the whole layer, and one by one elsewhere", () => {
    const m = model([{ id: "api" }, { id: "scripts", role: "tooling", layer: "tooling" }], []);
    const p = m.byId.get("c:scripts");
    if (p === undefined) throw new Error("fixture");
    p.roleAssumed = true;
    expect(sceneOf(m).bands.find((b) => b.id === "tooling")).toMatchObject({ inferred: true, tip: "Every role here is inferred" });
    expect(sceneOf(m).byId.get("c:scripts")?.guessed).toBe(false);
    expect(sceneOf(m).bands.find((b) => b.id === "backend")?.inferred).toBe(false);
    const two = model([{ id: "api" }, { id: "jobs" }], []);
    const jobs = two.byId.get("c:jobs");
    if (jobs === undefined) throw new Error("fixture");
    jobs.roleAssumed = true;
    expect(sceneOf(two).bands.find((b) => b.id === "backend")?.inferred).toBe(false);
    expect(["c:api", "c:jobs"].map((id) => sceneOf(two).byId.get(id)?.guessed)).toEqual([false, true]);
  });
});

describe("the bar", () => {
  it("explains the inferred roles once, by role", () => {
    const m = model([{ id: "api" }, { id: "jobs", role: "Worker" }, { id: "mail", role: "Worker" }], []);
    expect(rolesTip(m.parts)).toBe("Graphvein found signs of these roles, but no proof. Each component says what its role rests on.\nWorker 2, Server 1");
  });
});

describe("text on the map", () => {
  it("is never smaller than 11.5 px and has its four lines at the smallest fit", () => {
    for (const z of [0.5, LEAST_FIT, 1, 3]) expect(textSize(z)).toBeGreaterThanOrEqual(11.5);
    const tops = cardLook(1, 240).rows.map((r) => r[0]);
    expect([...tops].sort((a, b) => a - b)).toEqual(tops);
    expect(cardLook(1, 240).inside).toBeNull();
    expect(cardLook(1.5, 240).inside).not.toBeNull();
  });

  it("shortens large numbers", () => {
    expect([999, 1400, 38800].map(compact)).toEqual(["999", "1.4K", "39K"]);
  });
});

describe("the steps of a selection", () => {
  const links = [link("web", "api", "net", 5), link("app", "api", "net", 2), link("api", "db", "sql", 9), link("db", "web", "code", 1)];
  it("are numbered from the furthest caller, the most calls first", () => {
    const s = stepsOf("c:api", links.slice(0, 3), "both", 6);
    expect(s.steps.map((x) => x.ids)).toEqual([["c:web", "c:app"], ["c:api"], ["c:db"]]);
    expect(s.steps.map((x) => x.number)).toEqual([1, 2, 3]);
  });
  it("stop at the depth, and a cycle ends", () => {
    expect(stepsOf("c:api", links, "down", 1).steps.at(-1)?.ids).toEqual(["c:db"]);
    expect(stepsOf("c:api", links, "down", 9).steps.map((x) => x.ids)).toEqual([["c:api"], ["c:db"], ["c:web"]]);
  });
});

describe("the parts", () => {
  it("keep an inferred role and its assumption", () => {
    const r = answer([{ id: "worker", role: "worker" }]);
    const c = r.components[0];
    if (c === undefined) throw new Error("fixture");
    c.role = { ...c.role, assumptions: [{ id: "x", text: "It takes jobs from the queue" }] };
    const p: Part | undefined = buildParts(r, SHOW).parts[0];
    expect(p?.roleAssumed).toBe(true);
  });

  it("count what a switch hides", () => {
    const m = buildParts(archGolden("components"), SHOW);
    expect(m.hidden).toEqual({ docs: 1, configured: 1 });
    expect(buildParts(archGolden("components-all"), { ...SHOW, tests: true, docs: true, configured: true }).hidden).toEqual({ docs: 0, configured: 0 });
  });
});

describe("a name on a card", () => {
  it("is whole while it fits, a little smaller at most, else the last part of its path", () => {
    expect(fitName("web/app", 200, 13)).toEqual({ text: "web/app", size: 13 });
    const tight = fitName("platform/app", 84, 13);
    expect(tight.text).toBe("platform/app");
    expect(tight.size).toBeLessThan(13);
    expect(fitName("autogpt_platform/frontend", 70, 13).text).toBe("frontend");
  });
});
