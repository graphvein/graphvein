// A source position whose end always shows: where the space is short the
// path is cut from the left, so the file name and the line stay readable.

import { cn } from "@/lib/utils";

/** PathTail writes file:line. The path's box runs from right to left, so
 * its ellipsis is on the left; the text inside stays left to right. */
export function PathTail({ file, line, className }: { file: string; line: number; className?: string }) {
  return (
    <span className={cn("inline-flex max-w-full min-w-0 font-mono", className)} data-testid="path-tail">
      <span dir="rtl" className="min-w-0 overflow-hidden text-ellipsis whitespace-nowrap">
        <bdi dir="ltr">{file}</bdi>
      </span>
      <span className="flex-none">:{line}</span>
    </span>
  );
}
