// The never-called state of an endpoint (M5 .empty). It says what is known
// and nothing more: no stored caller, possible reasons, and that dynamic
// calls exist which are not attached to any endpoint. For a route it shows
// the server's verdict with the calls that may reach it (ADR 0114): each
// with the reason it could not be followed, never as the caller.

import { Ban } from "lucide-react";

import { callNoun, endpointNoun, neverCalledLabel } from "@/api/categories";
import type { Transport } from "@/api/endpoints";
import type { Uncalled } from "@/api/uncalled";
import { UncalledEvidence } from "@/sections/api/UncalledEvidence";
import { formatCount } from "@/lib/count";

export interface NeverCalledProps {
  transport: Transport;
  repository: string;
  /** The scope the callers were read in. In production scope test calls
   * are not callers (docs/cli/serve.md), so the text says so. */
  scope: string;
  /** The source-root filter, when set. */
  root: string | null;
  /** Dynamic calls of the transport in the current scope and root. */
  dynamicCount: number;
  /** Never-called endpoints of the transport in the current scope and root. */
  neverCount: number;
  /** T124: the callers in documentation examples production scope left
   * out; when some exist, only documentation examples call the endpoint. */
  documentationCallers?: number;
  /** serve --project (T022 B9 R1): no other member's call is linked to
   * the endpoint either, and the counts are the project's. */
  project?: boolean;
  /** ADR 0114: the server's verdict and evidence for a route. Without it
   * (another transport or scope) the general sentences stand. */
  uncalled?: Uncalled | null;
  /** The endpoint's framework: a handler of an Electron message stands for
   * a channel, not a command. */
  framework?: string | null;
  onReviewDynamic: () => void;
  onAllNever: () => void;
}

/** EXCLUDED_BOTH says what production scope leaves out and names both
 * switches of the toolbar (T124 PREB wording, developer 2026-12-20). */
export const EXCLUDED_BOTH = "test calls and documentation examples are excluded; turn on Include tests or Include docs examples to see them";

/** NeverCalled renders the empty callers state. */
export function NeverCalled(props: NeverCalledProps) {
  const electron = props.framework === "electron";
  const noun = endpointNoun(props.transport, 1, [props.framework ?? null]);
  // Tauri keeps its M5 wording; a server action's callers are action uses,
  // a remote procedure's procedure calls.
  const caller = props.transport === "server_action" || props.transport === "rpc" ? callNoun(props.transport, 1) : electron ? "message" : "client call";
  return (
    <div className="grid justify-items-start gap-2 rounded-lg border border-dashed p-[18px] text-[13px]" data-testid="never-called">
      <div aria-hidden="true" className="grid size-8 place-items-center rounded-lg bg-never-soft text-never">
        <Ban className="size-4" />
      </div>
      {props.scope === "production" && (props.documentationCallers ?? 0) > 0 ? (
        <b className="text-sm" data-testid="docs-only">
          Only documentation examples call this {noun}; no production {caller} is linked to it
          {props.project === true ? ", and no call of another repository of the project is linked to it" : ""}.
        </b>
      ) : (
        <b className="text-sm">
          {props.scope === "production" ? `No production ${caller}` : `No ${caller}`} in {props.repository}
          {props.root !== null ? ` (source root ${props.root})` : ""} is linked to this {noun}
          {props.scope === "production"
            ? ` (${EXCLUDED_BOTH})`
            : props.scope === "with_documentation"
              ? " (test calls are excluded; turn on Include tests to see them)"
              : ""}
          {props.project === true ? ", and no call of another repository of the project is linked to it" : ""}.
        </b>
      )}
      {props.uncalled !== undefined && props.uncalled !== null && <UncalledEvidence uncalled={props.uncalled} />}
      <span className="text-muted-foreground">
        {props.uncalled !== undefined && props.uncalled !== null ? "" : `${electron ? "A message that is not linked" : "Unresolved calls"} may still reach it. `}
        {electron ? "It may also be dead code." : "It may also be used by external clients, scripts or tests that are not indexed, or it may be dead code."} Graphvein does not guess.
      </span>
      {props.dynamicCount > 0 && (props.uncalled === undefined || props.uncalled === null) && (
        <span className="text-muted-foreground">
          {formatCount(props.dynamicCount)} dynamic {props.dynamicCount === 1 ? "call is" : "calls are"} not linked to any {noun}; one
          of them might be the caller.
        </span>
      )}
      <div className="mt-1 flex flex-wrap gap-2">
        {props.dynamicCount > 0 && (
          <button
            type="button"
            className="inline-flex h-7 items-center rounded-md border border-input bg-background px-2.5 text-[12.5px] font-medium shadow-xs hover:bg-accent"
            onClick={props.onReviewDynamic}
          >
            Review {formatCount(props.dynamicCount)} dynamic {props.dynamicCount === 1 ? "call" : "calls"}
          </button>
        )}
        <button
          type="button"
          className="inline-flex h-7 items-center rounded-md px-2.5 text-[12.5px] font-medium hover:bg-accent"
          onClick={props.onAllNever}
        >
          All {neverCalledLabel(props.scope, props.neverCount, props.project === true)}
        </button>
      </div>
    </div>
  );
}
