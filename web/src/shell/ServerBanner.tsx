// The banner above the content when the last status request failed. The
// text names the kind of failure, so an error answer from a running server
// is not reported as an unreachable one, and a slow answer from a busy
// server (the first requests after indexing a large repository can take a
// while) is not reported as a server that may be down.

import { CircleAlert, Hourglass, RefreshCw } from "lucide-react";

import { Button } from "@/components/ui/button";
import { ApiError } from "@/api/client";

/** bannerText explains a failed status request to the user. Only a
 * request that could not connect says the server may not be running; a
 * timeout means the server took the request but has not answered yet. */
export function bannerText(error: Error, origin: string): string {
  if (error instanceof ApiError && error.kind === "http") {
    return `The Graphvein server at ${origin} answered with an error (${error.message}).`;
  }
  if (error instanceof ApiError && error.kind === "format") {
    return `The Graphvein server at ${origin} sent a status this UI cannot read (${error.message}).`;
  }
  if (isSlow(error)) {
    return `Graphvein is still working on this request (${error.message}). Retry to check again.`;
  }
  return `Cannot reach the Graphvein server at ${origin}. Is graphvein serve still running?`;
}

/** isSlow says whether the request timed out rather than failed to connect. */
function isSlow(error: Error): error is ApiError {
  return error instanceof ApiError && error.kind === "timeout";
}

interface ServerBannerProps {
  error: Error;
  checking: boolean;
  onRetry: () => void;
}

/** ServerBanner explains a failed status request and offers Retry. A slow
 * server gets a status note, not an alert. */
export function ServerBanner({ error, checking, onRetry }: ServerBannerProps) {
  const slow = isSlow(error);
  const Icon = slow ? Hourglass : CircleAlert;
  return (
    <div
      role={slow ? "status" : "alert"}
      data-testid="server-banner"
      data-slow={slow ? "true" : undefined}
      className={
        slow
          ? "flex items-center gap-3 rounded-lg border border-border bg-muted px-3 py-2 text-[13px]"
          : "flex items-center gap-3 rounded-lg border border-stale/55 bg-stale/10 px-3 py-2 text-[13px]"
      }
    >
      <Icon aria-hidden="true" className="size-4 flex-none" />
      <p className="min-w-0 flex-1">{bannerText(error, window.location.origin)}</p>
      <Button variant="outline" size="sm" onClick={onRetry} disabled={checking}>
        <RefreshCw aria-hidden="true" className={checking ? "animate-spin" : undefined} />
        Retry
      </Button>
    </div>
  );
}
