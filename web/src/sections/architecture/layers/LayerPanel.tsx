// The panel of the layered map. It lies over the right side of the map, so
// nothing moves when it opens; pinned, it stands beside the map. It shows the
// selected part with its steps, the selected link, or everything about the
// map. Every section but the main one is one closed line, and the reader's
// choice is kept for this browser.

import { ArrowRight, ChevronRight, CircleDashed, Link2, Maximize2, Minimize2, Minus, Pin, Plus, SquareArrowOutUpRight, X } from "lucide-react";
import { useState, type ReactNode } from "react";

import { ipcLabel } from "@/api/categories";
import { ipcFrameworks } from "@/sections/architecture/countWords";
import type { ArchitectureResponse, ChainDirection, Component } from "@/api/architecture";
import { PeekPopover } from "@/components/PeekPopover";
import { ProjectAssumptionLine } from "@/components/LinkAssumptions";
import { useFold } from "@/components/fold";
import { useLabelStyle } from "@/hooks/useLabels";
import { formatCount } from "@/lib/count";
import { confidenceNumber, label } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { CellLine } from "@/sections/architecture/Glyph";
import { DbAccess, MemberRow, NotProvenList, StubPackages } from "@/sections/architecture/Inspector";
import { MiddlewareList } from "@/sections/architecture/MiddlewareCell";
import type { ShowOptions } from "@/sections/architecture/model";
import type { BarFacts } from "@/sections/architecture/layers/LayerBar";
import { RoleIcon } from "@/sections/architecture/layers/icons";
import { ghostRows, linkAssumptions, plural, sentence, type MapLink, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import type { PartSteps } from "@/sections/architecture/layers/steps";
import { INFERRED, KIND_WORDS, linkCount, linkWord, loginText, protocolOf, tlsText } from "@/sections/architecture/layers/words";
import type { DetailState } from "@/sections/architecture/useDetails";

export interface LayerPanelProps {
  data: ArchitectureResponse;
  model: PartsModel;
  facts: BarFacts;
  part: Part | null;
  link: MapLink | null;
  steps: PartSteps | null;
  direction: ChainDirection;
  depth: number | null;
  depthTitle: string;
  expanded: string | null;
  pinned: boolean;
  show: ShowOptions;
  detail: (end: string) => DetailState;
  /** The section the overview starts with open. */
  section: string | null;
  /** The Flow tab's address of the part's first endpoint; null: none. */
  flowHref: string | null;
  onSelect: (id: string) => void;
  onSelectLink: (id: string) => void;
  onOpen: (id: string | null) => void;
  onDirection: (d: ChainDirection) => void;
  onDepth: (depth: number) => void;
  onLinks: () => void;
  onRepository: ((repository: string) => void) | null;
  onPin: () => void;
  onClose: () => void;
}

const STEP_ROWS = 5;
const KIND_TEXT: Record<string, string> = { net: "text-http", ipc: "text-ipc", sql: "text-sql" };

export function LayerPanel(p: LayerPanelProps) {
  const tool = "grid size-6 place-items-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-brand-text focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-3.5";
  const buttons = (
    <span className="absolute top-3 right-2.5 flex gap-0.5">
      <button type="button" className={cn(tool, p.pinned && "bg-accent text-brand-text")} aria-pressed={p.pinned} aria-label={p.pinned ? "Unpin the panel" : "Pin the panel beside the map"} title={p.pinned ? "Unpin" : "Pin beside the map"} onClick={p.onPin}>
        <Pin aria-hidden="true" />
      </button>
      <button type="button" className={tool} aria-label="Close the panel" title="Close (Esc)" onClick={p.onClose}>
        <X aria-hidden="true" />
      </button>
    </span>
  );
  return (
    <aside className="h-full overflow-auto bg-card text-[13px]" aria-label="Details" data-testid="layer-panel" data-kind={p.link !== null ? "link" : p.part !== null ? p.part.of.type : "overview"}>
      {p.link !== null ? <LinkPanel {...p} link={p.link} buttons={buttons} /> : p.part !== null ? <PartPanel key={p.part.id} {...p} part={p.part} buttons={buttons} /> : <OverviewPanel key={p.section ?? ""} {...p} buttons={buttons} />}
    </aside>
  );
}

/** Closed is a section as one line: its title, number and most useful value.
 * Its open state is kept per kind of section. */
function Closed({ id, title, count, note, children, start = false }: { id: string; title: string; count?: number | undefined; note?: ReactNode; children: ReactNode; start?: boolean }) {
  const [kept, setOpen] = useFold(`map-${id}`);
  const [first, setFirst] = useState(start);
  const open = kept || first;
  return (
    <section className="border-t px-4 py-2.5" data-section={id}>
      <h3>
        <button type="button" aria-expanded={open} className="flex min-h-[22px] w-full items-center gap-1.5 rounded text-left outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => { setFirst(false); setOpen(!open); }}>
          <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none text-muted-foreground transition-transform", open && "rotate-90")} />
          <span className="flex-none font-medium">{title}</span>
          {count !== undefined && <span className="flex-none text-muted-foreground tabular-nums">{formatCount(count)}</span>}
          {note !== undefined && !open && <span className="ml-auto min-w-0 truncate text-muted-foreground">{note}</span>}
        </button>
      </h3>
      {open && <div className="mt-2">{children}</div>}
    </section>
  );
}

function Pairs({ rows }: { rows: readonly (readonly [ReactNode, ReactNode] | null)[] }) {
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3.5 gap-y-1">
      {rows.map((r, i) =>
        r === null ? null : (
          <div key={i} className="contents">
            <dt className="text-muted-foreground">{r[0]}</dt>
            <dd className="min-w-0 tabular-nums [overflow-wrap:anywhere]">{r[1]}</dd>
          </div>
        ),
      )}
    </dl>
  );
}

