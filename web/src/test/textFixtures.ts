// Text search answers for the jump-to tests, in the shape parseTextSearch
// gives.

import type { TextAnswer, TextFile, TextMatch, TextPlace, TextScope } from "@/api/searchText";

const none = { lines: 0, files: 0 };

export function textMatch(line: number, text: string, word: string, place: TextPlace | null = null): TextMatch {
  const at = text.indexOf(word);
  return { line, text, ranges: at < 0 ? [] : [[at, at + word.length]], in: place, ide: { link: `vscode://file/r/${String(line)}`, line, column: 1, exact: true, line_only: false, caveat: null } };
}

export function functionPlace(name: string): TextPlace {
  return { id: `function:a.ts#${name}`, kind: "function", name, method: null, path: null, test: false };
}

export function textFile(file: string, matches: TextMatch[], over: Partial<TextFile> = {}): TextFile {
  return { repository: "app", file, id: `file:${file}#${file}`, scope: "production", changed: false, lines: matches.length, matches, ...over };
}

export function textAnswer(files: TextFile[], over: Partial<TextAnswer> = {}): TextAnswer {
  const total = { lines: files.reduce((n, f) => n + f.lines, 0), files: files.length };
  const reach = { searched: 12, not_reached: 0, not_read: 0, long_lines: 0, path_files: 12 };
  const by_scope: Record<TextScope, { lines: number; files: number }> = { production: total, test: none, documentation: none, generated: none, all: total };
  return {
    project: null,
    query: "retry",
    scope: "production",
    total,
    by_scope,
    ...reach,
    time_limit_seconds: 10,
    offset: 0,
    limit: 100,
    members: [{ repository: "app", indexed: true, checkout: true, ide: { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "builtin" }, total, ...reach }],
    files,
    ...over,
  };
}
