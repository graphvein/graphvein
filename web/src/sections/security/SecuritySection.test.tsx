// The Security section: the dashboard keeps the server's order and leads to
// just the rows it counts, the tables state a shared text once, a row shows its
// code only while the file is the indexed one, and no state says that all is well.

import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import type { ApiClient } from "@/api/endpoints";
import type { SecurityClient } from "@/api/security";
import type { StatusView } from "@/hooks/useStatus";
import { SecuritySection } from "@/sections/security/SecuritySection";
import { callText, nothingText, routesNotRead } from "@/sections/security/words";
import { goldenStatus } from "@/test/fixtures";
import { fakeExportClient } from "@/test/exportFixtures";
import { fakeLoginClient } from "@/test/loginFixtures";
import { sourceBody } from "@/test/sourceFixtures";
import { fakeSecurityClient, RAW_ACCESS, securityFixture } from "@/test/securityFixtures";

const status: StatusView = { kind: "ok", status: goldenStatus("fresh") };
const noDetail = { endpoint: () => new Promise(() => undefined) } as unknown as ApiClient;

function go(hash: string) {
  act(() => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
}

async function show(hash = "#/security", client: SecurityClient = fakeSecurityClient(), ready = "security-dashboard") {
  window.location.hash = hash;
  const view = render(<SecuritySection status={status} client={client} apiClient={noDetail} loginClient={fakeLoginClient()} exportClient={fakeExportClient()} />);
  await screen.findByTestId(ready);
  return view;
}

const names = () => screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"));
/** What a page about security must never say. */
const PRAISE = /no problems|secure\b|\bsafe\b|protected|all good|score/i;

beforeEach(() => {
  window.localStorage.clear();
  window.location.hash = "#/security";
});

describe("the dashboard", () => {
  it("keeps the server's order, marks what is inferred and names the rest as a number", async () => {
    const { container } = await show();
    const entries = screen.getAllByTestId("security-first-entry");
    expect(entries.map((e) => e.querySelector("a")?.textContent)).toEqual([
      "2 routes write to a table, and no login check was seenPOST /api/batch, POST /api/send",
      "compose.yml may hold 2 passwords and tokensDATABASE_URL line 8, DB_PASS line 9",
      "compose.yml publishes the database db on port 5432Line 14. Image: postgres:18",
      "Whether GET /mcp asks for a login depends on guardguard may answer 403.",
    ]);
    expect(entries.map((e) => e.querySelectorAll('[data-marker="assumption"]').length)).toEqual([0, 1, 0, 0]);
    expect(within(entries[1] as HTMLElement).getByRole("img").getAttribute("aria-label")).toContain("57 of 60");
    expect(screen.getByTestId("security-first-more").textContent).toBe("2 more in the tables");
    expect(container.textContent).not.toMatch(PRAISE);
  });

  it("never finds no route while routes were found and not read (FN-S13)", () => {
    const text = "Found, not read: Koa (1 file). Its routes are not listed.";
    const o = securityFixture((f) => {
      const login = (f.kinds as Record<string, unknown>[]).find((k) => k.kind === "login_checks") ?? {};
      Object.assign(login, { count: 0, text, read: { ...(login.read as object), left_out: [{ cause: "routes_not_read", count: 1, text, files: [] }] } });
    });
    expect(o.login === null ? null : routesNotRead(o.login)).toBe(text);
    expect(nothingText(o)).not.toContain("no route");
  });

  it("leads from an entry and from each count to just those rows", async () => {
    await show();
    const hrefs = screen.getAllByTestId("security-first-entry").map((e) => e.querySelector("a")?.getAttribute("href"));
    expect(hrefs).toEqual(["#/security?view=routes&state=none&writes=1", "#/security?view=passwords&entry=passwords.file%3Acompose.yml", "#/security?view=ports&entry=ports.db", "#/security?view=routes&entry=login_checks.r-1"]);
    const none = screen.getByTestId("security-state-line-none_seen");
    expect([...none.querySelectorAll("a")].map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["No login check seen", "#/security?view=routes&state=none"],
      ["2 write to a table", "#/security?view=routes&state=none&writes=1"],
      ["1 called only behind a check", "#/security?view=routes&state=none&callers=checked"],
    ]);
  });

  it("has no line for a kind the server does not send", async () => {
    await show("#/security", fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture((o) => { o.kinds = (o.kinds as { kind: string }[]).filter((k) => k.kind !== "ports" && k.kind !== "outside_systems"); })) }));
    expect(screen.queryByText("Published ports")).toBeNull();
    expect(screen.queryByText("Outside systems")).toBeNull();
  });

  it("says what was read when there is nothing to list", async () => {
    const { container } = await show(
      "#/security",
      fakeSecurityClient([], {
        overview: () =>
          Promise.resolve(
            securityFixture((o) => {
              o.first = [];
              o.first_more = 0;
              for (const k of o.kinds as Record<string, unknown>[]) Object.assign(k, { count: 0, to_replace: 0, public_by_design: 0 });
            }),
          ),
      }),
    );
    expect(screen.getByTestId("security-nothing").textContent).toBe(
      "Nothing to list from these checksGraphvein read 234 files and found no route, no password or token written in a file, no call to a fixed outside address and no published port outside tests, examples and documentation. It doesn't cover what other tools check, such as versions with known weaknesses.",
    );
    expect(container.textContent).not.toMatch(PRAISE);
  });
});

