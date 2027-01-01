import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { ListParams } from "@/api/decisions";
import { useDecisionsTag } from "@/hooks/useDecisionsTag";
import type { StatusView } from "@/hooks/useStatus";
import { fakeDecisionsClient, SHOP } from "@/test/decisionFixtures";
import { goldenStatus } from "@/test/fixtures";

const OK: StatusView = { kind: "ok", status: goldenStatus("fresh") };

describe("useDecisionsTag", () => {
  it("says none found only when the index was read and holds none", async () => {
    const asked: (ListParams | string)[] = [];
    const empty = fakeDecisionsClient([], {}, asked);
    const { result } = renderHook(() => useDecisionsTag(empty, OK));
    expect(result.current).toBeNull();
    await waitFor(() => {
      expect(result.current?.text).toBe("none found");
    });
    // The counts are enough: no record is asked for.
    expect(asked).toEqual([{ limit: 1 }]);
    const old = fakeDecisionsClient([], { list: { known: false, reason: "before_pass", ide: null } });
    const before = renderHook(() => useDecisionsTag(old, OK));
    await waitFor(() => {
      expect(before.result.current?.text).toBe("re-index");
    });
    const unread = fakeDecisionsClient([], { list: { left_out_total: 2 } });
    const left = renderHook(() => useDecisionsTag(unread, OK));
    await waitFor(() => {
      expect(left.result.current).toMatchObject({ text: "not read", title: "2 files in folders for decision records were not read" });
    });
    const some = fakeDecisionsClient(SHOP);
    const filled = renderHook(() => useDecisionsTag(some, OK));
    await act(() => Promise.resolve());
    expect(filled.result.current).toBeNull();
  });
});
