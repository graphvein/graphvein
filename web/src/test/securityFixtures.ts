// Answers of the security overview as the server sends them, for the tests of
// the Security section and the Overview's line. Names and places are made up;
// no fixture holds a value.

import { parseAccess } from "@/api/loginCheck";
import { parseSecurity, type SecurityClient, type SecurityOverview } from "@/api/security";

type Raw = Record<string, unknown>;

const BY_NAME = { id: "passwords.by_name", confidence: 0.9, right: 57, judged: 60, count: 4, text: "Graphvein recognises passwords by their name and form, so a place may hold something else." };
const inferred = { provenance: "inferred", confidence: 0.9, assumption: "passwords.by_name" };
const SOURCE = "file:compose.yml#compose.yml";
const ide = (line: number) => ({ link: `vscode://file/shop/compose.yml:${String(line)}:1`, line, column: 1, exact: true });
const place = (name: string, line: number, more: Raw = {}) => ({ ...inferred, key: `SO-6:compose.yml:${name}`, row: "SO-6", group: "deployment", file: "compose.yml", line, name, form: "fixed_value", source: SOURCE, ide: ide(line), ...more });
const read = (left_out: Raw[] = []) => ({ files: 214, not_read: [], left_out });

const LOGIN = { none_seen: 4, not_known: 1, seen: 2, declared: 0, open_on_purpose: 0, only_behind_checks: 1, writes: 2, writes_complete: true };

export const RAW_SECURITY: Raw = {
  api_version: 0,
  repository: "shop",
  index: null,
  known: true,
  reason: null,
  files: 234,
  ide: { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "builtin" },
  first: [
    { id: "login_checks.writes", step: 2, kind: "login_checks", title: "2 routes write to a table, and no login check was seen", detail: "`POST /api/batch`, `POST /api/send`", keys: ["route:batch", "route:send"] },
    { id: "passwords.file:compose.yml", step: 4, kind: "passwords", title: "compose.yml may hold 2 passwords and tokens", detail: "`DATABASE_URL` line 8, `DB_PASS` line 9", keys: ["SO-6:compose.yml:DATABASE_URL", "SO-6:compose.yml:DB_PASS"], ...inferred },
    { id: "ports.db", step: 5, kind: "ports", title: "compose.yml publishes the database db on port 5432", detail: "Line 14. Image: `postgres:18`", keys: ["db"], notes: ["ports.no_address"] },
    { id: "login_checks.r-1", step: 7, kind: "login_checks", title: "Whether GET /mcp asks for a login depends on guard", detail: "guard may answer 403.", keys: ["route:mcp"] },
  ],
  first_more: 2,
  kinds: [
    { kind: "login_checks", count: 7, in_files: 5, not_known: 1, text: "7 routes", read: read(), notes: [], login: LOGIN },
    {
      kind: "passwords",
      count: 4,
      in_files: 1,
      not_known: 0,
      to_replace: 1,
      public_by_design: 1,
      text: "in 1 file · 1 of 4 is a text to replace",
      about: "Graphvein shows the name and the place of a value, never the value. It doesn't know whether a value is in use.",
      groups: { code: 0, deployment: 4, ci: 0, example: 1, documentation: 0, test: 31 },
      read: read([{ cause: "tokens_only", count: 20, text: "20 files are documentation.", files: ["README.md"] }]),
      assumptions: [BY_NAME],
      notes: [
        { id: "passwords.not_set", count: 1, text: "The value is used when the variable is not set." },
        { id: "passwords.to_replace", count: 1, text: "The text asks to be replaced." },
        { id: "passwords.public", count: 1, text: "It is public by design." },
      ],
      rows: [
        place("DATABASE_URL", 8, { form: "address" }),
        place("DB_PASS", 9, { setting: "DB_PASS", notes: ["passwords.not_set"] }),
        place("API_KEY", 3, { group: "example", file: "examples/a.env" }),
        place("APP_SECRET", 10, { to_replace: true, notes: ["passwords.to_replace"] }),
        place("ANON_KEY", 11, { public_by_design: true, notes: ["passwords.public"] }),
      ],
    },
    {
      kind: "ports",
      count: 2,
      in_files: 1,
      not_known: 1,
      text: "in 1 Compose file · 1 not known",
      about: "Each Compose file is read by itself.",
      groups: { code: 0, deployment: 2, ci: 0, example: 0, documentation: 0, test: 0 },
      read: read(),
      notes: [
        { id: "ports.no_address", count: 1, text: "The entry names no address, so Docker opens the port on every address of the machine." },
        { id: "ports.unset", count: 1, text: "A variable without a default decides the port, its address or the network." },
      ],
      rows: [
        { key: "db", row: "SO-12", group: "deployment", file: "compose.yml", line: 14, service: "db", image: "postgres:18", published: "5432", target: "5432", protocol: "tcp", opened: "every_address", notes: ["ports.no_address"], source: SOURCE, ide: ide(14) },
        { key: "web", row: "SO-12", group: "deployment", file: "compose.yml", line: 20, service: "web", image: "", built_here: true, published: "", target: "80", protocol: "tcp", opened: "not_known", unset: ["WEB_PORT"], notes: ["ports.unset"], source: SOURCE, ide: ide(20) },
      ],
    },
    {
      kind: "outside_systems",
      count: 2,
      in_files: 2,
      not_known: 1,
      text: "1 is called without encryption · 1 not known",
      about: "A WebSocket connection is not read.",
      groups: { code: 2, deployment: 0, ci: 0, example: 0, documentation: 0, test: 1 },
      read: read([{ cause: "inline_handlers", count: 3, text: "3 routes have their handler written in place.", files: [] }]),
      assumptions: [{ id: "outside.base_class", confidence: 0.3, right: 0, judged: 0, count: 1, text: "Graphvein assumes that the base class sends the requests." }],
      notes: [],
      rows: [
        {
          key: "SO-9:code:mail.shop.com", row: "SO-9", group: "code", host: "mail.shop.com", encryption: "mixed", not_encrypted_calls: 1, file: "src/mail.ts", line: 12, ide: ide(12),
          places: [
            { file: "src/mail.ts", line: 12, client: "fetch", method: "POST", path: "/send", origin: "http://mail.shop.com", encryption: "not_encrypted", ide: ide(12) },
            { file: "src/mail.ts", line: 30, client: "fetch", method: "GET", path: "/state", origin: "https://mail.shop.com", encryption: "encrypted", ide: ide(30) },
          ],
          routes: [{ id: "route:send", method: "POST", path: "/api/send" }], routes_known: false,
        },
        {
          key: "SO-9:code:maps.shop.com", row: "SO-9", group: "code", host: "maps.shop.com", encryption: "encrypted", file: "src/maps.ts", line: 6, ide: ide(6), provenance: "inferred", confidence: 0.3, assumption: "outside.base_class",
          places: [{ file: "src/maps.ts", line: 6, class: "MapsAPI", base_class: "ExternalAPI", node: "class:src/maps.ts#MapsAPI", origin: "https://maps.shop.com", encryption: "encrypted", why: "Graphvein assumes that ExternalAPI sends the requests of MapsAPI to this address.", ide: ide(6), provenance: "inferred", confidence: 0.3, assumption: "outside.base_class" }],
          routes: [], routes_known: false,
        },
      ],
      calls_not_known: [{ key: "SO-11:src/hook.ts::POST ", row: "SO-11", group: "code", file: "src/hook.ts", line: 30, client: "axios", method: "POST", ide: ide(30) }],
    },
    {
      kind: "uncalled_routes",
      count: 1,
      in_files: 1,
      not_known: 2,
      text: "of 7 routes · 2 not known",
      about: "Other programs may call a route.",
      read: read(),
      notes: [
        { id: "uncalled_routes.possible_callers", count: 1, text: "No linked caller found. Some calls could not be followed and may reach it." },
        { id: "uncalled_routes.address_not_known", count: 1, text: "The address of some other calls is not known." },
        { id: "uncalled_routes.no_caller", count: 1, text: "No caller found among the client calls Graphvein reads." },
      ],
      rows: [
        { key: "route:a", row: "SO-15", method: "GET", path: "/api/a", file: "src/app.ts", line: 3, verdict: "no_caller", known: true, notes: ["uncalled_routes.no_caller"], ide: ide(3) },
        { key: "route:b", row: "SO-15", method: "GET", path: "/api/b", file: "src/app.ts", line: 4, verdict: "possible_callers", known: false, possible_caller_count: 2, notes: ["uncalled_routes.possible_callers"], ide: ide(4) },
        { key: "route:c", row: "SO-15", method: "GET", path: "/api/c", file: "src/app.ts", line: 5, verdict: "address_not_known", known: false, notes: ["uncalled_routes.address_not_known"], ide: ide(5) },
      ],
    },
  ],
};

