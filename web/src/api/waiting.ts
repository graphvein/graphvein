// The reads that wait for an answer made from the index. After a start the
// first ones read much of the index from the disk; the page then says that
// it loads, and for how long (shell/workspace/Notices.tsx).

/** Reads that need no index, that are repeated in the background while the
 * page already shows an answer, or whose view shows its own progress. */
const NOT_THE_INDEX = ["/api/v0/search", "/api/v0/changes", "/api/v0/status", "/api/v0/index/run", "/api/v0/workspace", "/api/v0/store", "/api/v0/ui", "/api/v0/ide"];

const waiting = new Map<symbol, number>();
const listeners = new Set<() => void>();
let oldest: number | null = null;

function changed(): void {
  const now = waiting.size === 0 ? null : Math.min(...waiting.values());
  if (now === oldest) return;
  oldest = now;
  for (const l of listeners) l();
}

/** waitingFor notes a read of path until the function it returns is
 * called. */
export function waitingFor(path: string): () => void {
  if (NOT_THE_INDEX.some((p) => path === p || path.startsWith(`${p}?`) || path.startsWith(`${p}/`))) return () => undefined;
  const id = Symbol(path);
  waiting.set(id, Date.now());
  changed();
  return () => {
    waiting.delete(id);
    changed();
  };
}

/** waitingSince is when the longest waiting read started (Date.now()), or
 * null while none waits. */
export function waitingSince(): number | null {
  return oldest;
}

/** onWaiting calls listener whenever waitingSince changes. */
export function onWaiting(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
