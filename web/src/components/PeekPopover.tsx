// The code of a place, opened beside it: the second half of the pair that
// stands at a file and line (the first is the editor's button). The code
// stands over the page, so no row moves when it opens or closes.

import { Popover } from "radix-ui";
import { useRef, useState } from "react";

import { CodeButton } from "@/components/CodeButton";
import { CodePeek } from "@/components/CodePeek";

export interface PeekPopoverProps {
  /** The stored node whose lines are shown. */
  id: string;
  /** What the lines are, for the button's name: "Show the code of checkAuth". */
  of: string;
  /** A line of the node's file to show in place of the node's own. */
  line?: number | null | undefined;
  className?: string | undefined;
}

/** PeekPopover is the code button of a place. Rows of passwords and tokens
 * have none: their line holds the value. */
export function PeekPopover({ id, of, line, className }: PeekPopoverProps) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  // A modal dialog covers everything outside it: the code opens inside.
  const [dialog, setDialog] = useState<HTMLElement | null>(null);
  return (
    <Popover.Root
      open={open}
      onOpenChange={(next) => {
        setDialog(button.current?.closest<HTMLElement>("dialog") ?? null);
        setOpen(next);
      }}
    >
      <Popover.Trigger asChild>
        <CodeButton ref={button} of={of} open={open} className={className} data-testid="peek-popover-button" />
      </Popover.Trigger>
      <Popover.Portal container={dialog}>
        <Popover.Content align="end" sideOffset={6} collisionPadding={12} aria-label={`Code of ${of}`} className="z-50 flex w-[min(680px,calc(100vw-24px))] flex-col rounded-lg border bg-popover shadow-lg outline-none" data-testid="peek-popover">
          <CodePeek
            id={id}
            line={line}
            className="max-h-[min(360px,var(--radix-popover-content-available-height))]"
            onClose={() => {
              setOpen(false);
            }}
          />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
