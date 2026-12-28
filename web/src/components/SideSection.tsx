// A section beside the main content of a page (declutter rule 8): one closed
// line with its marker, its result and the most useful value, which opens to
// the details. Whether it is open is remembered in this browser per kind of
// section. A section that has nothing to say is one muted line (SideNote).

import { ChevronDown, ChevronRight } from "lucide-react";
import { useId, type ReactNode, type Ref } from "react";

import { useFold } from "@/components/fold";
import { TooltipProvider } from "@/components/ui/tooltip";
import { MARKERS, type MarkerKind } from "@/lib/markers";
import { cn } from "@/lib/utils";

const TONE = { neutral: "text-foreground", inferred: "text-dynamic", absent: "text-login-none" } as const;

/** SideIcon is a section's marker from the one table of markers, in the
 * marker's full colour. */
export function SideIcon({ kind, className }: { kind: MarkerKind; className?: string }) {
  const d = MARKERS[kind];
  return <d.Icon aria-hidden="true" className={cn("size-4 flex-none", TONE[d.tone], className)} data-marker={kind} />;
}

export interface SideSectionProps {
  /** The section's id among the remembered folds. */
  fold: string;
  /** The section's accessible name. */
  label: string;
  /** The start of the test ids: `${testId}-section` and `${testId}-line`. */
  testId: string;
  icon: ReactNode;
  /** The result, in semibold; it stays when the section is open. */
  title: ReactNode;
  /** The most useful value, shown while the section is closed. */
  rest?: ReactNode;
  /** The value in full, for one that is cut. */
  restTitle?: string | undefined;
  /** Markers at the line's end, such as "may be incomplete". */
  marks?: ReactNode;
  lineRef?: Ref<HTMLButtonElement>;
  onToggle?: (() => void) | undefined;
  /** Attributes a test or a style reads on the section. */
  state?: string | undefined;
  children: ReactNode;
}

/** SideSection is the line and, once open, the section's content. */
export function SideSection({ fold, label, testId, icon, title, rest, restTitle, marks, lineRef, onToggle, state, children }: SideSectionProps) {
  const [open, setOpen] = useFold(fold);
  const id = useId();
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <section aria-label={label} className="border-b" data-testid={`${testId}-section`} data-state={state}>
      <div className="flex h-10 items-center">
        <button
          ref={lineRef}
          type="button"
          aria-expanded={open}
          aria-controls={id}
          className="flex h-full min-w-0 flex-1 items-center gap-2 px-5 text-left text-[13px] outline-none hover:bg-accent/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
          onClick={() => {
            setOpen(!open);
            onToggle?.();
          }}
          data-testid={`${testId}-line`}
        >
          {icon}
          <span className="flex-none font-semibold">{title}</span>
          <span className="min-w-0 flex-1 truncate text-muted-foreground" title={open ? undefined : restTitle} data-testid={`${testId}-rest`}>
            {!open && rest}
          </span>
          {marks !== undefined && <TooltipProvider delayDuration={200}>{marks}</TooltipProvider>}
          <Chevron aria-hidden="true" className="size-4 flex-none text-muted-foreground" />
        </button>
      </div>
      <div id={id} hidden={!open} className="grid grid-cols-[minmax(0,1fr)] gap-2.5 px-5 pt-1 pb-3 text-[13px]">
        {open && children}
      </div>
    </section>
  );
}

/** SideNote is the one muted line of a section that has nothing to say. */
export function SideNote({ label, testId, kind, text, children }: { label: string; testId: string; kind: MarkerKind; text: string; /** Markers and actions behind the text. */ children?: ReactNode }) {
  return (
    <section aria-label={label} className="flex h-10 items-center gap-2 border-b px-5 text-[13px] text-muted-foreground" data-testid={`${testId}-section`}>
      <SideIcon kind={kind} className="text-muted-foreground" />
      <span className="min-w-0 truncate" data-testid={`${testId}-none`}>
        {text}
      </span>
      <TooltipProvider delayDuration={200}>{children}</TooltipProvider>
    </section>
  );
}
