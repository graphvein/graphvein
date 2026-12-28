// Small pieces of the page the user's agent wrote: its buttons, the
// instruction's copy button and a request that failed.

import { Check, Copy } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { copyText } from "@/lib/clipboard";
import { cn } from "@/lib/utils";
import { BUTTON, COPY_REFUSED } from "@/sections/overview/agent/look";
import { TextSheet } from "@/sections/overview/agent/TextSheet";

const PRIMARY = "inline-flex h-9 flex-none items-center gap-2 rounded-md bg-brand px-4 text-[13.5px] font-medium whitespace-nowrap text-brand-foreground outline-none hover:bg-brand/90 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2";

/** COPIED is said after the instruction was copied. */
export const COPIED = "Copied. Paste it into your agent.";
const COPIED_MS = 6000;

/** CopyInstruction copies the instruction for the user's agent exactly as
 * the server wrote it. Where there is none, the
 * button's tooltip says why. What is said after a copy never moves the page:
 * it stands after children in the primary button's row, and over the page
 * below any other button. */
export function CopyInstruction({ instruction, missing, label, primary = false, children }: { instruction: string | null; missing: string | null; label: string; primary?: boolean; children?: ReactNode }) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");
  useEffect(() => {
    if (state !== "copied") return;
    const timer = setTimeout(() => {
      setState("idle");
    }, COPIED_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [state]);
  const look = primary ? PRIMARY : BUTTON;
  const size = primary ? "size-4" : "size-3.5";
  if (instruction === null) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <button type="button" aria-disabled="true" className={cn(look, "cursor-not-allowed opacity-60")}>
            <Copy aria-hidden="true" className={size} />
            {label}
          </button>
        </TooltipTrigger>
        {missing !== null && (
          <TooltipContent side="bottom" sideOffset={6} collisionPadding={8} className="max-w-[340px] text-left">
            {missing}
          </TooltipContent>
        )}
      </Tooltip>
    );
  }
  const Icon = state === "copied" ? Check : Copy;
  const button = (
    <button
      type="button"
      className={look}
      onClick={() => {
        void copyText(instruction).then((ok) => {
          setState(ok ? "copied" : "failed");
        });
      }}
    >
      <Icon aria-hidden="true" className={size} />
      {label}
    </button>
  );
  const said = state === "copied" ? COPIED : "";
  const sheet = state === "failed" && (
    <TextSheet
      title="Instruction for your agent"
      note={COPY_REFUSED}
      text={instruction}
      onClose={() => {
        setState("idle");
      }}
    />
  );
  if (primary) {
    return (
      <>
        {button}
        {children}
        <span role="status" className="text-[13px]">
          {said}
        </span>
        {sheet}
      </>
    );
  }
  return (
    <span className="relative inline-flex flex-none">
      {button}
      <span role="status" className={cn("absolute top-full right-0 z-30 mt-1.5 rounded-md bg-foreground text-xs whitespace-nowrap text-background", said !== "" && "px-3 py-1.5")}>
        {said}
      </span>
      {sheet}
    </span>
  );
}

/** Failed is a request that did not answer, with a retry. */
export function Failed({ what, error, retry }: { what: string; error: Error; retry: () => void }) {
  return (
    <p className="m-0 text-[13px] text-muted-foreground" role="alert">
      {what} could not be loaded: {error.message}.{" "}
      <button type="button" className="font-medium text-brand-text underline" onClick={retry}>
        Retry
      </button>
    </p>
  );
}
