// The words of the Security section, in one place. They say what was seen and
// where, and never that something is secure or a problem.

import type { Encryption, FirstEntry, KindHead, LoginNumbers, OutsideCall, OutsidePlace, OutsideRow, PasswordRow, PortRow, SecurityOverview, UncalledRow } from "@/api/security";
import type { AccessRow } from "@/api/loginCheck";
import type { MarkerKind } from "@/lib/markers";
import { counted, namesText } from "@/lib/words";
import { securityHash, type SecurityView } from "@/sections/security/params";
import { formatCount } from "@/lib/count";

export const ABOUT_PAGE = "What the code and the deployment files declare. Graphvein doesn't test it.";

export const FIRST_ORDER =
  "One entry per cause, in this order: keys of known services, routes that write without a login check seen, passwords in the code, passwords in deployment files, published databases, unencrypted calls, then what Graphvein couldn't decide. Texts to replace come last.";

export const VIEW_TITLE: Record<SecurityView, string> = { routes: "Login checks", passwords: "Passwords and tokens", outside: "Outside systems", ports: "Published ports", callers: "Routes without a caller" };

/** VIEW_OF is the table of a kind of the server. */
export const VIEW_OF: Record<string, SecurityView> = { login_checks: "routes", passwords: "passwords", outside_systems: "outside", ports: "ports", uncalled_routes: "callers" };

export const PLACES = { one: "place", many: "places" };

/** STEP_NOT_DECIDED is the server's step of what it could not decide. */
const STEP_NOT_DECIDED = 7;

export function entryMarker(e: FirstEntry): MarkerKind {
  if (e.kind === "login_checks") return e.step === STEP_NOT_DECIDED ? "login_unknown" : "login_none";
  return KIND_MARKER[e.kind] ?? "password_place";
}

const KIND_MARKER: Record<string, MarkerKind> = { ports: "published_port", outside_systems: "outside_system", uncalled_routes: "uncalled_route" };

/** WRITES_ENTRY is the entry whose rows a filter of the table gives too. */
const WRITES_ENTRY = "login_checks.writes";

/** entryHash opens the table with just the rows of the entry. */
export function entryHash(e: FirstEntry, login: LoginNumbers | null): string {
  const view = VIEW_OF[e.kind];
  if (view === undefined) return securityHash();
  if (e.id === WRITES_ENTRY) return securityHash({ view, state: "none_seen", writes: true, leaveOpen: (login?.openOnPurpose ?? 0) > 0 });
  return securityHash({ view, entry: e.id });
}

/** writesText is what stands beside "No login check seen". */
export function writesText(n: LoginNumbers): string | null {
  if (n.noneSeen === 0) return null;
  if (n.writes === 0) return n.writesComplete ? null : "writes not read";
  return `${n.writesComplete ? "" : "at least "}${String(n.writes)} ${n.writes === 1 ? "writes" : "write"} to a table`;
}

/** nothingText is the text of an empty list: what was read, and of what
 * nothing was found. */
export function nothingText(o: SecurityOverview): string {
  const none = [
    ...(o.login !== null && zero(o.login) && routesNotRead(o.login) === null ? ["no route"] : []),
    ...(o.passwords !== null && zero(o.passwords) ? ["no password or token written in a file"] : []),
    ...(o.outside !== null && zero(o.outside) ? ["no call to a fixed outside address"] : []),
    ...(o.ports !== null && zero(o.ports) ? ["no published port"] : []),
  ];
  const read = `Graphvein read ${counted(o.files, { one: "file", many: "files" })}`;
  const found = none.length === 0 ? `${read}. The counts beside this list say what it found.` : `${read} and found ${namesText(none)} outside tests, examples and documentation.`;
  return `${found} It doesn't cover what other tools check, such as versions with known weaknesses.`;
}

/** routesNotRead is what the project's routes go through when they were found
 * and not read (row FN-S13), so that "no route" is not said. */
export function routesNotRead(k: KindHead): string | null {
  return k.leftOut.find((l) => l.cause === "routes_not_read")?.text ?? null;
}

function zero(k: KindHead): boolean {
  return k.count === 0;
}

/** lowCount names the causes that can make a count too low. */
export function lowCount(k: KindHead): string | null {
  const n = k.leftOut.filter((l) => l.cause === "not_read" || l.cause === "not_in_index").reduce((sum, l) => sum + l.count, 0);
  return n === 0 ? null : `${counted(n, { one: "file", many: "files" })} could not be read, so this count may be too low.`;
}

const FORM: Record<string, string> = { address: "Address with a password", fixed_value: "Fixed value", private_key: "Private key" };

export function formText(r: PasswordRow): string {
  return r.form === "service_token" ? (r.service ?? "Token of a known service") : (FORM[r.form] ?? "Password or token");
}

const WHERE: Record<string, string> = { code: "Code", deployment: "Deployment file", ci: "CI workflow", example: "Example", documentation: "Documentation", test: "Test" };

export function whereText(group: string): string {
  return WHERE[group] ?? group;
}

export function openedText(r: PortRow): string {
  switch (r.opened) {
    case "every_address":
      return "Every address";
    case "this_machine":
      return "This machine only";
    case "named_address":
      return r.address ?? "A named address";
    case "machine_network":
      return "The machine's network";
    default:
      return "Not known";
  }
}

