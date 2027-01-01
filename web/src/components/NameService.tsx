// "Name this service" (ADR 0116): a quiet link where a folder's service is
// not known, and the panel behind it, like a Help answer: choose or type a
// name, see which routes move and the change to graphvein.yaml, save. A
// name given this way reads "declared by you" and is changed or removed
// from the same place. "Link calls to it" (ADR 0121) lists the addresses at
// which other code reaches the service; the next index run links the calls.

import { ChevronDown, ChevronRight } from "lucide-react";
import { useEffect, useId, useRef, useState, type RefObject } from "react";

import { httpServiceNamesClient, type AddressPreset, type LinkEffect, type MovedRoutes, type NameOptions, type NamePreview, type ServiceNamesClient } from "@/api/serviceNames";
import type { ServiceOwner } from "@/api/services";
import { AddressField, AnsweredNote, LinkEffectView, type AddressMessage } from "@/components/ServiceAddress";
import { cn } from "@/lib/utils";
import { DiffBlock } from "@/sections/explorer/tryit/Modal";
import { parseHashQuery, replaceHash, useHash } from "@/router";
import { announceServices } from "@/shell/service";
import { formatCount } from "@/lib/count";

const QUIET = "flex-none rounded text-[12.5px] whitespace-nowrap text-muted-foreground underline decoration-muted-foreground/40 underline-offset-[3px] outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring";
const routes = (n: number) => `${formatCount(n)} route${n === 1 ? "" : "s"}`;
const folderText = (dir: string) => (dir === "." ? "the repository root" : `${dir}/`);

// The folder whose service was just named or removed: what shows it next
// takes the keyboard focus the closed panel had.
let focusFolder: string | null = null;

/** useNamedFocus focuses ref when owner is what the last saved name was
 * about. */
export function useNamedFocus(owner: ServiceOwner, ref: RefObject<HTMLElement | null>): void {
  useEffect(() => {
    if (focusFolder === null || ref.current === null) return;
    if (owner.folder !== focusFolder && !(owner.folders ?? []).includes(focusFolder) && !(owner.declared ?? []).some((d) => d.folder === focusFolder)) return;
    focusFolder = null;
    ref.current.focus();
  }, [owner, ref]);
}

/** nameSummary is the first line of a preview. */
export function nameSummary(p: NamePreview, removing: boolean): string {
  if (removing) return p.moves === 0 ? "No route changes its service." : `${routes(p.moves)} ${p.moves === 1 ? "goes" : "go"} back to ${listOf(p.to)}.`;
  return p.moves === 0 ? "No route changes its service." : `${routes(p.moves)} ${p.moves === 1 ? "moves" : "move"} to ${p.to.length === 1 && p.to[0]?.known === true ? p.label : listOf(p.to)}.`;
}

function listOf(m: readonly MovedRoutes[]): string {
  return m.map((x) => (x.known ? x.label : `${x.label} (service not known)`)).join(", ");
}

type Step = { kind: "answer" } | { kind: "preview"; p: NamePreview; removing: boolean; /** What was left out of an address only Preview read. */ note?: string | null } | { kind: "failed"; message: string };

