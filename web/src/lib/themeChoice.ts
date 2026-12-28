// The appearance chosen in this browser: System (the default, follows the
// operating system's light or dark setting, live), Light or Dark. Stored
// like the walk depths (lib/depthChoice.ts):
// - key graphvein.theme.v1 holds "light" or "dark"; an absent key means
//   System; any other value is ignored (read as System);
// - a later format uses a new key (.v2);
// - every access is wrapped: blocked storage keeps the choice in memory
//   for this page and reports it as not saved.
//
// The applied theme is the root element's data-theme attribute ("light" or
// "dark"), which tokens.css and Tailwind's dark: variant read. public/
// theme.js sets it before the first paint from the same key (the page's
// CSP allows no inline script); startThemeSync keeps it in step afterwards.
//
// The colour preset (ADR 0141) is a second choice of the same kind: key
// graphvein.preset.v1 holds its id, an absent key or an unknown value means
// the default, and data-preset on the root element carries it.

/** ThemeChoice is what this browser chose. */
export type ThemeChoice = "system" | "light" | "dark";

/** AppliedTheme is the theme the page shows. */
export type AppliedTheme = "light" | "dark";

/** THEME_CHOICES in the order the controls show them. */
export const THEME_CHOICES: readonly { id: ThemeChoice; label: string }[] = [
  { id: "system", label: "System" },
  { id: "light", label: "Light" },
  { id: "dark", label: "Dark" },
];

/** THEME_KEY is the localStorage key of the choice (public/theme.js reads
 * it too). */
export const THEME_KEY = "graphvein.theme.v1";

/** PresetId names a colour preset: its rules in styles/tokens.css. */
export type PresetId = "ink" | "paper" | "forest" | "indigo";

/** PRESETS in the order Settings shows them; the first is the default. */
export const PRESETS: readonly { id: PresetId; label: string }[] = [
  { id: "ink", label: "Ink" },
  { id: "paper", label: "Paper" },
  { id: "forest", label: "Forest" },
  { id: "indigo", label: "Indigo" },
];

/** DEFAULT_PRESET is what a browser without a choice shows. */
export const DEFAULT_PRESET: PresetId = "ink";

/** PRESET_KEY is the localStorage key of the preset (public/theme.js reads
 * it too). */
export const PRESET_KEY = "graphvein.preset.v1";

/** DARK_QUERY is the operating system's dark setting. */
export const DARK_QUERY = "(prefers-color-scheme: dark)";

/** StoredTheme is what storage holds now; saved is false when storage is
 * blocked. */
export interface StoredTheme {
  choice: ThemeChoice;
  saved: boolean;
}

/** The in-memory choices for a page whose storage is blocked. */
let memory: ThemeChoice = "system";
let presetMemory: PresetId = DEFAULT_PRESET;

/** parseTheme reads a stored value: only "light" and "dark" count. */
export function parseTheme(value: unknown): ThemeChoice {
  return value === "light" || value === "dark" ? value : "system";
}

/** readTheme reads this browser's choice. */
export function readTheme(): StoredTheme {
  try {
    return { choice: parseTheme(window.localStorage.getItem(THEME_KEY)), saved: true };
  } catch {
    return { choice: memory, saved: false };
  }
}

/** Listeners of this page's writes (subscribeTheme). */
const listeners = new Set<() => void>();

function changed(): void {
  for (const l of listeners) l();
}

/** writeTheme stores a choice (System removes the key). It returns false
 * when storage is blocked; the choice then lasts for this page. */
export function writeTheme(choice: ThemeChoice): boolean {
  memory = choice;
  try {
    if (choice === "system") window.localStorage.removeItem(THEME_KEY);
    else window.localStorage.setItem(THEME_KEY, choice);
    return true;
  } catch {
    return false;
  } finally {
    changed();
  }
}

/** StoredPreset is the preset this browser uses; saved is false when
 * storage is blocked. */
export interface StoredPreset {
  preset: PresetId;
  saved: boolean;
}

/** parsePreset reads a stored value: an unknown one is the default. */
export function parsePreset(value: unknown): PresetId {
  return PRESETS.find((p) => p.id === value)?.id ?? DEFAULT_PRESET;
}

/** readPreset reads this browser's colour preset. */
export function readPreset(): StoredPreset {
  try {
    return { preset: parsePreset(window.localStorage.getItem(PRESET_KEY)), saved: true };
  } catch {
    return { preset: presetMemory, saved: false };
  }
}

/** writePreset stores a preset, the default included, so a choice stays
 * when a later version has another default. It returns false when storage
 * is blocked; the choice then lasts for this page. */
export function writePreset(preset: PresetId): boolean {
  presetMemory = preset;
  try {
    window.localStorage.setItem(PRESET_KEY, preset);
    return true;
  } catch {
    return false;
  } finally {
    changed();
  }
}

/** systemTheme is the operating system's setting now (light where the
 * media query is unavailable). */
export function systemTheme(): AppliedTheme {
  return typeof window.matchMedia === "function" && window.matchMedia(DARK_QUERY).matches ? "dark" : "light";
}

/** appliedTheme resolves a choice to the theme the page shows. */
export function appliedTheme(choice: ThemeChoice): AppliedTheme {
  return choice === "system" ? systemTheme() : choice;
}

/** subscribeTheme calls onChange when this page writes either choice, another
 * tab of this origin changes it (the storage event) or the operating
 * system's setting changes. It returns the unsubscribe function. */
export function subscribeTheme(onChange: () => void): () => void {
  const onStorage = (e: StorageEvent) => {
    // A null key means the whole storage was cleared.
    if (e.key === null || e.key === THEME_KEY || e.key === PRESET_KEY) onChange();
  };
  const media = typeof window.matchMedia === "function" ? window.matchMedia(DARK_QUERY) : null;
  listeners.add(onChange);
  window.addEventListener("storage", onStorage);
  media?.addEventListener("change", onChange);
  return () => {
    listeners.delete(onChange);
    window.removeEventListener("storage", onStorage);
    media?.removeEventListener("change", onChange);
  };
}

/** applyTheme sets the root element's data-theme and data-preset to the
 * stored choices. */
export function applyTheme(): void {
  document.documentElement.dataset.theme = appliedTheme(readTheme().choice);
  document.documentElement.dataset.preset = readPreset().preset;
}

/** startThemeSync applies the theme now and after every change; it
 * returns the stop function. */
export function startThemeSync(): () => void {
  applyTheme();
  return subscribeTheme(applyTheme);
}
