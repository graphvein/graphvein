import { describe, expect, it } from "vitest";

import { assumption, assumptionTitle, middlewareAssumption, parsePlace, projectAssumption, sharedLine, type Assumption } from "@/lib/assumptions";
import { codeName, namesText } from "@/lib/words";

const CALLER = { one: "caller", many: "callers" };
const places = (n: number) => Array.from({ length: n }, (_, i) => parsePlace(`src/a${String(i)}.ts:3`));
const axios = (id: string, n: number): Assumption =>
  assumption({ id, rule: "AX-V1", text: `the code at src/a0.ts:3 and ${String(n - 1)} more, which Graphvein could not follow, does not change the address of requests made with axios`, short: `${String(n)} places Graphvein couldn't follow don't change where axios sends requests`, places: places(n) });
const mw = (...names: string[]) => middlewareAssumption("SH-V1", names.map((name, i) => ({ file: "app.js", line: i + 1, name })));

function text(items: string[][], all: Assumption[], noun = CALLER): string | null {
  const l = sharedLine(items, all, noun);
  return l === null ? null : l.only !== null ? `${l.only.before}${l.only.lead ?? ""}${l.only.after}` : l.text;
}

describe("the line above a list (developer decision 2026-12-23)", () => {
  it("counts the items and the assumptions", () => {
    const all = [axios("a", 16), axios("b", 8), assumption({ id: "c", text: "the server serves the API under the path in the page's <base href>" })];
    expect(text([["a", "b", "c"], ["a", "b", "c"], ["a", "b", "c"]], all)).toBe("All 3 callers rest on 3 assumptions");
    expect(text([["a", "b", "c"], ["a"]], all)).toBe("Both callers rest on 3 assumptions");
    expect(text([["a", "b"], []], all)).toBe("1 of 2 callers rests on 2 assumptions");
    expect(text([["a", "b"], ["a"], []], all)).toBe("2 of 3 callers rest on 2 assumptions");
    expect(text([["a", "b"]], all)).toBe("This caller rests on 2 assumptions");
  });

  it("is nothing when no item rests on any", () => {
    expect(text([[], []], [axios("a", 2)])).toBeNull();
    expect(text([], [axios("a", 2)])).toBeNull();
  });

  it("is the sentence itself for one short assumption, and the count for a long one", () => {
    const responses = { one: "response", many: "responses" };
    const five = [["SH-V1"], ["SH-V1"], ["SH-V1"], ["SH-V1"], ["SH-V1"], [], []];
    expect(text(five, [mw("requireJwtAuth", "checkBan")], responses)).toBe("5 of 7 responses assume that requireJwtAuth and checkBan don't change them.");
    expect(text([["SH-V1"], []], [mw("checkBan")], responses)).toBe("1 of 2 responses assumes that checkBan doesn't change it.");
    expect(text([["SH-V1"], ["SH-V1"]], [mw("a", "b", "c", "d")], responses)).toBe("Both responses assume that 4 middleware functions don't change them.");
    // 100 characters: closed, though it is only one.
    expect(text([["a"], ["a"], ["a"]], [axios("a", 16)])).toBe("All 3 callers rest on 1 assumption");
  });

  it("offers the places in the sentence", () => {
    expect(axios("a", 16).lead).toBe("16 places");
    // A short text about another number of places is not cut.
    expect(assumption({ id: "a", text: "x", short: "16 places don't", places: places(3) }).lead).toBeNull();
    expect(mw("a", "b").lead).toBe("a and b");
  });
});

describe("the words of an assumption", () => {
  it("writes every form after 'assumes that', or as its own sentence", () => {
    expect(assumption({ id: "origin", text: "origin http://localhost:4000 assumed to be this repository's server" }).full).toBe("origin http://localhost:4000 is this repository's server");
    expect(assumption({ id: "UP-V1", text: "The route is served below a prefix the code does not fix." }).full).toBe("the route is served below a prefix the code does not fix");
    expect(assumption({ id: "RO-V2", text: "a mounted app's catch-all may answer first: assumes ..." }).clause).toBe("the routers registered before this route let the request through");
    expect(assumption({ id: "EA-3", text: "The committed program starts." }).isClause).toBe(false);
  });

  it("shortens a long text about a call's address, and keeps one that fits", () => {
    const base = (text: string) => assumption({ id: "AB-V1", text });
    const fits = "VITE_API_URL holds no path, so /api/items is the whole address";
    expect(base(fits).clause).toBe(fits);
    const long = "VITE_API_URL is empty or ends in /backend/api/v1, so /backend/api/v1/items/{id}/comments is the whole address";
    expect(base(long).clause).toBe("the base address in front of this call adds no other path");
    expect(base(long).full).toBe(long);
    const page = "neither the build nor the server changes the base address / set in web/src/main/webapp/index.html:7, so api/account means /api/account";
    expect(assumption({ id: "PB-V1", text: page }).clause).toBe("neither the build nor the server changes the base address set in the page");
  });

  it("names the base address a link between repositories leaves out", () => {
    const link = projectAssumption("matched across project repositories; base URL not proven; VITE_API is empty or ends in /v9");
    expect(link.clause).toBe("the base URL leads to that repository and adds no other path");
    expect(link.full).toBe("the base URL leads to the matched repository, which the code doesn't show, and VITE_API is empty or ends in /v9");
    expect(link.isClause).toBe(true);
  });

  it("puts the whole texts into the marker, never the short ones or an id", () => {
    const t = assumptionTitle([axios("AX-V1", 16), mw("a"), assumption({ id: "user_declared_wrapper", text: "graphvein.yaml declares x a wrapper" })]);
    expect(t).toBe("Assumes that the code at src/a0.ts:3 and 15 more, which Graphvein could not follow, does not change the address of requests made with axios,\nand that a doesn't change what this route sends.\ngraphvein.yaml declares x a wrapper.");
    expect(t).not.toMatch(/V1/);
  });
});

describe("words", () => {
  it("joins names and names code", () => {
    expect([namesText([]), namesText(["a"]), namesText(["a", "b"]), namesText(["a", "b", "c"])]).toEqual(["", "a", "a and b", "a, b and c"]);
    expect(codeName("(req,res,next)=>{res.set('a','*');next();}")).toBe("inline function");
    expect(codeName("async function (req, res) {}")).toBe("inline function");
    expect(codeName("<inline middleware>")).toBe("inline function");
    expect(codeName("cors()")).toBe("cors()");
    expect(codeName("canAccessAgentResource({requiredPermission:PermissionBits.EDIT,resourceIdParam:'id',})")).toBe("canAccessAgentResource(…)");
    expect(codeName("chatConfigMiddleware, ...steerLimiters, createMessageFilterPii({onFailure:report}), moderateText")).toBe("chatConfigMiddleware, ...steerLimiters, …");
  });
});