/** NamePanel is the panel for one folder. */
export function NamePanel({ folder: first, removing = false, client = httpServiceNamesClient, onClose }: { folder: string; removing?: boolean; client?: ServiceNamesClient; onClose: () => void }) {
  const id = useId();
  const [folder, setFolder] = useState(first);
  const [options, setOptions] = useState<NameOptions | null>(null);
  const [choice, setChoice] = useState<string | null>(null);
  // The folders to choose from stay the ones around the first folder, so
  // the list does not change under the keyboard.
  const [choices, setChoices] = useState<NameOptions["choices"] | null>(null);
  const [choosing, setChoosing] = useState(false);
  const [other, setOther] = useState("");
  // The addresses ticked, those typed and added, and the text in "Other"
  // that is neither yet.
  const [addresses, setAddresses] = useState<string[]>([]);
  const [added, setAdded] = useState<AddressPreset[]>([]);
  const [typed, setTyped] = useState("");
  const [message, setMessage] = useState<AddressMessage | null>(null);
  const [linkOpen, setLinkOpen] = useState(false);
  const [remove, setRemove] = useState(removing);
  const [step, setStep] = useState<Step>({ kind: "answer" });
  const [busy, setBusy] = useState(false);
  const panel = useRef<HTMLDivElement>(null);
  const opener = useRef<Element | null>(null);
  useEffect(() => {
    opener.current = document.activeElement;
  }, []);
  // Each step replaces the controls: its first one takes the focus.
  const [moved, setMoved] = useState(false);
  useEffect(() => {
    if (moved) panel.current?.querySelector<HTMLElement>("input:not(:disabled), select, button:not(:disabled)")?.focus();
  }, [step, moved]);
  const cancel = () => {
    onClose();
    if (opener.current instanceof HTMLElement) opener.current.focus();
  };
  const fail = (err: unknown) => {
    setBusy(false);
    setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
  };
  useEffect(() => {
    const controller = new AbortController();
    const work = remove ? client.preview({ folder, action: "remove" }, { signal: controller.signal }).then((p) => () => { setStep({ kind: "preview", p, removing: true }); }) : client.options(folder, { signal: controller.signal }).then((o) => () => {
      setOptions(o);
      setAddresses(o.listed);
      setAdded([]);
      setTyped("");
      setMessage(null);
      setLinkOpen(o.listed.length > 0);
      if (o.current !== null) {
        const named = o.current.service;
        const offered = o.presets.some((p) => p.value === named);
        setChoice(offered ? named : "other");
        setOther(offered ? "" : named);
      }
      setChoices((c) => c ?? [{ folder: o.folder, routes: o.routes }, ...o.choices].sort((a, b) => (a.folder === "." ? -1 : b.folder === "." ? 1 : a.folder < b.folder ? -1 : 1)));
    });
    work.then(
      (done) => {
        if (!controller.signal.aborted) done();
      },
      (err: unknown) => {
        if (!controller.signal.aborted) setStep({ kind: "failed", message: err instanceof Error ? err.message : String(err) });
      },
    );
    return () => {
      controller.abort();
    };
  }, [client, folder, remove]);
  const value = choice === "other" ? other.trim() : (choice ?? "");
  // add reads the typed address: its host and port join the ticked ones, or
  // the reason it can't stays beside the field.
  const add = async (): Promise<{ list: string[]; note: string | null } | null> => {
    const c = await client.checkAddress({ folder, service: value, address: typed.trim() });
    if (c.refused !== null) {
      setMessage({ refused: true, text: c.refused });
      return null;
    }
    const next = [...addresses.filter((a) => a !== c.address), c.address];
    setAddresses(next);
    setAdded((list) => [...list.filter((a) => a.address !== c.address), { address: c.address, calls: c.calls, file: null, line: null }]);
    setTyped("");
    setMessage(c.note === null ? null : { refused: false, text: c.note });
    return { list: next, note: c.note };
  };
  const preview = async () => {
    setBusy(true);
    const read = linkOpen && typed.trim() !== "" ? await add() : { list: addresses, note: null };
    if (read !== null) {
      const { list, note } = read;
      // An entry without addresses, none listed before: a name alone.
      const p = await client.preview({ folder, service: value, ...(list.length > 0 || (options?.listed ?? []).length > 0 ? { addresses: list } : {}) }, {});
      setMoved(true);
      setStep({ kind: "preview", p, removing: false, note });
    }
    setBusy(false);
  };
  const save = (p: NamePreview) => {
    setBusy(true);
    client.save(p).then(() => {
      setBusy(false);
      focusFolder = p.folder;
      onClose();
      announceServices();
    }, fail);
  };
  const ready = options !== null && options.folder === folder;
  // A picked Compose or Kubernetes service states its addresses in its file:
  // they are ticked with it, no other address ever is.
  const stated = options?.presets.find((p) => p.value === choice)?.addresses ?? [];
  const pick = (v: string) => {
    const before = stated.map((a) => a.address);
    const now = (options?.presets.find((p) => p.value === v)?.addresses ?? []).map((a) => a.address);
    setChoice(v);
    setAddresses((list) => [...list.filter((a) => !now.includes(a) && (!before.includes(a) || (options?.listed ?? []).includes(a))), ...now]);
    if (now.length > 0) setLinkOpen(true);
  };
  const offered = [...stated, ...(options?.addresses ?? []), ...added].filter((a, i, all) => all.findIndex((x) => x.address === a.address) === i);
  const waiting = (options?.addresses ?? []).filter((a) => !(options?.listed ?? []).includes(a.address)).reduce((n, a) => n + a.calls.length, 0);
  const nameText = value === "" ? "this service" : (value.split(/[:/]/).pop() ?? value);
  return (
    <div ref={panel} className="grid gap-2 rounded-md border bg-background px-3 py-2.5 text-[13px]" role="group" aria-label={`Name the service of ${folderText(folder)}`} data-testid="name-service" data-step={step.kind}>
      {step.kind === "answer" && !remove && (
        <>
          <p className="font-medium">Which service runs the code in this folder?</p>
          <div className="grid gap-1.5">
            <div className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
              <span className="text-muted-foreground">Folder</span>
              <span className="font-mono" data-testid="name-folder">
                {folderText(folder)}
              </span>
              <span className="text-muted-foreground tabular-nums">· {ready ? routes(options.routes) : "…"}</span>
              {choices !== null && choices.length > 1 && (
                <button
                  type="button"
                  className={QUIET}
                  aria-expanded={choosing}
                  aria-label="Change the folder"
                  onClick={() => {
                    setChoosing(!choosing);
                  }}
                  data-testid="name-folder-change"
                >
                  Change
                </button>
              )}
            </div>
            {choosing && choices !== null && (
              <fieldset className="m-0 grid gap-1 rounded-md border px-2.5 py-2 text-[12.5px]" data-testid="name-folders">
                <legend className="sr-only">Folder</legend>
                <p className="text-muted-foreground">Pick a smaller folder if this one holds more than one service.</p>
                <div className="grid max-h-[160px] gap-1 overflow-auto">
                  {choices.map((c) => (
                    <label key={c.folder} className="flex items-center gap-2">
                      <input
                        type="radio"
                        name={`${id}-folder`}
                        checked={folder === c.folder}
                        onChange={() => {
                          setFolder(c.folder);
                          setChoice(null);
                        }}
                      />
                      <span>
                        <span className="font-mono">{folderText(c.folder)}</span> <span className="text-muted-foreground">· {routes(c.routes)}</span>
                      </span>
                    </label>
                  ))}
                </div>
              </fieldset>
            )}
          </div>
          {!ready ? (
            <p className="text-muted-foreground" aria-busy="true">Reading the names…</p>
          ) : !options.editable ? (
            <p className="text-dynamic">{options.reason}</p>
          ) : (
            <fieldset className="m-0 grid gap-1.5 border-0 p-0">
              <legend className="sr-only">Name of the service</legend>
              <div className="grid max-h-[220px] gap-1.5 overflow-auto">
                {options.presets.map((p) => (
                  <label key={p.value} className="flex items-start gap-2" data-testid="name-preset">
                    <input type="radio" name={id} checked={choice === p.value} onChange={() => { pick(p.value); }} className="mt-1" />
                    <span className="flex flex-wrap items-baseline gap-x-2">
                      {p.label}
                      {p.file !== null && (
                        <span className="font-mono text-[11.5px] text-muted-foreground">
                          {p.file}
                          {p.line !== null ? `:${String(p.line)}` : ""}
                        </span>
                      )}
                    </span>
                  </label>
                ))}
              </div>
              <label className="flex items-start gap-2">
                <input type="radio" name={id} checked={choice === "other"} onChange={() => { pick("other"); }} className="mt-1.5" />
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  Other
                  <input
                    type="text"
                    aria-label="Other name"
                    aria-describedby={`${id}-hint`}
                    value={other}
                    placeholder={options.example}
                    onFocus={() => { if (choice !== "other") pick("other"); }}
                    onChange={(e) => { if (choice !== "other") pick("other"); setOther(e.target.value); }}
                    className="h-7 w-[220px] rounded-md border bg-background px-2 font-mono text-[12.5px]"
                    data-testid="name-other"
                  />
                  <span id={`${id}-hint`} className="text-[12px] text-muted-foreground">
                    {options.hint}
                  </span>
                </span>
              </label>
            </fieldset>
          )}
          {ready && options.editable && (
            <div className="grid gap-2 border-t pt-2" data-testid="link-calls">
              <div className="flex flex-wrap items-center gap-x-1.5 text-[12.5px] leading-5">
                <button
                  type="button"
                  aria-expanded={linkOpen}
                  className="inline-flex items-center gap-1 rounded text-foreground outline-none hover:underline hover:underline-offset-[3px] focus-visible:ring-2 focus-visible:ring-ring"
                  onClick={() => {
                    setLinkOpen(!linkOpen);
                  }}
                  data-testid="link-toggle"
                >
                  {linkOpen ? <ChevronDown aria-hidden="true" className="size-3.5" /> : <ChevronRight aria-hidden="true" className="size-3.5" />}
                  Link calls to {nameText}
                </button>
                {!linkOpen && waiting > 0 && (
                  <span className="text-muted-foreground">
                    · {waiting} call{waiting === 1 ? " goes" : "s go"} to no known service
                  </span>
                )}
              </div>
              {linkOpen && (
                <div className="grid gap-1.5 pb-1.5 pl-[18px]">
                  <AddressField
                    service={nameText}
                    rows={offered}
                    picked={addresses}
                    onPick={setAddresses}
                    typed={typed}
                    onType={(t) => {
                      setTyped(t);
                      setMessage(null);
                    }}
                    message={message}
                    onAdd={() => {
                      add().catch(fail);
                    }}
                  />
                  <AnsweredNote answered={options.answered.filter((a) => addresses.includes(a.address))} />
                </div>
              )}
            </div>
          )}
        </>
      )}
      {step.kind === "preview" && <PreviewText p={step.p} removing={step.removing} note={step.note ?? null} />}
      {step.kind === "failed" && <p role="alert" className="text-unmatched">{step.message}</p>}
      <div className="flex flex-wrap items-center gap-2">
        {step.kind === "answer" && !remove && (
          <button type="button" disabled={value === "" || busy || !ready || !options.editable} onClick={() => { preview().catch(fail); }} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="name-preview">
            Preview
          </button>
        )}
        {step.kind === "preview" && step.p.refused === null && (
          <button type="button" disabled={busy} onClick={() => { save(step.p); }} className="h-7 rounded-md border bg-primary px-3 text-[13px] font-medium text-primary-foreground disabled:opacity-50" data-testid="name-save">
            {step.removing ? `Remove from ${step.p.file}` : `Save to ${step.p.file}`}
          </button>
        )}
        {step.kind !== "answer" && !removing && (
          <button type="button" onClick={() => { setRemove(false); setStep({ kind: "answer" }); }} className="h-7 rounded-md border px-3 text-[13px]">
            Back
          </button>
        )}
        {step.kind === "answer" && !remove && ready && options.current !== null && options.editable && (
          <button type="button" onClick={() => { setMoved(true); setRemove(true); }} className="h-7 rounded-md border px-3 text-[13px]" data-testid="name-remove-here">
            Remove
          </button>
        )}
        <button type="button" onClick={cancel} className="h-7 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent" data-testid="name-cancel">
          Cancel
        </button>
      </div>
    </div>
  );
}

