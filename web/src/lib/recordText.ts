// The text of a decision record as blocks (T170). Records are written by
// other people in whatever Markdown their tools accept, so this parser never
// refuses a form: what it does not know stays the text it is. It makes no
// HTML and gives no address to load: a picture becomes its words and its
// address as text, a tag stays text, and what a link may do is decided by the
// component that draws it.

export type Inline =
  | { t: "text"; v: string }
  | { t: "code"; v: string }
  | { t: "strong" | "em" | "strike"; c: Inline[] }
  | { t: "break" }
  | { t: "link"; href: string; c: Inline[] }
  | { t: "image"; href: string; alt: string };

export interface ListItem {
  /** A task list's box; null for a plain item. */
  done: boolean | null;
  blocks: Block[];
}

export type Block =
  | { t: "heading"; level: number; c: Inline[] }
  | { t: "paragraph"; c: Inline[] }
  | { t: "code"; v: string }
  | { t: "quote"; blocks: Block[] }
  | { t: "list"; ordered: boolean; start: number; items: ListItem[] }
  | { t: "table"; head: Inline[][]; rows: Inline[][][] }
  | { t: "rule" };

/** DEPTH bounds nested lists, quotes and emphasis: deeper is text. */
const DEPTH = 12;

/** LONGEST bounds the run of text whose marks are read: a longer one is no
 * paragraph somebody wrote, and is shown as it is. */
const LONGEST = 20_000;

const FENCE = /^ {0,3}(`{3,}|~{3,})(.*)$/;
const HEADING = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$/;
const RULE = /^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$/;
const ITEM = /^( *)([-*+]|\d{1,9}[.)])(?:( +)(.*)|)$/;
const QUOTE = /^ {0,3}> ?/;
const SEPARATOR = /^ {0,3}\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;
const DEFINITION = /^ {0,3}\[([^\]^][^\]]*)\]:[ \t]*<?([^\s>]+)>?(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^)]*\)))?[ \t]*$/;

type Links = ReadonlyMap<string, string>;

const label = (s: string) => s.trim().toLowerCase().replace(/\s+/g, " ");

/** parseRecordText reads Markdown. */
export function parseRecordText(text: string): Block[] {
  const links = new Map<string, string>();
  const lines: string[] = [];
  let fence: string | null = null;
  let comment = false;
  for (const raw of text.split(/\r\n|\r|\n/)) {
    let line = raw.replace(/\t/g, "    ");
    if (fence !== null) {
      if (closes(line, fence)) fence = null;
      lines.push(line);
      continue;
    }
    // Comments are notes of the template, not of the record.
    if (comment) {
      const end = line.indexOf("-->");
      if (end === -1) continue;
      comment = false;
      line = line.slice(end + 3);
    }
    line = line.replace(/<!--.*?-->/g, "");
    const start = line.indexOf("<!--");
    if (start !== -1 && !line.slice(0, start).includes("`")) {
      comment = true;
      line = line.slice(0, start);
    }
    const open = FENCE.exec(line.trimStart());
    if (open !== null) fence = open[1] ?? null;
    const d = DEFINITION.exec(line);
    if (d !== null) {
      const key = label(d[1] ?? "");
      if (!links.has(key)) links.set(key, d[2] ?? "");
      continue;
    }
    lines.push(line);
  }
  return blocks(lines, links, 0);
}

function closes(line: string, fence: string): boolean {
  const t = line.trim();
  return t.length >= fence.length && t.startsWith(fence) && t === fence.charAt(0).repeat(t.length);
}