function Numbers({ links }: { links: readonly MapLink[] }) {
  const by = new Map<string, number>();
  for (const l of links) if (l.kind !== "dep" || l.count > 0) by.set(l.kind, (by.get(l.kind) ?? 0) + l.count);
  const inferred = links.find((l) => l.inferred !== null);
  return (
    <span className="inline-flex flex-none items-center gap-1 tabular-nums">
      {[...by].sort((a, b) => Number(a[0] === "code") - Number(b[0] === "code")).map(([k, n]) => (
        <span key={k} className={KIND_TEXT[k] ?? "text-muted-foreground"}>{formatCount(n)}</span>
      ))}
      {inferred !== undefined && <CircleDashed aria-label="Inferred" className="size-3.5 text-dynamic" />}
    </span>
  );
}

const ROW = "flex min-h-[26px] w-full min-w-0 items-center gap-2 rounded px-1.5 text-left outline-none";
const HIT = "hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring";

function PartRow({ part, right, title, onSelect }: { part: Part; right?: ReactNode; title?: string; onSelect: (id: string) => void }) {
  return (
    <button type="button" className={cn(ROW, HIT)} title={title ?? (part.place === "" ? part.roleLabel : part.place)} onClick={() => { onSelect(part.id); }}>
      <RoleIcon role={part.role} className="size-3.5 flex-none text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate">{part.label}</span>
      {right}
    </button>
  );
}

const small = "inline-flex h-7 items-center gap-1.5 rounded-md border bg-card px-2 text-[12.5px] font-medium outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-3.5";

