// T026 AG-RF review fixes in the UI: one wording for a query builder's
// table access (C2), the deploy-tied note (C8), served paths in the Links
// Links tab (B3) and the unassigned root's kind row (C10).
import { describe, expect, it } from "vitest";

import { label } from "@/lib/labels";
import { kindRow } from "@/sections/architecture/kindText";
import { memberPath } from "@/sections/architecture/LinksTab";

describe("AG-RF review fixes", () => {
  it("words a query builder's access as builds a query on, in both styles (C2)", () => {
    expect(label("plain", "dbAccess", { reads: 2, builds: 13, writes: 4, mayAlsoUse: 0 }).text).toBe("reads 2 · builds a query on 13 · writes 4");
    expect(label("technical", "dbAccess", { reads: 2, builds: 13, writes: 4, mayAlsoUse: 1 }).text).toBe("R 2 · B 13 · W 4 · ? 1");
    expect(label("plain", "tableAccess", { reads: [], writes: [], builds: ["fact"], detail: "" }).text).toBe("Builds a query on · 1.0");
  });

  it("separates services without an image of their own in the tied note (C8)", () => {
    const text = label("plain", "deployTied", { services: ["db (compose.yml)"], followers: ["db (compose.deploy.yml)", "db (compose.override.yml)"], cards: ["SQLModel schema"] }).text;
    expect(text).toBe("Not listed: db (compose.yml), the database service whose image is on the SQLModel schema card; db (compose.deploy.yml), db (compose.override.yml), same-name services without an image of their own");
  });

  it("lists the served path (B3)", () => {
    const m = { source: "client_call:a", target: "route:b", method: "GET", path: "/", full_path: "/api/v1/items/", prefix_path: null, assumptions: [], command: null, tier: "fact", auth: null, source_repository: null, target_repository: null };
    expect(memberPath(m)).toBe("/api/v1/items/");
  });

  it("gives the unassigned root its own kind row (C10)", () => {
    expect(kindRow("unassigned_files")).toBe("CK7");
    expect(label("plain", "archKind", { kind: "unassigned_files", framework: null, row: "CK7" }).text).toBe("Unassigned files");
  });

  it("names a Compose service's folder with no other kind a deploy service (CK12)", () => {
    expect(kindRow("deploy_service")).toBe("CK12");
    expect(label("plain", "archKind", { kind: "deploy_service", framework: null, row: "CK12" }).text).toBe("Deploy service");
  });
});