function PreviewText({ p, removing, note }: { p: NamePreview; removing: boolean; note: string | null }) {
  if (p.refused !== null) return <p role="alert" className="text-unmatched" data-testid="name-refused">Not accepted: {p.refused}</p>;
  return (
    <div className="grid gap-1.5" data-testid="name-effect">
      {(p.moves > 0 || p.links === null) && (
        <p className="font-medium" role="status">
          {nameSummary(p, removing)}
        </p>
      )}
      {note !== null && (
        <p className="text-[12.5px] text-muted-foreground" data-testid="preview-note">
          {note}
        </p>
      )}
      {p.links !== null && <LinkEffectView l={p.links} />}
      {!removing && p.from.length > 0 && (p.from.length > 1 || p.from[0]?.known === true) && (
        <p className="text-[12.5px] text-muted-foreground">Now in {p.from.map((f) => `${f.label} (${routes(f.routes)})`).join(", ")}.</p>
      )}
      {p.kept.length > 0 && <p className="text-[12.5px] text-muted-foreground">{p.kept.map((k) => `${k.label} keeps ${routes(k.routes)}`).join(", ")} in a folder below.</p>}
      {p.notices.map((n) => (
        <p key={n} className="rounded-md border border-dynamic/50 bg-dynamic-soft px-2.5 py-1.5 text-[12.5px]" data-testid="name-notice">
          {n}
        </p>
      ))}
      <DiffBlock diff={p.diff} />
    </div>
  );
}