function PartPanel(p: LayerPanelProps & { part: Part; buttons: ReactNode }) {
  const { part, model, data } = p;
  const canOpen = part.of.type === "component" || part.of.type === "folder" || part.of.type === "database";
  const opened = p.expanded === part.id;
  const links = model.links.filter((l) => l.source === part.id || l.target === part.id).sort((a, b) => Number(a.kind === "code") - Number(b.kind === "code") || b.count - a.count);
  const c = part.of.type === "component" || part.of.type === "folder" ? part.of.component : null;
  const ghosts = (data.folders !== null && model.view === "folders" ? data.folders.ghosts : data.ghosts).filter((g) => c !== null && g.component === c.id);
  const unlinked = ghosts.reduce((n, g) => n + g.total, 0);
  const component = part.of.type === "component" ? c : null;
  const across = component !== null ? data.project?.across.find((a) => a.component === component.id) : undefined;
    const open = component !== null ? data.not_proven.filter((n) => n.component === component.id && n.kind !== "calls_not_linked") : [];
  return (
    <>
      <header className="relative px-4 pt-3.5 pb-2.5">
        {p.buttons}
        <h2 className="flex items-center gap-2 pr-14 text-base font-semibold">
          <span className="gvl-tile size-[26px] flex-none"><RoleIcon role={part.role} className="size-3.5" /></span>
          <span className="min-w-0 [overflow-wrap:anywhere]">{part.label}</span>
          <span className={cn("flex-none rounded-md border px-1.5 py-px text-xs font-medium", part.roleAssumed && "border-dashed border-dynamic/70 text-dynamic")}>{part.roleLabel}</span>
        </h2>
        {part.place !== "" && <p className="mt-1.5 font-mono text-[12px] text-muted-foreground [overflow-wrap:anywhere]">{part.place}</p>}
      </header>
      <section className="border-t px-4 py-2.5" aria-label="Steps">
        <div className="mb-2 flex flex-wrap gap-1.5">
          {canOpen && (
            <button type="button" className={small} onClick={() => { p.onOpen(opened ? null : part.id); }}>
              {opened ? <Minimize2 aria-hidden="true" /> : <Maximize2 aria-hidden="true" />}
              {opened ? "Collapse" : "Open"}
            </button>
          )}
          {part.of.type === "repository" && p.onRepository !== null && (
            <button type="button" className={small} onClick={() => { p.onRepository?.(part.name); }}>
              <Maximize2 aria-hidden="true" />
              Open its map
            </button>
          )}
          {p.flowHref !== null ? (
            <a className={small} href={p.flowHref} title="Open in the Flow tab of the API section">
              <SquareArrowOutUpRight aria-hidden="true" />
              Flow
            </a>
          ) : (
            <span className={cn(small, "opacity-50 hover:bg-card")} title="The Flow tab shows endpoints; this component has none.">
              <SquareArrowOutUpRight aria-hidden="true" />
              Flow
            </span>
          )}
          <button type="button" className={small} title="Show these links in the Links tab" onClick={p.onLinks}>
            <Link2 aria-hidden="true" />
            Links
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <div className="inline-flex rounded-md border p-0.5" role="group" aria-label="Direction">
            {(["up", "both", "down"] as const).map((d) => (
              <button key={d} type="button" aria-pressed={p.direction === d} className={cn("h-[23px] rounded px-2 text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring", p.direction === d ? "bg-brand-soft font-medium text-brand-text" : "text-muted-foreground hover:text-foreground")} onClick={() => { p.onDirection(d); }}>
                {d === "up" ? "Upstream" : d === "down" ? "Downstream" : "Both"}
              </button>
            ))}
          </div>
          <div className="ml-auto inline-flex items-center gap-1.5 text-xs text-muted-foreground" title={p.depthTitle} role="group" aria-label="Depth">
            Depth
            <button type="button" className="grid size-5 place-items-center rounded border outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50" aria-label="One step less" disabled={p.depth === null || p.depth <= 1} onClick={() => { p.onDepth((p.depth ?? 1) - 1); }}>
              <Minus aria-hidden="true" className="size-3" />
            </button>
            <b className="min-w-3.5 text-center text-foreground" data-testid="layer-depth">{p.depth ?? "…"}</b>
            <button type="button" className="grid size-5 place-items-center rounded border outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50" aria-label="One step more" disabled={p.depth === null || p.depth >= 10} onClick={() => { p.onDepth((p.depth ?? 10) + 1); }}>
              <Plus aria-hidden="true" className="size-3" />
            </button>
          </div>
        </div>
      </section>
      {p.steps !== null && <Steps {...p} steps={p.steps} part={part} />}
      {links.length > 0 && (
        <Closed id="links" title="Links" count={links.length}>
          <ul>
            {links.map((l) => {
              const out = l.source === part.id;
              const other = model.byId.get(out ? l.target : l.source);
              return (
                <li key={l.id}>
                  <button type="button" className={cn(ROW, HIT)} title={linkCount(l) === "" ? l.declared?.texts.join("\n") : linkCount(l)} onClick={() => { p.onSelectLink(l.id); }}>
                    <span className="w-7 flex-none text-xs text-muted-foreground">{out ? "to" : "from"}</span>
                    <span className="min-w-0 flex-1 truncate">{other?.label ?? ""}</span>
                    <Numbers links={[l]} />
                  </button>
                </li>
              );
            })}
          </ul>
        </Closed>
      )}
      {c !== null && <Counts c={c} part={part} />}
      {part.of.type === "database" && (
        <>
          <Closed id="counts" title="Counts" note={part.chips.map((x) => x.text).join(", ")}>
            <Pairs rows={[["Tables", formatCount(part.of.database.tables)], part.of.database.functions > 0 ? ["Functions", formatCount(part.of.database.functions)] : null, part.of.database.buckets > 0 ? ["Storage buckets", formatCount(part.of.database.buckets)] : null, ["Tool", part.of.database.tool]]} />
          </Closed>
          <Closed id="engine" title="Engine" note={part.of.database.engine.state === "unknown" ? "not known" : part.of.database.engine.value}>
            <CellLine name="Engine" cell={part.of.database.engine} />
            {part.of.database.evidence.map((e) => (
              <p key={e} className="mt-1 text-xs text-muted-foreground">{e}</p>
            ))}
          </Closed>
          {part.of.database.accessors.length > 0 && (
            <Closed id="accessed" title="Accessed by" count={part.of.database.accessors.length}>
              {part.of.database.accessors.map((a) => (
                <div key={a.component} className="flex items-center gap-2">
                  <span className="min-w-0 truncate">{model.byId.get(`c:${a.component}`)?.label ?? a.component}</span>
                  <DbAccess a={a} />
                </div>
              ))}
            </Closed>
          )}
        </>
      )}
      {part.of.type === "service" && (
        <Closed id="deployment" title="Deployment" count={part.of.service.files.length} note={part.of.service.images[0]}>
          <Pairs rows={[["Image", part.of.service.images.join(", ")], ...part.of.service.files.map((f) => ["Compose", <code key={f}>{f}</code>] as const)]} />
        </Closed>
      )}
      {part.of.type === "external" && (
        <Closed id="calls" title="Calls" count={part.of.external.calls} start>
          <Pairs
            rows={[
              ["Host written in the code", formatCount(part.of.external.facts)],
              ["Inferred", formatCount(part.of.external.inferred)],
              part.of.external.declared > 0 ? ["Declared by you", formatCount(part.of.external.declared)] : null,
              ...part.of.external.callers.map((x) => [model.byId.get(`c:${x.component}`)?.label ?? x.component, `${formatCount(x.calls)}${x.inferred > 0 ? ` (${formatCount(x.inferred)} inferred, lowest confidence ${confidenceNumber(x.weakest)})` : ""}`] as const),
            ]}
          />
        </Closed>
      )}
      {part.of.type === "repository" && (
        <Closed id="across" title="Linked across repositories" start>
          <Pairs rows={[["Calls to it", formatCount(part.of.member.calls_out)], ["Calls from it", formatCount(part.of.member.calls_in)], part.of.member.operations_out > 0 ? ["Operations describing it", formatCount(part.of.member.operations_out)] : null, part.of.member.operations_in > 0 ? ["Operations from it", formatCount(part.of.member.operations_in)] : null]} />
          {(data.project?.assumptions.length ?? 0) > 0 && <ProjectAssumptionLine texts={data.project?.assumptions ?? []} />}
        </Closed>
      )}
      {across !== undefined && (across.linked_across > 0 || across.operations_across > 0) && (
        <Closed id="across" title="Linked across repositories" count={across.linked_across} note={across.repositories.join(", ")}>
          <Pairs rows={[["Calls linked", formatCount(across.linked_across)], ["Without the project", `${plural(across.repository_not_linked, "call")} not linked`], across.operations_across > 0 ? ["Operations linked", formatCount(across.operations_across)] : null, ["Repositories", across.repositories.join(", ")]]} />
        </Closed>
      )}
      {unlinked > 0 && (
        <Closed id="unlinked" title="Calls not linked" count={unlinked}>
          <Pairs rows={ghostRows(ghosts, c?.counts.ipc_framework === "electron").map((g) => [formatCount(g.count), g.text] as const)} />
        </Closed>
      )}
      {component !== null && <About c={component} data={data} detail={p.detail} />}
      {open.length > 0 && (
        <Closed id="open" title="Not proven" count={open.length}>
          <NotProvenList data={data} items={open} />
        </Closed>
      )}
    </>
  );
}

