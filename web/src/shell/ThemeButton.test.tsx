import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AppearanceSection } from "@/sections/settings/AppearanceSection";
import { PRESET_KEY, readTheme, THEME_KEY, writePreset, writeTheme } from "@/lib/themeChoice";
import { nextChoice, ThemeButton } from "@/shell/ThemeButton";

describe("ThemeButton", () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
  });
  afterEach(() => {
    act(() => {
      writeTheme("system");
      writePreset("ink");
    });
    vi.unstubAllGlobals();
  });

  it("cycles System, Light, Dark with one click each and names the next choice", () => {
    expect(nextChoice("system")).toBe("light");
    expect(nextChoice("light")).toBe("dark");
    expect(nextChoice("dark")).toBe("system");
    render(<ThemeButton />);
    const button = screen.getByTestId("theme-button");
    expect(button.getAttribute("title")).toBe("Appearance: System (dark now). Click for Light.");
    fireEvent.click(button);
    expect(readTheme().choice).toBe("light");
    expect(window.localStorage.getItem(THEME_KEY)).toBe("light");
    expect(button.getAttribute("title")).toBe("Appearance: Light. Click for Dark.");
    expect(button.getAttribute("aria-label")).toBe(button.getAttribute("title"));
    fireEvent.click(button);
    expect(button.getAttribute("title")).toBe("Appearance: Dark. Click for System.");
    fireEvent.click(button);
    expect(readTheme().choice).toBe("system");
    expect(window.localStorage.getItem(THEME_KEY)).toBeNull();
  });

  it("stays in step with the Settings section", () => {
    render(
      <>
        <ThemeButton />
        <AppearanceSection />
      </>,
    );
    fireEvent.click(screen.getByTestId("theme-light"));
    expect(screen.getByTestId("theme-light").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("theme-button").getAttribute("title")).toBe("Appearance: Light. Click for Dark.");
    expect(screen.getByTestId("theme-in-use").textContent).toBe("In use: Light");
    fireEvent.click(screen.getByTestId("theme-button"));
    expect(screen.getByTestId("theme-dark").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("theme-system").getAttribute("aria-checked")).toBe("false");
    fireEvent.click(screen.getByTestId("theme-system"));
    expect(screen.getByTestId("theme-in-use").textContent).toBe("In use: Dark (from the operating system)");
  });

  it("chooses a colour preset by click and by arrow key, and leaves the theme alone", () => {
    render(<AppearanceSection />);
    expect(screen.getByTestId("preset-in-use").textContent).toBe("In use: Ink (the default)");
    expect(window.localStorage.getItem(PRESET_KEY)).toBeNull();
    fireEvent.click(screen.getByTestId("preset-forest"));
    expect(screen.getByTestId("preset-in-use").textContent).toBe("In use: Forest");
    expect(window.localStorage.getItem(PRESET_KEY)).toBe("forest");
    expect(window.localStorage.getItem(THEME_KEY)).toBeNull();
    fireEvent.keyDown(screen.getByTestId("preset-forest"), { key: "ArrowRight" });
    expect(screen.getByTestId("preset-indigo").getAttribute("aria-checked")).toBe("true");
    expect(document.activeElement).toBe(screen.getByTestId("preset-indigo"));
    fireEvent.keyDown(screen.getByTestId("preset-indigo"), { key: "ArrowRight" });
    expect(screen.getByTestId("preset-ink").getAttribute("aria-checked")).toBe("true");
    // Every preview wears its own preset in the theme that is applied.
    const preview = screen.getByTestId("preset-paper").querySelector("[data-preset]");
    expect(preview?.getAttribute("data-preset")).toBe("paper");
    expect(preview?.getAttribute("data-theme")).toBe("dark");
  });
});