describe("other states", () => {
  it("says why the facts are not known, and never shows a count of zero then", async () => {
    await show("#/security", fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture((o) => { Object.assign(o, { known: false, reason: "before_pass", first: [], kinds: [], ide: null }); })) }), "security-not-known");
    expect(screen.getByTestId("security-not-known").textContent).toContain("Re-index to fill this page.");
    expect(screen.queryByTestId("security-counts")).toBeNull();
  });

  it("goes on without the marks when graphvein.yaml does not load", async () => {
    await show("#/security", fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture((o) => { o.config_error = "graphvein.yaml: line 3: unknown key"; })) }));
    expect(screen.getByTestId("security-config-error").textContent).toBe("graphvein.yaml could not be read, so your own marks are not applied. Settings");
    expect(screen.getAllByTestId("security-first-entry")).toHaveLength(4);
  });

  it("offers to try again when a request fails, and keeps the other tables", async () => {
    let fail = true;
    const base = fakeSecurityClient();
    const client = fakeSecurityClient([], { access: (o) => (fail ? Promise.reject(new ApiError("network", "gone")) : base.access(o)) });
    await show("#/security?view=routes", client, "security-tabs");
    expect((await screen.findByRole("alert")).textContent).toBe("Login checks could not be loaded. Try again");
    expect(screen.getByTestId("security-tabs").textContent).toContain("Passwords and tokens 4");
    fail = false;
    fireEvent.click(screen.getByText("Try again"));
    await screen.findByTestId("security-table");
  });
});