/** portText is the entry as a Compose file writes it: "8090:8080". */
export function portText(r: PortRow): string {
  if (r.opened === "machine_network") return "every port it opens";
  const from = r.chosen ? "chosen by Docker" : r.published === "" ? "not known" : r.published;
  const to = r.target === "" ? "not known" : r.target;
  return `${from}:${to}${r.protocol === "tcp" || r.protocol === "" ? "" : `/${r.protocol}`}`;
}

const ENCRYPTION: Record<Encryption, string> = { encrypted: "Encrypted", not_encrypted: "Not encrypted", mixed: "Partly encrypted", not_known: "Not known" };

/** schemeOf is the scheme of an address: "https". */
const schemeOf = (origin: string | null) => (origin === null ? "" : origin.slice(0, origin.indexOf("://")));

/** encryptionText is "Encrypted (https)", with the schemes the calls use. */
export function encryptionText(of: Encryption, places: readonly OutsidePlace[]): string {
  const schemes = [...new Set(places.map((p) => schemeOf(p.origin)).filter((s) => s !== ""))];
  return schemes.length === 0 ? ENCRYPTION[of] : `${ENCRYPTION[of]} (${schemes.join(", ")})`;
}

/** mixedText says how many calls of a system are not encrypted or not known. */
export function mixedText(r: OutsideRow): string | null {
  const parts = [
    ...(r.encryption === "mixed" ? [`${formatCount(r.notEncryptedCalls)} of ${formatCount(r.places.length)} calls are not encrypted.`] : []),
    ...(r.notKnownCalls > 0 && r.places.length > 1 ? [`For ${counted(r.notKnownCalls, { one: "call", many: "calls" })} it is not known.`] : []),
  ];
  return parts.length === 0 ? null : parts.join(" ");
}

/** routesText is what is known of the routes that lead to a system. */
export function routesText(r: OutsideRow): string {
  if (r.routes.length > 0) return `${r.routesKnown ? "" : "at least "}${counted(r.routes.length, { one: "route", many: "routes" })}`;
  return r.routesKnown ? "None seen" : "Not known";
}

/** callText names a call: "GET /repos/{}", or the class that hands the address
 * on for all its requests. */
export function callText(c: OutsidePlace | OutsideCall): string {
  if (c.path !== null) return [c.method, c.path].filter((x) => x !== null).join(" ");
  if (c.className !== null) return `class ${c.className}`;
  return `${c.method ?? "a call"} with ${c.client ?? "an HTTP client"}`;
}

/** callerText is a route's own words for its verdict (ADR 0114). */
export function callerText(r: UncalledRow): string {
  switch (r.verdict) {
    case "no_caller":
      return "No caller found";
    case "possible_callers":
      return `${counted(r.possibleCallers, { one: "call", many: "calls" })} may reach it`;
    case "clients_not_read":
      return "Some client code is not read";
    case "address_not_known":
      return "The address of some calls is not known";
    default:
      return "Not checked. Index again.";
  }
}

/** variablesText names the variables that decide a port. */
export function variablesText(r: PortRow): string | null {
  const parts = [...(r.defaults.length > 0 ? [`Default used: ${r.defaults.join(", ")}.`] : []), ...(r.unset.length > 0 ? [`Without a default: ${r.unset.join(", ")}.`] : [])];
  return parts.length === 0 ? null : parts.join(" ");
}

export const PORTS_FOOTER = "Docker opens a port on every address of the machine unless the file names one, such as 127.0.0.1:5432:5432. A firewall may still close it.";

const STATE_ORDER = { none_seen: 0, not_known: 1, seen: 2, declared: 3 } as const;

/** sortedRoutes puts the routes without a login check first, those that write
 * to a table before the others, then those not known; the server's order by
 * path stays inside each part. */
export function sortedRoutes(rows: readonly AccessRow[]): AccessRow[] {
  const rank = (r: AccessRow) => STATE_ORDER[r.state] * 2 + (r.state === "none_seen" && r.tables.length === 0 ? 1 : 0);
  return rows.map((r, i) => ({ r, i })).sort((a, b) => rank(a.r) - rank(b.r) || a.i - b.i).map((x) => x.r);
}

export function openOnPurpose(r: AccessRow): boolean {
  return r.state === "none_seen" && (r.opened !== null || r.openByYou !== null);
}

/** onlyBehind: every caller that was found has a login check. */
export function onlyBehind(r: AccessRow): boolean {
  return r.state === "none_seen" && r.front?.onlyChecked === true;
}

/** furtherText is what a route asks for after the login, as the export says it. */
export function furtherText(r: AccessRow): string {
  return r.checks.flatMap((c) => c.further.map((f) => (f.text === c.name && c.alsoAsksFor?.includes(".") === true ? c.alsoAsksFor : f.text))).join(", ");
}

export const CONFIG_NOT_READ = "graphvein.yaml could not be read, so your own marks are not applied.";

/** encryptionWord is a call's encryption in one word or two. */
export function encryptionWord(e: string): string {
  return new Map<string, string>(Object.entries(ENCRYPTION)).get(e) ?? ENCRYPTION.not_known;
}
