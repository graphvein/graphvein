import { describe, expect, it } from "vitest";

import { NO_OPTIONS, addPage, failureText, fitLine, limitText, moreText, nextFile, nothingText, notSearched, pieces, reachText, resultText, textRows, type TextAsked } from "@/shell/textModel";
import { functionPlace, textAnswer, textFile, textMatch } from "@/test/textFixtures";

const asked: TextAsked = { ...NO_OPTIONS, q: "retry", member: "all" };
const save = functionPlace("save");
const two = textAnswer([textFile("a.ts", [textMatch(1, "retry one", "retry", save), textMatch(2, "retry two", "retry", save), textMatch(9, "retry", "retry")]), textFile("b.ts", [textMatch(4, "x retry", "retry")])]);

describe("rows", () => {
  it("names a file and what is around a line once", () => {
    expect(textRows(two).map((r) => [r.file.file, r.match.line, r.head, r.place])).toEqual([
      ["a.ts", 1, true, true],
      ["a.ts", 2, false, false],
      ["a.ts", 9, false, false],
      ["b.ts", 4, true, false],
    ]);
    expect(textRows(null)).toEqual([]);
  });
  it("goes from file to file and around", () => {
    const rows = textRows(two);
    expect([nextFile(rows, 1, 1), nextFile(rows, 3, 1), nextFile(rows, 1, -1), nextFile(rows, 3, -1), nextFile([], 0, 1)]).toEqual([3, 0, 3, 0, -1]);
  });
  it("joins a page that starts inside the last file", () => {
    const first = textAnswer([textFile("a.ts", [textMatch(1, "retry", "retry")], { lines: 2 })], { total: { lines: 3, files: 2 } });
    const next = textAnswer([textFile("a.ts", [textMatch(5, "retry", "retry")], { lines: 2 }), textFile("b.ts", [textMatch(1, "retry", "retry")])], { offset: 1, total: { lines: 3, files: 2 } });
    const all = addPage(first, next);
    expect(textRows(all).map((r) => `${r.file.file}:${String(r.match.line)}`)).toEqual(["a.ts:1", "a.ts:5", "b.ts:1"]);
    expect(moreText(first, 100)).toBe("Show the next 2 of 3 lines");
    expect(moreText(all, 100)).toBeNull();
  });
});

describe("a line", () => {
  it("is cut at its matched parts", () => {
    expect(pieces("a retry b", [[2, 7]])).toEqual([{ text: "a ", match: false }, { text: "retry", match: true }, { text: " b", match: false }]);
    expect(pieces("plain", [])).toEqual([{ text: "plain", match: false }]);
  });
  it("loses its start only when the match would not be seen", () => {
    const text = `${"x".repeat(50)}retry${"y".repeat(50)}`;
    expect(fitLine(text, [[50, 55]], 60).text).toBe(text);
    expect(fitLine(text, [[50, 55]], 0).text).toBe(text);
    const cut = fitLine(text, [[50, 55]], 30);
    expect(cut.text.startsWith("…xxxxxxxxxxretry")).toBe(true);
    expect(cut.ranges).toEqual([[11, 16]]);
    // Never half of an emoji.
    const smile = fitLine(`${"😀".repeat(20)}retry`, [[40, 45]], 9);
    expect(smile.text).toBe("…😀😀retry");
    expect(smile.ranges).toEqual([[5, 10]]);
  });
});

describe("the sentences", () => {
  it("count what was found and read", () => {
    expect(resultText(two)).toBe("Text matches, not facts · 4 lines in 2 files · 12 files searched");
    expect(resultText(textAnswer([textFile("a.ts", [textMatch(1, "retry", "retry")])], { searched: 1 }))).toBe("Text matches, not facts · 1 line in 1 file · 1 file searched");
    expect(reachText(two)).toBe("");
    expect(reachText({ ...two, long_lines: 1, not_read: 2 })).toBe("1 line is longer than 4,096 bytes: only the start was searched.\n2 indexed files could not be read now (deleted, larger than 4 MB, or no longer text).");
  });
  it("say that the time was up, and mark the counts", () => {
    const a = { ...two, searched: 9_665, not_reached: 568 };
    expect(limitText(two)).toBeNull();
    expect(limitText(a)).toEqual({ bold: "Stopped after 10 seconds.", rest: "568 of 10.2K files were not searched. Search in one folder, or for a longer text." });
    expect(resultText(a)).toBe("Text matches, not facts · 4+ lines in 2+ files · 9,665 files searched");
  });
  it("say why there are no lines", () => {
    const none = textAnswer([]);
    expect(nothingText(two, asked)).toBeNull();
    expect(nothingText(none, asked)?.title).toBe("“retry” is not in the 12 files searched.");
    expect(nothingText(none, { ...asked, regexp: true })?.title).toBe("No line of the 12 files searched matches “retry”.");
    expect(nothingText({ ...none, by_scope: { ...none.by_scope, generated: { lines: 6, files: 1 } } }, asked)).toEqual({ title: "No line of production code contains “retry”.", detail: null, elsewhere: [{ scope: "generated", label: "Show 6 lines in generated files" }] });
    expect(nothingText({ ...none, path_files: 0 }, { ...asked, path: "web/scr" })?.title).toBe("No indexed file is at or below “web/scr”.");
    expect(nothingText({ ...none, path_files: 0 }, { ...asked, path: "*.tsy" })?.title).toBe("No indexed file matches “*.tsy”.");
    const member = none.members[0];
    if (member === undefined) throw new Error("fixture changed");
    expect(nothingText({ ...none, members: [{ ...member, indexed: false }] }, asked)?.title).toBe("Not indexed: app.");
    const away = { ...none, members: [{ ...member, checkout: false }] };
    expect(nothingText(away, asked)?.title).toBe("No file was searched.");
    expect(notSearched(away)).toEqual(["Not searched in app: no checkout here"]);
  });
  it("say what is wrong with a text without the error's code", () => {
    expect(failureText('bad_request: the text to search for is empty')).toBe("The text to search for is empty.");
    expect(failureText("the server did not answer within 15 s")).toBe("The search failed: the server did not answer within 15 s");
  });
});
