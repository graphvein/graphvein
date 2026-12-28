// The login check in the endpoint list (ADR 0131): markers, legend, filter,
// the count in the strip and the export; and the guards of the API module.
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { functionOf, httpLoginClient, parseAssumed, parseLoginBrief, parseMarkPreview, type LoginAssumption, type LoginMark } from "@/api/loginCheck";
import type { EndpointsResponse } from "@/api/endpoints";
import type { StatusView } from "@/hooks/useStatus";
import { MARKERS } from "@/lib/markers";
import { ApiSection } from "@/sections/api/ApiSection";
import { assumedTitle, assumedWords, nounOf } from "@/sections/api/login/loginText";
import { apiHash, parseApiParams } from "@/sections/api/params";
import { endpointsGolden, fakeClient } from "@/test/apiFixtures";
import { fakeArchClient } from "@/test/architectureFixtures";
import { goldenStatus } from "@/test/fixtures";
import { fakeLoginClient } from "@/test/loginFixtures";

const status: StatusView = { kind: "ok", status: goldenStatus("fresh") };

// The golden's nine routes, one of each state in turn; the fifth is open
// on purpose.
function data(): EndpointsResponse {
  const d = endpointsGolden("api-endpoints-production");
  const states = ["none_seen", "not_known", "seen", "declared"] as const;
  for (const t of d.transports) {
    if (t.transport !== "http") {
      // The counts below are those of the routes.
      for (const r of t.endpoints) delete r.login_check;
      continue;
    }
    t.endpoints.forEach((r, i) => {
      const state = states[i % 4] ?? "seen";
      r.login_check = { state, name: state === "seen" ? "checkAuth" : null, open: state === "none_seen" && i === 4, why: state === "not_known" ? "Line 45 calls x." : null, front: i === 0 ? "called by 4 routes of orchestrator, all with a login check" : null, behind: i === 0 };
    });
  }
  return d;
}

function show(asked: (LoginMark | string)[] = [], assumed: Map<string, LoginAssumption[]> | Error = new Map<string, LoginAssumption[]>()) {
  const client = assumed instanceof Error ? { ...fakeLoginClient(asked), assumed: () => Promise.reject(assumed) } : fakeLoginClient(asked, {}, assumed);
  render(<ApiSection status={status} client={{ ...fakeClient(), endpoints: () => Promise.resolve(data()) }} architectureClient={fakeArchClient("components")} loginClient={client} />);
}

const http = data().transports.find((t) => t.transport === "http")?.endpoints ?? [];
const n = (state: string) => http.filter((r) => r.login_check?.state === state).length;

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, "", "#/api");
});