function blocks(lines: readonly string[], links: Links, depth: number): Block[] {
  const out: Block[] = [];
  let paragraph: string[] = [];
  const flush = () => {
    if (paragraph.length > 0) out.push({ t: "paragraph", c: parseInline(paragraph.join("\n"), links) });
    paragraph = [];
  };
  let i = 0;
  while (i < lines.length) {
    const line = lines[i] ?? "";
    if (line.trim() === "") {
      flush();
      i++;
      continue;
    }
    const fence = FENCE.exec(line);
    if (fence !== null && !(fence[1]?.startsWith("`") === true && fence[2]?.includes("`") === true)) {
      flush();
      const body: string[] = [];
      for (i++; i < lines.length && !closes(lines[i] ?? "", fence[1] ?? ""); i++) body.push(lines[i] ?? "");
      i++;
      out.push({ t: "code", v: body.join("\n") });
      continue;
    }
    if (paragraph.length === 0 && line.startsWith("    ")) {
      const body: string[] = [];
      for (; i < lines.length && ((lines[i] ?? "").startsWith("    ") || (lines[i] ?? "").trim() === ""); i++) body.push((lines[i] ?? "").slice(4));
      out.push({ t: "code", v: body.join("\n").trimEnd() });
      continue;
    }
    const heading = HEADING.exec(line);
    if (heading !== null) {
      flush();
      out.push({ t: "heading", level: (heading[1] ?? "#").length, c: parseInline(heading[2] ?? "", links) });
      i++;
      continue;
    }
    // A line of = or - under a paragraph makes it a heading.
    if (paragraph.length > 0 && /^ {0,3}(=+|-+)[ \t]*$/.test(line)) {
      out.push({ t: "heading", level: line.trim().startsWith("=") ? 1 : 2, c: parseInline(paragraph.join(" "), links) });
      paragraph = [];
      i++;
      continue;
    }
    if (RULE.test(line)) {
      flush();
      out.push({ t: "rule" });
      i++;
      continue;
    }
    if (depth < DEPTH && QUOTE.test(line)) {
      flush();
      const body: string[] = [];
      for (; i < lines.length && (lines[i] ?? "").trim() !== "" && (QUOTE.test(lines[i] ?? "") || body.length > 0); i++) body.push((lines[i] ?? "").replace(QUOTE, ""));
      out.push({ t: "quote", blocks: blocks(body, links, depth + 1) });
      continue;
    }
    const item = ITEM.exec(line);
    if (depth < DEPTH && item !== null && (item[1] ?? "").length < 4 && (paragraph.length === 0 || (item[4] ?? "") !== "")) {
      flush();
      i = list(lines, i, links, depth, out);
      continue;
    }
    if (line.includes("|") && paragraph.length === 0 && SEPARATOR.test(lines[i + 1] ?? "") && cells(line).length === cells(lines[i + 1] ?? "").length) {
      const head = cells(line);
      const rows: Inline[][][] = [];
      for (i += 2; i < lines.length && (lines[i] ?? "").includes("|") && (lines[i] ?? "").trim() !== ""; i++) {
        const row = cells(lines[i] ?? "");
        // Cells beyond the head stay readable: they join the last one.
        const kept = row.length > head.length ? [...row.slice(0, head.length - 1), row.slice(head.length - 1).join(" | ")] : row;
        rows.push(head.map((_, c) => parseInline(kept[c] ?? "", links)));
      }
      out.push({ t: "table", head: head.map((c) => parseInline(c, links)), rows });
      continue;
    }
    paragraph.push(line.trimStart());
    i++;
  }
  flush();
  return out;
}

/** list reads the list that starts at line i and returns the line after it. */
function list(lines: readonly string[], i: number, links: Links, depth: number, out: Block[]): number {
  const first = ITEM.exec(lines[i] ?? "");
  const mark = first?.[2] ?? "-";
  const ordered = /\d/.test(mark);
  const items: ListItem[] = [];
  while (i < lines.length) {
    const m = ITEM.exec(lines[i] ?? "");
    if (m === null || (m[1] ?? "").length >= 4 || RULE.test(lines[i] ?? "")) break;
    const own = m[2] ?? "";
    if (/\d/.test(own) !== ordered || (!ordered && own !== mark)) break;
    const gap = m[3]?.length ?? 1;
    const indent = (m[1] ?? "").length + own.length + (gap > 4 ? 1 : gap);
    const task = /^\[([ xX])\] +(.*)$/.exec(m[4] ?? "");
    const body = [task !== null ? (task[2] ?? "") : (m[4] ?? "")];
    i++;
    while (i < lines.length) {
      const line = lines[i] ?? "";
      if (line.trim() === "") {
        // A blank line belongs to the item when an indented line follows.
        let n = i + 1;
        while (n < lines.length && (lines[n] ?? "").trim() === "") n++;
        if (n === lines.length || (lines[n] ?? "").search(/\S/) < Math.min(indent, 2)) break;
        body.push("");
        i = n;
        continue;
      }
      const at = line.search(/\S/);
      if (at >= indent) body.push(line.slice(indent));
      else if (at >= 2 && at < indent && (body[body.length - 1] === "" || ITEM.test(line))) body.push(line.slice(at));
      else if (ITEM.test(line) || HEADING.test(line) || FENCE.test(line) || QUOTE.test(line) || body[body.length - 1] === "") break;
      else body.push(line.trimStart());
      i++;
    }
    items.push({ done: task === null ? null : task[1] !== " ", blocks: blocks(body, links, depth + 1) });
    let next = i;
    while (next < lines.length && (lines[next] ?? "").trim() === "") next++;
    if (next > i && ITEM.test(lines[next] ?? "")) i = next;
  }
  out.push({ t: "list", ordered, start: ordered ? Number.parseInt(mark, 10) : 1, items });
  return i;
}