function Counts({ c, part }: { c: Component; part: Part }) {
  const k = c.counts;
  const n = (name: string, v: number, more = 0) => (v + more === 0 ? null : ([name, `${formatCount(v)}${more > 0 ? ` and ${formatCount(more)} through wrapper functions` : ""}`] as const));
  return (
    <Closed id="counts" title="Counts" note={part.chips.slice(0, 2).map((x) => x.text).join(", ")}>
      <Pairs rows={[n("Files", k.files), n("Test files", k.test_files), n("Functions", c.functions), n("Routes", k.routes), n("Procedures", k.rpc_procedures), n(ipcLabel("endpoints", ipcFrameworks(k)), k.ipc_commands), n("Client calls", k.client_calls, k.client_wrapper_calls), n("RPC calls", k.rpc_calls), n(ipcLabel("calls", ipcFrameworks(k)), k.ipc_calls, k.ipc_wrapper_calls), n("Tables", k.tables)]} />
    </Closed>
  );
}

/** About is what holds for a whole component: its role, its deployment and the
 * external packages it imports. A repository drawn by its folders has them in
 * the panel of the map. */
function About({ c, data, detail }: { c: Component; data: ArchitectureResponse; detail: LayerPanelProps["detail"] }) {
  const style = useLabelStyle();
  const stub = data.stubs.find((s) => s.component === c.id);
  return (
    <>
      <Role c={c} />
      {c.markers.length + c.ingress.length > 0 && (
        <Closed id="deployment" title="Deployment" count={c.markers.length + c.ingress.length} note={c.markers[0]?.file ?? undefined}>
          <Pairs
            rows={[
              ...c.markers.map((m) => {
                const bare = m.basis !== null && m.label.endsWith(`, ${m.basis}`) ? m.label.slice(0, -(m.basis.length + 2)) : m.label;
                const word = m.kind === "dockerfile" ? "Dockerfile" : m.kind === "tauri_app" ? "Tauri" : "Compose";
                return [word, <span key={m.label} data-testid="marker"><code>{bare.replace(/^Dockerfile |^compose service |^Tauri app$/, "") || m.file}</code>{m.basis !== null && <span className="block text-xs text-dynamic">{sentence(m.basis)}</span>}</span>] as const;
              }),
              ...c.ingress.map((g) => {
                const written = [g.rule !== null ? `rule ${g.rule}` : "", g.entrypoints !== null ? `entrypoints ${g.entrypoints}` : "", g.certResolver !== null ? `certresolver ${g.certResolver}` : ""].filter((t) => t !== "");
                return ["TLS", <span key={g.router} data-testid="ingress" title={label(style, "ingress", { text: g.text, row: g.row, basis: g.basis }).title}>{label(style, "ingress", { text: g.text, row: g.row, basis: g.basis }).text}{written.length > 0 && <span className="block font-mono text-[11px] text-muted-foreground">{written.join(" · ")}</span>}</span>] as const;
              }),
            ]}
          />
        </Closed>
      )}
      {stub !== undefined && (
        <Closed id="sdk" title="SDK imports" count={stub.packages}>
          <StubPackages text={label(style, "stub", { text: stub.text, row: stub.row })} detail={detail(c.id)} />
        </Closed>
      )}
    </>
  );
}

