import { describe, expect, it } from "vitest";

import { NO_PARAMS, parseSecurityParams, securityHash, type SecurityParams } from "@/sections/security/params";

describe("the address of Security", () => {
  const cases: [string, Partial<SecurityParams>][] = [
    ["#/security", {}],
    ["#/security?view=routes&state=none&writes=1", { view: "routes", state: "none_seen", writes: true }],
    ["#/security?view=routes&state=none&open=0&callers=checked&q=api", { view: "routes", state: "none_seen", leaveOpen: true, behind: true, q: "api" }],
    ["#/security?view=routes&state=unknown&key=route%3Aa", { view: "routes", state: "not_known", key: "route:a" }],
    ["#/security?view=passwords&group=test&entry=passwords.code", { view: "passwords", group: "test", entry: "passwords.code" }],
    ["#/security?view=ports", { view: "ports" }],
    ["#/security?view=outside&encryption=no&calls=1", { view: "outside", notEncrypted: true, calls: true }],
    ["#/security?view=callers&known=0", { view: "callers", notKnown: true }],
  ];
  it.each(cases)("%s goes there and back", (hash, p) => {
    expect(securityHash(p)).toBe(hash);
    expect(parseSecurityParams(hash)).toEqual({ ...NO_PARAMS, ...p });
  });

  it("falls back to the dashboard for a table it doesn't know", () => {
    expect(parseSecurityParams("#/security?view=secrets&state=none")).toEqual(NO_PARAMS);
    expect(parseSecurityParams("#/security?view=routes&state=protected&group=x").state).toBeNull();
  });
});
