// The architecture map's canvas (T026 AG-C1): React Flow draws the cards
// and lines at ELK's positions (AG2, ADR 0046). This module is the lazy
// chunk: it alone imports @xyflow/react, so the section's entry chunk
// stays small, and its layout runs in the page's ELK worker.
//
// AG-C2: a chain drawn in place arrives as the model of chain.ts
// (buildChainMap): the crossed cards opened to their members, nested for
// ELK, which lays out across the hierarchy in the same single run (the
// other cards are laid out again too; pinning them is a follow-up).

import "@xyflow/react/dist/style.css";
import "@/sections/api/flow/flow.css";

import { getViewportForBounds, MiniMap, ReactFlow, ReactFlowProvider, useReactFlow, useReactFlowStoreApi, useViewportStore, type Node } from "@xyflow/react";
import { Maximize, Minus, Plus, TriangleAlert } from "lucide-react";
import { useCallback, useEffect, useEffectEvent, useMemo, useRef, useState, type ReactNode, type RefObject } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import { useLabelStyle } from "@/hooks/useLabels";
import { label } from "@/lib/labels";
import { pageElk } from "@/sections/api/flow/elk";
import { MapCard, type CardNode } from "@/sections/architecture/Cards";
import { ElkTimeoutError } from "@/sections/api/flow/elk";
import { chooseLayout, mapBounds, type LayoutRunner, type View } from "@/sections/architecture/chooseLayout";
import { MIN_TEXT_PX } from "@/sections/architecture/large";
import { MapContext, type MapActions } from "@/sections/architecture/context";
import { Legend } from "@/sections/architecture/Legend";
import { elkGraph, type Placed } from "@/sections/architecture/layout";
import { MapLine, RAISED_LINE_Z, chainLineText, type LineEdge } from "@/sections/architecture/Line";
import { MINIMAP_CARDS, type MapEdge, type MapModel } from "@/sections/architecture/model";

export type { LayoutRunner } from "@/sections/architecture/chooseLayout";

export interface MapViewProps {
  model: MapModel;
  actions: MapActions;
  /** Rows of the expanded component (null while loading or none). */
  expandedRows: number | null;
  elk?: LayoutRunner | undefined;
  /** Reports each layout's time in ms (the ELK timing gate). */
  onLayout?: ((ms: number) => void) | undefined;
  /** The closed libraries band's line, beside the legend. */
  libraries?: ReactNode;
}

const nodeTypes = { card: MapCard };
const FIT_PADDING = { top: "52px", left: "24px", right: "24px", bottom: "56px" } as const;
/** The room FIT_PADDING takes. */
const PADDING = { width: 48, height: 108 };
const edgeTypes = { line: MapLine };

type LayoutState = { kind: "loading" } | { kind: "ok"; placed: Placed; key: string } | { kind: "failed"; error: string; key: string };

/** failureText says in plain words why no map is drawn; the layout
 * library's own message means nothing to a reader. */
export function failureText(err: unknown): string {
  if (err instanceof ElkTimeoutError) return "The layout stopped after 10 s. Reduce the components or links with the filters, or retry.";
  return "The layout failed for these components and links. Reduce them with the filters, or retry.";
}

function useMapLayout(model: MapModel, expandedRows: number | null, runner: LayoutRunner, onLayout: ((ms: number) => void) | undefined, canvas: RefObject<HTMLDivElement | null>) {
  const style = useLabelStyle();
  const familyText = (f: string) => label(style, "linkFamily", { family: f, row: "" }).text;
  const chainText = (e: MapEdge) => chainLineText(style, e).text;
  const graph = elkGraph(model, expandedRows, familyText);
  const key = JSON.stringify([graph, model.edges.filter((e) => e.type === "chain").map(chainText), model.nodes.filter((n) => n.type === "member" || n.type === "fold" || n.type === "loose" || n.type === "band" || n.type === "library").map((n) => n.id)]);
  const [state, setState] = useState<LayoutState>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const run = useEffectEvent(async () => {
    const t0 = performance.now();
    // Without a size (a test's document) the view of a 1440 x 900 window.
    const box = canvas.current;
    const view: View = box === null || box.clientWidth === 0 || box.clientHeight === 0 ? { width: 780, height: 687 } : { width: box.clientWidth - PADDING.width, height: box.clientHeight - PADDING.height };
    const placed = await chooseLayout(model, runner, view, expandedRows, familyText, chainText);
    onLayout?.(performance.now() - t0);
    return placed;
  });
  useEffect(() => {
    let live = true;
    run().then(
      (placed) => {
        if (live) setState({ kind: "ok", placed, key });
      },
      (err: unknown) => {
        if (live) setState({ kind: "failed", error: failureText(err), key });
      },
    );
    return () => {
      live = false;
    };
  }, [key, attempt]);
  // A layout of another graph stays on screen until the new one is ready,
  // so expanding never flashes an empty canvas; the stale one is never
  // drawn with the new model's cards (both come from the same key).
  return {
    state,
    stale: state.kind !== "loading" && state.key !== key,
    retry: () => {
      setAttempt((n) => n + 1);
    },
  };
}