describe("the table of login checks", () => {
  it("lists what writes without a check first, and filters by state, writes and callers", async () => {
    await show("#/security?view=routes", undefined, "security-table");
    expect(names()).toEqual([
      "POST /api/batch, no login check seen",
      "POST /api/send, no login check seen",
      "GET /api/health, no login check seen",
      "GET /api/orders, no login check seen",
      "GET /mcp, login check not known",
      "GET /api/a, login check seen",
      "GET /api/b, login check seen",
    ]);
    fireEvent.click(screen.getByTestId("security-writes"));
    expect(names()).toHaveLength(2);
    expect(window.location.hash).toBe("#/security?view=routes&writes=1");
    fireEvent.click(screen.getByTestId("security-writes"));
    fireEvent.click(screen.getByTestId("security-behind"));
    expect(names()).toEqual(["GET /api/orders, no login check seen"]);
  });

  it("shows the rows of an entry and takes the entry back", async () => {
    await show("#/security?view=routes&entry=login_checks.r-1", undefined, "security-table");
    expect(names()).toEqual(["GET /mcp, login check not known"]);
    fireEvent.click(screen.getByTestId("security-entry-chip"));
    expect(names()).toHaveLength(7);
  });

  it("has the column Further check only when a row has one", async () => {
    await show("#/security?view=routes", undefined, "security-table");
    expect(screen.getByTestId("security-columns").textContent).not.toContain("Further check");
    cleanup();
    const access = structuredClone(RAW_ACCESS) as { rows: { checks: Record<string, unknown>[] }[] };
    (access.rows[0]?.checks[0] as Record<string, unknown>).further_checks = [{ text: "isAdmin(user)", file: "src/app.ts", line: 9 }];
    await show("#/security?view=routes", fakeSecurityClient([], {}, access), "security-table");
    expect(screen.getByTestId("security-columns").textContent).toContain("Further check");
    expect(screen.getByText("isAdmin(user)")).toBeTruthy();
  });

  it("shows each path of one route, and opens the one that was chosen", async () => {
    const access = structuredClone(RAW_ACCESS) as { rows: Record<string, unknown>[] };
    const [first] = access.rows.splice(0);
    access.rows.push({ ...first, id: "route:x", key: "route:x /a", path: "/a" }, { ...first, id: "route:x", key: "route:x /b", path: "/b" });
    await show("#/security?view=routes", fakeSecurityClient([], {}, access), "security-table");
    const rows = screen.getAllByTestId("security-row");
    expect(rows).toHaveLength(2);
    fireEvent.click(rows[1] as HTMLElement);
    expect((await screen.findByTestId("security-panel")).getAttribute("aria-label")).toContain("/b");
  });

  it("states an assumption once above the rows, and says where writes were not read", async () => {
    await show("#/security?view=routes", undefined, "security-table");
    expect(screen.getByTestId("assumption-line").textContent).toContain("The login check of 1 route works only if settings.key is not empty.");
    const rows = screen.getAllByTestId("security-row");
    expect(rows[1]?.textContent).toContain("events, revenueor more");
    expect(rows[4]?.textContent).toContain("Not read");
    expect(rows[2]?.textContent).toContain("—");
  });

  it("says once that no write was read, in place of a column", async () => {
    const access = structuredClone(RAW_ACCESS) as { rows: Record<string, unknown>[] };
    for (const r of access.rows) Object.assign(r, { tables_written: [], tables_read_complete: false });
    await show("#/security?view=routes", fakeSecurityClient([], {}, access), "security-table");
    expect(screen.getByTestId("security-columns").textContent).not.toContain("Writes to");
    expect(screen.getByTestId("security-footer").textContent).toContain("Graphvein couldn't read which tables these routes write to.");
    expect(screen.queryByText("Not read")).toBeNull();
  });

  it("opens a row's evidence beside it; Escape closes that first and then the table", async () => {
    await show("#/security?view=routes", undefined, "security-table");
    fireEvent.click(screen.getAllByRole("option")[2] as HTMLElement);
    const panel = screen.getByTestId("security-panel");
    expect(panel.textContent).toContain("Why: Graphvein found no login check.");
    expect(within(panel).getByTestId("security-open-route").getAttribute("href")).toBe("#/api?sel=route%3Ahealth&tab=overview");
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
    expect(screen.queryByTestId("security-panel")).toBeNull();
    expect(window.location.hash).toBe("#/security?view=routes");
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
    expect(window.location.hash).toBe("#/security");
  });
});

