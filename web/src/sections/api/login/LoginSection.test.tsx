// The login check in a route's page (ADR 0131): one closed line, the
// evidence behind it, and the marks with their preview and undo.
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/client";
import { fileNode, parseLoginCheck, type LoginMark, type LoginStep } from "@/api/loginCheck";
import { FOLDS_KEY } from "@/components/fold";
import { LOGIN_FOLD, LoginSection } from "@/sections/api/login/LoginSection";
import { TooltipProvider } from "@/components/ui/tooltip";
import { runsText, tablesText } from "@/sections/api/login/loginText";
import { fakeLoginClient, loginFixture, type LoginFixture } from "@/test/loginFixtures";

function show(name: LoginFixture, asked: (LoginMark | string)[] = [], client = fakeLoginClient(asked), onChanged = vi.fn()) {
  render(<LoginSection check={loginFixture(name)} client={client} onChanged={onChanged} />, { wrapper: TooltipProvider });
  return onChanged;
}
const open = () => {
  fireEvent.click(screen.getByTestId("login-line"));
};
const text = (id: string) => screen.getByTestId(id).textContent;

beforeEach(() => {
  window.localStorage.clear();
});

describe("login check section", () => {
  it("is one closed line with the state and the check's place, and remembers being opened", () => {
    show("seen");
    expect(screen.getByTestId("login-line").getAttribute("aria-expanded")).toBe("false");
    expect(text("login-line")).toBe("Login check seencheckAuth src/lib/auth.ts:71");
    expect(screen.queryByTestId("login-tables")).toBeNull();
    open();
    expect(JSON.parse(window.localStorage.getItem(FOLDS_KEY) ?? "{}")).toEqual({ [LOGIN_FOLD]: true });
    expect(text("login-check-name")).toBe("checkAuth src/lib/auth.ts:71");
    expect(text("login-runs")).toBe("In the handler at line 43");
    expect(text("login-answers")).toBe("Answers 401");
    expect(text("login-further")).toBe("canUpdateWebsite(auth, websiteId), line 52");
    expect(text("login-tables")).toBe("Share (insert, delete), Website (update). The login check itself writes to ApiKey (update).");
    // Nothing to mark where the code has a check.
    expect(screen.queryByTestId("login-mark")).toBeNull();
    expect(screen.queryByTestId("login-choose")).toBeNull();
  });

  it("opens at once where the reader left it open", () => {
    window.localStorage.setItem(FOLDS_KEY, JSON.stringify({ [LOGIN_FOLD]: true }));
    show("none");
    expect(screen.getByTestId("login-line").getAttribute("aria-expanded")).toBe("true");
  });

  it("says what a check rests on in the opened details only", () => {
    show("assumed");
    expect(text("login-section")).not.toContain("settings.main.apiKey");
    open();
    expect(text("login-assumption")).toBe("This login check works only if settings.main.apiKey is not empty.");
    expect(text("login-runs")).toBe("Before the handler, registered at server/routes/auth.ts:33");
    expect(text("login-answers")).toBe("Answers 403 or redirects to /login");
    expect(text("login-tables")).toBe("No table seen");
  });

  it("tells several checks of a route apart and says once what they share", () => {
    show("several");
    expect(text("login-line")).toBe("Login check seen2 checks · isAuthenticated() server/middleware/auth.ts:47");
    open();
    expect(text("login-checks-text")).toBe("2 checks, one after the other");
    expect(text("login-answers")).toBe("Answers 403");
    expect(text("login-assumption")).toBe("Both checks work only if settings.main.apiKey is not empty.");
    expect(text("login-function")).toBe("isAuthenticated server/middleware/auth.ts:47");
    expect(screen.getAllByTestId("login-check-entry").map((e) => e.textContent)).toEqual([
      "1isAuthenticated() server/routes/index.ts:159All routes under /api/v1/request",
      "2isAuthenticated(Permission.MANAGE_REQUESTS) server/routes/request.ts:754Only this route · also asks for Permission.MANAGE_REQUESTS",
    ]);
    // The code of each place can be opened, and no call is said twice.
    expect(screen.getByRole("button", { name: "Show the code of server/routes/request.ts:754" })).toBeTruthy();
    expect(screen.queryByTestId("login-further")).toBeNull();
    expect(screen.queryByTestId("login-runs")).toBeNull();
  });

  it("says at each of several checks what only that one does", () => {
    show("apart");
    open();
    expect(screen.queryByTestId("login-shared")).toBeNull();
    expect(screen.getAllByTestId("login-check-entry").map((e) => e.textContent)).toEqual([
      "1authentication.RequireClient router/router.go:219Answers 401 · function at auth/authentication.go:72",
      "2SessionAPI.Logout api/session.go:139In the handler · answers 403",
    ]);
  });

  it("says what one check asks beyond a login without writing its call again", () => {
    const check = loginFixture("several");
    render(<LoginSection check={{ ...check, checks: check.checks.slice(1), checksText: null }} />, { wrapper: TooltipProvider });
    open();
    expect(screen.queryByTestId("login-checks")).toBeNull();
    expect(text("login-also")).toBe("Permission.MANAGE_REQUESTS");
    expect(screen.queryByTestId("login-further")).toBeNull();
  });

  it("names a file as the index does", () => {
    expect(fileNode("app/[id]/(a) b.ts")).toBe("file:app/%5Bid%5D/%28a%29%20b.ts#app%2F%5Bid%5D%2F%28a%29%20b.ts");
  });

  // Row LC-25: a database whose use is not read is not "no table".
  it("says that the tables are not known when the use of the database is not read", () => {
    const unread = "Graphvein doesn't read which tables the code uses through GORM.";
    const check = { ...loginFixture("assumed"), tablesComplete: false, tablesUnread: unread };
    expect(tablesText(check)).toBe(`Not known. ${unread}`);
    expect(tablesText({ ...check, tables: [{ name: "share", operations: ["insert"] }] })).toBe(`share (insert). ${unread}`);
  });

  it("says who calls the route in its closed line, and names the callers without a check first", () => {
    show("behind");
    expect(text("login-line")).toBe("No login check seenCalled by 7 routes of orchestrator, 1 without a login check");
    open();
    expect(text("login-front")).toContain("Called by 7 routes of orchestrator: 6 with a login check, 1 without: GET /d-open.docker-compose.yml publishes no port of orders.");
    // All callers are of one service, which the sentence names.
    expect(document.querySelector('[data-marker="login_assumed"]')?.getAttribute("aria-label")).toContain("Assumes that the calls reach this service");
    expect(text("login-front-unplaced")).toBe("2 more calls may lead here. Graphvein couldn't tell for certain.");
    expect(screen.getAllByTestId("login-caller")[0]?.textContent).toContain("GET /d-openorchestrator/main.py:38");
    expect(text("login-callers-more")).toContain("Show 2 more");
  });

  it("says what a check asks another service", () => {
    show("asking");
    expect(text("login-line")).toBe("Login check seenremote_login orchestrator/main.py:19");
    open();
    expect(text("login-asks")).toContain("remote_login asks GET /verify of users (orchestrator/main.py:21) and answers 401 when that refuses.");
    expect(text("login-assumption")).toBe("This login check works only if {USERS_URL}/verify reaches GET /verify of users.");
  });

  it("names every reason of a check that is not known", () => {
    show("unknown");
    expect(text("login-rest")).toContain("Line 45 calls authenticateMcpRequest");
    open();
    expect(text("login-why")).toContain("Why: Line 45 calls authenticateMcpRequest, which may refuse a request without a login.");
    expect(text("login-reasons")).toBe("initDemoData (server/index.ts:261) receives the app and may add a login check that Graphvein didn't see.2 more reasons");
    expect(text("login-tables")).toBe("Graphvein couldn't read every write of this route.");
    expect(screen.queryByTestId("login-mark-open")).toBeNull();
  });

  it("marks the function a reason names, after a preview of the routes", async () => {
    const asked: (LoginMark | string)[] = [];
    const changed = show("unknown", asked);
    open();
    fireEvent.click(screen.getByTestId("login-mark"));
    expect(text("mark-title")).toBe("Mark authenticateMcpRequest as a login check");
    await screen.findByTestId("mark-changes");
    expect(asked).toEqual([{ op: "mark", function: "authenticateMcpRequest", file: "src/lib/mcp/auth.ts" }]);
    expect(text("mark-changes")).toContain("These 3 routes will show “Login check declared by you”");
    expect(changed).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("mark-save"));
    await waitFor(() => {
      expect(changed).toHaveBeenCalledOnce();
    });
    expect(asked.at(-1)).toBe("save sha256:0");
  });

  it("lets the reader choose among the functions that run for the route", async () => {
    const asked: (LoginMark | string)[] = [];
    show("none", asked);
    open();
    expect(text("login-reads")).toBe("readUser server/user.ts:5 reads the login and lets requests without one through.");
    expect(screen.queryByTestId("login-mark")).toBeNull();
    fireEvent.click(screen.getByTestId("login-choose"));
    expect(asked).toEqual([]);
    expect(screen.getByTestId<HTMLButtonElement>("mark-save").disabled).toBe(true);
    expect(text("mark-choices")).toContain("Before the handlerrateLimit server/limit.ts:3");
    fireEvent.click(screen.getByRole("radio"));
    await screen.findByTestId("mark-changes");
    expect(asked).toEqual([{ op: "mark", function: "rateLimit", file: "server/limit.ts" }]);
  });

  it("marks a route as open on purpose with a reason, and saves only what the preview shows", async () => {
    const asked: (LoginMark | string)[] = [];
    show("none", asked, fakeLoginClient(asked, { changes: [{ id: "r", method: "POST", path: "/api/send", after: "none_seen" }] }));
    open();
    fireEvent.click(screen.getByTestId("login-mark-open"));
    await screen.findByTestId("mark-changes");
    expect(text("mark-changes")).toContain("This route will show “Open on purpose, declared by you”");
    fireEvent.change(screen.getByTestId("mark-reason"), { target: { value: "Visitors may send events" } });
    expect(screen.getByTestId<HTMLButtonElement>("mark-save").disabled).toBe(true);
    await waitFor(() => {
      expect(asked.at(-1)).toEqual({ op: "open", route: "POST /api/send", reason: "Visitors may send events" });
    });
    await waitFor(() => {
      expect(screen.getByTestId<HTMLButtonElement>("mark-save").disabled).toBe(false);
    });
  });

  it("undoes a mark with the same preview, and says when the function changed", async () => {
    const asked: (LoginMark | string)[] = [];
    show("declared", asked, fakeLoginClient(asked, { changes: [{ id: "r", method: "POST", path: "/mcp", after: "not_known" }] }));
    expect(text("login-line")).toBe("Login check declared by youauthenticateMcpRequest src/lib/mcp/auth.ts:12");
    open();
    expect(text("login-declared")).toContain("The code of authenticateMcpRequest has changed since you marked it.");
    fireEvent.click(screen.getByTestId("login-undo"));
    await screen.findByTestId("mark-changes");
    expect(asked).toEqual([{ op: "unmark", function: "authenticateMcpRequest", file: "src/lib/mcp/auth.ts" }]);
    expect(text("mark-changes")).toContain("This route will show “Login check not known”");
  });

  it("undoes open on purpose", async () => {
    const asked: (LoginMark | string)[] = [];
    show("opened", asked, fakeLoginClient(asked, { changes: [{ id: "r", method: "POST", path: "/api/send", after: "none_seen" }] }));
    expect(text("login-line")).toBe("No login check seenOpen on purpose, declared by you");
    open();
    expect(text("login-open")).toBe("Open on purpose, declared by you: Visitors may send events");
    fireEvent.click(screen.getByTestId("login-undo"));
    await screen.findByTestId("mark-changes");
    expect(asked).toEqual([{ op: "close", route: "POST /api/send" }]);
  });

  it("closes with Escape, gives the focus back and shows why a preview fails", async () => {
    const client = { ...fakeLoginClient(), preview: () => Promise.reject(new ApiError("http", "invalid_config: graphvein.yaml does not load", 409, "invalid_config")) };
    show("unknown", [], client);
    open();
    const button = screen.getByTestId("login-mark");
    button.focus();
    fireEvent.click(button);
    expect((await screen.findByTestId("mark-failed")).textContent).toContain("graphvein.yaml does not load");
    fireEvent.keyDown(screen.getByTestId("mark-panel"), { key: "Escape" });
    expect(screen.queryByTestId("mark-panel")).toBeNull();
    await act(() => new Promise((r) => requestAnimationFrame(() => { r(undefined); })));
    expect(document.activeElement).toBe(screen.getByTestId("login-line"));
  });

  it("says of the handler itself that it runs in the handler", () => {
    const own = { name: "createUser", file: "api/user.go", line: 210, place: "route", function: "function:api/user.go#createUser" };
    const check = parseLoginCheck({ state: "seen", method: "POST", path: "/user", handler: "function:api/user.go#createUser", checks: [own] }, "x");
    expect(runsText(check.checks[0] as LoginStep)).toBe("In the handler at line 210");
    expect(runsText({ ...(check.checks[0] as LoginStep), own: false })).toBe("Before the handler, registered at api/user.go:210");
  });

  it("offers no mark where nothing can be written", () => {
    render(<LoginSection check={loginFixture("unknown")} />);
    open();
    expect(screen.queryByTestId("login-actions")).toBeNull();
  });
});
