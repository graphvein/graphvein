// useStatus polls GET /api/v0/status and exposes the latest result.
//
// Rules (task T016c D8):
// - request on mount, every 30 s while the page is visible, when the page
//   becomes visible again or the window gets focus, and on "Check";
// - never two requests at once: a timer, visibility or focus tick is skipped
//   while one is in flight, and "Check" waits for it and then sends its own;
// - a failed request replaces the previous result, so an old "Fresh" is
//   never shown after a check failed;
// - when the page becomes visible or gets focus again and the last answer
//   is older than the poll interval, that answer is withdrawn ("checking")
//   until a new one arrives: a tab left in the background for an hour must
//   not keep showing the hour-old "Fresh" while the new request runs;
// - an answer to a request started before the latest withdrawal is ignored
//   (it may describe the state before the absence), and a withdrawal while
//   a request is in flight queues a new one, so a current answer follows;
// - comparing every file can take minutes after a start. Until it is done the
//   status that doesn't wait for it (freshness "checking") is shown when there
//   is no result for the index it names, and asked for every second for the
//   progress.

import { useCallback, useEffect, useRef, useState } from "react";

import { fetchStatus, fetchStatusAtOnce } from "@/api/client";
import type { CheckProgress, Status } from "@/api/status";

/** How often the status is requested while the page is visible. */
export const POLL_INTERVAL_MS = 30_000;

/** How often the progress is requested while the files are compared. */
export const PROGRESS_INTERVAL_MS = 1_000;

/** The result shown by the shell: still loading the first answer, the last
 * successful answer, a withdrawn answer that was too old when the page came
 * back into view (a new one is on its way), or the last request's failure. */
export type StatusView =
  | { kind: "loading" }
  | { kind: "checking" }
  | { kind: "ok"; status: Status }
  | { kind: "failed"; error: Error; at: Date };

/** StatusFetcher requests the status once; tests pass their own. */
export type StatusFetcher = (options: { signal: AbortSignal }) => Promise<Status>;

/** StatusResult is what useStatus returns to the shell. */
export interface StatusResult {
  view: StatusView;
  /** True while a request is in flight. */
  checking: boolean;
  /** The repository name from the last successful answer. It identifies the
   * page and is kept after a failure; freshness is not. */
  repository: string | undefined;
  /** The files compared so far, while the view's freshness is "checking". */
  progress?: CheckProgress | undefined;
  /** Requests the status now, after any request already in flight. */
  check: () => void;
}

interface State {
  view: StatusView;
  checking: boolean;
  repository: string | undefined;
  progress: CheckProgress | undefined;
}

/** withUnchecked is state with an answer that didn't wait for the files. A
 * result for the same index stays; and the view stays the same object while
 * only the progress differs, so nothing but the badge is drawn again. */
function withUnchecked(state: State, status: Status): State {
  const shown = state.view.kind === "ok" ? state.view.status : null;
  const sameRun = shown !== null && shown.index.last_run?.finished_at === status.index.last_run?.finished_at;
  if (sameRun && shown.freshness.state !== "checking") return state;
  const progress = status.freshness.progress;
  if (shown !== null && content(shown) === content(status)) return { ...state, progress };
  return { ...state, view: { kind: "ok", status }, repository: status.repository, progress };
}

function content(s: Status): string {
  return JSON.stringify({ ...s, freshness: { ...s.freshness, progress: null, checked_at: null } });
}

/** useDrawnUnchecked is true for a view that was drawn before the files were
 * compared: a banner that came or went with the result would move what the
 * reader looks at. The badge in the top bar tells the result. */
export function useDrawnUnchecked(view: StatusView): boolean {
  const unchecked = view.kind === "ok" && view.status.freshness.state === "checking";
  const [drawn, setDrawn] = useState(unchecked);
  if (unchecked && !drawn) setDrawn(true);
  return drawn || unchecked;
}

