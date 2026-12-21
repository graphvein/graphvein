import { act, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import cursorDark from "@/assets/editor-logos/cursor-cube-2d-dark.svg";
import cursorLight from "@/assets/editor-logos/cursor-cube-2d-light.svg";
import vscodiumLogo from "@/assets/editor-logos/vscodium.svg";
import { CLEAR_SPACE, CURSOR_ASPECT, EditorMark, type MarkBadge, type MarkKind, type SourceMarker } from "@/components/EditorMark";
import { writeTheme } from "@/lib/themeChoice";

// The DOM structure behind the brand terms (A1): on an official logo the
// marker and badge sit in the side column, never inside the tile; on a
// generic tile they keep the corner overlay. Playwright measures the geometry.
describe("EditorMark", () => {
  const markers: SourceMarker[] = ["yours", "repo", null];
  const badges: MarkBadge[] = ["warn", "bad", "info", null];

  it.each(["vscode", "vscodium", "jetbrains", "zed", "cursor"])("keeps marker and badge out of the %s logo tile", (editor) => {
    for (const marker of markers) {
      for (const badge of badges) {
        const { unmount } = render(<EditorMark mark={{ kind: "preset", editor }} marker={marker} badge={badge} />);
        const tile = screen.getByTestId("editor-tile");
        expect(tile.querySelector('[data-testid="editor-logo"]')).not.toBeNull();
        expect(tile.querySelector('[data-testid="editor-marker"], [data-testid="editor-badge"]')).toBeNull();
        const side = screen.queryByTestId("editor-mark-side");
        expect(side !== null).toBe(marker !== null || badge !== null);
        expect(screen.queryAllByTestId("editor-marker")).toHaveLength(marker === null ? 0 : 1);
        expect(screen.queryAllByTestId("editor-badge")).toHaveLength(badge === null ? 0 : 1);
        if (side !== null) {
          for (const el of side.querySelectorAll("[data-testid]")) expect(el.className).not.toMatch(/\babsolute\b/);
        }
        unmount();
      }
    }
  });

  it("draws no border inside IntelliJ IDEA's clear space", () => {
    render(<EditorMark mark={{ kind: "preset", editor: "jetbrains" }} />);
    expect(screen.getByTestId("editor-tile").className).toContain("border-transparent");
    expect(screen.getByTestId("editor-tile").className).not.toContain("border-border");
  });

  it("keeps the corner overlay on generic tiles and the small IntelliJ IDEA tile", () => {
    for (const mark of [{ kind: "preset", editor: "vscode-insiders" }, { kind: "custom" }, { kind: "custom", letters: "…" }, { kind: "off" }] as const) {
      const { unmount } = render(<EditorMark mark={mark} marker="yours" badge="warn" />);
      const tile = screen.getByTestId("editor-tile");
      expect(tile.querySelector('[data-testid="editor-marker"]')).not.toBeNull();
      expect(tile.querySelector('[data-testid="editor-badge"]')).not.toBeNull();
      expect(screen.queryByTestId("editor-mark-side")).toBeNull();
      unmount();
    }
    render(<EditorMark mark={{ kind: "preset", editor: "jetbrains" }} size="sm" />);
    expect(screen.getByTestId("editor-mark").getAttribute("data-logo")).toBeNull();
    expect(screen.queryByTestId("editor-logo")).toBeNull();
  });

  // Editors without an approved logo share one generic editor icon, never
  // two-letter monograms; VS Code Insiders keeps no brand icon.
  it.each(["xs", "sm", "md"] as const)("draws the generic editor icon for editors without a logo at size %s", (size) => {
    const marks: MarkKind[] = [{ kind: "preset", editor: "vscode-insiders" }, { kind: "preset", editor: "some-new-editor" }, { kind: "custom" }];
    if (size !== "md") marks.push({ kind: "preset", editor: "jetbrains" });
    for (const mark of marks) {
      const { unmount } = render(<EditorMark mark={mark} size={size} />);
      const tile = screen.getByTestId("editor-tile");
      expect(tile.querySelector('[data-testid="editor-generic"]')).not.toBeNull();
      expect(screen.queryByTestId("editor-logo")).toBeNull();
      expect(tile.textContent).toBe("");
      unmount();
    }
    // A state keeps its symbol, not the editor icon.
    render(<EditorMark mark={{ kind: "off" }} size={size} />);
    expect(screen.queryByTestId("editor-generic")).toBeNull();
    expect(screen.getByTestId("editor-tile").textContent).toBe("–");
  });

  // VSCodium's icon is drawn at VS Code's size at every size, so it keeps
  // the same 25% clear space inside the same tile.
  it.each(["xs", "sm", "md"] as const)("draws the VSCodium icon like VS Code's at size %s", (size) => {
    const { unmount } = render(<EditorMark mark={{ kind: "preset", editor: "vscode" }} size={size} />);
    const want = screen.getByTestId<HTMLImageElement>("editor-logo").getAttribute("width");
    const tile = screen.getByTestId("editor-tile").className;
    unmount();
    render(<EditorMark mark={{ kind: "preset", editor: "vscodium" }} size={size} />);
    expect(screen.getByTestId("editor-mark").getAttribute("data-logo")).toBe("true");
    const img = screen.getByTestId<HTMLImageElement>("editor-logo");
    expect(img.getAttribute("src")).toBe(vscodiumLogo);
    expect(img.getAttribute("width")).toBe(want);
    expect(img.getAttribute("height")).toBe(want);
    expect(screen.getByTestId("editor-tile").className).toBe(tile);
  });

  it("records a clear-space rule for every logo", () => {
    expect(CLEAR_SPACE).toEqual({ vscode: 0.25, vscodium: 0.25, jetbrains: 0.125, zed: 0, cursor: 0 });
  });

  // T016k2: Cursor shows its official 2D cube at both sizes (the picker and
  // the "Open in" buttons), the dark-theme file under the applied dark
  // theme, drawn at the cube's own aspect ratio.
  it.each(["sm", "md"] as const)("draws the Cursor cube, not a monogram, at size %s", (size) => {
    expect(cursorLight).not.toBe(cursorDark);
    render(<EditorMark mark={{ kind: "preset", editor: "cursor" }} size={size} />);
    expect(screen.getByTestId("editor-mark").getAttribute("data-logo")).toBe("true");
    expect(screen.getByTestId("editor-tile").textContent).toBe("");
    const img = screen.getByTestId<HTMLImageElement>("editor-logo");
    expect(img.getAttribute("src")).toBe(cursorLight);
    const height = size === "sm" ? 13 : 18;
    expect(img.style.height).toBe(`${String(height)}px`);
    expect(parseFloat(img.style.width) / parseFloat(img.style.height)).toBeCloseTo(CURSOR_ASPECT, 5);
    // The dark file follows the applied theme (Appearance), not the OS.
    act(() => {
      writeTheme("dark");
    });
    expect(screen.getByTestId<HTMLImageElement>("editor-logo").getAttribute("src")).toBe(cursorDark);
    act(() => {
      writeTheme("system");
    });
  });
});