/** ServiceNaming is what stands beside an owner: "Name this service" for a
 * folder whose service is not known, or "declared by you" with change and
 * remove. Nothing for a service only Compose names. The panel opens in
 * children's place below through onOpen, so a header keeps one line. */
export function ServiceNaming({ owner, open, onOpen }: { owner: ServiceOwner; open: NamingState | null; onOpen: (s: NamingState | null) => void }) {
  const declared = owner.declared ?? [];
  if (declared.length === 0) {
    if (owner.known) return null;
    return (
      <button type="button" className={QUIET} aria-expanded={open !== null} aria-label={`Name the service of ${owner.label}`} onClick={() => { onOpen(open === null ? { folder: owner.folder, removing: false } : null); }} data-testid="name-link">
        Name this service
      </button>
    );
  }
  return (
    <span className="flex flex-none flex-wrap items-center gap-x-2 text-[12.5px] text-muted-foreground" data-testid="declared-by-you">
      {declared.map((d) => (
        <span key={d.folder} className="flex items-center gap-x-1.5">
          <span title={`graphvein.yaml:${String(d.line)}: ${folderText(d.folder)} is ${d.service}`}>declared by you{declared.length > 1 ? ` (${folderText(d.folder)})` : ""}</span>
          {(d.addresses ?? []).length > 0 && (
            <span className="max-w-[260px] truncate" title={`Calls to ${(d.addresses ?? []).join(", ")} are linked to ${owner.label}.`} data-testid="declared-addresses">
              · <span className="font-mono text-[12px]">{(d.addresses ?? []).join(", ")}</span>
            </span>
          )}
          <button type="button" className={QUIET} aria-label={`Change the declared service of ${folderText(d.folder)}`} onClick={() => { onOpen({ folder: d.folder, removing: false }); }} data-testid="name-change">
            Change
          </button>
          <button type="button" className={QUIET} aria-label={`Remove the declared service of ${folderText(d.folder)}`} onClick={() => { onOpen({ folder: d.folder, removing: true }); }} data-testid="name-remove">
            Remove
          </button>
        </span>
      ))}
    </span>
  );
}