/**
 * useStatus keeps the server status current for the shell, following the
 * rules at the top of this file. It owns the polling timer and the page
 * visibility and focus listeners, so components only render the view; the
 * fetchers are injectable so tests can answer requests by hand; atOnce is the
 * one that doesn't wait for the files, null for none.
 */
export function useStatus(fetcher: StatusFetcher = fetchStatus, atOnce: StatusFetcher | null = fetcher === fetchStatus ? fetchStatusAtOnce : null): StatusResult {
  const [state, setState] = useState<State>({
    view: { kind: "loading" },
    checking: true,
    repository: undefined,
    progress: undefined,
  });
  const checkRef = useRef<() => void>(() => undefined);

  useEffect(() => {
    const controller = new AbortController();
    const signal = controller.signal;
    let inFlight = false;
    let checkQueued = false;
    // When the last successful answer arrived (Date.now()), or undefined.
    let lastSuccess: number | undefined;
    // Incremented by each withdrawal; a request remembers the value it
    // started with, and its answer is used only if no withdrawal came since.
    let epoch = 0;

    // peek shows the status before the files are compared, for as long as
    // the request it belongs to is open.
    let open = 0;
    let timerPeek: ReturnType<typeof setTimeout> | undefined;
    const peek = (of: number) => {
      if (atOnce === null) return;
      const current = () => !signal.aborted && inFlight && of === open;
      atOnce({ signal })
        .then(
          (status) => {
            if (current()) setState((s) => withUnchecked(s, status));
          },
          () => undefined, // The request it belongs to tells what is wrong.
        )
        .finally(() => {
          if (!current()) return;
          timerPeek = setTimeout(() => {
            if (current()) peek(of);
          }, PROGRESS_INTERVAL_MS);
        });
    };

    const request = () => {
      const startedIn = epoch;
      inFlight = true;
      open++;
      peek(open);
      setState((s) => (s.checking ? s : { ...s, checking: true }));
      fetcher({ signal })
        .then(
          (status) => {
            if (signal.aborted || startedIn !== epoch) return;
            lastSuccess = Date.now();
            setState({ view: { kind: "ok", status }, checking: false, repository: status.repository, progress: undefined });
          },
          (err: unknown) => {
            if (signal.aborted || startedIn !== epoch) return;
            lastSuccess = undefined;
            const error = err instanceof Error ? err : new Error(String(err));
            setState((s) => ({ ...s, view: { kind: "failed", error, at: new Date() }, checking: false, progress: undefined }));
          },
        )
        .finally(() => {
          inFlight = false;
          if (checkQueued && !signal.aborted) {
            checkQueued = false;
            request();
          }
        });
    };

    const tick = () => {
      if (!inFlight && document.visibilityState === "visible") request();
    };
    // A return to the page (visible again, or focus) first withdraws an
    // answer older than the poll interval, even when a request is already
    // in flight, then requests as a tick would. A request in flight at the
    // withdrawal started before it, so its answer is ignored and a new
    // request is queued behind it.
    const onReturn = () => {
      if (document.visibilityState !== "visible") return;
      if (lastSuccess !== undefined && Date.now() - lastSuccess > POLL_INTERVAL_MS) {
        lastSuccess = undefined;
        epoch++;
        if (inFlight) checkQueued = true;
        setState((s) => (s.view.kind === "ok" ? { ...s, view: { kind: "checking" } } : s));
      }
      tick();
    };
    checkRef.current = () => {
      if (inFlight) checkQueued = true;
      else request();
    };
    request();
    const timer = setInterval(tick, POLL_INTERVAL_MS);
    document.addEventListener("visibilitychange", onReturn);
    window.addEventListener("focus", onReturn);
    return () => {
      controller.abort();
      clearInterval(timer);
      clearTimeout(timerPeek);
      document.removeEventListener("visibilitychange", onReturn);
      window.removeEventListener("focus", onReturn);
      checkRef.current = () => undefined;
    };
  }, [fetcher, atOnce]);

  const check = useCallback(() => {
    checkRef.current();
  }, []);

  return { ...state, check };
}