describe("the table of passwords and tokens", () => {
  it("states the assumption once, marks every row and lists what is no password last", async () => {
    const { container } = await show("#/security?view=passwords", undefined, "security-table");
    expect(screen.getByTestId("security-said").textContent).toContain("4 places: Graphvein recognises passwords by their name and form, so a place may hold something else.");
    expect(names().map((n) => n?.split(",")[0])).toEqual(["DATABASE_URL", "DB_PASS", "APP_SECRET", "ANON_KEY"]);
    expect(screen.getAllByTestId("security-row").every((r) => r.querySelector('[data-marker="assumption"]') !== null)).toBe(true);
    const headings = screen.getAllByTestId("security-heading").map((h) => h.textContent);
    expect(headings).toContain("Texts to replace 1The text asks to be replaced.");
    expect(headings).toContain("Keys that are public by design 1It is public by design.");
    expect(container.textContent).not.toMatch(PRAISE);
  });

  /** answer lets the source endpoint show lines, or none in a changed file. */
  const answer = (state: string) => {
    const lines = state === "exact" ? ["DATABASE_URL: postgres://app:******@db/shop"] : [];
    const body = sourceBody({ state, path: "compose.yml", lines, first_line: lines.length > 0 ? 8 : null, highlight: null });
    const fetched = vi.fn<(path: string) => Promise<Response>>(() => Promise.resolve(new Response(JSON.stringify(body), { headers: { "content-type": "application/json" } })));
    vi.stubGlobal("fetch", fetched);
    return fetched;
  };

  it("shows the code of a row by a click and by Enter, and leaves the editor to its icon", async () => {
    const fetched = answer("exact");
    await show("#/security?view=passwords", undefined, "security-table");
    const row = screen.getAllByTestId("security-row")[0] as HTMLElement;
    const editor = vi.fn((e: Event) => { e.preventDefault(); });
    row.querySelector("a")?.addEventListener("click", editor);
    fireEvent.click(within(row).getByText("DATABASE_URL"));
    expect((await screen.findByTestId("peek-code")).textContent).toContain("postgres://app:******@db/shop");
    expect(editor).not.toHaveBeenCalled();
    const asked = String(fetched.mock.calls[0]?.[0]);
    expect(asked).toContain("unchanged=1");
    expect(asked).toContain("line=8");
    fireEvent.keyDown(screen.getByTestId("code-peek"), { key: "Escape" });
    await waitFor(() => { expect(screen.queryByTestId("peek-popover")).toBeNull(); });
    const list = screen.getByRole("listbox");
    expect(document.activeElement).toBe(list);
    fireEvent.keyDown(list, { key: "Enter" });
    expect(await screen.findByTestId("peek-popover")).toBeTruthy();
    vi.unstubAllGlobals();
  });

  it("shows no line of a file that changed, and says so", async () => {
    answer("changed");
    await show("#/security?view=ports", undefined, "security-table");
    fireEvent.click(within(screen.getAllByTestId("security-row")[0] as HTMLElement).getByTestId("peek-popover-button"));
    expect((await screen.findByTestId("peek-empty")).textContent).toContain("compose.yml changed since the last index");
    expect(screen.queryByTestId("peek-code")).toBeNull();
    expect(screen.queryByTestId("peek-banner")).toBeNull();
    vi.unstubAllGlobals();
  });

  it("keeps the room of the two icons and shows them with the pointer, the focus or the choice", async () => {
    await show("#/security?view=passwords", undefined, "security-table");
    const actions = () => screen.getAllByTestId("row-actions").map((a) => a.className.split(" "));
    expect(actions()[0]).toContain("opacity-0");
    expect(actions()[0]).not.toContain("opacity-100");
    expect(actions()[0]).toContain("group-hover/mrow:opacity-100");
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "ArrowDown" });
    expect(actions()[0]).toContain("opacity-100");
  });

  it("keeps examples and tests closed and asks for the rows of tests only then", async () => {
    const asked: string[] = [];
    await show("#/security?view=passwords", fakeSecurityClient(asked), "security-table");
    expect(asked).toEqual(["overview"]);
    fireEvent.click(screen.getByTestId("security-group-example"));
    expect(names()).toHaveLength(1);
    fireEvent.click(screen.getByTestId("security-group-test"));
    await waitFor(() => { expect(asked).toContain("overview tests"); });
    expect(screen.queryByTestId("security-group-documentation")).toBeNull();
  });

  it("says which files were not searched in full, closed at rest", async () => {
    await show("#/security?view=passwords", undefined, "security-table");
    expect(screen.queryByText("20 files are documentation.")).toBeNull();
    fireEvent.click(screen.getByTestId("security-read-toggle"));
    expect(screen.getByTestId("security-read").textContent).toContain("20 files are documentation.README.md");
  });
});

