// Colour arithmetic for the check of the colour presets
// (styles/presets.test.ts): HSL triplets as in styles/tokens.css, WCAG 2.2 contrast, CIEDE2000 (Sharma, Wu and
// Dalal 2005) and the Machado, Oliveira and Fernandes (2009) simulation of
// the three complete colour vision deficiencies.

/** Rgb and Lab are three channels; sRGB runs from 0 to 1. */
export type Rgb = readonly [number, number, number];
export type Lab = readonly [number, number, number];
export type Triplet = readonly [number, number, number];

/** hsl turns [h, s%, l%] into sRGB, each part from 0 to 1. */
export function hsl([h, s100, l100]: Triplet): Rgb {
  const s = s100 / 100;
  const l = l100 / 100;
  const f = (n: number) => {
    const k = (n + h / 30) % 12;
    const v = l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1));
    // Browsers paint whole 8-bit steps, so the checks use them too.
    return Math.round(v * 255) / 255;
  };
  return [f(0), f(8), f(4)];
}

const map = (c: Rgb, f: (v: number, i: 0 | 1 | 2) => number): Rgb => [f(c[0], 0), f(c[1], 1), f(c[2], 2)];
/** mix paints a over b with the given opacity. */
export const mix = (a: Rgb, b: Rgb, share: number): Rgb => map(a, (v, i) => v * share + b[i] * (1 - share));
const linear = (c: Rgb): Rgb => map(c, (v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
const gamma = (rgb: Rgb): Rgb =>
  map(rgb, (v) => {
    const c = Math.min(1, Math.max(0, v));
    return c <= 0.0031308 ? c * 12.92 : 1.055 * c ** (1 / 2.4) - 0.055;
  });

const luminance = (rgb: Rgb): number => {
  const [r, g, b] = linear(rgb);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};

/** contrast is the WCAG 2.2 contrast ratio. */
export function contrast(a: Rgb, b: Rgb): number {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

export function lab(rgb: Rgb): Lab {
  const [r, g, b] = linear(rgb);
  const x = (0.4124564 * r + 0.3575761 * g + 0.1804375 * b) / 0.95047;
  const y = 0.2126729 * r + 0.7151522 * g + 0.072175 * b;
  const z = (0.0193339 * r + 0.119192 * g + 0.9503041 * b) / 1.08883;
  const f = (t: number) => (t > 216 / 24389 ? Math.cbrt(t) : (24389 / 27 * t + 16) / 116);
  return [116 * f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))];
}

const rad = (d: number) => (d * Math.PI) / 180;
const deg = (r: number) => {
  const d = (r * 180) / Math.PI;
  return d < 0 ? d + 360 : d;
};

/** labDistance is CIEDE2000 between two Lab colours. */
export function labDistance([L1, a1, b1]: Lab, [L2, a2, b2]: Lab): number {
  const mean = (Math.hypot(a1, b1) + Math.hypot(a2, b2)) / 2;
  const G = 0.5 * (1 - Math.sqrt(mean ** 7 / (mean ** 7 + 25 ** 7)));
  const p1 = (1 + G) * a1;
  const p2 = (1 + G) * a2;
  const C1 = Math.hypot(p1, b1);
  const C2 = Math.hypot(p2, b2);
  const h1 = C1 === 0 ? 0 : deg(Math.atan2(b1, p1));
  const h2 = C2 === 0 ? 0 : deg(Math.atan2(b2, p2));
  const grey = C1 * C2 === 0;
  let dh = grey ? 0 : h2 - h1;
  if (dh > 180) dh -= 360;
  if (dh < -180) dh += 360;
  const dL = L2 - L1;
  const dC = C2 - C1;
  const dH = 2 * Math.sqrt(C1 * C2) * Math.sin(rad(dh / 2));
  const L = (L1 + L2) / 2;
  const C = (C1 + C2) / 2;
  let h = h1 + h2;
  if (!grey) h = Math.abs(h1 - h2) <= 180 ? h / 2 : h < 360 ? (h + 360) / 2 : (h - 360) / 2;
  const T = 1 - 0.17 * Math.cos(rad(h - 30)) + 0.24 * Math.cos(rad(2 * h)) + 0.32 * Math.cos(rad(3 * h + 6)) - 0.2 * Math.cos(rad(4 * h - 63));
  const SL = 1 + (0.015 * (L - 50) ** 2) / Math.sqrt(20 + (L - 50) ** 2);
  const SC = 1 + 0.045 * C;
  const SH = 1 + 0.015 * C * T;
  const RT = -2 * Math.sqrt(C ** 7 / (C ** 7 + 25 ** 7)) * Math.sin(rad(60 * Math.exp(-(((h - 275) / 25) ** 2))));
  return Math.sqrt((dL / SL) ** 2 + (dC / SC) ** 2 + (dH / SH) ** 2 + RT * (dC / SC) * (dH / SH));
}

/** distance is CIEDE2000 between two sRGB colours. */
export const distance = (a: Rgb, b: Rgb): number => labDistance(lab(a), lab(b));

const DEFICIENCIES: Record<"protan" | "deutan" | "tritan", readonly [Rgb, Rgb, Rgb]> = {
  protan: [[0.152286, 1.052583, -0.204868], [0.114503, 0.786281, 0.099216], [-0.003882, -0.048116, 1.051998]],
  deutan: [[0.367322, 0.860646, -0.227968], [0.280085, 0.672501, 0.047413], [-0.01182, 0.04294, 0.968881]],
  tritan: [[1.255528, -0.076749, -0.178779], [-0.078411, 0.930809, 0.147602], [0.004733, 0.691367, 0.3039]],
};
export const DEFICIENCY_NAMES = ["protan", "deutan", "tritan"] as const;

/** simulate shows a colour as someone with the named deficiency sees it. */
export function simulate(name: (typeof DEFICIENCY_NAMES)[number], rgb: Rgb): Rgb {
  const c = linear(rgb);
  const m = DEFICIENCIES[name];
  const row = (r: Rgb) => r[0] * c[0] + r[1] * c[1] + r[2] * c[2];
  return gamma([row(m[0]), row(m[1]), row(m[2])]);
}

/** readTokens reads the HSL triplets of a stylesheet: one record per rule,
 * keyed by its selector. Aliases (var(--x)) and values with an alpha part
 * are left out. */
export function readTokens(css: string): Record<string, Record<string, Triplet>> {
  const out: Record<string, Record<string, Triplet>> = {};
  for (const [, selector = "", body = ""] of css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const rule = (out[selector.trim()] ??= {});
    for (const [, name = "", h, s, l] of body.matchAll(/--([a-z0-9-]+):\s*([\d.]+) ([\d.]+)% ([\d.]+)%\s*;/g)) rule[name] = [Number(h), Number(s), Number(l)];
  }
  return out;
}
