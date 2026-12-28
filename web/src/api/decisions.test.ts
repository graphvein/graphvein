import { afterEach, describe, expect, it, vi } from "vitest";

import { httpDecisionsClient, parseDecision, parseDecisions, parseNamed } from "@/api/decisions";
import { rawDetail, rawList, SHOP } from "@/test/decisionFixtures";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("decisions guards", () => {
  it("reads the list and one record", () => {
    const d = parseDecisions(rawList(SHOP));
    expect(d.records.map((r) => r.number)).toEqual(["0001", "0002", "0003", "0004"]);
    expect(d.records[1]?.replaced_by[0]?.path).toBe("docs/adr/0004-provider.md");
    expect(d.records[2]?.date).toMatchObject({ text: null, day: null, reason: "no_date" });
    const one = parseDecision(rawDetail(SHOP[0] ?? { path: "", title: "", group: "" }));
    expect(one.text).toMatchObject({ state: null, truncated: false });
    expect(one.mentions.at(-1)).toMatchObject({ reason: "file_missing", targets: [] });
  });

  it("refuses a body of another shape", () => {
    expect(() => parseDecisions({ ...rawList(SHOP), records: null })).toThrow("decisions.records");
    expect(() => parseDecisions({ ...rawList(SHOP), known: "yes" })).toThrow("known");
    expect(() => parseNamed({ api_version: 0, known: true, total: 1, named: [{}] })).toThrow("named");
  });

  it("reads every page of a long list", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", (url: string) => {
      asked.push(url);
      const offset = Number(new URL(url, "http://x").searchParams.get("offset") ?? "0");
      return Promise.resolve(new Response(JSON.stringify(rawList(SHOP.slice(offset, offset + 2), { total: 4 })), { status: 200, headers: { "Content-Type": "application/json" } }));
    });
    const d = await httpDecisionsClient.list({}, {});
    expect(d.records).toHaveLength(4);
    expect(asked).toHaveLength(2);
    asked.length = 0;
    await httpDecisionsClient.list({ limit: 1 }, {});
    expect(asked).toHaveLength(1);
  });
});
