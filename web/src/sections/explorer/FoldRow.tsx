// One header of the operation page that opens and closes its content. The
// header always carries the count and the markers of what is inside, so
// nothing is hidden by closing it.

import { ChevronRight } from "lucide-react";
import { useId, type ReactNode } from "react";

import { useFold } from "@/components/fold";
import { cn } from "@/lib/utils";

export interface FoldRowProps {
  id: string;
  open: boolean;
  /** Keep the choice in this browser: sections, not single responses. */
  remember?: boolean;
  level: "section" | "block" | "row";
  title: ReactNode;
  /** The muted part after the title; it may say less while open. */
  info?: ReactNode | ((open: boolean) => ReactNode);
  marks?: ReactNode;
  children: ReactNode;
}

export function FoldRow({ id, open: byDefault, remember = false, level, title, info, marks, children }: FoldRowProps) {
  const [open, setOpen] = useFold(id, { open: byDefault, remember });
  const region = useId();
  const button = (
    <button
      type="button"
      aria-expanded={open}
      aria-controls={region}
      data-fold={id}
      onClick={() => {
        setOpen(!open);
      }}
      className={cn(
        "flex w-full min-w-0 items-center gap-1.5 rounded-[5px] pr-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring",
        level === "section" ? "h-8" : "h-7",
      )}
    >
      <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none text-muted-foreground", open && "rotate-90")} />
      {title}
      <span className="flex min-w-0 flex-1 items-baseline gap-2 overflow-hidden text-[12.5px] whitespace-nowrap text-muted-foreground">{typeof info === "function" ? info(open) : info}</span>
    </button>
  );
  return (
    <div>
      {/* The markers stand beside the button, not inside: their tooltips
          and names stay their own. */}
      <div className="group/mrow flex min-w-0 items-center rounded-[5px] pr-1 hover:bg-accent/70">
        {level === "section" ? <h4 className="m-0 min-w-0 flex-1 font-normal">{button}</h4> : <div className="min-w-0 flex-1">{button}</div>}
        {marks !== undefined && <span className="flex flex-none items-center gap-0.5">{marks}</span>}
      </div>
      <div id={region} hidden={!open} className={cn("pt-0.5 pl-5", level === "section" ? "pb-3" : "pb-2")}>
        {open && children}
      </div>
    </div>
  );
}

/** Title is a section's name; Count the number after it. */
export function Title({ children }: { children: ReactNode }) {
  return <span className="flex-none text-[13px] font-semibold">{children}</span>;
}

export function Count({ n }: { n: number }) {
  return <span className="flex-none text-[12.5px] text-muted-foreground tabular-nums">{n}</span>;
}
