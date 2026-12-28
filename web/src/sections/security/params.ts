// The address of the Security section:
//   #/security                                     the dashboard
//   #/security?view=routes&state=none&writes=1     a table with its filter
//   &open=0, &callers=checked                      as in the API section
//   #/security?view=passwords&group=test
//   #/security?view=outside&encryption=no          not encrypted only
//   &calls=1                                       with the calls not known
//   #/security?view=callers&known=0                callers not known
//   &entry=<id>   only the rows of one entry of "What to look at first"
//   &key=<row>    the chosen row
// Unknown parameters and values are ignored.

import type { LoginState } from "@/api/loginCheck";
import { parseHashQuery } from "@/router";

export type SecurityView = "routes" | "passwords" | "outside" | "ports" | "callers";

const VIEWS: readonly SecurityView[] = ["routes", "passwords", "outside", "ports", "callers"];

/** The page's words for the states; the API's are longer. */
const STATE_WORD: Record<LoginState, string> = { none_seen: "none", not_known: "unknown", seen: "seen", declared: "declared" };

/** PlaceGroup is a filter of the places by the kind of file they are in. */
export type PlaceGroup = "code" | "example" | "documentation" | "test";

export const PLACE_GROUPS: readonly PlaceGroup[] = ["code", "example", "documentation", "test"];

export interface SecurityParams {
  /** null: the dashboard. */
  view: SecurityView | null;
  state: LoginState | null;
  writes: boolean;
  leaveOpen: boolean;
  behind: boolean;
  group: PlaceGroup;
  /** outside: the systems called without encryption only. */
  notEncrypted: boolean;
  /** outside: the calls whose address is not known are listed. */
  calls: boolean;
  /** callers: the routes for which it is not known. */
  notKnown: boolean;
  q: string;
  entry: string | null;
  key: string | null;
}

export const NO_PARAMS: SecurityParams = { view: null, state: null, writes: false, leaveOpen: false, behind: false, group: "code", notEncrypted: false, calls: false, notKnown: false, q: "", entry: null, key: null };

export function parseSecurityParams(hash: string): SecurityParams {
  const q = parseHashQuery(hash);
  const view = VIEWS.find((v) => v === q.get("view")) ?? null;
  if (view === null) return NO_PARAMS;
  const state = (Object.keys(STATE_WORD) as LoginState[]).find((s) => STATE_WORD[s] === q.get("state")) ?? null;
  const routes = view === "routes";
  return {
    view,
    state: routes ? state : null,
    writes: routes && q.get("writes") === "1",
    leaveOpen: routes && q.get("open") === "0",
    behind: routes && q.get("callers") === "checked",
    group: PLACE_GROUPS.find((g) => g === q.get("group")) ?? "code",
    notEncrypted: view === "outside" && q.get("encryption") === "no",
    calls: view === "outside" && q.get("calls") === "1",
    notKnown: view === "callers" && q.get("known") === "0",
    q: routes ? (q.get("q") ?? "") : "",
    entry: q.get("entry") || null,
    key: q.get("key") || null,
  };
}

/** securityHash writes the address; defaults are left out. */
export function securityHash(p: Partial<SecurityParams> = {}): string {
  const v = { ...NO_PARAMS, ...p };
  if (v.view === null) return "#/security";
  const q = new URLSearchParams({ view: v.view });
  if (v.state !== null) q.set("state", STATE_WORD[v.state]);
  if (v.writes) q.set("writes", "1");
  if (v.leaveOpen) q.set("open", "0");
  if (v.behind) q.set("callers", "checked");
  if (v.group !== "code") q.set("group", v.group);
  if (v.notEncrypted) q.set("encryption", "no");
  if (v.calls) q.set("calls", "1");
  if (v.notKnown) q.set("known", "0");
  if (v.q !== "") q.set("q", v.q);
  if (v.entry !== null) q.set("entry", v.entry);
  if (v.key !== null) q.set("key", v.key);
  return `#/security?${q.toString()}`;
}
