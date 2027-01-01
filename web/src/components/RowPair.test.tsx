// The pair of a place in a row: hidden at rest in room that is kept, with the
// lines around the place, and the chip whose place opens the code.

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { fileNode } from "@/api/loginCheck";
import { RowPair } from "@/components/RowPair";
import { ChipLinksProvider } from "@/sections/explorer/chipLinks";
import { ProvenanceChip } from "@/sections/explorer/chips";

const links = {
  status: { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "builtin" },
  links: { "src/a.ts:4": { link: "vscode://file/r/src/a.ts:4:1", line: 4, column: 1, exact: true } },
} as never;

function fetching() {
  const fetched = vi.fn<(path: string) => Promise<Response>>(() => Promise.reject(new Error("no server here")));
  vi.stubGlobal("fetch", fetched);
  return fetched;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

it("keeps its room, appears with the pointer or the focus, and shows the lines around the place", async () => {
  const fetched = fetching();
  render(
    <ChipLinksProvider value={links}>
      <div className="group/mrow">
        <RowPair file="src/a.ts" line={4} />
      </div>
    </ChipLinksProvider>,
  );
  const actions = screen.getByTestId("row-actions");
  for (const c of ["w-14", "opacity-0", "group-hover/mrow:opacity-100", "focus-within:opacity-100"]) expect(actions.className.split(" ")).toContain(c);
  expect(screen.getByTestId("ide-button").getAttribute("href")).toBe("vscode://file/r/src/a.ts:4:1");
  fireEvent.click(screen.getByRole("button", { name: "Show the code of src/a.ts:4" }));
  await waitFor(() => { expect(fetched).toHaveBeenCalled(); });
  const asked = String(fetched.mock.calls[0]?.[0]);
  expect(asked).toContain(`id=${encodeURIComponent(fileNode("src/a.ts"))}`);
  expect(asked).toContain("line=4");
});

it("asks another member for its code, and has no link of this one", async () => {
  const fetched = fetching();
  render(
    <ChipLinksProvider value={links}>
      <RowPair file="src/a.ts" line={4} repository="web" />
    </ChipLinksProvider>,
  );
  expect(screen.queryByTestId("ide-button")).toBeNull();
  fireEvent.click(screen.getByTestId("peek-popover-button"));
  await waitFor(() => { expect(String(fetched.mock.calls[0]?.[0])).toContain("repository=web"); });
});

it("opens the code by the place of a chip, without a further icon", async () => {
  const fetched = fetching();
  const p = { kind: "read_in_handler", rule: "R1", file: "src/a.ts", line: 4, chain: [], confidence: 1 } as never;
  const { rerender } = render(
    <ChipLinksProvider value={links}>
      <ProvenanceChip p={p} />
    </ChipLinksProvider>,
  );
  expect(screen.queryByTestId("peek-popover-button")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Show the code of src/a.ts:4" }));
  expect(await screen.findByTestId("peek-popover")).toBeTruthy();
  await waitFor(() => { expect(fetched).toHaveBeenCalled(); });
  rerender(
    <ChipLinksProvider value={null}>
      <ProvenanceChip p={p} />
    </ChipLinksProvider>,
  );
  expect(screen.queryByRole("button")).toBeNull();
});
