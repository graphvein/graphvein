// The pieces the Explorer's two layouts share: one document (a
// repository, a member or one service) and one block per service (ADR
// 0116).

import { ChevronDown, ChevronRight, Lock } from "lucide-react";
import { useEffect, useRef, type ReactNode } from "react";

import { ApiError } from "@/api/client";
import type { DocCounts, DocOperation, ExplorerClient, OpenApiDocument } from "@/api/openapi";
import { useApiRequest } from "@/hooks/useApiRequest";
import { useLabelStyle } from "@/hooks/useLabels";
import { label } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { MethodBadge, methodRowTone, PathKey } from "@/sections/explorer/chips";
import { handlerName, operationId, operationMarkers } from "@/sections/explorer/model";
import { OperationDetail } from "@/sections/explorer/OperationDetail";
import { LabelChip } from "@/sections/explorer/tryit/dialogs";
import { useTryIt } from "@/sections/explorer/tryit/TryIt";
import { useProject } from "@/shell/project";

export function Segmented<T extends string>({ value, options, onChange, label: name, disabled }: { value: T; options: { value: T; text: string; title?: string }[]; onChange: (v: T) => void; label: string; disabled?: readonly T[] }) {
  return (
    <div role="radiogroup" aria-label={name} className="inline-flex rounded-md bg-muted p-0.5">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          disabled={disabled?.includes(o.value) === true}
          title={o.title}
          onClick={() => {
            onChange(o.value);
          }}
          className={cn("h-7 rounded-[5px] px-3 text-[13px] whitespace-nowrap disabled:opacity-50", value === o.value ? "bg-background font-medium shadow-xs" : "text-muted-foreground hover:text-foreground")}
        >
          {o.text}
        </button>
      ))}
    </div>
  );
}

/** MemberSelect is project mode's member choice with each member's
 * operation count, read from that member's own document. */
export function MemberSelect({ client, run }: { client: ExplorerClient; run: string }) {
  const project = useProject();
  const names = project?.project.members.map((m) => m.repository) ?? [];
  const counts = useApiRequest(project === null ? null : JSON.stringify(["member-counts", names, run]), async (signal) => {
    const out = new Map<string, number | string>();
    await Promise.all(
      names.map(async (n) => {
        try {
          out.set(n, client.memberOperations !== undefined ? await client.memberOperations(n, { signal }) : (await client.memberDocument(n, { signal })).counts.operations);
        } catch (err) {
          if (signal.aborted) throw err;
          out.set(n, err instanceof ApiError && err.code !== undefined ? err.code : "not read");
        }
      }),
    );
    return out;
  });
  if (project === null) return null;
  const c = counts.state.kind === "ok" ? counts.state.data : null;
  return (
    <label className="flex items-center gap-2 text-[13px]" data-testid="member-select">
      <span className="text-muted-foreground">Member</span>
      <select
        value={project.repository}
        onChange={(e) => {
          project.select(e.target.value);
        }}
        className="h-8 rounded-md border bg-background px-2 text-[13px] font-medium"
      >
        {names.map((n) => {
          const v = c?.get(n);
          return (
            <option key={n} value={n}>
              {n}
              {v === undefined ? "" : typeof v === "number" ? ` · ${String(v)} operation${v === 1 ? "" : "s"}` : ` · ${v}`}
            </option>
          );
        })}
      </select>
    </label>
  );
}

