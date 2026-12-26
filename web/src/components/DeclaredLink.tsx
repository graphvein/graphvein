// A link that rests on an address the user gave for a service: its line
// style (dash and dot, used by no other line), its icon and its words, the
// same in Architecture, Flow and the callers list.

import { UserPen } from "lucide-react";

import { cn } from "@/lib/utils";

/** DECLARED_ADDRESS is the assumption id of such a link. */
export const DECLARED_ADDRESS = "user_declared_service_address";
/** DECLARED_DASH is the line's pattern: long, gap, dot, gap. */
export const DECLARED_DASH = "10 4 2 4";
export const DECLARED_WORDS = "declared by you";

/** declaredIn is the address an assumption's text names. */
export function declaredIn(text: string): string | null {
  return /^(?:Assumption: )?(\S+:\d+) is the address of /.exec(text)?.[1] ?? null;
}

/** declaredAddress is the assumption among list, when the link rests on an
 * address you gave. */
export function declaredAddress(list: readonly { id: string; text: string }[]): { id: string; text: string } | null {
  return list.find((a) => a.id === DECLARED_ADDRESS) ?? null;
}

/** DeclaredSample is the line's sample in a legend or a row. */
export function DeclaredSample({ color = "--http-bar", width = 34 }: { color?: string; width?: number }) {
  return (
    <svg aria-hidden="true" width={width} height="8" className="flex-none">
      <line x1="0" y1="4" x2={width} y2="4" stroke={`hsl(var(${color}))`} strokeWidth="2.2" strokeDasharray={DECLARED_DASH} />
    </svg>
  );
}

/** DeclaredMark is the mark of one link: line, icon and, unless a legend
 * above says them, the words. */
export function DeclaredMark({ title, words = true, className }: { title?: string | undefined; words?: boolean; className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-1 text-[12px] whitespace-nowrap text-muted-foreground", className)} title={title} data-testid="declared-mark">
      <DeclaredSample color="--muted-foreground" width={18} />
      <UserPen aria-hidden="true" className="size-3.5 flex-none text-dynamic" />
      {words ? DECLARED_WORDS : <span className="sr-only">{DECLARED_WORDS}</span>}
    </span>
  );
}
