// The layered map of the Architecture section (ADR 0156): the canvas, the bar
// below it and the panel over its right side. The section holds what the page
// address names (the selection, the opened part, the switches); this holds
// what lasts for the view (zoom, open groups, the legend, the pin).

import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { ipcLabel } from "@/api/categories";
import { ipcFrameworks } from "@/sections/architecture/countWords";
import type { ArchitectureResponse, ChainDirection } from "@/api/architecture";
import type { PresentedNode } from "@/api/endpoints";
import { PeekPopover } from "@/components/PeekPopover";
import { formatCount } from "@/lib/count";
import { GENERATED, OWN_ROUTERS } from "@/components/NotReadLine";
import { useProject } from "@/shell/project";
import { cardParts, type ChainView } from "@/sections/architecture/layers/chainParts";
import "@/sections/architecture/layers/layers.css";
import { LayerBar, type BarFacts } from "@/sections/architecture/layers/LayerBar";
import { LayerCanvas, type CanvasHandle, type Lit } from "@/sections/architecture/layers/LayerCanvas";
import { LayerDrawer } from "@/sections/architecture/layers/LayerDrawer";
import { LayerPanel, unresolvedTitle } from "@/sections/architecture/layers/LayerPanel";
import { plural, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import { buildScene, fitScene, planLayers } from "@/sections/architecture/layers/scene";
import type { PartSteps } from "@/sections/architecture/layers/steps";
import { IdeLinkButton } from "@/sections/architecture/Inspector";
import type { ShowOptions } from "@/sections/architecture/model";
import type { DetailState } from "@/sections/architecture/useDetails";

const PIN_KEY = "graphvein.map.pin";
const PANEL = 360;

function readPin(): boolean {
  try {
    return window.localStorage.getItem(PIN_KEY) === "1";
  } catch {
    return false;
  }
}

/** barFacts are the numbers of what is not on the map. */
export function barFacts(data: ArchitectureResponse, model: PartsModel): BarFacts {
  const ghosts = model.view === "folders" && data.folders !== null ? data.folders.ghosts : data.ghosts;
  const kinds = new Map<string, number>();
  for (const n of data.not_proven) {
    if (n.kind === "calls_not_linked") continue;
    kinds.set(n.kind, (kinds.get(n.kind) ?? 0) + (n.kind === "documented_no_route" || n.kind === "may_also_use" ? (n.count ?? 1) : 1));
  }
  const families = new Map<string, number>();
  for (const g of ghosts) families.set(g.family, (families.get(g.family) ?? 0) + g.total);
  const word: Record<string, string> = { http: "HTTP calls", rpc: "RPC calls", tauri_ipc: ipcLabel("calls", data.components.flatMap((c) => ipcFrameworks(c.counts))) };
  const lower = (t: string) => (/^[A-Z]{2}/.test(t) ? t : t.charAt(0).toLowerCase() + t.slice(1));
  const repositories = data.whole?.repositories ?? [];
  return {
    unlinked: ghosts.reduce((n, g) => n + g.total, 0),
    unresolved: [...[...families].map(([f, n]) => `${formatCount(n)} ${word[f] ?? `${f} calls`}`), ...[...kinds].map(([k, n]) => `${formatCount(n)} ${lower(unresolvedTitle(k))}`)],
    notRead: [...new Set(data.frameworks_not_read.lines.flatMap((l) => (l.id === OWN_ROUTERS ? l.names.map((n) => `routes registered through ${n}`) : l.id === GENERATED ? l.names.map((n) => `the client in ${n}`) : l.names)))],
    notIndexed: repositories.filter((r) => r.state === "not_indexed").map((r) => `${r.repository}: ${r.reason ?? ""}`),
    rolesUnread: data.components.filter((c) => c.role.row === "CR-UO").length,
    older: repositories.filter((r) => r.state === "older").map((r) => `${r.repository}: ${r.reason ?? ""}`),
  };
}

export interface LayerViewProps {
  data: ArchitectureResponse;
  model: PartsModel;
  show: ShowOptions;
  /** The selected part or link, the opened part and the selected row. */
  node: string | null;
  edge: string | null;
  expanded: string | null;
  item: string | null;
  steps: PartSteps | null;
  /** The function chain of a selected row, lit on the cards it crosses. */
  chain: ChainView | null;
  /** The panel's content while a row is selected. */
  itemPanel: ReactNode;
  direction: ChainDirection;
  depth: number | null;
  depthTitle: string;
  detail: (end: string) => DetailState;
  flowHref: string | null;
  onRetry: () => void;
  onSelect: (id: string | null) => void;
  onSelectLink: (id: string) => void;
  onOpen: (id: string | null) => void;
  onItem: (identity: string) => void;
  onDirection: (d: ChainDirection) => void;
  onDepth: (depth: number) => void;
  onLinks: () => void;
  onClear: () => void;
  onLayout?: ((ms: number) => void) | undefined;
}

/** placePair is the code icon and the editor's logo of a stored node. */
const placePair = (n: PresentedNode) => (
  <span className="inline-flex items-center gap-0.5">
    <PeekPopover id={n.identity} of={n.name} />
    <IdeLinkButton ide={n.ide} place={n.identity} compact />
  </span>
);

export function LayerView(p: LayerViewProps) {
  const { data, model, onLayout } = p;
  const project = useProject();
  const canvas = useRef<CanvasHandle>(null);
  const [size, setSize] = useState({ width: 1110, height: 740 });
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const [legend, setLegend] = useState(false);
  const [pinned, setPinned] = useState(readPin);
  const [overview, setOverview] = useState<{ section: string | null } | null>(null);
  const [percent, setPercent] = useState(100);
  const packages = p.show.libraries;

  const plan = useMemo(() => planLayers(model, packages), [model, packages]);
  const found = useMemo(() => fitScene(model, plan, packages, size), [model, plan, packages, size]);
  // The same numbers are the same fit: another answer that lays out alike
  // leaves the reader's zoom and place.
  const { wide, zoom, x, y } = found;
  const fit = useMemo(() => ({ wide, zoom, x, y }), [wide, zoom, x, y]);
  const scene = useMemo(() => buildScene(model, plan, { packages, expanded: p.expanded, open, zoom }, wide), [model, plan, packages, p.expanded, open, wide, zoom]);
  useEffect(() => {
    if (onLayout === undefined) return;
    const t = performance.now();
    buildScene(model, plan, { packages, expanded: null, open: new Set(), zoom }, wide);
    onLayout(performance.now() - t);
  }, [onLayout, model, plan, packages, wide, zoom]);

  const part = p.node !== null ? (model.byId.get(p.node) ?? null) : null;
  const link = p.edge !== null ? (model.links.find((l) => l.id === p.edge) ?? null) : null;
  const pointed = data.whole !== null ? (project?.pointed ?? null) : null;
  const lit = useMemo((): Lit | null => {
    const none = new Set<string>();
    if (p.item !== null && p.chain !== null) {
      const at = cardParts(model, p.chain);
      return { parts: new Set(at.keys()), links: none, own: none, framed: none };
    }
    if (link !== null) return { parts: new Set([link.source, link.target]), links: new Set([link.id]), own: new Set([link.id]), framed: none };
    if (part !== null && p.steps !== null) return { parts: new Set(p.steps.numbers.keys()), links: p.steps.links, own: new Set(model.links.filter((l) => l.source === part.id || l.target === part.id).map((l) => l.id)), framed: none };
    if (pointed !== null) {
      const framed = new Set(model.parts.filter((x) => x.repository === pointed).map((x) => x.id));
      const links = model.links.filter((l) => framed.has(l.source) || framed.has(l.target));
      return { parts: new Set([...framed, ...links.flatMap((l) => [l.source, l.target])]), links: new Set(links.map((l) => l.id)), own: new Set(links.map((l) => l.id)), framed };
    }
    return null;
  }, [model, part, link, p.steps, p.item, p.chain, pointed]);
  const numbers = useMemo((): PartSteps | null => (p.item !== null && p.chain !== null ? { steps: [], numbers: cardParts(model, p.chain), links: new Set() } : p.steps), [p.item, p.chain, p.steps, model]);

  const facts = useMemo(() => barFacts(data, model), [data, model]);
  const panelOpen = part !== null || link !== null || p.item !== null || overview !== null || pinned;
  const covered = panelOpen && !pinned ? PANEL : 0;

  const { onSelect, onClear, onSelectLink } = p;
  const select = useCallback(
    (id: string) => {
      setOverview(null);
      onSelect(p.node === id && p.item === null ? null : id);
    },
    [onSelect, p.node, p.item],
  );
  // A part chosen in a list comes into view; inside a closed group the group
  // opens first.
  const wanted = useRef<string | null>(null);
  const reveal = useCallback(
    (id: string) => {
      setOverview(null);
      const group = scene.boxes.find((b) => b.type === "group" && !b.open && b.members.some((m) => m.id === id));
      if (group !== undefined) setOpen((o) => new Set([...o, group.id]));
      wanted.current = id;
      onSelect(id);
    },
    [scene, onSelect],
  );
  useEffect(() => {
    if (wanted.current === null || !scene.byId.has(wanted.current)) return;
    canvas.current?.reveal(wanted.current);
    wanted.current = null;
  });
  const clear = useCallback(() => {
    setOverview(null);
    setLegend(false);
    onClear();
  }, [onClear]);
  const toggleGroup = useCallback((id: string) => {
    setOpen((o) => {
      const next = new Set(o);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }, []);
  const pickLine = useCallback(
    (id: string) => {
      setOverview(null);
      onSelectLink(id);
    },
    [onSelectLink],
  );

  const walk = useMemo(() => p.steps?.steps.flatMap((s) => s.ids) ?? [], [p.steps]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target;
      if (t instanceof HTMLElement && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable)) return;
      if (e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
      if (e.key === "Escape") clear();
      else if (e.key === "+" || e.key === "=") canvas.current?.zoomBy(1.2);
      else if (e.key === "-") canvas.current?.zoomBy(1 / 1.2);
      else if (e.key === "0") canvas.current?.fit();
      else if ((e.key === "ArrowDown" || e.key === "ArrowUp") && p.node !== null && p.item === null && walk.length > 1) {
        e.preventDefault();
        const next = walk[Math.max(0, Math.min(walk.length - 1, walk.indexOf(p.node) + (e.key === "ArrowDown" ? 1 : -1)))];
        if (next !== undefined && next !== p.node) reveal(next);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
  }, [clear, reveal, walk, p.node, p.item]);

  const opened = p.expanded !== null ? (model.byId.get(p.expanded) ?? null) : null;
  const links = data.folders !== null && model.view === "folders" ? data.folders.links : data.links;
  const drawer = opened !== null ? <LayerDrawer key={opened.id} part={opened} detail={drawerDetail(model, opened, p.detail)} links={links} selectedItem={p.item} pair={placePair} onSelectItem={p.onItem} onClose={() => { p.onOpen(null); }} onRetry={p.onRetry} /> : null;

  const pin = () => {
    const next = !pinned;
    setPinned(next);
    try {
      window.localStorage.setItem(PIN_KEY, next ? "1" : "0");
    } catch {
      // Blocked storage: the pin lasts for this page.
    }
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col" data-testid="layer-view" data-view={model.view}>
      <div className="relative flex min-h-0 flex-1">
        <LayerCanvas
          model={model}
          scene={scene}
          fit={fit}
          lit={lit}
          selected={p.item === null ? (part?.id ?? null) : null}
          selectedLine={link?.id ?? null}
          steps={numbers}
          expanded={p.expanded}
          covered={covered}
          drawer={drawer}
          handle={canvas}
          onSize={setSize}
          onZoom={setPercent}
          onSelect={select}
          onSelectLine={pickLine}
          onOpen={p.onOpen}
          onGroup={toggleGroup}
          onClear={clear}
        />
        {panelOpen && (
          <div className={pinned ? "w-[360px] flex-none border-l" : "absolute top-0 right-0 bottom-0 z-[5] w-[360px] border-l shadow-[-8px_0_20px_hsl(240_10%_4%/.08)]"} data-testid="layer-panel-box">
            {p.item !== null ? (
              <div className="h-full overflow-auto bg-card">{p.itemPanel}</div>
            ) : (
              <LayerPanel
                data={data}
                model={model}
                facts={facts}
                part={overview === null ? part : null}
                link={overview === null ? link : null}
                steps={p.steps}
                direction={p.direction}
                depth={p.depth}
                depthTitle={p.depthTitle}
                expanded={p.expanded}
                pinned={pinned}
                show={p.show}
                detail={p.detail}
                section={overview?.section ?? null}
                flowHref={p.flowHref}
                onSelect={reveal}
                onSelectLink={pickLine}
                onOpen={p.onOpen}
                onDirection={p.onDirection}
                onDepth={p.onDepth}
                onLinks={p.onLinks}
                onRepository={project === null ? null : project.select}
                onPin={pin}
                onClose={() => {
                  if (pinned && part === null && link === null && overview === null) pin();
                  clear();
                }}
              />
            )}
          </div>
        )}
      </div>
      <LayerBar
        model={model}
        scene={scene}
        facts={facts}
        percent={percent}
        legend={legend}
        onLegend={() => { setLegend((v) => !v); }}
        onOverview={(section) => {
          onClear();
          setOverview({ section });
        }}
        onZoom={(f) => { canvas.current?.zoomBy(f); }}
        onFit={() => { canvas.current?.fit(); }}
      />
      <p className="sr-only" aria-live="polite">
        {part !== null && p.steps !== null ? `${part.label} selected, ${plural(p.steps.steps.length, "step")}` : ""}
      </p>
    </div>
  );
}

/** ownerOf is the component whose folder holds a database's schema: its
 * answer lists the tables. */
export function ownerOf(model: PartsModel, part: Part): string | null {
  if (part.of.type === "component" || part.of.type === "folder") return part.end;
  if (part.of.type !== "database") return null;
  const set = part.of.database.set;
  let best: Part | null = null;
  for (const x of model.parts) {
    if ((x.of.type !== "component" && x.of.type !== "folder") || x.repository !== part.repository) continue;
    const dir = x.of.component.directory;
    if (dir !== "." && set !== dir && !set.startsWith(`${dir}/`)) continue;
    if (best === null || dir.length > (best.of.type === "component" || best.of.type === "folder" ? best.of.component.directory.length : 0)) best = x;
  }
  return best?.end ?? null;
}

function drawerDetail(model: PartsModel, part: Part, detail: (end: string) => DetailState): DetailState {
  const owner = ownerOf(model, part);
  if (owner === null) return { kind: "failed", error: "no component holds its schema" };
  const d = detail(owner);
  if (part.of.type !== "database" || d.kind !== "ok") return d;
  const set = part.of.database.set;
  return { kind: "ok", data: { ...d.data, files: [], external_packages: [], routes: [], calls: [], commands: [], procedures: [], tables: d.data.tables.filter((t) => t.attributes.set === set) } };
}
