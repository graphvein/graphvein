import type { PresentedNode } from "@/api/endpoints";

/** partlyLinked says how many of a call's addresses have a link, for a
 * call that builds its address in several ways and has a link for some of
 * them only; null for every other call. */
export function partlyLinked(n: PresentedNode): { linked: number; total: number } | null {
  const paths = Array.isArray(n.attributes.paths) ? (n.attributes.paths as unknown[]) : [];
  const linked = paths.filter((p) => typeof p === "object" && p !== null && (p as Record<string, unknown>).status === "linked").length;
  return paths.length > 1 && linked > 0 && linked < paths.length ? { linked, total: paths.length } : null;
}

export const PARTLY_TITLE = "This call builds its address in several ways. Graphvein linked the ones it could match to a route.";
