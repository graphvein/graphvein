// A component's call chips (T096 B): the calls, then the calls through
// wrappers, with a tooltip that gives the API page's total.
import { describe, expect, it } from "vitest";

import type { ComponentCounts } from "@/api/architecture";
import { callChips, wrapperTitle } from "@/sections/architecture/countWords";

const ZERO: ComponentCounts = { files: 1, test_files: 0, manifests: 1, routes: 0, client_calls: 0, ipc_commands: 0, ipc_calls: 0, rpc_procedures: 0, rpc_calls: 0, wrapper_calls: 0, client_wrapper_calls: 0, ipc_wrapper_calls: 0, tables: 0 };

describe("callChips", () => {
  it("names the calls through wrappers next to the calls of their kind", () => {
    const chips = callChips({ ...ZERO, client_calls: 4, client_wrapper_calls: 2, ipc_calls: 3, ipc_wrapper_calls: 1, wrapper_calls: 3 });
    expect(chips.map((c) => c.text)).toEqual(["4 client calls", "2 more through wrappers", "3 IPC calls", "1 more through wrappers"]);
    // The calls chip names them too: the map's one-line chip row may cut
    // the wrapper chip, which comes last there.
    expect(chips[0]?.title).toMatch(/^2 more through wrappers: 2 client calls inside/);
    expect(chips.map((c) => c.wrapper === true)).toEqual([false, true, false, true]);
    expect(chips[1]?.title).toBe(
      "2 client calls inside a recognized wrapper that forward its parameter: the requests are the wrapper's call sites, already among the 4 client calls. The API page counts both, 6 client calls in all, and lists these under Wrapper.",
    );
    expect(chips[3]?.title).toContain("4 invoke sites in all");
  });

  it("says the kind when a component has only calls through wrappers, and leaves zeros and, on request, IPC out", () => {
    expect(callChips({ ...ZERO, client_wrapper_calls: 1, wrapper_calls: 1 }).map((c) => c.text)).toEqual(["1 client call through wrappers"]);
    expect(callChips(ZERO)).toEqual([]);
    expect(callChips({ ...ZERO, ipc_calls: 2, ipc_wrapper_calls: 2 }, false)).toEqual([]);
  });

  it("words one call in the singular", () => {
    expect(wrapperTitle(1, 0, "IPC call", "IPC calls", "invoke site", "invoke sites")).toBe(
      "1 IPC call inside a recognized wrapper that forwards its parameter: the requests are the wrapper's call sites. The API page counts both, 1 invoke site in all, and lists these under Wrapper.",
    );
  });
});
