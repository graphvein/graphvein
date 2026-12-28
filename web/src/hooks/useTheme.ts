// This browser's appearance choice and the theme it applies, kept in step
// with every write of the page, other tabs and the operating system's
// setting (lib/themeChoice.ts).

import { useCallback, useSyncExternalStore } from "react";

import { appliedTheme, readPreset, readTheme, subscribeTheme, writePreset, writeTheme, type AppliedTheme, type PresetId, type ThemeChoice } from "@/lib/themeChoice";

/** ThemeState is the choice, the theme it applies now and whether the
 * choice is saved. */
export interface ThemeState {
  choice: ThemeChoice;
  applied: AppliedTheme;
  /** False when browser storage is blocked: a choice lasts for this page. */
  saved: boolean;
  choose: (choice: ThemeChoice) => void;
}

// The snapshot is a string so useSyncExternalStore compares it by value.
function snapshot(): string {
  const s = readTheme();
  return `${s.choice} ${appliedTheme(s.choice)} ${s.saved ? "saved" : "memory"}`;
}

/** useTheme reads this browser's appearance choice. */
export function useTheme(): ThemeState {
  const snap = useSyncExternalStore(subscribeTheme, snapshot, () => "system light saved");
  const [choice, applied, saved] = snap.split(" ") as [ThemeChoice, AppliedTheme, string];
  const choose = useCallback((c: ThemeChoice) => {
    writeTheme(c);
  }, []);
  return { choice, applied, saved: saved === "saved", choose };
}

/** PresetState is this browser's colour preset and whether it is saved. */
export interface PresetState {
  preset: PresetId;
  /** False when browser storage is blocked: a choice lasts for this page. */
  saved: boolean;
  choose: (preset: PresetId) => void;
}

function presetSnapshot(): string {
  const s = readPreset();
  return `${s.preset} ${s.saved ? "saved" : "memory"}`;
}

/** usePreset reads this browser's colour preset. */
export function usePreset(): PresetState {
  const snap = useSyncExternalStore(subscribeTheme, presetSnapshot, () => "ink saved");
  const [preset, saved] = snap.split(" ") as [PresetId, string];
  const choose = useCallback((p: PresetId) => {
    writePreset(p);
  }, []);
  return { preset, saved: saved === "saved", choose };
}
