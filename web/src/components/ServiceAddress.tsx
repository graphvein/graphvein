// The addresses of a named service (ADR 0121): calls to them are linked to
// its routes. One field for host and port, the addresses of calls no service
// is known for as choices, and what an answer does to links.

import { useId } from "react";

import type { AddressPreset, AnsweredBase, CallAt, LinkEffect } from "@/api/serviceNames";
import { DeclaredMark } from "@/components/DeclaredLink";
import { formatCount } from "@/lib/count";

const callsText = (n: number) => (n === 0 ? "no calls" : `${formatCount(n)} call${n === 1 ? "" : "s"}`);
const at = (c: { file: string | null; line: number | null }) => (c.file === null ? "" : `${c.file}${c.line === null ? "" : `:${String(c.line)}`}`);

export interface AddressMessage {
  refused: boolean;
  text: string;
}

/** AddressField ticks addresses and takes typed ones. Its text and messages
 * belong to the panel, whose Preview also reads text not added yet. */
export function AddressField({
  service,
  rows,
  picked,
  onPick,
  typed,
  onType,
  message,
  onAdd,
}: {
  service: string;
  rows: readonly AddressPreset[];
  picked: readonly string[];
  onPick: (addresses: string[]) => void;
  typed: string;
  onType: (text: string) => void;
  message: AddressMessage | null;
  onAdd: () => void;
}) {
  const id = useId();
  return (
    <fieldset className="m-0 grid gap-1.5 border-0 p-0 text-[13px]" data-testid="address-field">
      <legend className="mb-1.5 p-0 text-[12.5px] text-muted-foreground">Tick the addresses that reach {service}.</legend>
      {rows.length > 0 && (
        <div className="grid max-h-[160px] grid-cols-[auto_auto_auto_minmax(0,1fr)] items-baseline gap-x-3 gap-y-1.5 overflow-auto">
          {rows.map((p) => (
            <label key={p.address} className="col-span-full grid grid-cols-subgrid items-baseline" data-testid="address-preset">
              <input
                type="checkbox"
                className="translate-y-[2px]"
                checked={picked.includes(p.address)}
                onChange={(e) => {
                  onPick(e.target.checked ? [...picked, p.address] : picked.filter((x) => x !== p.address));
                }}
              />
              <span className="font-mono text-[12.5px]">{p.address}</span>
              <span className="text-[12.5px] text-muted-foreground tabular-nums">{callsText(p.calls.length)}</span>
              <span className="truncate text-[12.5px] text-muted-foreground" title={p.calls.map(at).join("\n")}>
                {p.file !== null && "address from "}
                <span className="font-mono text-[11.5px]">{p.file !== null ? at(p) : p.calls[0] !== undefined ? at(p.calls[0]) : ""}</span>
                {p.file === null && p.calls.length > 1 && ` and ${formatCount(p.calls.length - 1)} more`}
              </span>
            </label>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor={`${id}-t`}>{rows.length > 0 ? "Other" : "Address"}</label>
        <input
          id={`${id}-t`}
          type="text"
          value={typed}
          placeholder="host:port"
          autoComplete="off"
          spellCheck={false}
          aria-invalid={message?.refused === true}
          aria-describedby={message === null ? undefined : `${id}-m`}
          onChange={(e) => {
            onType(e.target.value);
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || typed.trim() === "") return;
            e.preventDefault();
            onAdd();
          }}
          className="h-7 w-[260px] rounded-md border bg-background px-2 font-mono text-[12.5px] aria-invalid:border-unmatched"
          data-testid="address-other"
        />
        <button type="button" disabled={typed.trim() === ""} onClick={onAdd} className="h-7 rounded-md border px-2.5 text-[13px] disabled:opacity-50" data-testid="address-add">
          Add
        </button>
      </div>
      {message !== null && (
        <p id={`${id}-m`} role={message.refused ? "alert" : "status"} className={message.refused ? "text-[12.5px] text-unmatched" : "text-[12.5px] text-muted-foreground"} data-testid="address-message">
          {message.text}
        </p>
      )}
    </fieldset>
  );
}

/** AnsweredNote says which calls an answer on the Couldn't read page
 * decides instead of an address. */
export function AnsweredNote({ answered }: { answered: readonly AnsweredBase[] }) {
  return answered.map((a) => (
    <p key={`${a.base} ${a.address}`} className="m-0 text-[12.5px] text-muted-foreground" data-testid="address-answered">
      {callsText(a.calls)} to {a.address} {a.calls === 1 ? "keeps" : "keep"} your answer for <span className="font-mono text-[12px]">{a.base}</span> in{" "}
      <a href="#/unread?cause=client_calls" className="underline underline-offset-[3px]">
        Couldn&apos;t read
      </a>
      .
    </p>
  ));
}

function CallList({ calls }: { calls: readonly CallAt[] }) {
  return (
    <ul className="m-0 grid max-h-[150px] list-none grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-0.5 overflow-auto p-0 text-[12px]">
      {calls.map((c, i) => (
        <li key={`${c.name}${at(c)} ${String(i)}`} className="col-span-full grid grid-cols-subgrid">
          <span className="font-mono">{c.name}</span>
          <span className="truncate font-mono text-muted-foreground">{at(c)}</span>
        </li>
      ))}
    </ul>
  );
}

/** leftOutWhy says why calls to an address on localhost do not reach the
 * service. */
function leftOutWhy(reason: string, address: string, n: number): string {
  if (reason === "own_port") return `${n === 1 ? "its" : "their"} own service listens on port ${address.slice(address.lastIndexOf(":") + 1)}`;
  return `${n === 1 ? "its" : "their"} code runs in a container, where localhost is the container itself`;
}

/** LinkEffectView says which calls get a link, lose it, stay without one or
 * keep another answer. */
export function LinkEffectView({ l }: { l: LinkEffect }) {
  const one = (n: number, a: string, b: string) => (n === 1 ? a : b);
  const changes = l.added.length + l.removed.length > 0;
  return (
    <div className="grid gap-2" data-testid="link-effect">
      {l.added.length > 0 && (
        <div className="grid gap-1">
          <p className="flex flex-wrap items-center gap-2 font-medium" role="status">
            {callsText(l.added.length)} {one(l.added.length, "links", "link")} to {l.service}, as you declared.
            <DeclaredMark words={false} />
          </p>
          <CallList calls={l.added} />
        </div>
      )}
      {l.unlinked.length > 0 && (
        <div className="grid gap-1">
          <p className="text-muted-foreground">
            {callsText(l.unlinked.length)} {one(l.unlinked.length, "stays", "stay")} without a link: no matching route found in {l.service}.
          </p>
          <CallList calls={l.unlinked} />
        </div>
      )}
      {l.leftOut.map((x) => (
        <div key={`${x.address} ${x.reason}`} className="grid gap-1" data-testid="address-left-out">
          <p className="text-muted-foreground">
            {callsText(x.calls.length)} to {x.address} {one(x.calls.length, "stays", "stay")} without a link: {leftOutWhy(x.reason, x.address, x.calls.length)}.
          </p>
          <CallList calls={x.calls} />
        </div>
      ))}
      {l.removed.length > 0 && (
        <div className="grid gap-1">
          <p className="font-medium" role="status">
            {String(l.removed.length)} {one(l.removed.length, "link is", "links are")} removed.
          </p>
          <CallList calls={l.removed} />
        </div>
      )}
      <AnsweredNote answered={l.answered} />
      {changes && <p className="text-[12.5px] text-muted-foreground">Takes effect at the next index run.</p>}
    </div>
  );
}
