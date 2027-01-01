// The workspace's notices in the content area (T038): a link naming an
// index this server does not have (S13, claim row WS-47), and the line
// while an index opens or loads (A5, WS-48). That line floats over the
// content's skeletons, so nothing moves when the index answers.

import { LoaderCircle, Plus, TriangleAlert, X } from "lucide-react";

import { useEffect, useState, useSyncExternalStore } from "react";

import { onWaiting, waitingSince } from "@/api/waiting";
import { Button } from "@/components/ui/button";
import { useWorkspace } from "@/shell/workspace/WorkspaceRoot";

/** UnknownLinkNotice says that the opened link names an entry this server
 * does not have, and what is shown instead. */
export function UnknownLinkNotice() {
  const state = useWorkspace();
  if (state === null || state.unknownLink === null) return null;
  const shown = state.entry;
  return (
    <div role="status" className="flex flex-none items-center gap-3 rounded-lg border border-dynamic/50 bg-dynamic-soft px-3 py-2 text-[13px]" data-testid="unknown-link">
      <TriangleAlert aria-hidden="true" className="size-4 flex-none text-dynamic" />
      <p className="m-0 min-w-0 flex-1">
        This link opens <b className="font-semibold font-mono">{state.unknownLink}</b>, which this server does not have.{" "}
        {shown !== null ? (
          <>
            Showing <b className="font-semibold">{shown.name}</b> instead.
          </>
        ) : (
          "Nothing is shown in its place."
        )}{" "}
        Add the folder to open it, or ask whoever sent the link which folder it is.
      </p>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          state.openAdd();
        }}
      >
        <Plus aria-hidden="true" />
        Add a folder
      </Button>
      <Button size="sm" variant="ghost" onClick={state.dismissUnknown} aria-label="Dismiss">
        <X aria-hidden="true" />
        Dismiss
      </Button>
    </div>
  );
}

/** After this long a read counts as slow and the note says so. */
export const SLOW_MS = 3_000;

/** elapsed is a waiting time in words: "12 s", "1 min 5 s". */
export function elapsed(ms: number): string {
  const s = Math.floor(ms / 1000);
  return s < 60 ? `${String(s)} s` : `${String(Math.floor(s / 60))} min ${String(s % 60)} s`;
}

/** useSlow is how long since has passed, every second from SLOW_MS on; null
 * before. */
function useSlow(since: number | null): number | null {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (since === null) return;
    const tick = () => {
      setNow(Date.now());
    };
    const timer = setInterval(tick, 1_000);
    return () => {
      clearInterval(timer);
    };
  }, [since]);
  return since !== null && now - since >= SLOW_MS ? now - since : null;
}

/** LoadingNote floats over the content while the viewed index's first
 * answer is awaited (opening), and while an answer takes long because the
 * index is read from the disk: it says so with the time passed, so waiting
 * never looks like an error. */
export function LoadingNote({ opening }: { opening: boolean }) {
  const state = useWorkspace();
  const [opened] = useState(() => Date.now());
  const waiting = useSyncExternalStore(onWaiting, waitingSince);
  const slow = useSlow(opening ? opened : waiting);
  if (slow === null && (!opening || state === null || state.entry === null)) return null;
  const name = state?.entry?.name;
  return (
    <div className="pointer-events-none sticky top-0 z-20 -mb-3.5 h-0" data-testid="opening-note">
      <p role="status" className="m-0 ml-auto flex w-fit items-center gap-2 rounded-full border bg-background/95 px-3 py-1 text-[12.5px] text-muted-foreground shadow-sm">
        <LoaderCircle aria-hidden="true" className="size-3.5 animate-spin" />
        {slow === null ? (
          <span>
            Opening the index of <b className="font-semibold text-foreground">{name}</b>; nothing of the previous index is shown meanwhile.
          </span>
        ) : (
          <span>
            Loading the index{name === undefined ? "" : " of "}
            {name !== undefined && <b className="font-semibold text-foreground">{name}</b>}
            {/* Read out once, not every second. */}
            <span aria-hidden="true" className="tabular-nums">
              {" "}
              · {elapsed(slow)}
            </span>
          </span>
        )}
      </p>
    </div>
  );
}