describe("the table of published ports and the export", () => {
  it("names the entry's ports, where it is opened and the variable that decides", async () => {
    await show("#/security?view=ports", undefined, "security-table");
    const rows = screen.getAllByTestId("security-row");
    expect(rows[0]?.textContent).toContain("5432:5432dbpostgres:18Every address");
    expect(rows[1]?.textContent).toContain("not known:80webbuilt hereNot known");
    expect(within(rows[1] as HTMLElement).getByRole("img").getAttribute("aria-label")).toContain("Without a default: WEB_PORT.");
  });

  it("exports all three tables, or the rows of the open one", async () => {
    const asked: string[] = [];
    await show();
    fireEvent.click(screen.getByTestId("export-open"));
    const dialog = await screen.findByTestId("export-dialog");
    expect(within(dialog).queryByRole("radio")).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
    window.location.hash = "#/security?view=ports";
    cleanup();
    render(<SecuritySection status={status} client={fakeSecurityClient()} apiClient={noDetail} loginClient={fakeLoginClient()} exportClient={fakeExportClient(asked)} />);
    fireEvent.click(await screen.findByTestId("export-open"));
    expect((await screen.findByRole<HTMLInputElement>("radio", { name: "The 2 ports shown" })).checked).toBe(true);
    expect(JSON.parse(asked[0] ?? "")).toMatchObject({ workbook: "security", rows: { ports: expect.any(Array) as string[] } });
    fireEvent.click(screen.getByRole("radio", { name: "Login checks, passwords, outside systems, ports and callers" }));
    await waitFor(() => { expect(asked.map((a) => JSON.parse(a) as object)).toContainEqual({ workbook: "security" }); });
  });

  it("moves the focus to the heading and back to the count", async () => {
    await show();
    go("#/security?view=ports");
    expect(document.activeElement?.tagName).toBe("H1");
    go("#/security");
    expect(document.activeElement?.id).toBe("security-count-ports");
  });
});