/** Role is what the part is and why, with the manifests that say so. */
function Role({ c }: { c: Component }) {
  const style = useLabelStyle();
  const rows = label(style, "contractRows", [...c.rows, c.role.row].join(" ")).text;
  const technical = style !== "plain";
  return (
    <Closed id="role" title="Role" note={c.role.evidence[0] ?? c.role.label}>
      <Pairs
        rows={[
          [c.role.label, <span key="e">{c.role.evidence.map((e) => <span key={e} className="block">{sentence(e)}</span>)}</span>],
          ...c.role.assumptions.map((a) => [<span key="i" className="text-dynamic">{INFERRED}</span>, a.text] as const),
          c.start !== null ? ["Start command", <code key="s">{c.start.command}</code>] : null,
          c.technology.length > 0 ? ["Technology", c.technology.join(", ")] : null,
          c.gateway !== null ? ["Gateway", `${c.gateway.program}, ${c.gateway.files.join(", ")}`] : null,
          ...c.manifests.map(
            (m) =>
              [
                m.ecosystem ?? "manifest",
                <span key={m.file} className="group/mrow flex items-start gap-1">
                  <span className="min-w-0 flex-1">
                    <code>{m.file}</code>
                    {m.name !== null && <span className="block text-muted-foreground">{m.name}</span>}
                    {m.unread !== null && <span className="block text-dynamic">{sentence(m.unread)}</span>}
                  </span>
                  {m.package !== null && <span className="opacity-0 group-focus-within/mrow:opacity-100 group-hover/mrow:opacity-100"><PeekPopover id={m.package} of={m.file} /></span>}
                </span>,
              ] as const,
          ),
          c.reason !== null ? ["Note", sentence(c.reason.charAt(0).toUpperCase() + c.reason.slice(1))] : null,
          ...c.inferred_kinds.map((k) => [<span key={k.kind} className="text-dynamic">{label(style, "archKind", { kind: k.kind, framework: null, row: k.row }).text}</span>, <span key="t">{sentence(k.text.charAt(0).toUpperCase() + k.text.slice(1))} {k.assumptions.map((a) => a.text).join(" ")}<span className="block text-xs text-muted-foreground">Evidence: {k.evidence_label ?? "not known"}. Not part of the counts.</span></span>] as const),
          technical ? ["Kinds", c.kinds.join(", ")] : null,
          technical ? ["Rows", <code key="r">{rows}</code>] : null,
        ]}
      />
    </Closed>
  );
}

function Steps(p: LayerPanelProps & { steps: PartSteps; part: Part }) {
  const [all, setAll] = useState<ReadonlySet<number>>(new Set());
  return (
    <ol className="px-3 pt-0.5 pb-2.5" data-testid="layer-steps">
      {p.steps.steps.map((s, i) => {
        const shown = all.has(s.number) ? s.ids : s.ids.slice(0, STEP_ROWS);
        return (
          <li key={s.number} className={cn("relative grid grid-cols-[22px_minmax(0,1fr)] gap-1.5 pb-1", i < (p.steps.steps.length - 1) && "before:absolute before:top-5 before:-bottom-1 before:left-[9.5px] before:w-px before:bg-border")} data-step={s.number} data-side={s.side}>
            <span className="z-[1] mt-[3px] size-5 rounded-full bg-brand text-center text-[11px] leading-5 font-semibold text-brand-foreground">{s.number}</span>
            <div className="min-w-0">
              {s.side === "start" ? (
                <div className={ROW}>
                  <RoleIcon role={p.part.role} className="size-3.5 flex-none text-muted-foreground" />
                  <b className="truncate font-semibold">{p.part.label}</b>
                </div>
              ) : (
                shown.map((id) => {
                  const other = p.model.byId.get(id);
                  if (other === undefined) return null;
                  const links = s.links.filter((l) => (s.side === "up" ? l.source : l.target) === id);
                  return <PartRow key={id} part={other} right={<Numbers links={links} />} title={links.slice(0, 4).map((l) => `${p.model.byId.get(l.source)?.label ?? ""} → ${p.model.byId.get(l.target)?.label ?? ""}: ${linkCount(l) === "" ? (l.declared?.texts.join(", ") ?? "") : linkCount(l)}`).join("\n")} onSelect={p.onSelect} />;
                })
              )}
              {s.ids.length > STEP_ROWS && (
                <button type="button" className="px-1.5 py-0.5 text-xs font-medium text-brand-text hover:underline" onClick={() => { setAll((v) => { const n = new Set(v); if (n.has(s.number)) n.delete(s.number); else n.add(s.number); return n; }); }}>
                  {all.has(s.number) ? "Show fewer" : `${formatCount(s.ids.length - STEP_ROWS)} more`}
                </button>
              )}
            </div>
          </li>
        );
      })}
      {p.steps.steps.length === 1 && <li className="pl-7 text-muted-foreground">No stored link starts or ends here. A use that isn&apos;t resolved isn&apos;t counted.</li>}
    </ol>
  );
}

