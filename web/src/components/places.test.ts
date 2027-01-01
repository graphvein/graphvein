// Every component that shows a file with a line has the code icon and the
// editor's logo, or its reason in places.ts. A new one fails here until it has
// either.

import { expect, it } from "vitest";

import { WITHOUT_PAIR } from "@/components/places";

const SOURCES = import.meta.glob<string>("/src/**/*.tsx", { query: "?raw", import: "default", eager: true });

/** What writes a file with a line: the shared pieces, or a line after a colon
 * or the word line. */
const SHOWS = [
  /<(?:WrappedPath|PathTail|PlaceLink|PlaceNames)\b/,
  /:\$\{String\([A-Za-z_.?]*(?:\b|_)line\b/i,
  /[:}]\{(?:String\()?[A-Za-z_.?]*\b(?:line|start_line)\)?\}/,
  /\bline (?:\$\{String\(|\{(?:String\()?)[A-Za-z_.?]*\bline\b/,
];

/** What shows the code of a place. */
const PAIR = /<(?:PlacePair|RowPair|PeekPopover|CodeButton|PeekButton|FilePlace|LoginPlace|CodePeek|PlaceCode|ChipPlace|CallActions)\b/;

/** parts are the top-level functions and constants of a file. */
function parts(text: string): { name: string; body: string }[] {
  const at = [...text.matchAll(/^(?:export )?(?:default )?(?:async )?(?:function|const|class) ([A-Za-z0-9_]+)/gm)];
  return at.map((m, i) => ({
    name: m[1] ?? "",
    body: text
      .slice(m.index, at[i + 1]?.index)
      .split("\n")
      .filter((l) => !/^\s*(?:\/\/|\/?\*)/.test(l) && !/\bkey=\{`[^`]*`\}\s*$/.test(l))
      .join("\n")
      .replace(/\b(?:key|place)=\{`[^`]*`\}/g, ""),
  }));
}

const shown = Object.entries(SOURCES).flatMap(([path, text]) => {
  const file = path.replace("/src/", "");
  if (file.includes(".test.") || file.startsWith("test/")) return [];
  return parts(text)
    .filter((p) => SHOWS.some((s) => s.test(p.body)))
    .map((p) => ({ id: `${file}#${p.name}`, pair: PAIR.test(p.body) }));
});

it("finds the places of the app", () => {
  expect(shown.length).toBeGreaterThan(50);
});

it("has the code beside every place, or a reason", () => {
  expect(shown.filter((s) => !s.pair && WITHOUT_PAIR[s.id] === undefined).map((s) => s.id)).toEqual([]);
});

it("keeps no reason that is not needed any more", () => {
  const needed = new Set(shown.filter((s) => !s.pair).map((s) => s.id));
  expect(Object.keys(WITHOUT_PAIR).filter((id) => !needed.has(id))).toEqual([]);
});

it("writes each reason as a sentence", () => {
  for (const [id, reason] of Object.entries(WITHOUT_PAIR)) expect(reason, id).toMatch(/^[A-Z].{15,}\.$/);
});