/** cells splits a table row at each | that is neither escaped nor in code. */
function cells(row: string): string[] {
  const out: string[] = [];
  let cell = "";
  let code = false;
  const s = row.trim().replace(/^\|/, "");
  for (let i = 0; i < s.length; i++) {
    const ch = s.charAt(i);
    if (ch === "\\" && s.charAt(i + 1) === "|") {
      cell += "|";
      i++;
    } else if (ch === "|" && !code) {
      out.push(cell.trim());
      cell = "";
    } else {
      if (ch === "`") code = !code;
      cell += ch;
    }
  }
  if (cell.trim() !== "" || !s.endsWith("|")) out.push(cell.trim());
  return out;
}

const PUNCTUATION = /[!-/:-@[-`{-~]/;

/** parseInline reads the inline forms of one run of text. */
export function parseInline(src: string, links: Links = new Map(), depth = 0): Inline[] {
  if (src.length > LONGEST) return [{ t: "text", v: src }];
  const out: Inline[] = [];
  let text = "";
  const flush = () => {
    if (text !== "") out.push({ t: "text", v: text });
    text = "";
  };
  const push = (node: Inline) => {
    flush();
    out.push(node);
  };
  let i = 0;
  while (i < src.length) {
    const ch = src.charAt(i);
    if (ch === "\\" && PUNCTUATION.test(src.charAt(i + 1))) {
      text += src.charAt(i + 1);
      i += 2;
      continue;
    }
    if (ch === "\n") {
      if (text.endsWith("  ") || text.endsWith("\\")) {
        text = text.replace(/(?: +|\\)$/, "");
        push({ t: "break" });
      } else text += " ";
      i++;
      continue;
    }
    if (ch === "`") {
      const run = /^`+/.exec(src.slice(i))?.[0] ?? "`";
      const end = codeEnd(src, i + run.length, run.length);
      if (end !== -1) {
        const v = src.slice(i + run.length, end).replace(/\n/g, " ");
        push({ t: "code", v: v.startsWith(" ") && v.endsWith(" ") && v.trim() !== "" ? v.slice(1, -1) : v });
        i = end + run.length;
        continue;
      }
      text += run;
      i += run.length;
      continue;
    }
    if (ch === "<") {
      const auto = /^<((?:https?:\/\/|mailto:)[^\s<>]+)>/i.exec(src.slice(i, i + 2048));
      if (auto !== null) {
        push({ t: "link", href: auto[1] ?? "", c: [{ t: "text", v: auto[1] ?? "" }] });
        i += auto[0].length;
        continue;
      }
      const br = /^<br ?\/?>/i.exec(src.slice(i, i + 8));
      if (br !== null) {
        push({ t: "break" });
        i += br[0].length;
        continue;
      }
    }
    if (depth < DEPTH && (ch === "[" || (ch === "!" && src.charAt(i + 1) === "["))) {
      const l = linkAt(src, ch === "!" ? i + 1 : i, links);
      if (l !== null) {
        push(ch === "!" ? { t: "image", href: l.href, alt: l.text } : { t: "link", href: l.href, c: parseInline(l.text, new Map(), depth + 1) });
        i = l.end;
        continue;
      }
    }
    if (depth < DEPTH && (ch === "*" || ch === "_" || (ch === "~" && src.charAt(i + 1) === "~"))) {
      const two = src.charAt(i + 1) === ch;
      const mark = two ? ch + ch : ch;
      const end = emphasisEnd(src, i, mark);
      if (end !== -1) {
        push({ t: ch === "~" ? "strike" : two ? "strong" : "em", c: parseInline(src.slice(i + mark.length, end), links, depth + 1) });
        i = end + mark.length;
        continue;
      }
      text += mark;
      i += mark.length;
      continue;
    }
    text += ch;
    i++;
  }
  flush();
  return out;
}