const WHY = 3;
const CALLS = 40;

function LinkPanel(p: LayerPanelProps & { link: MapLink; buttons: ReactNode }) {
  const { link: l, model } = p;
  const from = model.byId.get(l.source);
  const to = model.byId.get(l.target);
  const [all, setAll] = useState(false);
  const why = linkAssumptions(l);
  const stored = l.link;
  const details = [from, to].flatMap((x) => (x !== undefined && (x.of.type === "component" || x.of.type === "folder") ? [p.detail(x.end)] : []));
  const node = (identity: string) => {
    for (const d of details) {
      if (d.kind !== "ok") continue;
      const n = [...d.data.calls, ...d.data.routes, ...d.data.procedures, ...d.data.commands, ...d.data.tables].find((x) => x.identity === identity);
      if (n !== undefined) return n;
    }
    return null;
  };
  const end = (x: Part | undefined) => (
    <button type="button" className="min-w-0 rounded text-left [overflow-wrap:anywhere] outline-none hover:text-brand-text focus-visible:ring-2 focus-visible:ring-ring" onClick={() => { if (x !== undefined) p.onSelect(x.id); }}>
      {x?.label}
    </button>
  );
  const middleware = stored?.cells.auth.middleware ?? null;
  const count = linkCount(l);
  return (
    <>
      <header className="relative px-4 pt-3.5 pb-2.5">
        {p.buttons}
        <h2 className="flex flex-wrap items-center gap-x-1.5 pr-14 text-base font-semibold">
          {end(from)} <ArrowRight aria-label="to" className="size-4 flex-none text-muted-foreground" /> {end(to)}
        </h2>
        <p className={cn("mt-1.5", KIND_TEXT[l.kind] ?? "text-muted-foreground")}>{l.kind === "net" || l.kind === "ipc" ? linkWord(l) : KIND_WORDS[l.kind]}</p>
      </header>
      <section className="border-t px-4 py-2.5">
        <Pairs
          rows={[
            count !== "" ? ["Count", count] : null,
            l.back > 0 ? ["Back", formatCount(l.back)] : null,
            l.declared !== null ? ["Declared", <span key="d">{l.declared.texts.map((t) => <code key={t} className="block">{t}</code>)}</span>] : null,
            l.declared !== null && l.declared.imports === 0 ? ["Calls", "none stored"] : null,
            stored !== null ? ["Protocol", l.kind === "code" ? "in the same process" : protocolOf(stored)] : null,
            stored !== null && l.kind !== "code" && middleware === null ? ["Login", <Stated key="l" value={loginText(l)} cell={stored.cells.auth} />] : null,
            middleware !== null ? ["Middleware", <MiddlewareList key="m" list={middleware} />] : null,
            stored !== null && l.kind !== "code" ? ["TLS", <Stated key="t" value={tlsText(l)} cell={stored.cells.tls} />] : null,
            stored !== null && stored.methods.length > 0 ? ["Methods", stored.methods.join(", ")] : null,
            stored !== null && Object.keys(stored.tiers).length > 1 ? ["Evidence", Object.entries(stored.tiers).map(([t, n]) => `${formatCount(n)} ${t}`).join(", ")] : null,
            stored !== null && stored.origins.length > 0 ? ["Addresses", <span key="o">{stored.origins.map((o) => <span key={o.origin} className="block">{o.text}</span>)}</span>] : null,
            l.yours ? ["Address", "declared by you"] : null,
            stored !== null && stored.stale_reasons.length > 0 ? ["Older", <span key="s" className="text-dynamic">{stored.stale_reasons.join("; ")}</span>] : null,
          ]}
        />
      </section>
      {l.inferred !== null && (
        <section className="border-t px-4 py-2.5">
          <h3 className="mb-1 flex items-center gap-1.5 font-semibold">
            <CircleDashed aria-hidden="true" className="size-3.5 text-dynamic" />
            Inferred {l.inferred !== "" && <span className="font-normal text-muted-foreground">{l.inferred}</span>}
          </h3>
          <ul className="list-disc pl-4 [overflow-wrap:anywhere]">
            {(all ? why : why.slice(0, WHY)).map((a) => (
              <li key={a.text} className="mt-0.5">{sentence(a.text.charAt(0).toUpperCase() + a.text.slice(1))}</li>
            ))}
          </ul>
          {why.length > WHY && (
            <button type="button" className="py-0.5 text-xs font-medium text-brand-text hover:underline" onClick={() => { setAll(!all); }}>
              {all ? "Show fewer" : `${formatCount(why.length - WHY)} more`}
            </button>
          )}
        </section>
      )}
      {stored !== null && stored.members.length > 0 && (
        <section className="border-t px-4 py-2.5">
          <h3 className="mb-1 font-semibold">
            Calls <span className="font-normal text-muted-foreground tabular-nums">{formatCount(stored.members.length)}</span>
          </h3>
          <ul className="grid gap-1" data-testid="evidence">
            {stored.members.slice(0, CALLS).map((m) => (
              <MemberRow key={`${m.source}>${m.target}`} m={m} source={node(m.source)} target={node(m.target)} loading={details.some((d) => d.kind === "loading")} />
            ))}
          </ul>
          {stored.members.length > CALLS && <p className="mt-1 text-muted-foreground">{formatCount(stored.members.length - CALLS)} more in the Links tab</p>}
        </section>
      )}
    </>
  );
}

