// A sheet at the right that shows a text as it is: what the agent gets, or
// the instruction where the browser does not allow copying. It is a native
// <dialog>, as the API section's gap sheet (the page's CSP blocks the styles
// Radix Dialog injects).

import { Check, Copy, X } from "lucide-react";
import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react";

import { copyText } from "@/lib/clipboard";
import { cn } from "@/lib/utils";
import { BUTTON, COPY_REFUSED } from "@/sections/overview/agent/look";

export interface TextSheetProps {
  title: string;
  /** Null while the text is asked for; children then say so. */
  text: string | null;
  /** One line under the title. */
  note?: string;
  onClose: () => void;
  children?: ReactNode;
}

export function TextSheet({ title, text, note, onClose, children }: TextSheetProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const [copied, setCopied] = useState<boolean | null>(null);
  const closed = useEffectEvent(onClose);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog === null) return;
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (!dialog.open) dialog.showModal();
    const done = () => {
      // Opened again before the event came: React mounts twice in development.
      if (!dialog.open) closed();
    };
    dialog.addEventListener("close", done);
    return () => {
      dialog.removeEventListener("close", done);
      if (dialog.open) dialog.close();
      opener?.focus();
    };
  }, []);
  const said = copied === false ? COPY_REFUSED : note;
  return (
    <dialog
      ref={ref}
      aria-label={title}
      data-testid="text-sheet"
      className="fixed inset-y-0 right-0 left-auto m-0 h-dvh max-h-none w-[min(640px,92vw)] max-w-none flex-col gap-3 border-0 border-l bg-background p-4 text-foreground shadow-xl backdrop:bg-overlay open:flex"
    >
      <div className="flex items-center gap-3">
        <h2 className="m-0 flex-1 text-[15px] font-semibold">{title}</h2>
        {text !== null && <span className="text-[12.5px] text-muted-foreground tabular-nums">{Array.from(text).length.toLocaleString("en-US")} characters</span>}
        <button
          type="button"
          disabled={text === null}
          className={cn(BUTTON, "w-[86px] justify-center disabled:opacity-60")}
          onClick={() => {
            if (text !== null) void copyText(text).then(setCopied);
          }}
        >
          {copied === true ? <Check aria-hidden="true" className="size-3.5" /> : <Copy aria-hidden="true" className="size-3.5" />}
          <span role="status">{copied === true ? "Copied" : "Copy"}</span>
        </button>
        <button type="button" aria-label="Close" className="rounded p-1 text-muted-foreground hover:bg-accent" onClick={() => ref.current?.close()}>
          <X aria-hidden="true" className="size-4" />
        </button>
      </div>
      {said !== undefined && <p className="m-0 text-[13px]">{said}</p>}
      {text === null ? children : <pre tabIndex={0} className="m-0 min-h-0 flex-1 overflow-auto rounded-md border bg-code-bg p-3 font-mono text-[12px] leading-[1.6] [overflow-wrap:anywhere] whitespace-pre-wrap" data-testid="sheet-text">{text}</pre>}
    </dialog>
  );
}
