// The frame every card of the map shares: a button that selects the card,
// its selection ring, its dimming and React Flow's two ends.

import { Handle, Position } from "@xyflow/react";
import type { KeyboardEvent, ReactNode } from "react";

import { cn } from "@/lib/utils";

/** cardKey turns Enter and Space on a card into a click. */
export function cardKey(e: KeyboardEvent<HTMLElement>, act: () => void) {
  if (e.key === "Enter" || e.key === " ") {
    e.preventDefault();
    act();
  }
}

/** Frame is a card. */
export function Frame({
  id,
  name,
  dim,
  selected,
  muted = false,
  dashed = false,
  children,
  onSelect,
}: {
  id: string;
  name: string;
  dim: boolean;
  selected: boolean;
  muted?: boolean;
  dashed?: boolean;
  children: ReactNode;
  onSelect: () => void;
}) {
  return (
    <div
      role="button"
      tabIndex={0}
      aria-pressed={selected}
      aria-label={name}
      data-arch-card={id}
      data-dim={dim ? "true" : undefined}
      onClick={(e) => {
        e.stopPropagation();
        onSelect();
      }}
      onKeyDown={(e) => {
        cardKey(e, onSelect);
      }}
      className={cn(
        "relative flex h-full w-full cursor-pointer flex-col gap-1.5 overflow-hidden rounded-[10px] border bg-card px-3 py-2.5 text-left shadow-[0_1px_2px_hsl(240_10%_4%/.05)] outline-none transition-opacity focus-visible:ring-2 focus-visible:ring-ring",
        dashed && "border-dashed border-never-bar",
        muted && "bg-canvas text-muted-foreground shadow-none",
        selected && "border-brand ring-2 ring-brand/35",
        dim && "opacity-35",
      )}
    >
      <Handle type="target" position={Position.Top} isConnectable={false} />
      {children}
      <Handle type="source" position={Position.Bottom} isConnectable={false} />
    </div>
  );
}
