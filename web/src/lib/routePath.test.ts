import { describe, expect, it } from "vitest";

import { chosenPath, isFullPathEntry, pathAssumptions, pathAssumptionTitle, prefixDisplay, prefixReasonText, prefixSentence, prefixUnknownPaths, servedPath, shadowedPaths, shownRoutePath } from "@/lib/routePath";

describe("servedPath (T025 revision)", () => {
  it("restores a FastAPI trailing slash and keeps the root", () => {
    expect(servedPath({ template: "/api/v1/items", trailing_slash: true })).toBe("/api/v1/items/");
    expect(servedPath({ template: "/api/v1/items" })).toBe("/api/v1/items");
    expect(servedPath({ template: "/", trailing_slash: true })).toBe("/");
    expect(servedPath({ template: null })).toBeNull();
    expect(servedPath("x")).toBeNull();
  });
});

describe("unknown-prefix paths (T033 UP-29, NX-R4 under U6)", () => {
  it("marks the unknown prefix with an ellipsis, above it when known", () => {
    expect(prefixDisplay("", "/api/hosts/{host}/logs/stream", false)).toBe("…/api/hosts/{host}/logs/stream");
    expect(prefixDisplay("/outer", "/upb/inner/{name}", false)).toBe("/outer/…/upb/inner/{name}");
    expect(prefixDisplay("", "/upb/files", true)).toBe("…/upb/files/");
  });
  it("reads entries and Next.js unresolved-base paths, never full paths", () => {
    const attrs = {
      paths: [
        { template: "/api/search", resolution: "unresolved" },
        { template: "/api/known", resolution: "literal" },
      ],
      unresolved_prefix_paths: [{ template: "/api/version", prefix: "unresolved", prefix_reason: "route_prefix_unresolved", hop: "mount:a.go#f r.Route(base)" }],
    };
    expect(prefixUnknownPaths(attrs)).toEqual([
      { path: "…/api/version", reason: "route_prefix_unresolved", hop: "mount:a.go#f r.Route(base)", scope: "production" },
      { path: "…/api/search", reason: "nextjs_base_path_unresolved", hop: null, scope: "production" },
    ]);
    expect(isFullPathEntry({ template: "/api/search", resolution: "unresolved" })).toBe(false);
    expect(isFullPathEntry({ template: "/api/known", resolution: "literal" })).toBe(true);
  });
  it("keeps what a path with an unknown prefix rests on", () => {
    const [p] = prefixUnknownPaths({ paths: [{ template: "/api/x", resolution: "unresolved", assumptions: ["NX-V4"] }], prefix_unknown_reason: "Graphvein could not read the configuration in web/next.config.js, which can set a basePath" });
    expect(p?.assumptions?.map((a) => a.full)).toEqual(["no unread Next.js setting changes pageExtensions"]);
    expect(prefixSentence(p?.reason ?? "", p?.text)).toBe('Graphvein could not read the configuration in web/next.config.js, which can set a basePath. "…" stands for it.');
  });

  it("names the value in front of the path", () => {
    const attrs = { paths: [], unresolved_prefix_paths: [{ template: "/cart", prefix: "unresolved", prefix_reason: "route_prefix_unresolved", prefix_setting: "cfg.BaseURL", hop: "mount:main.go#main%20cfg.BaseURL" }] };
    const [p] = prefixUnknownPaths(attrs);
    expect(prefixReasonText(p?.reason ?? "", p?.text)).toBe("prefix unknown: the code puts `cfg.BaseURL` in front of this path, and Graphvein can't read its value");
  });

  it("words the reason", () => {
    expect(prefixReasonText("route_mount_unresolved")).toBe("prefix unknown: Graphvein can't follow how the router of this route is mounted");
    expect(prefixReasonText("other")).toBe("prefix unknown");
  });
});

describe("the one path a view shows (the server's routePath)", () => {
  const test = { template: "/agents/{id}", scope: "test" };
  const production = { template: "/api/agents/{id}" };
  it("is the first production path, also where a test's is stored first", () => {
    expect(shownRoutePath({ paths: [test, production] })).toBe("/api/agents/{id}");
    for (const scope of ["production", "all", "with_documentation"]) expect(shownRoutePath({ paths: [test, production] }, scope), scope).toBe("/api/agents/{id}");
    expect(shownRoutePath({ paths: [production, test] }, "test")).toBe("/agents/{id}");
    expect(shownRoutePath({ paths: [test] })).toBe("/agents/{id}");
    expect(shownRoutePath({ paths: [production] }, "test")).toBe("/api/agents/{id}");
    expect(shownRoutePath({ paths: [] })).toBeNull();
  });
  it("is never a test's path in place of a production path with an unknown prefix", () => {
    const attrs = { paths: [test], unresolved_prefix_paths: [{ template: "/agents/{id}", prefix_reason: "route_prefix_unresolved" }] };
    expect(chosenPath(attrs)).toMatchObject({ kind: "prefix", path: "…/agents/{id}" });
    expect(chosenPath(attrs, "test")).toEqual({ kind: "full", path: "/agents/{id}", test: true });
  });
});

describe("path assumptions and withheld paths", () => {
  it("reads a path's assumptions with the mounts they name", () => {
    const a = pathAssumptions({ template: "/health", assumptions: ["RO-V1"], may_answer_first: ['app.mount(os.environ["SUB"],sub) (api/app/main.py:58)'] });
    expect(a).toEqual({ ids: ["RO-V1"], names: ['app.mount(os.environ["SUB"],sub) (api/app/main.py:58)'], texts: {} });
    expect(a === null ? "" : pathAssumptionTitle(a)).toContain("a mount at an unknown prefix may answer first");
    expect(pathAssumptions({ template: "/x" })).toBeNull();
  });
  it("reads the withheld paths of a shadowed route", () => {
    expect(shadowedPaths({ shadowed_paths: [{ path: "/sh/a", by: "m" }, { path: 1 }] })).toEqual([{ path: "/sh/a", by: "m" }]);
    expect(shadowedPaths({})).toEqual([]);
  });
});