export interface NamingState {
  folder: string;
  removing: boolean;
}

/** usePendingLinks is what the next index run changes for a service with
 * addresses: null when the links are up to date, or not known. */
export function usePendingLinks(owner: ServiceOwner | null, client: ServiceNamesClient = httpServiceNamesClient): LinkEffect | null {
  const folder = owner?.declared?.find((d) => (d.addresses ?? []).length > 0)?.folder ?? null;
  const [links, setLinks] = useState<LinkEffect | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    const done = (l: LinkEffect | null) => {
      if (!controller.signal.aborted) setLinks(l !== null && l.added.length + l.removed.length > 0 ? l : null);
    };
    (folder === null ? Promise.resolve(null) : client.options(folder, { signal: controller.signal }).then((o) => o.links)).then(done, () => {
      done(null);
    });
    return () => {
      controller.abort();
    };
  }, [client, folder, owner]);
  return folder === null ? null : links;
}

/** PendingLinks says it, below the service. */
export function PendingLinks({ links }: { links: LinkEffect }) {
  const calls = (n: number, verb: string) => `${formatCount(n)} call${n === 1 ? ` ${verb}s` : `s ${verb}`}`;
  return (
    <p className="px-0.5 text-[12.5px] text-muted-foreground" role="status" data-testid="links-pending">
      {links.added.length > 0 && `${calls(links.added.length, "link")} to ${links.service}`}
      {links.added.length > 0 && links.removed.length > 0 && " and "}
      {links.removed.length > 0 && `${calls(links.removed.length, "lose")} ${links.removed.length === 1 ? "its link" : "their links"}`} at the next index run.
    </p>
  );
}

