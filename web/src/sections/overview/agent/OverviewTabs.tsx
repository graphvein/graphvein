// The two views of the Overview: what Graphvein read from the code, and the
// page the user's own agent wrote. They stand in the title line, so that
// neither ever looks like a part of the other.

import { Braces } from "lucide-react";
import { useRef, type KeyboardEvent } from "react";

import { AgentBubble } from "@/lib/markers";
import type { OverviewView } from "@/lib/overviewView";
import { cn } from "@/lib/utils";

const VIEWS: readonly OverviewView[] = ["code", "agent"];
const VIEW_LABEL: Record<OverviewView, string> = { code: "Read from the code", agent: "Written by your agent" };

/** PANEL_ID is the element both tabs control. */
export const PANEL_ID = "overview-panel";

/** tabId is a tab's element id, which names the panel. */
export function tabId(view: OverviewView): string {
  return `overview-tab-${view}`;
}

export function OverviewTabs({ view, onView }: { view: OverviewView; onView: (view: OverviewView) => void }) {
  const tabs = useRef<Partial<Record<OverviewView, HTMLButtonElement | null>>>({});
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    let next: OverviewView;
    if (event.key === "ArrowLeft" || event.key === "ArrowRight") next = view === "code" ? "agent" : "code";
    else if (event.key === "Home") next = "code";
    else if (event.key === "End") next = "agent";
    else return;
    event.preventDefault();
    onView(next);
    tabs.current[next]?.focus();
  };
  return (
    <div role="tablist" aria-label="Overview" onKeyDown={onKeyDown} className="inline-flex w-fit flex-none gap-0.5 rounded-lg border bg-muted/60 p-0.5" data-testid="overview-tabs">
      {VIEWS.map((v) => {
        const on = v === view;
        const Icon = v === "code" ? Braces : AgentBubble;
        return (
          <button
            key={v}
            ref={(el) => {
              tabs.current[v] = el;
            }}
            type="button"
            role="tab"
            id={tabId(v)}
            aria-selected={on}
            aria-controls={PANEL_ID}
            tabIndex={on ? 0 : -1}
            onClick={() => {
              onView(v);
            }}
            className={cn(
              "inline-flex h-[30px] items-center gap-1.5 rounded-md px-3 text-[13px] font-medium whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1",
              on ? "bg-brand text-brand-foreground" : "text-foreground hover:bg-accent",
            )}
          >
            <Icon aria-hidden="true" className={cn("size-3.5", v === "agent" && !on && "text-agent")} />
            {VIEW_LABEL[v]}
          </button>
        );
      })}
    </div>
  );
}
