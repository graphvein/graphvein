// The server keeps the answers of the Overview with the index, under the
// addresses the page asks for (savedRequests in
// internal/server/savedanswers.go, held against the same file). A request that changes here without that
// list would make the first page after a start slow again.
import { describe, expect, it } from "vitest";

import saved from "../../../../internal/server/testdata/overview-requests.json";

import { architecturePath } from "@/api/architecture";
import { endpointsPath } from "@/api/endpoints";
import { SCHEMA_SUMMARY_PATH } from "@/api/schema";
import { securityPath } from "@/api/security";
import { unreadPath } from "@/api/unread";

import overview from "./OverviewSection.tsx?raw";

const sorted = (path: string) => {
  const [p = "", q = ""] = path.split("?");
  const query = new URLSearchParams(q);
  // Says how the answer is served, not which one.
  query.delete("wait");
  query.sort();
  return `${p}?${query.toString()}`;
};

describe("the Overview's requests", () => {
  it("are the ones the server keeps answers for", () => {
    const asked = [architecturePath("production"), endpointsPath({ scope: "production", root: null }), SCHEMA_SUMMARY_PATH, securityPath({}), unreadPath({ scope: "production", limit: 1, asOfRun: true })].map(sorted);
    expect(saved.map(sorted)).toEqual(asked);
    // The calls above are the page's own.
    for (const call of ['architectureClient.overview("production"', 'client.endpoints({ scope: "production", root: null }', "client.overview({}", 'unreadFetcher({ scope: "production", limit: 1, asOfRun: true,']) expect(overview).toContain(call);
  });
});
