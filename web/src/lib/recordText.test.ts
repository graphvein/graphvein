import { describe, expect, it } from "vitest";

import { parseInline, parseRecordText, plainInline, resolveLink, type Block } from "@/lib/recordText";

const kinds = (list: Block[]) => list.map((b) => b.t);

describe("parseRecordText", () => {
  it("reads headings, paragraphs, code, quotes, rules and tables", () => {
    const text = "Title\n=====\n\nOne\ntwo.\n\n## Next ##\n\n```go\n# no heading\n```\n\n> quoted\n> - item\n\n---\n\n| A | B |\n|---|:-:|\n| `x|y` | 2 |\n| only |\n";
    const b = parseRecordText(text);
    expect(kinds(b)).toEqual(["heading", "paragraph", "heading", "code", "quote", "rule", "table"]);
    expect(b[0]).toMatchObject({ level: 1 });
    expect(b[1]).toMatchObject({ c: [{ t: "text", v: "One two." }] });
    expect(b[3]).toMatchObject({ v: "# no heading" });
    expect(b[4]).toMatchObject({ blocks: [{ t: "paragraph" }, { t: "list" }] });
    expect(b[6]).toMatchObject({ rows: [[[{ t: "code", v: "x|y" }], [{ t: "text", v: "2" }]], [[{ t: "text", v: "only" }], []]] });
  });

  it("reads nested lists, task lists and lazy lines", () => {
    const b = parseRecordText("- one\n  - inner\n  more\n- [x] done\n\n  second paragraph\n- three\nlazy\n\n3. third\n4. fourth\n");
    expect(kinds(b)).toEqual(["list", "list"]);
    const [first, second] = b;
    if (first?.t !== "list" || second?.t !== "list") throw new Error("no lists");
    expect(first.items.map((i) => i.done)).toEqual([null, true, null]);
    expect(kinds(first.items[0]?.blocks ?? [])).toContain("list");
    expect(kinds(first.items[1]?.blocks ?? [])).toEqual(["paragraph", "paragraph"]);
    expect(second).toMatchObject({ ordered: true, start: 3 });
  });

  it("drops comments and never makes markup of a tag", () => {
    expect(parseRecordText("<!-- note\nof the template -->\nText <b>x</b>")).toEqual([{ t: "paragraph", c: [{ t: "text", v: "Text <b>x</b>" }] }]);
    // A comment that never ends hides nothing but itself.
    expect(parseRecordText("`<!--` is how a comment starts\n\nnext")).toHaveLength(2);
  });

  it("ends for every text, however its marks are nested", () => {
    for (const s of ["*".repeat(5000), "[".repeat(5000), "`".repeat(4999), "> ".repeat(3000), "- ".repeat(3000), "|".repeat(3000), "\n".repeat(20000), "_a".repeat(4000)]) expect(Array.isArray(parseRecordText(s))).toBe(true);
  });
});

describe("parseInline", () => {
  it("reads code, emphasis, links and pictures", () => {
    expect(parseInline("**b** *i* `a*b` snake_case_name ~~s~~")).toEqual([
      { t: "strong", c: [{ t: "text", v: "b" }] },
      { t: "text", v: " " },
      { t: "em", c: [{ t: "text", v: "i" }] },
      { t: "text", v: " " },
      { t: "code", v: "a*b" },
      { t: "text", v: " snake_case_name " },
      { t: "strike", c: [{ t: "text", v: "s" }] },
    ]);
    expect(parseInline('[a](b(c).md "title") ![pic](x.png) <https://e.org>')).toMatchObject([{ t: "link", href: "b(c).md" }, { t: "text" }, { t: "image", href: "x.png", alt: "pic" }, { t: "text" }, { t: "link", href: "https://e.org" }]);
    expect(plainInline(parseInline("2 * 3 * 4 and [x] and \\*y\\*"))).toBe("2 * 3 * 4 and [x] and *y*");
  });

  it("follows a link whose address stands elsewhere", () => {
    expect(parseRecordText("See [the plan][p] and [p].\n\n[p]: ../plan.md 'Plan'\n")).toMatchObject([{ c: [{ t: "text" }, { t: "link", href: "../plan.md" }, { t: "text" }, { t: "link", href: "../plan.md" }, { t: "text" }] }]);
  });
});

describe("resolveLink", () => {
  it("keeps inside the repository what is inside", () => {
    const at = "docs/adr/0001-a.md";
    expect(resolveLink(at, "0002-b.md#why")).toEqual({ kind: "file", path: "docs/adr/0002-b.md" });
    expect(resolveLink(at, "../../src/a%20b.ts")).toEqual({ kind: "file", path: "src/a b.ts" });
    expect(resolveLink(at, "/README.md")).toEqual({ kind: "file", path: "README.md" });
    expect(resolveLink(at, "#why")).toEqual({ kind: "here" });
    for (const href of ["https://e.org/x", "//e.org/x", "javascript:alert(1)", "data:text/html,x", "../../../out.md", "..\\x"]) expect(resolveLink(at, href)).toEqual({ kind: "outside", address: href });
  });
});