/** Stated is a login or TLS value with where it comes from; for a value that
 * is not known the reason is in the tooltip. */
function Stated({ value, cell }: { value: string; cell: { source: string; state: string; rows: string[] } }) {
  const l = label(useLabelStyle(), "cellSource", { source: cell.source, state: cell.state, rows: cell.rows });
  const text = value.charAt(0).toUpperCase() + value.slice(1);
  if (cell.state === "unknown") {
    const why = l.text.replace(/^unknown: /, "");
    return <span title={sentence(why.charAt(0).toUpperCase() + why.slice(1))}>{text}</span>;
  }
  return (
    <span>
      {text}
      <span className="block text-xs text-muted-foreground" title={l.title}>{l.text}</span>
    </span>
  );
}

const OPEN_TITLES: Record<string, string> = {
  documented_no_route: "Documented operations without a route",
  may_also_use: "Queries without a table",
  service_not_mapped: "Compose services without a component",
  service_not_found: "Compose services defined nowhere",
  ingress_not_mapped: "TLS settings without a component",
  ingress_ignored: "TLS settings the proxy ignores",
  component_unread: "Manifests not read",
};

/** unresolvedTitle is the words for a kind of what is not proven. */
export const unresolvedTitle = (kind: string): string => OPEN_TITLES[kind] ?? kind.replaceAll("_", " ");

const NOT_DRAWN: Record<string, string> = { calls: "Calls", imports: "Imports", calls_procedure: "RPC calls", calls_route: "HTTP calls", passes_function: "Functions passed", renders: "Renders", foreign_key: "Foreign keys", uses_config: "Configuration", routes_to: "Page routes", injects: "Injections", invokes_command: "IPC calls" };

