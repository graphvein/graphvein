// The login check filter of the endpoint list: which rows a state keeps,
// and how many routes each state has.

import type { EndpointRow, TransportSummary } from "@/api/endpoints";
import type { LoginState } from "@/api/loginCheck";

/** LoginFilter is the chosen state (null: all), whether the routes opened
 * on purpose are left out, and whether only those stay that nothing but
 * routes with a login check call (both state none_seen only). */
export interface LoginFilter {
  state: LoginState | null;
  leaveOpen: boolean;
  behind?: boolean;
}

export const NO_LOGIN_FILTER: LoginFilter = { state: null, leaveOpen: false };

export interface LoginCounts {
  /** The routes with an answer; the others have no login check marker. */
  total: number;
  by: Record<LoginState, number>;
  /** The routes of none_seen that are open on purpose. */
  open: number;
  /** The routes of none_seen that only routes with a login check call. */
  behind: number;
}

/** loginCounts counts the rows that carry a login check. */
export function loginCounts(rows: readonly EndpointRow[]): LoginCounts {
  const out: LoginCounts = { total: 0, by: { none_seen: 0, not_known: 0, seen: 0, declared: 0 }, open: 0, behind: 0 };
  for (const r of rows) {
    if (r.login_check === undefined) continue;
    out.total++;
    out.by[r.login_check.state]++;
    if (r.login_check.state === "none_seen" && r.login_check.open) out.open++;
    if (r.login_check.state === "none_seen" && r.login_check.behind) out.behind++;
  }
  return out;
}

/** keepsLogin says whether the filter keeps a row. */
export function keepsLogin(row: EndpointRow, f: LoginFilter): boolean {
  if (f.state === null) return true;
  const b = row.login_check;
  if (f.behind === true && b?.behind !== true) return false;
  return b !== undefined && b.state === f.state && !(f.state === "none_seen" && f.leaveOpen && b.open);
}

/** withLogin are the transports whose rows carry a login check. */
export function withLogin(transports: readonly TransportSummary[]): TransportSummary[] {
  return transports.filter((t) => t.endpoints.some((r) => r.login_check !== undefined));
}
