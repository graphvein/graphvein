// The code icon and the editor's logo in a row of a list: one pair at the end
// of the row, which appears with the pointer, the focus or the choice in room
// that is always kept, so that a row at rest is only its text.

import type { ReactNode } from "react";

import { fileNode } from "@/api/loginCheck";
import { PeekPopover } from "@/components/PeekPopover";
import { ROW_ACTIONS } from "@/components/PlacePair";
import { cn } from "@/lib/utils";
import { IdeButton } from "@/sections/api/parts";
import { chipLinkKey, usePlaceIde } from "@/sections/explorer/chipLinks";

/** RowActions hides the actions of a row (class group/mrow) at rest. */
export function RowActions({ active = false, className, children }: { active?: boolean; className?: string; children: ReactNode }) {
  return (
    <span className={cn("inline-flex flex-none items-center gap-0.5", ROW_ACTIONS, active && "opacity-100", className)} data-testid="row-actions">
      {children}
    </span>
  );
}

export interface RowPairProps {
  file: string;
  line: number;
  /** What stands at the place; without it the place names itself. */
  of?: string | undefined;
  /** The stored node whose own lines are shown; without it the lines around
   * the place. */
  node?: string | undefined;
  /** The project member the file is in, when it is not the one shown. */
  repository?: string | undefined;
}

/** RowPair is the pair of a place in a row. The editor's link is the one the
 * answer around the row has (ChipLinksProvider); without one the code window
 * offers the editor. */
export function RowPair({ file, line, of, node, repository }: RowPairProps) {
  const at = usePlaceIde(file, line);
  const place = chipLinkKey(file, line);
  return (
    <RowActions className="w-14">
      <PeekPopover id={node ?? fileNode(file)} line={node === undefined ? line : undefined} of={of ?? place} repository={repository} />
      {at !== null && repository === undefined && <IdeButton ide={at.ide} status={at.status} place={place} />}
    </RowActions>
  );
}
