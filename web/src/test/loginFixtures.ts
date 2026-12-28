// Login checks as the server sends them, for the tests of the list, the
// route's page and the marks. The states and texts are those of the
// contract's examples (docs/contract/claims/login-checks.md).

import { parseLoginCheck, type LoginAssumption, type LoginCheck, type LoginClient, type LoginMark, type MarkPreview } from "@/api/loginCheck";

const step = (name: string, file: string, line: number, place: string, defined?: [string, number]) => ({
  name,
  file,
  line,
  place,
  ...(defined === undefined ? {} : { function: `function:${defined[0]}#${name.replace(/\(.*$/, "")}`, defined_file: defined[0], defined_line: defined[1] }),
});

const BASE = { id: "route:x", method: "POST", path: "/mcp", checks: [], reasons: [], reason_count: 0, reads: [], off: [], steps: [], tables_written: [], tables_written_by_check: [], tables_read_complete: true };

const mcp = step("authenticateMcpRequest", "src/app/mcp/route.ts", 45, "handler", ["src/lib/mcp/auth.ts", 12]);
const limit = step("rateLimit", "server/index.ts", 20, "app", ["server/limit.ts", 3]);

const RAW = {
  seen: {
    ...BASE,
    path: "/api/websites/{websiteId}",
    state: "seen",
    checks: [{ ...step("checkAuth", "src/app/api/websites/route.ts", 43, "handler", ["src/lib/auth.ts", 71]), rule: "LC-11", answers: ["401"], further_checks: [{ text: "canUpdateWebsite(auth, websiteId)", file: "src/app/api/websites/route.ts", line: 52 }], confidence: 1 }],
    tables_written: [
      { name: "Share", operations: ["insert", "delete"], file: "src/q.ts", line: 3 },
      { name: "Website", operations: ["update"], file: "src/q.ts", line: 9 },
    ],
    tables_written_by_check: [{ name: "ApiKey", operations: ["update"], file: "src/lib/auth.ts", line: 90 }],
  },
  assumed: {
    ...BASE,
    state: "seen",
    checks: [{ ...step("isAuthenticated()", "server/routes/auth.ts", 33, "route", ["server/middleware/auth.ts", 47]), rule: "LC-5", answers: ["403", "redirect to /login"], assumptions: [{ id: "LC-V6", text: "settings.main.apiKey is not empty" }], confidence: 0.3 }],
  },
  several: {
    ...BASE,
    path: "/api/v1/request/{requestId}/retry",
    state: "seen",
    checks_text: "2 checks, one after the other",
    checks: [
      { ...step("isAuthenticated()", "server/routes/index.ts", 159, "router", ["server/middleware/auth.ts", 47]), rule: "LC-3", answers: ["403"], assumptions: [{ id: "LC-V6", text: "`settings.main.apiKey` is not empty" }], confidence: 0.3, stands_for: "all routes under /api/v1/request" },
      { ...step("isAuthenticated(Permission.MANAGE_REQUESTS)", "server/routes/request.ts", 754, "route", ["server/middleware/auth.ts", 47]), rule: "LC-3", answers: ["403"], further_checks: [{ text: "isAuthenticated(Permission.MANAGE_REQUESTS)", file: "server/routes/request.ts", line: 754 }], assumptions: [{ id: "LC-V6", text: "`settings.main.apiKey` is not empty" }], confidence: 0.3, stands_for: "only this route", also_asks_for: "Permission.MANAGE_REQUESTS" },
    ],
  },
  apart: {
    ...BASE,
    path: "/auth/logout",
    state: "seen",
    checks_text: "2 checks, one after the other",
    checks: [
      { ...step("authentication.RequireClient", "router/router.go", 219, "router", ["auth/authentication.go", 72]), rule: "LC-3", answers: ["401"], confidence: 1 },
      { ...step("SessionAPI.Logout", "api/session.go", 139, "handler", ["api/session.go", 136]), rule: "LC-3", answers: ["403"], confidence: 1 },
    ],
  },
  none: { ...BASE, path: "/api/send", state: "none_seen", why: "Graphvein read the handler and everything that runs before it and found no login check.", steps: [limit], reads: [step("readUser", "server/index.ts", 21, "app", ["server/user.ts", 5])] },
  behind: {
    ...BASE,
    method: "GET",
    path: "/orders",
    state: "none_seen",
    why: "Graphvein read the handler and everything that runs before it and found no login check.",
    front: {
      line: "called by 7 routes of orchestrator, 1 without a login check",
      text: ["Called by 7 routes of orchestrator: 6 with a login check, 1 without: GET /d-open.", "docker-compose.yml publishes no port of orders."],
      callers: ["d-open", "a", "b", "c", "e", "f", "g"].map((p, i) => ({ id: `route:${p}`, service: "orchestrator", method: "GET", path: `/${p}`, file: "orchestrator/main.py", line: 38 + i, state: i === 0 ? "none_seen" : "seen" })),
      asked_by: [],
      other_calls: [],
      unplaced: 2,
      confidence: 0.3,
      only_behind_checks: false,
    },
  },
  asking: {
    ...BASE,
    path: "/b-remote",
    state: "seen",
    checks: [{ ...step("remote_login", "orchestrator/main.py", 43, "dependency", ["orchestrator/main.py", 19]), rule: "LC-29", assumptions: [{ id: "LC-V7", text: "{USERS_URL}/verify reaches GET /verify of users" }], confidence: 0.3 }],
    asks: [{ text: "remote_login asks GET /verify of users (orchestrator/main.py:21) and answers 401 when that refuses. GET /verify refuses a request without a login at users/main.py:9." }],
  },
  opened: { ...BASE, path: "/api/send", state: "none_seen", why: "Graphvein read the handler and everything that runs before it and found no login check.", open_by_you: { route: "POST /api/send", reason: "Visitors may send events" } },
  unknown: {
    ...BASE,
    state: "not_known",
    why: "Line 45 calls authenticateMcpRequest, which may refuse a request without a login. Its answer is only decided while the program runs.",
    reasons: [
      { cause: "status", name: "authenticateMcpRequest", function: "function:src/lib/mcp/auth.ts#authenticateMcpRequest", file: "src/app/mcp/route.ts", line: 45, text: "Line 45 calls authenticateMcpRequest, which may refuse a request without a login. Its answer is only decided while the program runs." },
      { cause: "receives_app", name: "initDemoData", file: "server/index.ts", line: 261, text: "initDemoData (server/index.ts:261) receives the app and may add a login check that Graphvein didn't see." },
    ],
    reason_count: 4,
    steps: [limit, mcp],
    tables_read_complete: false,
  },
  declared: { ...BASE, state: "declared", declared: { function: "authenticateMcpRequest", file: "src/app/mcp/route.ts", line: 45, changed: true }, steps: [limit, mcp] },
};

export type LoginFixture = keyof typeof RAW;

export function loginFixture(name: LoginFixture): LoginCheck {
  return parseLoginCheck(structuredClone(RAW[name]), name);
}

export const PREVIEW: MarkPreview = {
  file: "graphvein.yaml",
  baseHash: "sha256:0",
  text: "access:\n",
  diff: "--- graphvein.yaml\n+++ graphvein.yaml\n@@ -0,0 +1 @@\n+access:",
  changes: ["DELETE", "GET", "POST"].map((method) => ({ id: `route:${method}`, method, path: "/mcp", after: "declared" as const })),
};

/** fakeLoginClient answers with PREVIEW and records what it was
 * asked. */
export function fakeLoginClient(asked: (LoginMark | string)[] = [], preview: Partial<MarkPreview> = {}, assumed = new Map<string, LoginAssumption[]>()): LoginClient {
  return {
    preview: (mark) => {
      asked.push(mark);
      return Promise.resolve({ ...PREVIEW, ...preview });
    },
    save: (p) => {
      asked.push(`save ${p.baseHash}`);
      return Promise.resolve();
    },
    assumed: () => Promise.resolve(assumed),
  };
}