const MIN_ZOOM = 0.2;

function Canvas({ model, actions, placed }: { model: MapModel; actions: MapActions; placed: Placed }) {
  const rf = useReactFlow<CardNode, LineEdge>();
  const nodes = useMemo(
    (): CardNode[] =>
      model.nodes.flatMap((n) => {
        const b = placed.boxes.get(n.id);
        if (b === undefined) return [];
        // An opened card lies under its chain lines, its members above them;
        // the band lies under its lines, its chips above them.
        const zIndex = n.type === "member" || n.type === "fold" || n.type === "library" || n.type === "more" || (n.type === "external" && n.block !== undefined) ? 2 : 0;
        return [{ id: n.id, type: "card" as const, position: { x: b.x, y: b.y }, width: b.width, height: b.height, data: { node: n, width: b.width, height: b.height, bandRows: n.type === "band" ? placed.bandRows : null, text: placed.text }, draggable: false, selectable: false, zIndex }];
      }),
    [model, placed],
  );
  const edges = useMemo(
    (): LineEdge[] =>
      model.edges.flatMap((e) => {
        const r = placed.routes.get(e.id);
        if (r === undefined) return [];
        return [{ id: e.id, source: e.source, target: e.target, type: "line" as const, data: { edge: e, points: r.points, chip: r.chip, text: placed.text }, selectable: false, zIndex: e.type === "chain" || e.type === "fold" || e.band !== undefined ? RAISED_LINE_Z : 0 }];
      }),
    [model, placed],
  );
  // The whole map fits between the Hidden note and the legend (T067: the
  // band's text sizes of the design record assume this room).
  // fitView knows the cards only: a line and its chip beside the outermost
  // card would be cut, so the box around all of them is fitted.
  const { viewportStore } = useReactFlowStoreApi();
  const fit = useCallback(() => {
    const { width, height } = viewportStore.getState();
    if (width === 0 || height === 0) void rf.fitView({ padding: FIT_PADDING, maxZoom: 1, duration: 0 });
    else {
      const b = mapBounds(placed);
      const v = getViewportForBounds(b, width, height, MIN_ZOOM, 1, FIT_PADDING);
      // A large map with its libraries open stays readable: the band stands
      // at the bottom and the cards above it may reach outside.
      const least = placed.text === null || placed.bandRows === null ? 0 : MIN_TEXT_PX / placed.text.small;
      if (v.zoom < least) void rf.setViewport({ zoom: least, x: Math.max(24 - b.x * least, (width - b.width * least) / 2 - b.x * least), y: height - 56 - (b.y + b.height) * least });
      else void rf.setViewport(v);
    }
  }, [rf, viewportStore, placed]);
  // Fit on every new layout (first view, expand, a toggle): the expanded
  // card when there is one (its rows stay readable), else the whole map.
  const expandedId = model.nodes.find((n) => n.type === "component" && n.expanded)?.id ?? null;
  // A chain fits its opened cards and folds (the rest stays dimmed around).
  const chainIds = model.nodes.filter((n) => n.type === "container" || (n.type === "fold" && n.parent === null)).map((n) => n.id).join("\n");
  // A bare number would be pixels since React Flow 13: "10%" is the
  // fraction the old padding 0.25 gave (0.25 / (2 * 1.25)).
  useEffect(() => {
    const f = requestAnimationFrame(() => {
      if (chainIds !== "") void rf.fitView({ nodes: chainIds.split("\n").map((id) => ({ id })), padding: { top: "96px", left: "24px", right: "24px", bottom: "56px" }, maxZoom: 1, duration: 0 });
      else if (expandedId !== null) void rf.fitView({ nodes: [{ id: expandedId }], padding: "10%", maxZoom: 1, duration: 0 });
      else fit();
    });
    return () => {
      cancelAnimationFrame(f);
    };
  }, [placed, rf, fit, expandedId, chainIds]);
  // A large map shows its overview only while a part of it is outside.
  const bounds = useMemo(() => mapBounds(placed), [placed]);
  const outside = useViewportStore((s) => {
    const [x, y, zoom] = s.transform;
    return bounds.x * zoom + x < -1 || bounds.y * zoom + y < -1 || (bounds.x + bounds.width) * zoom + x > s.width + 1 || (bounds.y + bounds.height) * zoom + y > s.height + 1;
  });
  const btn = "grid size-8 place-items-center rounded-md border bg-card text-muted-foreground shadow-xs hover:bg-accent outline-none focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-4";
  return (
    <>
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        edgeTypes={edgeTypes}
        minZoom={MIN_ZOOM}
        maxZoom={2}
        nodesDraggable={false}
        nodesConnectable={false}
        nodesFocusable={false}
        edgesFocusable={false}
        elementsSelectable={false}
        deleteKeyCode={null}
        selectionKeyCode={null}
        multiSelectionKeyCode={null}
        zoomActivationKeyCode={null}
        panActivationKeyCode={null}
        disableKeyboardA11y
        onlyRenderVisibleElements={false}
        attributionPosition="bottom-left"
        onPaneClick={() => {
          actions.clear();
        }}
        onEdgeClick={(_, e) => {
          if (e.type === "line" && e.data?.edge.type === "link") actions.selectEdge(e.id);
        }}
      >
        {model.cards > MINIMAP_CARDS && (placed.text === null || outside) && (
          <MiniMap
            pannable
            zoomable
            position="bottom-right"
            ariaLabel="Overview of the whole map"
            nodeClassName={(n: Node) => (n.id === actions.selectedNode ? "gv-mm-focus" : "")}
            nodeStrokeWidth={0}
            nodeBorderRadius={3}
            style={{ width: 168, height: 112, right: 52, bottom: 8, margin: 0 }}
          />
        )}
      </ReactFlow>
      <div className="absolute right-3 bottom-3 z-[5] grid gap-1.5" data-testid="map-controls">
        <button type="button" className={btn} aria-label="Zoom in" title="Zoom in" onClick={() => void rf.zoomIn({ duration: 0 })}>
          <Plus aria-hidden="true" />
        </button>
        <button type="button" className={btn} aria-label="Zoom out" title="Zoom out" onClick={() => void rf.zoomOut({ duration: 0 })}>
          <Minus aria-hidden="true" />
        </button>
        <button type="button" className={btn} aria-label="Fit the map" title="Fit the map" onClick={fit}>
          <Maximize aria-hidden="true" />
        </button>
      </div>
    </>
  );
}