function codeEnd(src: string, from: number, size: number): number {
  for (let i = src.indexOf("`", from); i !== -1; i = src.indexOf("`", i)) {
    let n = 1;
    while (src.charAt(i + n) === "`") n++;
    if (n === size) return i;
    i += n;
  }
  return -1;
}

/** emphasisEnd is where the emphasis opened at i closes, or -1. An
 * underscore inside a word (snake_case) opens nothing. */
function emphasisEnd(src: string, i: number, mark: string): number {
  const word = /[\p{L}\p{N}]/u;
  const after = src.charAt(i + mark.length);
  if (after === "" || /\s/.test(after)) return -1;
  if (mark.startsWith("_") && i > 0 && word.test(src.charAt(i - 1))) return -1;
  for (let j = i + mark.length; j < src.length; j++) {
    const ch = src.charAt(j);
    if (ch === "\\") {
      j++;
      continue;
    }
    if (ch === "`") {
      let n = 1;
      while (src.charAt(j + n) === "`") n++;
      const end = codeEnd(src, j + n, n);
      j = end === -1 ? j + n - 1 : end + n - 1;
      continue;
    }
    if (!src.startsWith(mark, j)) continue;
    // One mark never closes at a pair of the same mark.
    if (mark.length === 1 && src.charAt(j + 1) === mark) {
      j++;
      continue;
    }
    if (j === i + mark.length || /\s/.test(src.charAt(j - 1))) continue;
    if (mark.startsWith("_") && word.test(src.charAt(j + mark.length))) continue;
    return j;
  }
  return -1;
}

function linkAt(src: string, i: number, links: Links): { href: string; text: string; end: number } | null {
  let depth = 0;
  let close = -1;
  for (let j = i; j < src.length; j++) {
    const ch = src.charAt(j);
    if (ch === "\\") j++;
    else if (ch === "[") depth++;
    else if (ch === "]" && --depth === 0) {
      close = j;
      break;
    }
  }
  if (close === -1) return null;
  const text = src.slice(i + 1, close);
  const rest = src.slice(close + 1);
  const inline = /^\(\s*(?:<([^<>\n]*)>|((?:[^\s()\\]|\\.|\([^\s()]*\))*))(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?\s*\)/.exec(rest);
  if (inline !== null) return { href: (inline[1] ?? inline[2] ?? "").replace(/\\(.)/g, "$1"), text, end: close + 1 + inline[0].length };
  const named = /^\[([^\]]*)\]/.exec(rest);
  const href = links.get(label(named !== null && named[1] !== "" ? (named[1] ?? "") : text));
  return href === undefined ? null : { href, text, end: close + 1 + (named?.[0].length ?? 0) };
}

/** plainInline is the text of inline pieces without markup. */
export function plainInline(c: readonly Inline[]): string {
  return c.map((x) => (x.t === "text" || x.t === "code" ? x.v : x.t === "break" ? " " : x.t === "image" ? x.alt : plainInline(x.c))).join("");
}

/** resolveLink says where a link of the record at path leads: a file of the
 * repository, an address outside it, or a place in the same text. */
export function resolveLink(path: string, href: string): { kind: "file"; path: string } | { kind: "outside"; address: string } | { kind: "here" } {
  const outside = { kind: "outside", address: href } as const;
  if (href === "" || href.startsWith("#")) return { kind: "here" };
  if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith("//") || href.includes("\\")) return outside;
  let target = href.replace(/[?#].*$/s, "");
  try {
    target = decodeURIComponent(target);
  } catch {
    // A stray %: the address as it is written.
  }
  const parts = target.startsWith("/") ? [] : path.split("/").slice(0, -1);
  for (const p of target.split("/")) {
    if (p === "" || p === ".") continue;
    if (p !== "..") parts.push(p);
    else if (parts.pop() === undefined) return outside;
  }
  return parts.length === 0 ? outside : { kind: "file", path: parts.join("/") };
}
