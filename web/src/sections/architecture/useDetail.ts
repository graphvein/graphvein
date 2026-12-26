import { useViewportStore } from "@xyflow/react";

import { detailAt, type Detail, type MapText } from "@/sections/architecture/large";

/** useDetail is what the current zoom shows on a large map; a smaller map
 * always shows its full cards. */
export function useDetail(text: MapText | null): Detail {
  return useViewportStore((s) => (text === null ? "full" : detailAt(s.transform[2], text)));
}