/** NamedServicePanel is the panel of the service an address is listed for
 * (named= in the hash, "Change or remove" beside a link), above the
 * Explorer's operations. */
export function NamedServicePanel({ client = httpServiceNamesClient }: { client?: ServiceNamesClient }) {
  const address = parseHashQuery(useHash()).get("named");
  return address === null || address === "" ? null : <AddressPanel key={address} address={address} client={client} />;
}

function AddressPanel({ address, client }: { address: string; client: ServiceNamesClient }) {
  const [folder, setFolder] = useState<string | null>(null);
  const [failed, setFailed] = useState<string | null>(null);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const controller = new AbortController();
    client.folderOf(address, { signal: controller.signal }).then(
      (f) => {
        if (!controller.signal.aborted) setFolder(f);
      },
      (err: unknown) => {
        if (!controller.signal.aborted) setFailed(err instanceof Error ? err.message : String(err));
      },
    );
    return () => {
      controller.abort();
    };
  }, [address, client]);
  useEffect(() => {
    if (folder !== null) box.current?.focus();
  }, [folder]);
  const close = () => {
    const q = parseHashQuery(window.location.hash);
    q.delete("named");
    replaceHash(`#/explorer${q.toString() === "" ? "" : `?${q.toString()}`}`);
  };
  return (
    <div ref={box} tabIndex={-1} className="outline-none" data-testid="named-service">
      {failed !== null ? (
        <p role="alert" className="flex flex-wrap items-center gap-x-3 rounded-lg border border-dashed px-3 py-2 text-[13px]">
          <span>
            The service of <span className="font-mono">{address}</span> can&apos;t be shown: {failed}
          </span>
          <button type="button" className="underline" onClick={close}>
            Dismiss
          </button>
        </p>
      ) : (
        folder !== null && <NamePanel folder={folder} client={client} onClose={close} />
      )}
    </div>
  );
}

/** ServiceContradiction states both names of a folder whose declaration
 * and Compose disagree; its routes have no service until one changes. */
export function ServiceContradiction({ owner, className }: { owner: ServiceOwner; className?: string }) {
  const conflict = owner.conflict ?? [];
  const d = owner.declared?.[0];
  if (conflict.length === 0 || d === undefined) return null;
  return (
    <p className={cn("rounded-md border border-dynamic/50 bg-dynamic-soft px-2.5 py-1.5 text-[12.5px]", className)} role="note" data-testid="service-contradiction">
      You named this folder <b className="font-semibold">{d.service}</b> (graphvein.yaml:{d.line}); Compose names it{" "}
      {conflict.map((c, i) => (
        <span key={c.name}>
          {i > 0 ? ", " : ""}
          <b className="font-semibold">{c.name}</b> ({c.file}:{c.line})
        </span>
      ))}
      . Its routes have no service until one of them is changed.
    </p>
  );
}