describe("login checks in the endpoint list", () => {
  it("has a marker with its own shape for each state, and one legend entry", async () => {
    show();
    const legend = await screen.findByTestId("login-legend");
    expect(legend.textContent).toBe(`Login check:${String(n("none_seen"))} none seen${String(n("not_known"))} not known${String(n("seen"))} seen${String(n("declared"))} declared by you`);
    const icons = ["login_none", "login_unknown", "login_seen", "login_declared"].map((k) => document.querySelector(`[data-marker="${k}"]`));
    for (const i of icons) expect(i).not.toBeNull();
    expect(new Set(icons.map((i) => i?.querySelector("svg")?.innerHTML)).size).toBe(4);
    // None seen stands out at rest; the others are quiet until the row is
    // hovered or selected.
    expect(icons[0]?.className).toContain("text-login-none");
    expect(icons[2]?.className).toContain("text-muted-foreground");
    expect(icons[2]?.getAttribute("aria-label")).toBe("Login check seen: checkAuth");
    expect(icons[1]?.getAttribute("aria-label")).toBe("Login check not known\nWhy: Line 45 calls x.");
    expect(MARKERS.login_none.tone).toBe("absent");
  });

  it("filters the routes that only routes with a login check call", async () => {
    show();
    const select = await screen.findByTestId<HTMLSelectElement>("login-filter");
    const option = [...select.options].find((o) => o.value === "behind");
    expect(option?.textContent).toBe("None seen, but called only behind a check 1");
    fireEvent.change(select, { target: { value: "behind" } });
    expect(document.querySelectorAll('[data-marker="login_none"]').length).toBeGreaterThan(0);
    await waitFor(() => {
      expect(window.location.hash).toContain("login=none_seen&callers=checked");
    });
    expect(parseApiParams(window.location.hash).login).toEqual({ state: "none_seen", leaveOpen: false, behind: true });
    // Its row has the marker of its state and no other; who calls it is the
    // marker's text.
    expect(document.querySelector('[data-marker="login_none"]')?.getAttribute("aria-label")).toContain("Called by 4 routes of orchestrator, all with a login check.");
  });

  it("says a shared assumption once above the list, with the marker on each row it covers", async () => {
    const on = [{ id: "LC-V6", text: "settings.main.apiKey is not empty" }];
    const seen = http.filter((r) => r.login_check?.state === "seen").map((r) => r.id);
    show([], new Map(seen.map((id) => [id, on])));
    const line = await screen.findByTestId("assumption-line");
    expect(line.textContent).toBe(`The login check of ${String(seen.length)} routes works only if settings.main.apiKey is not empty.`);
    const marks = [...document.querySelectorAll('[data-marker="login_assumed"]')];
    expect(marks).toHaveLength(seen.length);
    expect(marks[0]?.getAttribute("aria-label")).toBe("This login check works only if settings.main.apiKey is not empty.");
    // The line is the marker's legend; the group's legend doesn't repeat it.
    expect(document.querySelector('[data-legend="login_assumed"]')).toBeNull();
  });

  it("says when the assumptions couldn't be loaded", async () => {
    show([], new Error("no answer"));
    expect((await screen.findByTestId("login-assumed-failed")).textContent).toContain("Some login checks may rest on an assumption.");
  });

  it("filters by state, in the hash, and leaves out what is open on purpose", async () => {
    show();
    const select = await screen.findByTestId<HTMLSelectElement>("login-filter");
    expect([...select.options].map((o) => o.textContent)).toEqual([`All ${String(http.length)}`, `None seen ${String(n("none_seen"))}`, "None seen, but called only behind a check 1", `Not known ${String(n("not_known"))}`, `Seen ${String(n("seen"))}`, `Declared ${String(n("declared"))}`]);
    fireEvent.change(select, { target: { value: "not_known" } });
    expect(window.location.hash).toBe("#/api?login=not_known");
    await waitFor(() => {
      expect(screen.getByTestId("endpoints-footer").textContent).toContain(`${String(n("not_known"))} matching`);
    });
    expect(screen.queryByTestId("login-leave-open")).toBeNull();
    fireEvent.change(select, { target: { value: "none_seen" } });
    fireEvent.click(within(screen.getByTestId("login-leave-open")).getByRole("checkbox"));
    expect(window.location.hash).toBe("#/api?login=none_seen&open=0");
    expect(screen.getByTestId("endpoints-footer").textContent).toContain(`${String(n("none_seen") - 1)} matching`);
  });

  it("counts the routes without a login check seen and filters them in one click", async () => {
    show();
    const chip = await screen.findByTestId("login-chip");
    expect(chip.textContent).toBe(`${String(n("none_seen"))}no login check seen›`);
    fireEvent.click(chip);
    expect(window.location.hash).toBe("#/api?login=none_seen");
    expect(screen.getByTestId("login-chip").getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByTestId("login-chip"));
    expect(window.location.hash).toBe("#/api");
  });

  it("shows no login check control while no route carries one", async () => {
    const plain = data();
    for (const t of plain.transports) for (const r of t.endpoints) delete r.login_check;
    render(<ApiSection status={status} client={{ ...fakeClient(), endpoints: () => Promise.resolve(plain) }} architectureClient={fakeArchClient("components")} />);
    await screen.findByTestId("endpoints-footer");
    for (const id of ["login-filter", "login-chip", "login-legend"]) expect(screen.queryByTestId(id)).toBeNull();
  });
});

