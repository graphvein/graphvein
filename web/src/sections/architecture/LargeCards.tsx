// The cards of a large map (large.ts) while the reader has not zoomed in:
// names, kinds and one fact in text sized for the screen, external systems
// in blocks, and the headings over the cards without a line.

import { Handle, Position } from "@xyflow/react";
import { Globe } from "lucide-react";
import type { ReactNode } from "react";

import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { useMapActions } from "@/sections/architecture/context";
import { Frame } from "@/sections/architecture/Frame";
import { inferredOnly } from "@/sections/architecture/kindText";
import { nameLines, type Detail, type ExtBlock, type Loose, type MapText } from "@/sections/architecture/large";
import { BAND_TEXT, largeTexts } from "@/sections/architecture/layout";
import { databaseTitle, type MapNode } from "@/sections/architecture/model";

const line = (size: number) => ({ fontSize: size, lineHeight: `${String(size + 6)}px` });

/** LargeCard is a card while the map is small: its name, its kind and one
 * fact. A text too small to read is left out, not shrunk. */
export function LargeCard({ node, text, detail, width, dim, selected }: { node: Extract<MapNode, { type: "component" | "database" | "repository" }>; text: MapText; detail: Detail; width: number; dim: boolean; selected: boolean }) {
  const a = useMapActions();
  const t = largeTexts(node);
  if (t === null) return null;
  const dashed = node.type === "repository" || (node.type === "component" && inferredOnly(node.component));
  const full = node.type === "component" ? node.component.name : node.type === "database" ? databaseTitle(node.database) : node.member.repository;
  const what = node.type === "component" ? "Component" : node.type === "database" ? "Database" : "Other repository";
  return (
    <Frame id={node.id} name={`${what} ${full}`} dim={dim} selected={selected} dashed={dashed} muted={node.type === "repository"} onSelect={() => { a.selectNode(node.id); }}>
      <div title={[full, ...t.small].join("\n")} data-large-card={detail}>
        <div className="font-semibold" style={{ fontSize: text.name, lineHeight: `${String(text.name + 3)}px` }} data-map-text="name">
          {nameLines(t.name, width, text).map((l) => (
            <span key={l} className="block truncate">
              {l}
            </span>
          ))}
        </div>
        {detail !== "names" &&
          t.small.map((l, i) => (
            <div key={l} className={cn("truncate", i < t.small.length - 1 && "text-muted-foreground")} style={line(text.small)} data-map-text="small">
              {l}
            </div>
          ))}
      </div>
    </Frame>
  );
}

/** ExternalRow is one external system of a block; its calls are counted
 * once the reader zooms in. */
export function ExternalRow({ node, text, detail, dim, selected }: { node: Extract<MapNode, { type: "external" }>; text: MapText; detail: Detail; dim: boolean; selected: boolean }) {
  const a = useMapActions();
  const x = node.system;
  const calls = `${formatCount(x.calls)} ${x.calls === 1 ? "call" : "calls"}`;
  return (
    <button
      type="button"
      aria-pressed={selected}
      aria-label={`External system ${x.host}`}
      title={`${x.host} · ${calls}${x.inferred > 0 ? `, ${formatCount(x.inferred)} inferred` : ""}${x.declared > 0 ? `, ${formatCount(x.declared)} declared by you` : ""}`}
      data-arch-card={node.id}
      data-dim={dim ? "true" : undefined}
      className={cn(
        "flex h-full w-full items-center gap-2 rounded-md border bg-card px-2.5 text-left outline-none hover:border-brand focus-visible:ring-2 focus-visible:ring-ring",
        x.facts === 0 && "border-dashed border-never-bar",
        selected && "border-brand bg-brand text-brand-foreground ring-2 ring-brand/40",
        dim && "opacity-35",
      )}
      onClick={(e) => {
        e.stopPropagation();
        a.selectNode(node.id);
      }}
    >
      {node.alone === true && <Globe aria-hidden="true" className={cn("flex-none", !selected && "text-muted-foreground")} style={{ width: text.small * 0.8, height: text.small * 0.8 }} />}
      <span className="min-w-0 flex-1 truncate font-medium" style={{ fontSize: detail === "full" ? 14 : text.small }} data-map-text="host">
        {x.host}
      </span>
      {detail === "full" && <span className={cn("text-xs tabular-nums", selected ? "text-brand-foreground/80" : "text-muted-foreground")}>{calls}</span>}
    </button>
  );
}

/** ExtBlockCard frames the external systems one set of components calls;
 * a block of one is its row alone. */
export function ExtBlockCard({ node, text, detail, dim }: { node: ExtBlock; text: MapText; detail: Detail; dim: boolean }) {
  const ends = (
    <>
      <Handle type="target" position={Position.Top} isConnectable={false} />
      <Handle type="source" position={Position.Bottom} isConnectable={false} />
    </>
  );
  if (node.members.length === 1) return ends;
  return (
    <div className={cn("h-full w-full rounded-[10px] border bg-muted/60", dim && "opacity-45")} data-ext-block={node.id}>
      {detail !== "names" && (
        <div className="flex items-center gap-2 px-3 pt-1.5 text-muted-foreground" style={line(detail === "full" ? 14 : text.small)} data-map-text="small">
          <Globe aria-hidden="true" className="flex-none" style={{ width: text.small * 0.8, height: text.small * 0.8 }} />
          <span className="truncate">External systems · {formatCount(node.members.length)}</span>
        </div>
      )}
      {ends}
    </div>
  );
}

/** LooseGroup is the heading over cards without a line. */
export function LooseGroup({ node, text, detail }: { node: Loose; text: MapText; detail: Detail }) {
  if (detail === "names") return null;
  return (
    <div className="truncate font-medium text-muted-foreground" style={line(detail === "full" ? 14 : text.small)} data-loose={node.id} data-map-text="small">
      {node.title}
    </div>
  );
}

/** Scaled draws a part of the libraries band at a large map's text size:
 * the layout scaled its box by the same factor. */
export function Scaled({ text, width, height, children }: { text: MapText | null; width: number; height: number; children: ReactNode }) {
  if (text === null) return children;
  const k = text.small / BAND_TEXT;
  return <div style={{ width: width / k, height: height / k, transform: `scale(${String(k)})`, transformOrigin: "0 0" }}>{children}</div>;
}