describe("outside systems", () => {
  const open = (hash = "#/security?view=outside", client?: SecurityClient) => show(hash, client, "security-table");
  const press = (key: string) => { fireEvent.keyDown(screen.getByRole("listbox"), { key }); };

  it("counts on the dashboard what the table lists, not encrypted first", async () => {
    const { container } = await show();
    const line = screen.getByTestId("security-count-outside");
    expect(line.textContent).toBe("Outside systems1 is called without encryption · 1 not known2");
    go(line.getAttribute("href") ?? "");
    await screen.findByTestId("security-table");
    expect(names()).toEqual([
      "mail.shop.com, Partly encrypted (http, https), src/mail.ts line 12, closed",
      "maps.shop.com, Encrypted (https), src/maps.ts line 6, closed",
      "Address not known, 1, closed",
    ]);
    expect(container.textContent).not.toMatch(PRAISE);
  });

  it("opens a system to its calls and routes, and the calls not known, by click and keyboard", async () => {
    await open();
    fireEvent.click(screen.getAllByTestId("security-row")[0] as HTMLElement);
    expect(names().slice(1, 4)).toEqual(["POST /send, src/mail.ts line 12", "GET /state, src/mail.ts line 30", "Route POST /api/send"]);
    expect(screen.getByText("POST /api/send").closest("a")?.getAttribute("href")).toBe("#/api?sel=route%3Asend");
    press("Enter");
    expect(names()).toHaveLength(3);
    press("End");
    press("Enter");
    expect(names().at(-1)).toBe("POST with axios, address not known, src/hook.ts line 30");
    expect(window.location.hash).toContain("calls=1");
  });

  it("states an assumption once, with the row's own sentence in its tooltip", async () => {
    await open();
    expect(screen.getByTestId("security-said").textContent).toContain("1 of 2 outside systems: Graphvein assumes that the base class sends the requests.");
    const mark = screen.getAllByTestId("security-row")[1]?.querySelector('[role="img"]');
    expect(mark?.getAttribute("aria-label")).toContain("ExternalAPI sends the requests of MapsAPI");
    expect(mark?.getAttribute("aria-label")).toContain("not yet checked on public repositories");
    expect(screen.getByRole("button", { name: "Show the code of class MapsAPI" })).toBeTruthy();
  });

  it("filters those that are not encrypted, and shows the rows of an entry", async () => {
    await open();
    fireEvent.click(screen.getByTestId("security-not-encrypted"));
    expect(names()).toEqual([expect.stringContaining("mail.shop.com")]);
    expect(window.location.hash).toBe("#/security?view=outside&encryption=no");
    cleanup();
    const entry = { id: "outside_systems.not_encrypted", step: 6, kind: "outside_systems", title: "The code calls 1 outside system without encryption", detail: "", keys: ["SO-9:code:mail.shop.com"] };
    const client = fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture((o) => { o.first = [entry]; })) });
    await show("#/security", client);
    const a = screen.getByTestId("security-first-entry").querySelector("a");
    expect(a?.getAttribute("href")).toBe("#/security?view=outside&entry=outside_systems.not_encrypted");
    go(a?.getAttribute("href") ?? "");
    await screen.findByTestId("security-table");
    expect(names()).toEqual([expect.stringContaining("mail.shop.com")]);
  });

  it("takes an encryption it doesn't know as not known", () => {
    const o = securityFixture((raw) => { ((raw.kinds as { kind: string; rows: Record<string, unknown>[] }[]).find((k) => k.kind === "outside_systems")?.rows[1] ?? {}).encryption = "later"; });
    expect(o.outside?.rows[1]?.encryption).toBe("not_known");
  });
});

describe("routes without a caller", () => {
  it("keeps the two numbers apart and leads to the route's page", async () => {
    await show("#/security?view=callers", undefined, "security-table");
    expect(names()).toEqual(["GET /api/a, No caller found, src/app.ts line 3"]);
    expect(screen.getByTestId("security-callers-unknown").textContent).toBe("Not known 2");
    fireEvent.click(screen.getByTestId("security-callers-unknown"));
    expect(names()).toEqual(["GET /api/b, 2 calls may reach it, src/app.ts line 4", "GET /api/c, The address of some calls is not known, src/app.ts line 5"]);
    expect(screen.getByTestId("security-said").textContent).toContain("1 route: the address of some other calls is not known.");
    expect(screen.getByTestId("security-footer").textContent).toContain("Other programs may call a route.");
    fireEvent.click(screen.getAllByTestId("security-row")[0] as HTMLElement);
    expect(window.location.hash).toBe("#/api?sel=route%3Ab");
  });

  it("says how many are not known when none is seen", async () => {
    const client = fakeSecurityClient([], { overview: () => Promise.resolve(securityFixture((o) => { const k = (o.kinds as { kind: string; count: number; rows: { known: boolean }[] }[]).find((x) => x.kind === "uncalled_routes"); if (k !== undefined) { k.count = 0; k.rows = k.rows.filter((r) => !r.known); } })) });
    await show("#/security?view=callers", client, "security-table");
    expect(screen.getByTestId("security-no-rows").textContent).toBe("None seen. For 2 routes Graphvein couldn't tell. Show them");
    fireEvent.click(screen.getByText("Show them"));
    expect(names()).toHaveLength(2);
  });
});

describe("the name of a call", () => {
  it("names a request of a class by its path, and the class only for all its requests", () => {
    const call = { key: "k", group: "code", file: "src/library.ts", line: 10, client: null, method: "GET", path: "/library/all", helper: false, className: "LibraryAPI", node: null, source: "", ide: null };
    expect(callText(call)).toBe("GET /library/all");
    expect(callText({ ...call, method: null, path: null })).toBe("class LibraryAPI");
  });
});
