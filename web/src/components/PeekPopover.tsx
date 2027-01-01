// The code of a place, opened beside it: the second half of the pair that
// stands at a file and line (the first is the editor's button). The code
// stands over the page, so no row moves when it opens or closes.

import { Popover } from "radix-ui";
import { useRef, useState, type ReactNode } from "react";

import { CodeButton, codeName } from "@/components/CodeButton";
import { CodePeek } from "@/components/CodePeek";
import { cn } from "@/lib/utils";

export interface PeekPopoverProps {
  /** The stored node whose lines are shown. */
  id: string;
  /** What the lines are, for the button's name: "Show the code of checkAuth". */
  of: string;
  /** A line of the node's file to show in place of the node's own. */
  line?: number | null | undefined;
  /** Shows lines only while the file is the indexed one. */
  unchanged?: boolean | undefined;
  /** The project member of the node; the one shown when absent. */
  repository?: string | undefined;
  /** The place's own text opens the code instead of the icon, where a further
   * icon would crowd the line. */
  text?: ReactNode;
  className?: string | undefined;
}

/** PeekPopover is the code button of a place. */
export function PeekPopover({ id, of, line, unchanged, repository, text, className }: PeekPopoverProps) {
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
        {text === undefined ? (
          <CodeButton ref={button} of={of} open={open} className={className} data-testid="peek-popover-button" />
        ) : (
          <button
            ref={button}
            type="button"
            aria-label={codeName(of)}
            onClick={(e) => { e.stopPropagation(); }}
            className={cn("cursor-pointer rounded-[3px] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring", open && "underline", className)}
            data-testid="peek-popover-text"
          >
            {text}
          </button>
        )}
      </Popover.Trigger>
      <Popover.Portal container={dialog}>
        <Popover.Content align={text === undefined ? "end" : "start"} sideOffset={6} collisionPadding={12} aria-label={`Code of ${of}`} className="z-50 flex w-[min(680px,calc(100vw-24px))] flex-col rounded-lg border bg-popover shadow-lg outline-none" data-testid="peek-popover"
          onCloseAutoFocus={(e) => {
            // In a list the arrow keys go on from the row.
            const list = button.current?.closest<HTMLElement>('[role="listbox"]');
            if (list === null || list === undefined) return;
            e.preventDefault();
            list.focus({ preventScroll: true });
          }}
        >
          <CodePeek
            id={id}
            line={line}
            unchanged={unchanged}
            repository={repository}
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
