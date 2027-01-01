// The pieces the Overview's cards share.

import { ArrowRight } from "lucide-react";
import type { ReactNode } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import type { RequestResult } from "@/hooks/useApiRequest";

export function Card({ title, sub, testId, children }: { title: string; sub?: ReactNode; testId: string; children: ReactNode }) {
  return (
    <section aria-label={title} data-testid={testId} className="grid min-w-0 grid-cols-[minmax(0,1fr)] content-start gap-3 rounded-xl border bg-card p-4 text-[13px] shadow-[0_1px_2px_rgba(0,0,0,.04)]">
      <h2 className="m-0 flex flex-wrap items-baseline gap-x-2 text-[15px] font-semibold">
        {title}
        {sub !== undefined && <span className="text-[13px] font-normal text-muted-foreground">{sub}</span>}
      </h2>
      {children}
    </section>
  );
}

export function More({ href, children, testId }: { href: string; children: ReactNode; testId?: string }) {
  return (
    <a href={href} data-testid={testId} className="inline-flex w-fit items-center gap-1 font-medium text-brand-text underline-offset-4 hover:underline">
      {children}
      <ArrowRight aria-hidden="true" className="size-3.5" />
    </a>
  );
}

export function Chip({ children, title }: { children: ReactNode; title?: string | undefined }) {
  return (
    <span title={title} className="inline-flex h-6 items-center rounded-md border px-2 text-xs whitespace-nowrap text-muted-foreground tabular-nums">
      {children}
    </span>
  );
}

/** Pending is a part's state other than an answer: a skeleton while it is
 * requested, the failure with a retry. */
export function Pending<T>({ request, what }: { request: RequestResult<T>; what: string }) {
  if (request.state.kind === "failed") {
    return (
      <p className="m-0 text-muted-foreground" role="alert">
        {what} could not be loaded: {request.state.error.message}.{" "}
        <button type="button" className="font-medium text-brand-text underline" onClick={request.retry}>
          Retry
        </button>
      </p>
    );
  }
  return <Skeleton className="h-16" />;
}