export function securityFixture(change: (o: Raw) => void = () => undefined): SecurityOverview {
  const o = structuredClone(RAW_SECURITY);
  change(o);
  return parseSecurity(o);
}

const step = (name: string) => ({ name, file: "src/app.ts", line: 4, place: "handler", function: `function:src/auth.ts#${name}`, defined_file: "src/auth.ts", defined_line: 7 });
const route = (id: string, method: string, path: string, state: string, more: Raw = {}) => ({
  id: `route:${id}`, kind: "route", method, path, path_known: true, handler: `function:src/app.ts#${id}`, file: "src/app.ts", line: 3, state, checks: [], reasons: [], reads: [], steps: [], tables_written: [], tables_written_by_check: [], tables_read_complete: true, ...more,
});
const table = (name: string) => ({ name, operations: ["insert"], file: "src/q.ts", line: 1 });

export const RAW_ACCESS: Raw = {
  rows: [
    route("seen", "GET", "/api/a", "seen", { checks: [{ ...step("checkAuth"), answers: ["401"] }] }),
    route("assumed", "GET", "/api/b", "seen", { checks: [{ ...step("isUser"), assumptions: [{ id: "LC-V6", text: "settings.key is not empty" }] }] }),
    route("batch", "POST", "/api/batch", "none_seen", { tables_written: [table("events")] }),
    route("health", "GET", "/api/health", "none_seen", { why: "Graphvein found no login check." }),
    route("orders", "GET", "/api/orders", "none_seen", { front: { line: "called by 1 route of shop", text: ["Called by 1 route."], callers: [], confidence: 1, only_behind_checks: true } }),
    route("send", "POST", "/api/send", "none_seen", { tables_written: [table("events"), table("revenue")], tables_read_complete: false }),
    route("mcp", "GET", "/mcp", "not_known", { why: "guard may answer 403.", tables_read_complete: false }),
  ],
};

/** fakeSecurityClient answers with the fixtures and records what it was asked. */
export function fakeSecurityClient(asked: string[] = [], over: Partial<SecurityClient> = {}, access: Raw = RAW_ACCESS): SecurityClient {
  return {
    overview: ({ tests }) => {
      asked.push(tests === true ? "overview tests" : "overview");
      return Promise.resolve(securityFixture());
    },
    access: () => {
      asked.push("access");
      return Promise.resolve(parseAccess(structuredClone(access)));
    },
    ...over,
  };
}