/** MapView is the lazy chunk's component: layout, then the canvas. */
export default function MapView({ model, actions, expandedRows, elk, onLayout, libraries = null }: MapViewProps) {
  const canvas = useRef<HTMLDivElement>(null);
  const runner = elk ?? pageElk();
  const { state, stale, retry } = useMapLayout(model, expandedRows, runner, onLayout, canvas);
  return (
    <MapContext.Provider value={actions}>
      <div ref={canvas} className="gv-flow gv-arch gv-flow-canvas relative h-full min-h-0 w-full" data-testid="arch-map" data-cards={model.cards} data-layout={state.kind}>
        {state.kind === "loading" && (
          <div className="grid h-full place-items-center" aria-label="Laying out the map">
            <Skeleton className="h-40 w-72" />
          </div>
        )}
        {state.kind === "failed" && !stale && (
          <div className="grid h-full place-items-center p-6 text-sm">
            <div className="max-w-md rounded-lg border bg-card p-4">
              <div className="flex items-center gap-2 font-medium text-unmatched">
                <TriangleAlert aria-hidden="true" className="size-4" /> The map could not be laid out
              </div>
              <p className="mt-1 text-muted-foreground">{state.error}</p>
              <button type="button" className="mt-2 font-medium text-brand-text underline" onClick={retry}>
                Retry
              </button>
              <p className="mt-1 text-xs text-muted-foreground">The Links tab lists every link without a layout.</p>
            </div>
          </div>
        )}
        {state.kind === "ok" && (
          <ReactFlowProvider>
            <Canvas model={model} actions={actions} placed={state.placed} />
          </ReactFlowProvider>
        )}
        <Legend>{libraries}</Legend>
      </div>
    </MapContext.Provider>
  );
}
