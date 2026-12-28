// The code icon beside a place: one button with one tooltip and one name
// wherever a view shows the lines of a place, over the page or below a list.

import { CodeXml } from "lucide-react";
import type { ComponentProps } from "react";

import { cn } from "@/lib/utils";

/** codeName is the accessible name of the button. of names the thing or the
 * place, since a screen reader lists every row's button. */
export const codeName = (of: string) => `Show the code of ${of}`;

export interface CodeButtonProps extends Omit<ComponentProps<"button">, "children" | "type" | "title" | "aria-label" | "disabled"> {
  of: string;
  /** The code is shown now. */
  open: boolean;
  /** Why there is no code to show. */
  unavailable?: string | undefined;
}

export function CodeButton({ of, open, unavailable, onClick, onKeyDown, className, ...rest }: CodeButtonProps) {
  return (
    <button
      type="button"
      {...rest}
      aria-label={codeName(of)}
      title={unavailable ?? (open ? "Close the code (Esc)" : "Show the code (Enter)")}
      disabled={unavailable !== undefined}
      onClick={(e) => {
        e.stopPropagation();
        onClick?.(e);
      }}
      onKeyDown={(e) => {
        onKeyDown?.(e);
        // A code window over the page closes itself.
        if (!open || e.key !== "Escape" || e.defaultPrevented) return;
        e.preventDefault();
        e.stopPropagation();
        e.currentTarget.click();
      }}
      className={cn(
        "inline-flex size-6 flex-none items-center justify-center rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-3.5",
        unavailable !== undefined ? "cursor-not-allowed text-muted-foreground opacity-60" : open ? "bg-brand text-brand-foreground hover:bg-brand/90" : "text-foreground hover:bg-accent",
        className,
      )}
    >
      <CodeXml aria-hidden="true" />
    </button>
  );
}