export function OperationRow({ op, doc, open, onToggle, claimScroll, note }: { op: DocOperation; doc: OpenApiDocument; open: boolean; onToggle: () => void; claimScroll: (id: string) => boolean; note: ReactNode }) {
  const style = useLabelStyle();
  const ref = useRef<HTMLLIElement>(null);
  // A link to this operation (op= or route= in the hash, "Open in
  // Explorer") brings it into view once, when its row first renders.
  useEffect(() => {
    const el = ref.current;
    if (!claimScroll(operationId(op)) || el === null) return;
    // Scroll the shell's main pane only: scrollIntoView would also move
    // the page and the shell around it (the top bar out of view).
    const box = el.closest("main");
    if (box !== null) box.scrollTop += el.getBoundingClientRect().top - box.getBoundingClientRect().top - 12;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, on mount
  }, []);
  const tryit = useTryIt();
  const env = tryit?.selected ?? null;
  const markers = operationMarkers(op, doc);
  const handler = handlerName(op);
  const auth = Array.isArray(op.auth.security_dependencies) && op.auth.security_dependencies.length > 0;
  const middleware = Array.isArray(op.auth.middleware) && op.auth.middleware.length > 0;
  const resolution = op.resolution === "set_by_you" ? label(style, "resolution", op.resolution) : null;
  // An address for this service (or for the whole repository): without
  // one no request goes anywhere, so the row carries no label.
  const addressed = env !== null && env.addressMissing !== true;
  const id = `op-${doc.service === undefined || doc.service === null ? "" : `${doc.service.key.replace(/[^A-Za-z0-9_-]/g, "_")}-`}${operationId(op).replace(/[^A-Za-z0-9_-]/g, "_")}`;
  return (
    <li ref={ref} className={cn("scroll-mt-3 overflow-hidden rounded-md border", methodRowTone(op.method))} data-testid="operation" data-route={op.route} data-op={operationId(op)}>
      {note}
      <button type="button" aria-expanded={open} aria-controls={id} onClick={onToggle} className="flex min-h-10 w-full items-center gap-3 px-2.5 py-1.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <MethodBadge method={op.method} />
        <span className="min-w-0 text-[14px] font-medium">
          <PathKey path={op.key} />
        </span>
        {handler !== null && <span className="min-w-0 truncate text-[13px] text-muted-foreground max-[1000px]:hidden">{handler}</span>}
        <span className="ml-auto flex flex-none flex-wrap items-center justify-end gap-1.5">
          {resolution !== null && (
            <span className="rounded-[5px] border border-brand/40 bg-brand-soft px-1.5 text-[11.5px] text-brand-text" title={resolution.title}>
              {resolution.text}
            </span>
          )}
          {markers.map((m) => (
              <span key={m.kind + m.text} title={m.title} data-marker={m.kind} className="rounded-[5px] border border-dynamic/40 bg-dynamic-soft px-1.5 text-[11.5px] text-dynamic">
                {m.text}
              </span>
            ))}
          {addressed && (
            <span title={`requests go to ${env.name} (${env.baseUrl}), labelled ${env.label}`} data-testid="row-env-label">
              <LabelChip env={env} />
            </span>
          )}
          {(auth || middleware) && (
            <span title={auth ? "declares a security dependency (what the code declares, not proof the route is protected)" : "route middleware as written"} className="text-muted-foreground">
              <Lock aria-hidden="true" className="size-3.5" />
              <span className="sr-only">auth declared</span>
            </span>
          )}
          {open ? <ChevronDown aria-hidden="true" className="size-4" /> : <ChevronRight aria-hidden="true" className="size-4" />}
        </span>
      </button>
      {open && (
        <div id={id} className="bg-card">
          <OperationDetail op={op} doc={doc} />
        </div>
      )}
    </li>
  );
}

function Pill({ n, children, href, title, warn }: { n: number; children: ReactNode; href?: string; title?: string; warn?: boolean }) {
  const cls = cn("inline-flex h-7 items-center gap-1.5 rounded-md border px-2 text-[12.5px] whitespace-nowrap", warn === true ? "border-dashed border-dynamic/50 text-dynamic" : "bg-muted/50");
  const body = (
    <>
      <b className="font-semibold tabular-nums">{n}</b>
      {children}
    </>
  );
  return href !== undefined ? (
    <a href={href} className={cn(cls, "hover:underline")} title={title}>
      {body}
    </a>
  ) : (
    <span className={cls} title={title}>
      {body}
    </span>
  );
}

/** Coverage is the strip of counts below the toolbar: every count is the
 * document's own (x-graphvein.counts), of this repository or member. */
export function Coverage({ doc }: { doc: OpenApiDocument }) {
  return <Counts c={doc.counts} notIn="#not-in-document" testRoutes={doc.excludedTest.routes} specs={doc.importedSpecs} />;
}

/** Counts are the pills of one document, or of every shown service's
 * together; notIn is where the routes without an operation are listed. */
export function Counts({ c, notIn, testRoutes, specs }: { c: DocCounts; notIn?: string; testRoutes: number; specs: OpenApiDocument["importedSpecs"] }) {
  return (
    <div className="flex flex-wrap gap-1.5" data-testid="coverage">
      <Pill n={c.operations} title="operations in the generated document">
        operations
      </Pill>
      <Pill n={c.path_keys}>paths</Pill>
      <Pill n={c.with_shape} title="Graphvein read the code of these operations to find their parameters, request body and responses">
        with request details
      </Pill>
      {c.unresolved > 0 && (
        <Pill n={c.unresolved} warn title="routes whose path has an unknown part: listed below, not in the document" {...(notIn !== undefined ? { href: notIn } : {})}>
          unknown path part
        </Pill>
      )}
      {c.conflicts > 0 && (
        <Pill n={c.conflicts} warn {...(notIn !== undefined ? { href: notIn } : {})}>
          {c.conflicts === 1 ? "conflict" : "conflicts"}
        </Pill>
      )}
      {c.unrepresentable > 0 && (
        <Pill n={c.unrepresentable} warn {...(notIn !== undefined ? { href: notIn } : {})}>
          not expressible in OpenAPI
        </Pill>
      )}
      {c.may_be_shadowed > 0 && (
        <Pill n={c.may_be_shadowed} warn title="operations another route of a first-match framework may answer first">
          may be shadowed
        </Pill>
      )}
      {c.set_by_you > 0 && <Pill n={c.set_by_you}>set by you</Pill>}
      {c.any_method > 0 && (
        <Pill n={c.any_method} {...(notIn !== undefined ? { href: notIn } : {})}>
          any-method routes
        </Pill>
      )}
      {testRoutes > 0 && (
        <Pill n={testRoutes} title="test-scope routes are left out of the document">
          test routes left out
        </Pill>
      )}
      <Pill n={specs.length} title={specs.map((s) => `${s.file}: ${String(s.operations)} operations`).join("\n") || "no OpenAPI document is committed in this repository"}>
        {specs.length === 1 ? "committed spec" : "committed specs"}
      </Pill>
    </div>
  );
}

