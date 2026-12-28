// The rules a colour preset has to pass (ADR 0141), checked for every
// preset in light and dark on the values of tokens.css itself. A failure
// names the preset, the theme, the pair and the number.

import { describe, expect, it } from "vitest";

import { PRESETS, type AppliedTheme, type PresetId } from "@/lib/themeChoice";
import { contrast, DEFICIENCY_NAMES, distance, hsl, labDistance, mix, readTokens, simulate, type Rgb, type Triplet } from "@/test/colour";

import css from "./tokens.css?raw";

const rules = readTokens(css);
const LIGHT = ":root";
const DARK = '[data-theme="dark"]:root';

const PRESET_TOKENS = [
  ...["background", "foreground", "card", "popover", "muted", "muted-foreground", "accent", "border", "input", "sidebar"],
  ...["brand", "brand-foreground", "brand-soft", "brand-text"],
  ...["code-bg", "code-hl", "code-sp", "edge", "canvas", "dotgrid"],
];
const STATUS = ["linked", "unmatched", "dynamic", "wrapper", "never", "other"];
const TRANSPORT = ["http", "ipc", "action", "cli", "mcp"];
// What the brand colour used to say, and what the user's agent wrote.
const OWN = ["sql", "across", "precise", "agent"];
const FAMILIES = [...TRANSPORT, ...STATUS, ...OWN];
const WORDS = [...FAMILIES, "login-none", "stale-text", "m-get", "m-post", "m-put", "m-patch", "m-delete"];
const BARS = FAMILIES.map((k) => `${k}-bar`);
const GROUNDS = ["background", "card", "popover", "muted", "accent", "sidebar", "canvas", "brand-soft"];
/** Bars under 3:1 on a card; a word always stands beside them. No preset
 * may take more than a tenth of what they have in Indigo. */
const PALE = ["dynamic-bar", "wrapper-bar", "action-bar", "never-bar", "stale"];

/** Indigo is the look before the presets, kept as it was: its brand is the
 * colour of database links and stands near the CLI colour. */
const EXCEPTIONS: Partial<Record<PresetId, readonly string[]>> = { indigo: ["brand to a bar", "link to a word"] };

const selector = (id: PresetId, theme: AppliedTheme) => {
  const own = `[data-preset="${id}"]${theme === "dark" ? '[data-theme="dark"]' : ""}`;
  return id === "ink" ? `${theme === "dark" ? DARK : LIGHT}, ${own}` : own;
};

function colours(id: PresetId, theme: AppliedTheme): (name: string) => Rgb {
  const all: Record<string, Triplet> = { ...rules[LIGHT], ...(theme === "dark" ? rules[DARK] : {}), ...rules[selector(id, theme)] };
  return (name) => {
    const v = all[name];
    if (v === undefined) throw new Error(`tokens.css has no --${name} for ${id}, ${theme}`);
    return hsl(v);
  };
}

/** check lists every pair of a preset that misses its rule. */
function check(id: PresetId, theme: AppliedTheme): string[] {
  const c = colours(id, theme);
  const indigo = colours("indigo", theme);
  const fails: string[] = [];
  const need = (rule: string, what: string, got: number, least: number) => {
    if (got < least && !(EXCEPTIONS[id] ?? []).includes(rule)) fails.push(`${rule}: ${what} ${got.toFixed(2)}, needs ${least.toFixed(2)}`);
  };
  const text = (fg: string, bg: string, ground = c(bg)) => {
    need("text", `${fg} on ${bg}`, contrast(c(fg), ground), 4.5);
  };

  for (const bg of [...GROUNDS, "code-bg", "code-hl", "code-sp"]) text("foreground", bg);
  for (const bg of [...GROUNDS, "code-bg"]) for (const fg of ["muted-foreground", "brand-text"]) text(fg, bg);
  for (const fg of WORDS) for (const bg of GROUNDS) text(fg, bg);
  for (const f of [...FAMILIES, "login-none"]) text(f, `${f}-soft`);
  text("stale-foreground", "stale");
  // Buttons and the numbers on the map: on the brand, on the brand under
  // the pointer (90%) and on the plain text colour of a selected step.
  text("brand-foreground", "brand");
  text("brand-foreground", "brand at 90%", mix(c("brand"), c("card"), 0.9));
  text("background", "foreground");
  // The amber note of the code peek is a tenth of --stale over the card.
  text("foreground", "stale at 10%", mix(c("stale"), c("card"), 0.1));

  for (const bg of GROUNDS) need("icon", `brand on ${bg}`, contrast(c("brand"), c(bg)), 3);
  for (const bg of ["canvas", "card"]) need("icon", `edge on ${bg}`, contrast(c("edge"), c(bg)), 3);
  for (const b of [...BARS, "stale"]) {
    for (const bg of ["card", "background"]) {
      const before = contrast(indigo(b), indigo(bg));
      need("bar", `${b} on ${bg}`, contrast(c(b), c(bg)), before < 3 && PALE.includes(b) ? before * 0.9 : 3);
    }
  }

  for (const b of ["linked-bar", "unmatched-bar", "dynamic-bar", "wrapper-bar", "stale"]) need("brand to a status", b, distance(c("brand"), c(b)), 24);
  for (const b of BARS) need("brand to a bar", b, distance(c("brand"), c(b)), 15);
  for (const w of WORDS) need("link to a word", w, distance(c("brand-text"), c(w)), 10);
  need("link to plain text", "foreground", distance(c("brand-text"), c("foreground")), 10);
  for (const d of DEFICIENCY_NAMES) {
    for (const s of STATUS) need("colour-blind", `${d}, brand to ${s}-bar`, distance(simulate(d, c("brand")), simulate(d, c(`${s}-bar`))), 10);
  }
  for (const other of ["card", "accent"]) need("selected row", other, distance(c("brand-soft"), c(other)), 4);
  return fails;
}

describe("colour presets", () => {
  it("measures the colour distance of the published CIEDE2000 test pairs", () => {
    // Sharma, Wu and Dalal (2005), pairs 1, 7, 17 and 25.
    expect(labDistance([50, 2.6772, -79.7751], [50, 0, -82.7485])).toBeCloseTo(2.0425, 4);
    expect(labDistance([50, 0, 0], [50, -1, 2])).toBeCloseTo(2.3669, 4);
    expect(labDistance([50, 2.5, 0], [73, 25, -18])).toBeCloseTo(27.1492, 4);
    expect(labDistance([60.2574, -34.0099, 36.2677], [60.4626, -34.1751, 39.4387])).toBeCloseTo(1.2644, 4);
  });

  it("has one light and one dark rule per preset and no other rule", () => {
    const want = PRESETS.flatMap((p) => [selector(p.id, "light"), selector(p.id, "dark")]);
    expect(Object.keys(rules).filter((s) => s.includes("data-preset"))).toEqual(want);
    // Every token that has a light value and is not a preset's has a dark
    // one too; the logo is the same on purpose.
    expect(Object.keys(rules[LIGHT] ?? {}).filter((t) => t !== "logo")).toEqual(Object.keys(rules[DARK] ?? {}));
  });

  for (const { id } of PRESETS) {
    for (const theme of ["light", "dark"] as const) {
      it(`${id}, ${theme}: sets its own tokens and no colour with a meaning`, () => {
        expect(Object.keys(rules[selector(id, theme)] ?? {}).sort()).toEqual([...PRESET_TOKENS].sort());
      });
      it(`${id}, ${theme}: every text, icon and distance meets its rule`, () => {
        expect(check(id, theme)).toEqual([]);
      });
    }
  }
});
