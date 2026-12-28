// The statements of the agent's page in one column. The number after a
// statement is the count of its references; pressing it opens them beside
// the statements, or below the statement in a narrow window.

import type { ReactNode } from "react";

import { CURRENT, type OverviewPage, type PageStatement } from "@/api/overviewPage";
import { CodeText } from "@/components/CodeText";
import { MarkerIcon } from "@/components/markers/Markers";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import { counted, plainText } from "@/lib/words";
import { REFERENCE } from "@/sections/overview/agent/References";

/** REFERENCES_ID is the element the open statement's number controls. */
export const REFERENCES_ID = "overview-references";

export interface ListedStatement {
  /** Section and text, so that a statement stays open while the page is
   * asked for again. */
  key: string;
  statement: PageStatement;
}

/** listStatements gives every statement its key; the same text twice in one
 * section is told apart by its turn. */
export function listStatements(page: OverviewPage): ListedStatement[][] {
  return page.sections.map((s) => {
    const seen = new Map<string, number>();
    return s.statements.map((statement) => {
      const n = seen.get(statement.text) ?? 0;
      seen.set(statement.text, n + 1);
      return { key: JSON.stringify([s.id, statement.text, n]), statement };
    });
  });
}

interface StatementProps {
  item: ListedStatement;
  open: boolean;
  onToggle: (button: HTMLButtonElement) => void;
  /** The references below the statement; null where they stand beside it. */
  below: ReactNode;
  side: boolean;
}

function Statement({ item, open, onToggle, below, side }: StatementProps) {
  const { statement } = item;
  const n = statement.refs.length;
  const references = counted(n, REFERENCE);
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5" data-testid="statement" data-state={statement.state}>
      <div className={cn("grid grid-cols-[20px_minmax(0,1fr)] gap-x-2 rounded-md py-0.5", open && side && "bg-brand-soft")}>
        <span className="flex h-[23px] items-center justify-center">
          {statement.state !== CURRENT && <MarkerIcon hit={{ kind: "agent_text_changed", ...(statement.reason !== null ? { text: statement.reason } : {}) }} active={open} focusable above />}
        </span>
        <p className="m-0 text-[14px] leading-[1.65] [overflow-wrap:anywhere]">
          {/* The agent's words: names in code marks, everything else as characters. */}
          <CodeText text={statement.text} className="bg-muted px-1 py-px text-[0.9em]" />{" "}
          {n > 0 && (
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label={`${references} for: ${plainText(statement.text)}`}
                  aria-expanded={open}
                  aria-controls={open ? REFERENCES_ID : undefined}
                  onClick={(event) => {
                    onToggle(event.currentTarget);
                  }}
                  className={cn(
                    "inline-grid h-[18px] min-w-[18px] place-items-center rounded-full border px-1 align-[1px] text-[11px] leading-none font-medium tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    open ? "border-brand bg-brand text-brand-foreground" : "text-muted-foreground hover:bg-accent",
                  )}
                >
                  {n}
                </button>
              </TooltipTrigger>
              <TooltipContent sideOffset={6}>{references}</TooltipContent>
            </Tooltip>
          )}
        </p>
      </div>
      {open && below}
    </div>
  );
}

export interface StatementsProps {
  page: OverviewPage;
  items: ListedStatement[][];
  open: string | null;
  onToggle: (key: string, button: HTMLButtonElement) => void;
  side: boolean;
  below: (statement: PageStatement) => ReactNode;
}

/** Statements is every section with its statements; a section without any is
 * not drawn, and one this UI does not know has no heading. */
export function Statements({ page, items, open, onToggle, side, below }: StatementsProps) {
  return (
    <>
      {page.sections.map((s, i) =>
        s.statements.length === 0 ? null : (
          <section key={s.id} className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
            {s.heading !== "" && <h2 className="m-0 pl-7 text-[15px] font-semibold">{s.heading}</h2>}
            {(items[i] ?? []).map((item) => (
              <Statement
                key={item.key}
                item={item}
                open={open === item.key}
                side={side}
                below={side ? null : below(item.statement)}
                onToggle={(button) => {
                  onToggle(item.key, button);
                }}
              />
            ))}
          </section>
        ),
      )}
    </>
  );
}
