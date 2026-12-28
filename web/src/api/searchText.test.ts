import { describe, expect, it } from "vitest";

import golden from "../../../internal/server/testdata/search-text.golden.json";
import { ApiFormatError } from "@/api/endpoints";
import { parseTextSearch, searchTextPath } from "@/api/searchText";
import { sourcePagePath } from "@/api/source";

const bodies = golden as Record<string, unknown>;

describe("parseTextSearch", () => {
  it("reads every answer of the server's golden", () => {
    expect(Object.keys(bodies).length).toBeGreaterThan(4);
    for (const body of Object.values(bodies)) {
      const a = parseTextSearch(body);
      expect(a.by_scope.all.lines).toBeGreaterThanOrEqual(a.total.lines);
      for (const f of a.files) for (const m of f.matches) for (const [from, to] of m.ranges) expect(m.text.slice(from, to)).toMatch(/orders|insert into|update/i);
    }
  });

  it("refuses matched parts outside the line", () => {
    const body = structuredClone(bodies["q=orders.created"]) as { files: { matches: { ranges: number[][] }[] }[] };
    const m = body.files[0]?.matches[0];
    if (m === undefined) throw new Error("fixture changed");
    for (const ranges of [[[0, 9999]], [[3, 3]], [[5, 8], [2, 4]], [[1]]]) {
      m.ranges = ranges;
      expect(() => parseTextSearch(body)).toThrow(ApiFormatError);
    }
  });
});

describe("the requests", () => {
  const base = { q: "a b&c", regexp: false, caseSensitive: false, scope: "production", path: "", offset: 0, limit: 100 } as const;
  it("names only what is not the default", () => {
    expect(searchTextPath(base)).toBe("/api/v0/search/text?q=a+b%26c&scope=production&limit=100");
    expect(searchTextPath({ ...base, regexp: true, caseSensitive: true, path: "web/**", offset: 100, editor: "zed", project: { member: "all", first: "api" } })).toBe("/api/v0/search/text?q=a+b%26c&regexp=1&case=1&path=web%2F**&scope=production&limit=100&offset=100&editor=zed&first=api");
    expect(searchTextPath({ ...base, project: { member: "api" } })).toContain("&repository=api");
  });
  it("asks for a page of a file with the text to mark", () => {
    expect(sourcePagePath({ id: "file:a.ts#a.ts", from: 401, repository: "api", mark: { q: "x+", regexp: true, caseSensitive: false } })).toBe("/api/v0/source?id=file%3Aa.ts%23a.ts&from=401&mark=x%2B&regexp=1&repository=api");
  });
});
