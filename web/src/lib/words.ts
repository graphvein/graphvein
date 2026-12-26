// Small sentence parts the pages share: names joined as a sentence reads
// them, and a piece of code shortened to a name a reader can recognise.

/** Noun is what a list holds, for "1 caller" and "3 callers". */
export interface Noun {
  one: string;
  many: string;
}

/** counted is "1 place" or "16 places". */
export function counted(n: number, noun: Noun): string {
  return `${String(n)} ${n === 1 ? noun.one : noun.many}`;
}

/** namesText joins names: "a", "a and b", "a, b and c". */
export function namesText(names: readonly string[]): string {
  if (names.length <= 1) return names[0] ?? "";
  return `${names.slice(0, -1).join(", ")} and ${names[names.length - 1] ?? ""}`;
}

/** codeParts splits a text of the server at its `quoted` names of the
 * code; an odd number of backticks leaves the text as it is. */
export function codeParts(text: string): { text: string; code: boolean }[] {
  const parts = text.split("`");
  if (parts.length % 2 === 0) return [{ text, code: false }];
  return parts.map((t, i) => ({ text: t, code: i % 2 === 1 })).filter((p) => p.text !== "");
}

/** plainText is such a text without the backticks, for a tooltip or an
 * accessible name. */
export function plainText(text: string): string {
  return codeParts(text)
    .map((p) => p.text)
    .join("");
}

const LONG_CODE = 44;

/** codeName is the name of a middleware as the code writes it: "inline
 * function" for a function written in place, and "name(…)" for a call
 * whose arguments would fill the line. The whole code belongs into the
 * tooltip. */
export function codeName(code: string): string {
  if (code === "<inline middleware>" || /^(async\s*)?(\([^()]*\)|[\w$]+)\s*=>/.test(code) || /^(async\s*)?function\b/.test(code)) return "inline function";
  if (code.length <= LONG_CODE) return code;
  let out = "";
  let depth = 0;
  for (const c of code) {
    if (c === ")") depth--;
    if (depth === 0) out += c;
    if (c === "(") {
      if (depth === 0) out += "…";
      depth++;
    }
  }
  if (out.length <= LONG_CODE) return out;
  // A list of several functions ends after a whole one.
  const cut = out.slice(0, LONG_CODE);
  const comma = cut.lastIndexOf(", ");
  return comma > 0 ? `${cut.slice(0, comma)}, …` : `${cut}…`;
}