describe("login check guards", () => {
  it("reads an unknown state as not known, never as a check", () => {
    expect(parseLoginBrief({ state: "protected" }, "x").state).toBe("not_known");
    expect(() => parseLoginBrief({}, "x")).toThrow(/x\.state/);
    expect(() => parseMarkPreview({ file: "graphvein.yaml" })).toThrow(/base_hash/);
  });

  it("counts a route as resting on an assumption only when no check holds without one", () => {
    const check = (assumptions: unknown[]) => ({ name: "a", file: "a.ts", line: 1, place: "route", assumptions });
    const on = { id: "LC-V6", text: "x is not empty" };
    const row = (id: string, ...checks: unknown[]) => ({ id, method: "GET", path: "/", state: "seen", checks });
    const got = parseAssumed({ rows: [row("both", check([on]), check([])), row("one", check([on])), row("none", check([]))] });
    expect([...got]).toEqual([["one", [on]]]);
  });

  it("reads the function of an identity", () => {
    expect(functionOf("function:src/app/%5Bid%5D/route.ts#Auth.Cron")).toEqual({ file: "src/app/[id]/route.ts", name: "Auth.Cron", id: "function:src/app/%5Bid%5D/route.ts#Auth.Cron" });
    expect(functionOf("route:a.ts#GET%20%2F")).toBeNull();
    expect(functionOf(null)).toBeNull();
  });

  it("keeps the filter in the address and drops an unknown one", () => {
    for (const h of ["#/api?login=none_seen&open=0", "#/api?login=seen"]) expect(apiHash(parseApiParams(h))).toBe(h);
    expect(apiHash(parseApiParams("#/api?login=safe&open=0"))).toBe("#/api");
    expect(apiHash(parseApiParams("#/api?login=seen&open=0"))).toBe("#/api?login=seen");
  });

  it("saves the first mark of a repository without a graphvein.yaml", async () => {
    const empty = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855";
    const save = async (exists: boolean) => {
      const sent: unknown[] = [];
      vi.stubGlobal("fetch", (_: string, init: RequestInit) => {
        if (init.method === "POST") sent.push(JSON.parse(init.body as string));
        return Promise.resolve(Response.json({ token: "t", exists, hash: exists ? empty : "absent", result_hash: "sha256:1" }));
      });
      await httpLoginClient.save({ file: "graphvein.yaml", baseHash: empty, text: "x", diff: "", changes: [] });
      vi.unstubAllGlobals();
      return sent;
    };
    expect(await save(false)).toEqual([{ base_hash: "absent", text: "x" }, { base_hash: "absent", text: "x", apply: true, result_hash: "sha256:1" }]);
    expect((await save(true))[0]).toEqual({ base_hash: empty, text: "x" });
  });
});

describe("words for more than routes", () => {
  it("names what a list holds by the kinds in it", () => {
    expect(nounOf(["route:a.ts#GET /a", "route"]).many).toBe("routes");
    expect(nounOf(["rpc_procedure:a.ts#appRouter.PROCEDURE a"]).one).toBe("procedure");
    expect(nounOf(["server_action"]).many).toBe("server actions");
    expect(nounOf(["route", "server_action"]).many).toBe("entry points");
  });

  it("says once what several checks rest on", () => {
    expect(assumedWords(nounOf(["route"])).before(1)).toBe("The login check of 1 route works only if ");
    expect(assumedWords(nounOf(["rpc_procedure"])).several(4)).toBe("The login check of 4 procedures rests on");
    expect(assumedTitle([{ id: "LC-V7", text: "`{USERS_URL}/verify` reaches `GET /verify` of users" }])).toBe("This login check works only if {USERS_URL}/verify reaches GET /verify of users.");
  });
});
