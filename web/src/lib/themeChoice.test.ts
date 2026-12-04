import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import script from "../../public/theme.js?raw";

import { appliedTheme, readTheme, startThemeSync, THEME_KEY, writeTheme } from "@/lib/themeChoice";

/** A controllable stand-in for the operating system's dark setting. */
function fakeOs(dark: boolean) {
  const listeners = new Set<() => void>();
  const media = {
    get matches() {
      return dark;
    },
    addEventListener: (_: string, l: () => void) => listeners.add(l),
    removeEventListener: (_: string, l: () => void) => listeners.delete(l),
  };
  vi.stubGlobal("matchMedia", (query: string) => {
    expect(query).toBe("(prefers-color-scheme: dark)");
    return media;
  });
  return {
    set(next: boolean) {
      dark = next;
      for (const l of [...listeners]) l();
    },
    listeners,
  };
}

const attr = () => document.documentElement.getAttribute("data-theme");

describe("themeChoice", () => {
  beforeEach(() => {
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("persists Light and Dark and stores System as no key", () => {
    expect(readTheme()).toEqual({ choice: "system", saved: true });
    expect(writeTheme("dark")).toBe(true);
    expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
    expect(readTheme().choice).toBe("dark");
    writeTheme("light");
    expect(readTheme().choice).toBe("light");
    writeTheme("system");
    expect(window.localStorage.getItem(THEME_KEY)).toBeNull();
    expect(readTheme().choice).toBe("system");
  });

  it("reads an unknown stored value as System", () => {
    window.localStorage.setItem(THEME_KEY, "sepia");
    expect(readTheme().choice).toBe("system");
  });

  it("keeps a choice for the page when storage is blocked", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(writeTheme("dark")).toBe(false);
    expect(readTheme()).toEqual({ choice: "dark", saved: false });
    vi.restoreAllMocks();
    writeTheme("system");
  });

  it("follows the operating system live under System, with no stale attribute", () => {
    const os = fakeOs(true);
    const stop = startThemeSync();
    expect(attr()).toBe("dark");
    os.set(false);
    expect(attr()).toBe("light");
    os.set(true);
    expect(attr()).toBe("dark");
    // An explicit choice wins over the OS, and going back to System
    // applies the OS setting at once instead of keeping the old theme.
    writeTheme("light");
    expect(attr()).toBe("light");
    os.set(true);
    expect(attr()).toBe("light");
    os.set(false);
    writeTheme("dark");
    expect(attr()).toBe("dark");
    writeTheme("system");
    expect(attr()).toBe("light");
    stop();
    expect(os.listeners.size).toBe(0);
  });

  it("applies another tab's choice", () => {
    fakeOs(false);
    const stop = startThemeSync();
    window.localStorage.setItem(THEME_KEY, "dark");
    window.dispatchEvent(new StorageEvent("storage", { key: THEME_KEY }));
    expect(attr()).toBe("dark");
    stop();
  });

  // public/theme.js sets the attribute before the first paint; it must
  // decide exactly as appliedTheme does.
  it.each([
    [null, false],
    [null, true],
    ["light", true],
    ["dark", false],
    ["sepia", true],
  ] as const)("the pre-paint script agrees for stored %s, OS dark %s", (stored, dark) => {
    fakeOs(dark);
    if (stored !== null) window.localStorage.setItem(THEME_KEY, stored);
    expect(script).toContain(`"${THEME_KEY}"`);
    // Runs the shipped script's text, as the page's <head> does.
    // eslint-disable-next-line @typescript-eslint/no-implied-eval, @typescript-eslint/no-unsafe-call -- the script is a file of this repository, not input
    new Function(script)();
    expect(attr()).toBe(appliedTheme(readTheme().choice));
  });
});
