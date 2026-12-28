import { describe, expect, it } from "vitest";

import { fetchUnread, parseUnread, unreadPath } from "@/api/unread";
import { chosenRow, helpText, keptItems, leadText, memberRows, pageText, parseUnreadParams, schemaCause, underText, unreadHash } from "@/sections/unread/model";
import { craftedSummary } from "@/test/schemaFixtures";
import { cause, causeItem, question, questionCause, questionsAnswer, unreadPage } from "@/test/unreadFixtures";

const paths = cause("route_paths", "3 routes show only part of their path", [causeItem({ method: "GET", code: "…/x", file: "a.go", line: 4 })]);
const calls = cause("client_calls", "2 client calls have an unknown address", [causeItem({ code: "url", detail: "in load", file: "a.ts", line: 9, more: 2, right: "3 places" })]);
const formats = cause("formats", "4 files are in formats Graphvein doesn't read", [], { also: true });

describe("rows", () => {
  it("puts a question into the cause it helps with, and answers no longer used first", () => {
    const answered = question({ key: "k2", declared: { value: "/", line: 3, used: false, reason: "gone" } });
    const m = memberRows(unreadPage([paths, calls, formats]), questionsAnswer([question(), answered]), null);
    expect(m.rows.map((r) => r.id)).toEqual(["unused_answers", "route_paths", "client_calls"]);
    expect(m.also.map((r) => r.id)).toEqual(["formats"]);
    expect(m.rows.map(helpText)).toEqual(["", "1 answer fixes this", ""]);
  });

  it("keeps a row for the answers of a cause that is gone", () => {
    const q = question({ declared: { value: "/", line: 3, used: true, reason: null } });
    const a = questionsAnswer([q]);
    const m = memberRows(unreadPage([calls]), a, null);
    expect(m.rows.map((r) => [r.id, r.title, r.cause === null, helpText(r)])).toEqual([
      ["client_calls", "2 client calls have an unknown address", false, ""],
      ["route_paths", "Questions about route_paths", true, ""],
    ]);
    // An answer is nothing that could not be read.
    expect(leadText([m])).toBe(unreadPage([calls]).lead);
  });

  it("names the model sources of the schema summary, and counts them in the lead", () => {
    const schema = schemaCause(craftedSummary({ refused_sources: [{ tool: "gorm", file: "go.mod", code: "schema_model_not_proven", message: "go.mod: GORM module example.com/app is not read: no gorm.Open site is read" }] }));
    expect(schema?.first.groups[0]?.items[0]).toMatchObject({ code: "go.mod", text: "GORM models: GORM module example.com/app is not read: no gorm.Open site is read" });
    expect(schemaCause(craftedSummary({ refused_sources: [] }))).toBeNull();
    expect(leadText([memberRows(unreadPage([calls]), null, schema)])).toBe("Graphvein read this repository, except for 2 things. Other views show what depends on them as unknown.");
  });

  it("writes one lead for several repositories", () => {
    const member = (repository: string, causes = [calls]) => memberRows(unreadPage(causes, { repository }), null, null);
    expect(leadText([member("a"), member("b", [])])).toBe("Graphvein read these 2 repositories, except for 1 thing. Other views show what depends on it as unknown.");
    expect(leadText([member("a", []), member("b", [])])).toBe("Nothing is missing in the code that Graphvein reads in these repositories.");
  });

  it("chooses the row the address names, else the first", () => {
    const list = [memberRows(unreadPage([paths, calls, formats], { repository: "a" }), null, null), memberRows(unreadPage([calls], { repository: "b" }), null, null)];
    expect(chosenRow(list, { cause: null, in: null })?.key).toBe("a/route_paths");
    expect(chosenRow(list, { cause: "client_calls", in: "b" })?.key).toBe("b/client_calls");
    expect(chosenRow(list, { cause: "formats", in: null })?.key).toBe("a/formats");
    expect(chosenRow(list, { cause: "gone", in: null })?.key).toBe("a/route_paths");
    expect(chosenRow([], { cause: null, in: null })).toBeNull();
  });
});

describe("address", () => {
  it("keeps the cause and the view, and what other parts of the page wrote", () => {
    const hash = unreadHash({ cause: "function_calls:java", all: true }, "#/unread?service=cart&tests=1");
    expect(parseUnreadParams(hash)).toEqual({ tests: true, member: null, cause: "function_calls:java", in: null, all: true });
    expect(hash).toContain("service=cart");
    expect(unreadHash({ tests: false, cause: null, all: false }, "#/unread?tests=1&cause=x&all=1")).toBe("#/unread");
  });
});

describe("items", () => {
  it("names a file once, and further places by their number", () => {
    expect(underText(causeItem({ code: "url", detail: "in load", file: "a.ts", line: 9, more: 2 }))).toBe("in load · a.ts:9 and 2 more");
    expect(underText(causeItem({ code: "a.ts", text: "Not read: settings", file: "a.ts" }))).toBe("Not read: settings");
    expect(underText(causeItem({ text: "inline function", file: "a.ts", line: 1 }))).toBe("a.ts:1");
  });

  it("filters by every part of a line", () => {
    const g = calls.first.groups[0];
    if (g === undefined) throw new Error("no group");
    expect(keptItems(g, " LOAD ")).toHaveLength(1);
    expect(keptItems(g, "other")).toHaveLength(0);
  });
});

describe("copied text", () => {
  it("has the rows' words, the whole lists with their codes, and the questions", () => {
    const more = cause("client_calls", "2 client calls have an unknown address", [causeItem({ code: "url", file: "a.ts", line: 9 })], { more: [causeItem({ code: "base", file: "b.ts", line: 1 })] });
    const answered = question({ kind: "env_base", key: "base", question: "Where does `base` point?", declared: { value: "/v1", line: 3, used: true, reason: null } });
    const a = questionsAnswer([question()], "route_paths");
    a.questions.items.push(answered);
    a.causes.push(questionCause("client_calls", [], { answered: [{ kind: "env_base", key: "base" }] }));
    const text = pageText([memberRows(unreadPage([paths, more, formats]), a, null)], a).join("\n");
    expect(text).toContain("3 routes show only part of their path. Something may be missing. 1 answer fixes this\n");
    expect(text).toContain("[stored_code]");
    expect(text).toContain("  - GET …/x · a.go:4");
    expect(text).toContain("  - base · b.ts:1");
    expect(text).toContain("  - What prefix does r.Route(base,…) (server/api.go:15) add in front of its 3 routes?");
    expect(text).toContain("declared by you: Where does base point? Your answer: /v1");
    expect(text.indexOf("Also not read")).toBeLessThan(text.indexOf("4 files are in formats"));
  });
});

describe("request", () => {
  it("asks for the causes, and refuses an answer of another form", () => {
    expect(unreadPath({ scope: "production", member: "all" })).toBe("/api/v0/unread/causes?scope=production&limit=2000");
    expect(unreadPath({ scope: "all", member: "web", service: "cart", limit: 1 })).toBe("/api/v0/unread/causes?scope=all&limit=1&repository=web&service=cart");
    expect(typeof fetchUnread).toBe("function");
    expect(() => parseUnread({ api_version: 0, repository: "app" })).toThrow();
  });
});
