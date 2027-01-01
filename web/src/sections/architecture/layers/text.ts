// The width of text on the map, measured with the page's own font. Without a
// canvas (a test's document) a fixed width per letter stands in for it.

let context: CanvasRenderingContext2D | null | undefined;
let sans = "Inter, system-ui, sans-serif";
let mono = "ui-monospace, monospace";
const kept = new Map<string, number>();

/** setMapFonts takes the fonts of an element's page. */
export function setMapFonts(sansFamily: string, monoFamily: string): void {
  if (sansFamily === sans && monoFamily === mono) return;
  sans = sansFamily;
  mono = monoFamily;
  kept.clear();
}

/** textWidth is a text's width in pixels. */
export function textWidth(text: string, size: number, weight = 400, monospace = false): number {
  if (context === undefined) {
    try {
      context = document.createElement("canvas").getContext("2d");
    } catch {
      context = null;
    }
  }
  if (context === null) return text.length * size * (monospace ? 0.6 : 0.54);
  // Measured once at 100 px: a width grows with its size.
  const key = `${String(weight)}${monospace ? "m" : ""}\n${text}`;
  let w = kept.get(key);
  if (w === undefined) {
    context.font = `${String(weight)} 100px ${monospace ? mono : sans}`;
    w = context.measureText(text).width;
    if (kept.size > 5000) kept.clear();
    kept.set(key, w);
  }
  return (w * size) / 100;
}
