// The lines above the agent's page: who wrote it and what Graphvein checked,
// which statements refer to code that changed, and what is new since then.
// The origin is said here once, not on each statement.

import { ChevronDown, Clock } from "lucide-react";
import { Popover } from "radix-ui";
import type { ReactNode } from "react";

import type { OverviewPage } from "@/api/overviewPage";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { AgentBubble } from "@/lib/markers";
import { formatDay } from "@/lib/time";
import { cn } from "@/lib/utils";
import { counted } from "@/lib/words";
import { LINK } from "@/sections/overview/agent/look";
import { CopyInstruction } from "@/sections/overview/agent/parts";

/** NEW_SHOWN is how many new names the line shows itself. */
const NEW_SHOWN = 3;

/** More opens what a line cannot hold over the page, so nothing moves. */
function More({ children, label, content }: { children: ReactNode; label?: string; content: ReactNode }) {
  return (
    <Popover.Root>
      <Popover.Trigger asChild>
        <button type="button" aria-label={label} className="inline-flex items-center gap-1 rounded-[3px] text-left underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring">
          {children}
          <ChevronDown aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content align="start" sideOffset={6} collisionPadding={12} className="z-50 max-h-[320px] w-max max-w-[min(520px,calc(100vw-48px))] overflow-auto rounded-lg border bg-popover p-3 text-[13px] text-popover-foreground shadow-md outline-none">
          {content}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}

const STATEMENT = { one: "statement", many: "statements" };

/** changedText is the line about statements whose code changed. */
export function changedText(changed: number, total: number): string {
  return `${String(changed)} of ${counted(total, STATEMENT)} ${changed === 1 ? "refers" : "refer"} to code that has changed since.`;
}

function ChangedLine({ page }: { page: OverviewPage }) {
  return (
    <span className="inline-flex items-center gap-1.5" data-testid="page-changed">
      <Clock aria-hidden="true" className="size-3.5 flex-none text-muted-foreground" />
      <More
        content={
          <ul className="m-0 grid list-none gap-1.5 p-0" data-testid="page-reasons">
            {page.reasons.map((r) => (
              <li key={r.text} className="[overflow-wrap:anywhere]">
                {r.text}
                {r.statements > 1 && <span className="whitespace-nowrap text-muted-foreground"> {counted(r.statements, STATEMENT)}</span>}
              </li>
            ))}
          </ul>
        }
      >
        {changedText(page.changed, page.total)}
      </More>
    </span>
  );
}

function Name({ name }: { name: string }) {
  return <code className="font-mono text-[12.5px] [overflow-wrap:anywhere]">{name}</code>;
}

function NewSinceLine({ names }: { names: readonly string[] }) {
  const rest = names.length - NEW_SHOWN;
  return (
    <span data-testid="page-new">
      New since then:{" "}
      {names.slice(0, NEW_SHOWN).map((n, i) => (
        <span key={n}>
          {i > 0 && ", "}
          <Name name={n} />
        </span>
      ))}
      {rest > 0 && (
        <>
          {" and "}
          <More
            content={
              <ul className="m-0 grid list-none gap-1 p-0">
                {names.slice(NEW_SHOWN).map((n) => (
                  <li key={n}>
                    <Name name={n} />
                  </li>
                ))}
              </ul>
            }
          >
            {rest} more
          </More>
        </>
      )}
    </span>
  );
}

/** WrittenBy is the page's origin in one sentence; the model, where the
 * agent named it, is the tooltip of the agent's name. */
export function WrittenBy({ written }: { written: NonNullable<OverviewPage["written"]> }) {
  const name = written.agent ?? "your agent";
  return (
    <>
      Written by{" "}
      {written.model === null ? (
        name
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>
            <span tabIndex={0} className="rounded-[3px] outline-none focus-visible:ring-2 focus-visible:ring-ring">
              {name}
            </span>
          </TooltipTrigger>
          <TooltipContent sideOffset={6}>{`Model, as ${name} named it: ${written.model}`}</TooltipContent>
        </Tooltip>
      )}{" "}
      on {formatDay(written.at)}.
    </>
  );
}

export function PageHeader({ page, previous, onPrevious }: { page: OverviewPage; previous: boolean; onPrevious: (previous: boolean) => void }) {
  return (
    <div className="grid flex-none gap-1.5" data-testid="page-header">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 max-[1100px]:flex-nowrap">
        <p className="m-0 flex min-w-0 flex-1 items-center gap-2 text-[13px] text-muted-foreground">
          <AgentBubble aria-hidden="true" className="size-4 flex-none text-agent" />
          <span className="min-w-0">
            {page.written !== null && <WrittenBy written={page.written} />} Graphvein checked that the code it names exists; it did not check the sentences.
          </span>
        </p>
        {(page.has_previous || previous) && (
          <button
            type="button"
            className={cn(LINK, "flex-none")}
            onClick={() => {
              onPrevious(!previous);
            }}
          >
            {previous ? "Show the current page" : "Show the earlier page"}
          </button>
        )}
        <CopyInstruction instruction={page.instruction} missing={page.no_instruction} label="Write it again" />
      </div>
      {(page.changed > 0 || page.new_since.length > 0) && (
        <p className="m-0 flex flex-wrap items-center gap-x-5 gap-y-1 text-[13px]">
          {page.changed > 0 && <ChangedLine page={page} />}
          {page.new_since.length > 0 && <NewSinceLine names={page.new_since} />}
        </p>
      )}
      {page.left_aside !== null && <LeftAside text={page.left_aside} />}
    </div>
  );
}

/** LeftAside says that a page file of the repository was not read. */
export function LeftAside({ text }: { text: string }) {
  return (
    <p className="m-0 text-[12.5px] text-muted-foreground [overflow-wrap:anywhere]" data-testid="page-left-aside">
      {text}
    </p>
  );
}
