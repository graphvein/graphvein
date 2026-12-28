// The code button of a place: it opens the lines over the page, from the
// pointer and the keyboard, and gives the focus back.
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { PeekPopover } from "@/components/PeekPopover";
import { PlacePair, usePeek } from "@/components/PlacePair";

afterEach(() => {
  vi.unstubAllGlobals();
});

it("asks for the code only when it is opened, and closes with Escape", async () => {
  const fetched = vi.fn(() => Promise.reject(new Error("no server here")));
  vi.stubGlobal("fetch", fetched);
  render(<PeekPopover id="function:src/auth.ts#checkAuth" of="checkAuth" />);
  const button = screen.getByRole("button", { name: "Show the code of checkAuth" });
  expect(button.getAttribute("aria-expanded")).toBe("false");
  expect(fetched).not.toHaveBeenCalled();
  button.focus();
  fireEvent.click(button);
  const panel = await screen.findByRole("dialog", { name: "Code of checkAuth" });
  await waitFor(() => { expect(fetched).toHaveBeenCalled(); });
  expect(String((fetched.mock.calls[0] as unknown[])[0])).toContain(encodeURIComponent("function:src/auth.ts#checkAuth"));
  await act(async () => { await Promise.resolve(); });
  fireEvent.keyDown(panel, { key: "Escape" });
  await waitFor(() => { expect(screen.queryByRole("dialog")).toBeNull(); });
  expect(document.activeElement).toBe(button);
});

it("opens inside a modal dialog, which covers everything outside it", async () => {
  vi.stubGlobal("fetch", () => Promise.reject(new Error("no server here")));
  const { container } = render(
    <dialog open>
      <PeekPopover id="function:a.ts#f" of="f" />
    </dialog>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Show the code of f" }));
  const panel = await screen.findByTestId("peek-popover");
  expect(container.querySelector("dialog")?.contains(panel)).toBe(true);
});

const IDE = { available: true, error: null, label: "VS Code", editor: "vscode", source: null };

function Below() {
  const peek = usePeek("panel");
  return <PlacePair place={{ file: "src/a.ts", line: 4, source: "file:src/a.ts#src%2Fa.ts" }} ide={IDE} peek={peek} />;
}

it("has the same name and tooltip whether the code opens over the page or in the view's panel", async () => {
  vi.stubGlobal("fetch", () => Promise.reject(new Error("no server here")));
  const place = { file: "src/a.ts", line: 4, source: "file:src/a.ts#src%2Fa.ts" };
  render(
    <>
      <PlacePair place={place} ide={IDE as never} />
      <Below />
    </>,
  );
  const [over, below] = screen.getAllByRole("button", { name: "Show the code of src/a.ts:4" }) as [HTMLElement, HTMLElement];
  for (const b of [over, below]) expect(b.title).toBe("Show the code (Enter)");
  fireEvent.click(below);
  expect(below.title).toBe("Close the code (Esc)");
  fireEvent.keyDown(below, { key: "Escape" });
  expect(below.title).toBe("Show the code (Enter)");
  fireEvent.click(over);
  await screen.findByTestId("peek-popover");
  expect(over.title).toBe("Close the code (Esc)");
});

it("says why there is no code of a file that is not in the index", () => {
  render(<PlacePair place={{ file: "a.vue", line: null }} ide={IDE as never} />);
  const b = screen.getByRole("button", { name: "Show the code of a.vue" });
  expect((b as HTMLButtonElement).disabled).toBe(true);
  expect(b.title).toBe("This file is not in the index: open it in your editor");
});