function OverviewPanel(p: LayerPanelProps & { buttons: ReactNode }) {
  const { data, model, facts } = p;
  const kinds = new Map<string, typeof data.not_proven>();
  for (const n of data.not_proven) if (n.kind !== "calls_not_linked") kinds.set(n.kind, [...(kinds.get(n.kind) ?? []), n]);
  const linked = new Set(model.links.flatMap((l) => [l.source, l.target]));
  const components = model.parts.filter((x) => x.of.type === "component" || x.of.type === "folder");
  const unlinked = (data.folders !== null && model.view === "folders" ? data.folders.ghosts : data.ghosts).filter((g) => g.total > 0);
  const notDrawn = Object.entries(data.not_drawn);
  const tests = data.scope === "production" ? Object.values(data.hidden.test_edges).reduce((a, b) => a + b, 0) : 0;
  const across = data.project;
  const only = model.view === "folders" ? data.components.find((c) => c.id === data.folders?.component) : undefined;
  return (
    <>
      <header className="relative px-4 pt-3.5 pb-2.5">
        {p.buttons}
        <h2 className="pr-14 text-base font-semibold">{model.title}</h2>
      </header>
      <section className="border-t px-4 py-2.5">
        <Pairs
          rows={[
            [model.view === "folders" ? "Folders" : "Components", formatCount(components.length)],
            data.whole !== null ? ["Repositories", formatCount(data.whole.repositories.length)] : null,
            ["Links", formatCount(model.links.length)],
            model.view === "folders" ? null : ["Packages", formatCount(components.filter((x) => x.role === "package").length)],
            ["Without a link", formatCount(components.filter((x) => !linked.has(x.id)).length)],
            tests > 0 ? ["Links from tests", `${formatCount(tests)}, hidden`] : null,
            model.hidden.docs + model.hidden.configured > 0 ? ["Hidden components", formatCount(model.hidden.docs + model.hidden.configured)] : null,
            data.notice !== null ? ["Manifests", <span key="n" className="text-dynamic">{sentence(data.notice)}</span>] : null,
          ]}
        />
      </section>
      {data.whole !== null && facts.notIndexed.length + facts.older.length > 0 && (
        <Closed id="not-indexed" title="Not indexed or older" count={facts.notIndexed.length + facts.older.length} start={p.section === "not-indexed"}>
          <Pairs rows={data.whole.repositories.filter((r) => r.state !== "indexed").map((r) => [r.repository, r.reason ?? ""] as const)} />
        </Closed>
      )}
      {across !== null && (
        <Closed id="across" title="Linked across repositories" count={across.members.reduce((n, m) => n + m.calls_in + m.calls_out, 0)}>
          <Pairs rows={[["Project", across.project], ...across.members.map((m) => [m.repository, [m.calls_out > 0 ? `${plural(m.calls_out, "call")} to it` : "", m.calls_in > 0 ? `${plural(m.calls_in, "call")} from it` : "", m.operations_out + m.operations_in > 0 ? plural(m.operations_out + m.operations_in, "documented operation") : ""].filter((t) => t !== "").join(", ")] as const), across.linkPass.state === "stale" ? ["Links", <span key="s" className="text-dynamic">older than an index: {across.linkPass.staleReasons.join("; ")}</span>] : null]} />
          {across.assumptions.length > 0 && <ProjectAssumptionLine texts={across.assumptions} />}
        </Closed>
      )}
      {only !== undefined && <About c={only} data={data} detail={p.detail} />}
      {facts.unlinked > 0 && (
        <Closed id="calls-not-linked" title="Calls not linked" count={facts.unlinked} start={p.section === "not-linked"}>
          <ul>
            {unlinked.sort((a, b) => b.total - a.total).map((g) => {
              const part = model.parts.find((x) => x.end === g.component && (x.of.type === "component" || x.of.type === "folder"));
              return part === undefined ? null : (
                <li key={`${g.component}:${g.family}`}>
                  <PartRow part={part} right={<span className="text-muted-foreground tabular-nums">{formatCount(g.total)}</span>} title={ghostRows([g]).map((x) => `${formatCount(x.count)} ${x.text}`).join("\n")} onSelect={p.onSelect} />
                </li>
              );
            })}
          </ul>
        </Closed>
      )}
      {[...kinds].map(([k, list]) => (
        <Closed key={k} id={`open-${k}`} title={unresolvedTitle(k)} count={k === "documented_no_route" || k === "may_also_use" ? list.reduce((n, x) => n + (x.count ?? 1), 0) : list.length}>
          {k.startsWith("service_") ? (
            <ul className="grid gap-1">
              {list.map((n) => (
                <li key={`${n.file ?? ""}:${n.service ?? ""}`}>
                  <span className="font-medium">{n.service}</span> <code className="text-xs text-muted-foreground">{n.file}</code>
                  <span className="block text-xs text-muted-foreground">{sentence((n.reason ?? "").charAt(0).toUpperCase() + (n.reason ?? "").slice(1))}</span>
                </li>
              ))}
            </ul>
          ) : (
            <NotProvenList data={data} items={list} show={p.show} />
          )}
        </Closed>
      ))}
      {data.frameworks_not_read.lines.length > 0 && (
        <Closed id="not-read" title="Not read" count={facts.notRead.length} start={p.section === "not-read"}>
          <ul className="grid gap-1.5">
            {data.frameworks_not_read.lines.map((l, i) => (
              <li key={`${l.id}:${String(i)}`} className="[overflow-wrap:anywhere]">
                <b className="font-medium">{l.title}:</b> {l.text.replace("Found, not read: ", "")} {l.means}
              </li>
            ))}
          </ul>
          <a href="#/unread" className="mt-1 inline-block font-medium text-brand-text hover:underline">Couldn&apos;t read</a>
        </Closed>
      )}
      {notDrawn.length > 0 && (
        <Closed id="not-drawn" title="Not drawn">
          <p className="mb-1.5 text-muted-foreground">Links inside one component, and kinds that link no components.</p>
          <Pairs rows={notDrawn.map(([k, n]) => [(k === "invokes_command" ? ipcLabel("calls", data.components.flatMap((c) => ipcFrameworks(c.counts))) : NOT_DRAWN[k]) ?? k.replaceAll("_", " "), formatCount(n)] as const)} />
        </Closed>
      )}
    </>
  );
}
