// The canvas of the layered map: React draws the boxes once per scene, and
// paint() places them for a zoom and a position without another render, so
// zooming and dragging stay smooth on a large map. Mouse and keyboard only.
//
// Nothing moves on hover or selection: a selection changes colours, opacity,
// the step number at a card's corner and the numbers of the entries, whose
// room is kept free. Opening a part in place moves only what is below it.

import { ChevronRight, CircleDashed, CornerLeftUp, History, KeyRound, Lock, Maximize2, Minimize2, UserPen } from "lucide-react";
import { memo, useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from "react";

import { formatCount } from "@/lib/count";
import { cn } from "@/lib/utils";
import { MARK, RoleIcon } from "@/sections/architecture/layers/icons";
import { MapTip } from "@/sections/architecture/layers/MapTip";
import { cardLook, clamp, COUNTS_FROM, fitName, placeCounts, screenPath, arrowPath, textSize, type View } from "@/sections/architecture/layers/paint";
import { compact, plural, type PartsModel } from "@/sections/architecture/layers/parts";
import { GUTTER, marksText, MAX_ZOOM, MIN_ZOOM, type Box, type Fit, type Line, type Scene } from "@/sections/architecture/layers/scene";
import type { PartSteps } from "@/sections/architecture/layers/steps";
import { setMapFonts, textWidth } from "@/sections/architecture/layers/text";
import { lineTip } from "@/sections/architecture/layers/words";

/** Lit is what a selection leaves undimmed; null: nothing is selected. */
export interface Lit {
  parts: ReadonlySet<string>;
  links: ReadonlySet<string>;
  /** The links at the selected part itself, drawn stronger. */
  own: ReadonlySet<string>;
  /** The parts of a repository that is pointed at in the list. */
  framed: ReadonlySet<string>;
}

export interface CanvasHandle {
  zoomBy: (factor: number) => void;
  fit: () => void;
  /** Moves the map only when the part is outside the view. */
  reveal: (id: string) => void;
}

export interface LayerCanvasProps {
  model: PartsModel;
  scene: Scene;
  fit: Fit;
  lit: Lit | null;
  selected: string | null;
  selectedLine: string | null;
  steps: PartSteps | null;
  expanded: string | null;
  /** Pixels at the right that a panel covers. */
  covered: number;
  drawer: ReactNode;
  handle: Ref<CanvasHandle>;
  onSize: (size: { width: number; height: number }) => void;
  onZoom: (percent: number) => void;
  onSelect: (id: string) => void;
  onSelectLine: (id: string) => void;
  onOpen: (id: string | null) => void;
  onGroup: (id: string) => void;
  onClear: () => void;
}

interface CardKids {
  tile: HTMLElement;
  name: HTMLElement;
  nameText: HTMLElement;
  open: HTMLElement;
  sub: HTMLElement;
  chips: { el: HTMLElement; text: string }[];
  marks: { el: HTMLElement; number: HTMLElement; text: string; rest: boolean }[];
  inside: HTMLElement[];
}

const place = (e: HTMLElement, left: number, top: number, height: number, width?: number) => {
  e.style.left = `${String(left)}px`;
  e.style.top = `${String(top)}px`;
  e.style.height = e.style.lineHeight = `${String(height)}px`;
  e.style.width = width === undefined ? "" : `${String(width)}px`;
};
const show = (e: HTMLElement, on: boolean) => {
  e.classList.toggle("gvl-hid", !on);
};

function paintCard(kids: CardKids, box: Box, zoom: number) {
  const t = textSize(zoom);
  const w = box.w * zoom;
  const look = cardLook(zoom, box.w);
  const [r1, r2, r3, r4] = look.rows as [[number, number], [number, number], [number, number], [number, number]];
  const tile = r1[1] * 0.94;
  place(kids.tile, look.pad, look.pad, tile, tile);
  const nameRoom = w - 2 * look.pad - tile - 12 - t * 1.4;
  const name = fitName(box.part?.name ?? box.name, nameRoom - (box.guessed ? look.name * 0.85 + 5 : 0), look.name);
  kids.name.style.fontSize = `${String(name.size)}px`;
  if (kids.nameText.textContent !== name.text) kids.nameText.textContent = name.text;
  place(kids.name, look.pad + tile + 7, look.pad, r1[1], nameRoom);
  place(kids.open, w - look.pad - t * 1.5, look.pad, r1[1], t * 1.5);
  place(kids.sub, look.pad, r2[0], r2[1], w - 2 * look.pad);
  let x = look.pad;
  let room = true;
  for (const c of kids.chips) {
    const cw = textWidth(c.text, t * 0.97) + t * 0.95;
    place(c.el, x, r3[0], r3[1], cw);
    room = room && x + cw <= w - look.pad + 0.5;
    show(c.el, room);
    x += cw + 5;
  }
  const slot = (w - 2 * look.pad) / Math.max(4, kids.marks.length);
  kids.marks.forEach((m, i) => {
    place(m.el, look.pad + i * slot, r4[0], r4[1]);
    show(m.el, look.marks && (m.rest || zoom >= COUNTS_FROM));
    show(m.number, t * 1.05 + 3 + textWidth(m.text, t * 0.97) <= slot - 0.5);
  });
  kids.inside.forEach((e, i) => {
    if (look.inside === null) {
      show(e, false);
      return;
    }
    const top = look.inside.top + (i >> 1) * look.inside.line;
    place(e, look.pad + (i & 1) * (look.inside.width + 14), top, look.inside.line, look.inside.width);
    show(e, top + look.inside.line <= box.h * zoom - look.pad * 0.4);
  });
}

function kidsOf(e: HTMLElement): CardKids | null {
  const one = (sel: string) => e.querySelector<HTMLElement>(`:scope > ${sel}`);
  const all = (sel: string) => [...e.querySelectorAll<HTMLElement>(`:scope > ${sel}`)];
  const [tile, name, open, sub] = [one(".gvl-tile"), one(".gvl-nm"), one(".gvl-opn"), one(".gvl-sub")];
  const nameText = e.querySelector<HTMLElement>(":scope > .gvl-nm > span");
  if (tile === null || name === null || nameText === null || open === null || sub === null) return null;
  return {
    tile,
    name,
    nameText,
    open,
    sub,
    chips: all(".gvl-ct").map((el) => ({ el, text: el.textContent })),
    marks: all(".gvl-mk").map((el) => {
      const number = el.querySelector<HTMLElement>("span") ?? el;
      return { el, number, text: number.textContent, rest: el.dataset.rest === "true" };
    }),
    inside: all(".gvl-in"),
  };
}

export function LayerCanvas({ model, scene, fit, lit, selected, selectedLine, steps, expanded, covered, drawer, handle, onSize, onZoom, onSelect, onSelectLine, onOpen, onGroup, onClear }: LayerCanvasProps) {
  const root = useRef<HTMLDivElement>(null);
  const view = useRef<View>({ x: fit.x, y: fit.y, zoom: fit.zoom });
  const kids = useRef(new Map<string, { el: HTMLElement; box: Box; kids: CardKids | null }>());
  const mini = useRef<SVGSVGElement>(null);
  // The lines of a selection stay while a pointer rests on another part.
  const [hover, setHover] = useState<string | null>(null);
  const shownQuiet = useMemo(() => {
    const at = new Set<string>();
    for (const l of scene.quiet) {
      if (lit !== null ? lit.own.has(l.id) : hover !== null && (l.link.source === hover || l.link.target === hover)) at.add(l.id);
    }
    return at;
  }, [scene, lit, hover]);
  const lines = useMemo(() => [...scene.lines, ...scene.quiet.filter((l) => shownQuiet.has(l.id))], [scene, shownQuiet]);
  const atRest = useMemo(() => new Set(scene.lines.map((l) => l.id)), [scene]);
  const labels = useMemo(
    () =>
      lines
        .filter((l) => l.link.kind !== "dep")
        .map((l) => ({ line: l, text: formatCount(l.link.count), icons: Number(l.back) + Number(l.link.inferred !== null) + Number(l.link.yours) + Number(l.link.stale) + Number(l.link.login) + Number(l.link.tls), first: lit?.own.has(l.id) === true || lit?.links.has(l.id) === true })),
    [lines, lit],
  );

  const paint = useCallback(() => {
    const el = root.current;
    if (el === null) return;
    const v = view.current;
    const t = textSize(v.zoom);
    for (const layer of el.querySelectorAll<HTMLElement>(":scope > .gvl-layer")) layer.style.fontSize = `${String(t)}px`;
    for (const { el: e, box, kids: k } of kids.current.values()) {
      e.style.transform = `translate(${String(box.x * v.zoom + v.x)}px,${String(box.y * v.zoom + v.y)}px)`;
      e.style.width = `${String(box.w * v.zoom)}px`;
      e.style.height = `${String(box.h * v.zoom)}px`;
      if (k !== null) paintCard(k, box, v.zoom);
    }
    for (const b of scene.bands) {
      const e = el.querySelector<HTMLElement>(`[data-band="${b.id}"]`);
      if (e === null) continue;
      e.style.transform = `translate(${String(b.x * v.zoom + v.x)}px,${String(b.y * v.zoom + v.y)}px)`;
      e.style.width = `${String(b.w * v.zoom)}px`;
      e.style.height = `${String(b.h * v.zoom)}px`;
      const title = e.firstElementChild;
      if (title instanceof HTMLElement) title.style.width = `${String((GUTTER - 6) * v.zoom)}px`;
    }
    for (const g of el.querySelectorAll<SVGGElement>(".gvl-ln")) {
      const line = lines.find((l) => l.id === g.dataset.line);
      if (line === undefined) continue;
      const p = screenPath(line.points, v);
      const [path, arrow, hit, mark] = [...g.children];
      // A dotted line is drawn from its target, so that dots of lines that
      // share a way lie on each other.
      path?.setAttribute("d", line.link.kind === "dep" && !line.back ? screenPath([...line.points].reverse(), v).d : p.d);
      arrow?.setAttribute("d", arrowPath(p.end, p.before));
      hit?.setAttribute("d", p.d);
      mark?.setAttribute("transform", `translate(${String(p.end[0] + (p.end[0] === p.before[0] ? 9 : -14 * Math.sign(p.end[0] - p.before[0])))},${String(p.end[1] + (p.end[0] === p.before[0] ? -14 * Math.sign(p.end[1] - p.before[1]) : -9))})`);
    }
    // The numbers at rest keep their places; a selection adds the others.
    const rest = placeCounts(scene, labels.filter((l) => atRest.has(l.line.id)).map((l) => ({ ...l, first: false })), scene.lines, v);
    const places = placeCounts(scene, labels, lines, v, rest);
    const size = Math.max(11.5, t * 0.98);
    for (const c of el.querySelectorAll<HTMLElement>(".gvl-lc")) {
      const r = places.get(c.dataset.count ?? "");
      show(c, r !== undefined);
      if (r === undefined) continue;
      c.style.fontSize = `${String(size)}px`;
      c.style.transform = `translate(${String(r[0])}px,${String(r[1])}px)`;
      c.style.width = `${String(r[2])}px`;
      c.style.height = `${String(r[3])}px`;
    }
    const m = mini.current;
    if (m !== null) {
      const [w, h] = [el.clientWidth, el.clientHeight];
      const outside = v.x < -1 || v.y < -1 || v.x + scene.width * v.zoom > w + 1 || v.y + scene.height * v.zoom > h + 1;
      m.parentElement?.classList.toggle("gvl-gone", !outside || expanded !== null);
      const k = Math.min(156 / scene.width, 100 / scene.height);
      const at = m.querySelector(".gvl-vp");
      at?.setAttribute("x", String((168 - scene.width * k) / 2 - (v.x / v.zoom) * k));
      at?.setAttribute("y", String((112 - scene.height * k) / 2 - (v.y / v.zoom) * k));
      at?.setAttribute("width", String((w / v.zoom) * k));
      at?.setAttribute("height", String((h / v.zoom) * k));
    }
    onZoom(Math.round(v.zoom * 100));
  }, [atRest, scene, lines, labels, expanded, onZoom]);

  // The elements of this scene, then their places.
  useLayoutEffect(() => {
    const el = root.current;
    if (el === null) return;
    const style = getComputedStyle(el);
    setMapFonts(style.getPropertyValue("--sans") || style.fontFamily, style.getPropertyValue("--mono") || "monospace");
    kids.current.clear();
    for (const e of el.querySelectorAll<HTMLElement>("[data-box]")) {
      const box = scene.byId.get(e.dataset.box ?? "");
      if (box !== undefined) kids.current.set(box.id, { el: e, box, kids: box.type === "card" ? kidsOf(e) : null });
    }
    paint();
  });

  // A new fit (first view, another answer or window size) places the map.
  useLayoutEffect(() => {
    view.current = { x: fit.x, y: fit.y, zoom: fit.zoom };
    paint();
    // Only a new fit moves the map, not a new paint function.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fit]);

  // Text measured before the page's font was there is measured again.
  const [, setFonts] = useState(0);
  useEffect(() => {
    let live = true;
    // A test's document has no font set.
    void (document as { fonts?: { ready: Promise<unknown> } }).fonts?.ready.then(() => {
      if (live) setFonts((n) => n + 1);
    });
    return () => {
      live = false;
    };
  }, []);

  useEffect(() => {
    const el = root.current;
    if (el === null) return;
    const read = () => {
      onSize({ width: el.clientWidth, height: el.clientHeight });
    };
    read();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(read);
    ro.observe(el);
    return () => {
      ro.disconnect();
    };
  }, [onSize]);

  // The opened part comes into view: the map moves up only as far as needed.
  const opened = expanded;
  useLayoutEffect(() => {
    const el = root.current;
    const box = opened === null ? undefined : scene.byId.get(opened);
    const inside = scene.byId.get("drawer");
    if (el === null || box === undefined || inside === undefined) return;
    const v = view.current;
    const low = (inside.y + inside.h + 14) * v.zoom + v.y - el.clientHeight;
    if (low > 0) v.y -= Math.min(low, Math.max(0, (box.y - 14) * v.zoom + v.y));
    paint();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [opened]);

  const zoomAt = useCallback(
    (zoom: number, cx: number, cy: number) => {
      const v = view.current;
      const z = clamp(MIN_ZOOM, zoom, MAX_ZOOM);
      v.x = cx - ((cx - v.x) * z) / v.zoom;
      v.y = cy - ((cy - v.y) * z) / v.zoom;
      v.zoom = z;
      paint();
    },
    [paint],
  );
  useImperativeHandle(
    handle,
    () => ({
      zoomBy: (factor) => {
        const el = root.current;
        if (el !== null) zoomAt(view.current.zoom * factor, el.clientWidth / 2, el.clientHeight / 2);
      },
      fit: () => {
        view.current = { x: fit.x, y: fit.y, zoom: fit.zoom };
        paint();
      },
      reveal: (id) => {
        const el = root.current;
        const b = scene.byId.get(id);
        if (el === null || b === undefined) return;
        const v = view.current;
        const [x, y, w, h] = [b.x * v.zoom + v.x, b.y * v.zoom + v.y, b.w * v.zoom, b.h * v.zoom];
        const right = el.clientWidth - covered;
        if (x < 6 || x + w > right - 6) v.x += right / 2 - x - w / 2;
        if (y < 6 || y + h > el.clientHeight - 6) v.y += el.clientHeight / 2 - y - h / 2;
        paint();
      },
    }),
    [zoomAt, fit, paint, scene, covered],
  );

  // The wheel zooms at the pointer. The listener stops the page from
  // scrolling, which React's own passive listener can't.
  useEffect(() => {
    const el = root.current;
    if (el === null) return;
    const onWheel = (e: WheelEvent) => {
      if (e.target instanceof Element && e.target.closest(".gvl-drawer") !== null && !e.ctrlKey) return;
      e.preventDefault();
      const r = el.getBoundingClientRect();
      zoomAt(view.current.zoom * Math.exp(-e.deltaY * (e.deltaMode !== 0 ? 0.05 : 0.0016)), e.clientX - r.left, e.clientY - r.top);
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      el.removeEventListener("wheel", onWheel);
    };
  }, [zoomAt]);

  const drag = useRef<{ x: number; y: number; moved: number } | null>(null);
  const dragged = useRef(false);
  const cardKey = (e: KeyboardEvent, act: () => void) => {
    if (e.target !== e.currentTarget || (e.key !== "Enter" && e.key !== " ")) return;
    e.preventDefault();
    e.stopPropagation();
    act();
  };
  const own = selected !== null ? (steps?.numbers.get(selected)?.[0] ?? 0) : 0;
  const numberOf = (ids: readonly string[]): number | null => {
    if (steps === null) return null;
    const all = ids.flatMap((id) => steps.numbers.get(id) ?? []);
    return all.length === 0 ? null : all.reduce((a, b) => (Math.abs(b - own) < Math.abs(a - own) ? b : a));
  };
  const selectedName = selected !== null ? (model.byId.get(selected)?.label ?? "") : "";
  const k = Math.min(156 / scene.width, 100 / scene.height);
  const [ox, oy] = [(168 - scene.width * k) / 2, (112 - scene.height * k) / 2];

  const boxes = scene.boxes.map((b) => {
    if (b.type === "drawer") {
      return (
        <div key={b.id} data-box={b.id} className="gvl-drawer" onMouseDown={(e) => { e.stopPropagation(); }} onClick={(e) => { e.stopPropagation(); }}>
          {drawer}
        </div>
      );
    }
    const ids = b.part !== null ? [b.id] : b.members.map((p) => p.id);
    const on = lit === null || ids.some((id) => lit.parts.has(id));
    const framed = lit !== null && ids.some((id) => lit.framed.has(id));
    const step = numberOf(ids);
    if (b.type === "card") return <CardBox key={b.id} box={b} dim={!on} me={b.id === selected} framed={framed} step={step} opened={expanded === b.id} onSelect={onSelect} onOpen={onOpen} onHover={setHover} onKey={cardKey} />;
    let from = 0;
    let to = 0;
    if (selected !== null && b.id !== selected && on) {
      for (const l of model.links) {
        if (l.source === selected && ids.includes(l.target)) from += l.count;
        if (l.target === selected && ids.includes(l.source)) to += l.count;
      }
    }
    return <EntryBox key={b.id} box={b} dim={!on} me={b.id === selected} framed={framed} step={step} from={from} to={to} selectedName={selectedName} onSelect={b.type === "group" ? onGroup : onSelect} onHover={setHover} />;
  });

  return (
    <div
      ref={root}
      className="gvl-view"
      data-testid="layer-map"
      onMouseDown={(e) => {
        if (e.button === 0) drag.current = { x: e.clientX, y: e.clientY, moved: 0 };
      }}
      onMouseMove={(e) => {
        const d = drag.current;
        if (d === null || (e.buttons & 1) === 0) {
          drag.current = null;
          return;
        }
        const [dx, dy] = [e.clientX - d.x, e.clientY - d.y];
        d.moved += Math.abs(dx) + Math.abs(dy);
        d.x = e.clientX;
        d.y = e.clientY;
        view.current.x += dx;
        view.current.y += dy;
        if (d.moved > 3) paint();
      }}
      onMouseUp={() => {
        dragged.current = (drag.current?.moved ?? 0) > 5;
        drag.current = null;
      }}
      onClickCapture={(e) => {
        if (!dragged.current) return;
        dragged.current = false;
        e.stopPropagation();
        e.preventDefault();
      }}
      onClick={onClear}
    >
      <div className="gvl-layer gvl-bg">
        {scene.bands.map((b) => (
          <div key={b.id} className="gvl-band" data-band={b.id}>
            <div className="gvl-bt" data-tip={b.tip === "" ? undefined : b.tip}>
              <h3>{b.title}</h3> <span>{formatCount(b.count)}</span>
              {b.inferred && <CircleDashed aria-label="Roles inferred" className="gvl-ic gvl-guess ml-1 inline" />}
            </div>
          </div>
        ))}
      </div>
      <svg className="gvl-lines" aria-hidden="true">
        {lines.map((l) => (
          <LineShape key={l.id} line={l} model={model} dim={lit !== null && !lit.links.has(l.id)} hot={lit?.own.has(l.id) === true || l.id === selectedLine} hover={hover !== null && (l.link.source === hover || l.link.target === hover)} onSelect={onSelectLine} />
        ))}
      </svg>
      <div className="gvl-layer gvl-fg">
        {labels.map(({ line, text }) => (
          <LineCount key={line.id} line={line} text={text} model={model} dim={lit !== null && !lit.links.has(line.id)} hot={lit?.own.has(line.id) === true || line.id === selectedLine} onSelect={onSelectLine} />
        ))}
        {boxes}
      </div>
      <button
        type="button"
        className="gvl-mini"
        style={{ right: 12 + covered }}
        aria-label="Overview of the whole map"
        onMouseDown={(e) => { e.stopPropagation(); }}
        onClick={(e) => {
          e.stopPropagation();
          const el = root.current;
          if (el === null) return;
          const r = e.currentTarget.getBoundingClientRect();
          const v = view.current;
          v.x = el.clientWidth / 2 - ((e.clientX - r.left - ox) / k) * v.zoom;
          v.y = el.clientHeight / 2 - ((e.clientY - r.top - oy) / k) * v.zoom;
          paint();
        }}
      >
        <svg ref={mini} width="168" height="112" aria-hidden="true">
          {scene.boxes.map((b) => (
            <rect key={b.id} className={b.id === selected ? "gvl-me" : undefined} x={ox + b.x * k} y={oy + b.y * k} width={Math.max(3, b.w * k)} height={Math.max(2, b.h * k)} rx="1" />
          ))}
          <rect className="gvl-vp" />
        </svg>
      </button>
      <MapTip root={root} />
    </div>
  );
}

/** PLAIN_ROLES are what a layer says already: a card of the backend is a
 * server unless it says otherwise. The icon's tooltip has the word. */
const PLAIN_ROLES = new Set(["server", "database", "package", "external_system", "repository", "folder"]);

interface CardBoxProps {
  box: Box;
  dim: boolean;
  me: boolean;
  framed: boolean;
  step: number | null;
  opened: boolean;
  onSelect: (id: string) => void;
  onOpen: (id: string | null) => void;
  onHover: (id: string | null) => void;
  onKey: (e: KeyboardEvent, act: () => void) => void;
}

/** CardBox is a part as a card. Its texts are placed by paint(); how many
 * have room depends on the zoom. */
const CardBox = memo(function CardBox({ box, dim, me, framed, step, opened, onSelect, onOpen, onHover, onKey }: CardBoxProps) {
  const p = box.part;
  if (p === null) return null;
  const said = [PLAIN_ROLES.has(p.role) ? "" : p.roleLabel, p.label !== p.name ? p.label.slice(p.name.length + 3) : "", p.technology, p.where].filter((t) => t !== "");
  const second = said.length === 0 && box.mixed ? [p.roleLabel] : said;
  const canOpen = p.of.type === "component" || p.of.type === "folder" || p.of.type === "database";
  const role = p.of.type === "component" ? p.of.component.role : p.of.type === "service" ? p.of.service.role : null;
  return (
    <div
      data-box={box.id}
      data-role={p.role}
      role="button"
      tabIndex={0}
      aria-pressed={me}
      aria-label={[p.label, p.roleLabel, ...p.chips.slice(0, 2).map((c) => c.text)].join(", ")}
      className={cn("gvl-card", dim && "gvl-dim", me && "gvl-me", framed && "gvl-mine", p.of.type === "repository" && "gvl-other")}
      onClick={(e) => {
        e.stopPropagation();
        onSelect(box.id);
      }}
      onDoubleClick={(e) => {
        e.stopPropagation();
        if (canOpen && !opened) onOpen(box.id);
      }}
      onKeyDown={(e) => {
        onKey(e, () => { onSelect(box.id); });
      }}
      onMouseEnter={() => { onHover(box.id); }}
      onMouseLeave={() => { onHover(null); }}
      onFocus={() => { onHover(box.id); }}
      onBlur={() => { onHover(null); }}
    >
      <span className="gvl-tile" data-tip={role !== null ? [role.label, ...role.evidence, ...role.assumptions.map((a) => `Inferred: ${a.text}`)].join("\n") : p.roleLabel}>
        <RoleIcon role={p.role} />
      </span>
      <span className="gvl-nm" data-tip={p.tip}>
        <span>{p.name}</span>
        {box.guessed && <CircleDashed aria-label="Role inferred" className="gvl-ic gvl-guess" />}
      </span>
      <button
        type="button"
        className={cn("gvl-opn", !canOpen && "gvl-none")}
        tabIndex={canOpen ? 0 : -1}
        aria-label={opened ? `Collapse ${p.name}` : `Open ${p.name} in place`}
        data-tip={opened ? "Collapse" : "Open in place"}
        onClick={(e) => {
          e.stopPropagation();
          onOpen(opened ? null : box.id);
        }}
        onDoubleClick={(e) => { e.stopPropagation(); }}
      >
        {opened ? <Minimize2 aria-hidden="true" /> : <Maximize2 aria-hidden="true" />}
      </button>
      <span className="gvl-sub">
        {second.map((t, i) => (
          <span key={t}>
            {i > 0 && " · "}
            {t === p.where && p.of.type !== "folder" ? <code>{t}</code> : t}
          </span>
        ))}
      </span>
      {p.chips.map((c) => (
        <span key={c.text} className="gvl-ct" data-tip={c.tip === "" ? undefined : c.tip}>
          {c.text}
        </span>
      ))}
      {p.marks.map((m) => {
        const { Icon, turned } = MARK[m.kind];
        return (
          <span key={m.kind} className={cn("gvl-mk", turned === true && "gvl-turn")} data-rest={m.rest} data-mark={m.kind} data-tip={m.tip} aria-label={m.tip}>
            <Icon aria-hidden="true" />
            <span>{m.count === null ? "" : compact(m.count)}</span>
          </span>
        );
      })}
      {p.inside.map((i) => (
        <span key={i.name} className="gvl-in" aria-hidden="true">
          <code>{i.name}</code>
          <b>{formatCount(i.count)}</b>
        </span>
      ))}
      {step !== null && <i className="gvl-no">{step}</i>}
    </div>
  );
});

interface EntryBoxProps {
  box: Box;
  dim: boolean;
  me: boolean;
  framed: boolean;
  step: number | null;
  from: number;
  to: number;
  selectedName: string;
  onSelect: (id: string) => void;
  onHover: (id: string | null) => void;
}

/** EntryBox is a part as one line, or a group of them. */
const EntryBox = memo(function EntryBox({ box, dim, me, framed, step, from, to, selectedName, onSelect, onHover }: EntryBoxProps) {
  const p = box.part;
  const marks = marksText(from, to);
  const tip = [
    p !== null ? p.tip : `${plural(box.members.length, "component")}: ${box.members.slice(0, 6).map((x) => x.name).join(", ")}${box.members.length > 6 ? ", ..." : ""}`,
    p !== null && p.files > 0 ? plural(p.files, "file") : "",
    // A card shows these as icons.
    ...(p?.marks ?? []).filter((m) => m.rest).map((m) => (m.kind === "unlinked" ? `Calls not linked: ${m.tip}` : m.kind === "deploy" ? `Deployment: ${m.tip.split("\n").join(", ")}` : m.tip)),
    box.alone && p !== null ? "No stored link. A use that isn't resolved isn't counted." : "",
    from > 0 ? `${formatCount(from)} from ${selectedName}` : "",
    to > 0 ? `${formatCount(to)} to ${selectedName}` : "",
  ].filter((t) => t !== "");
  return (
    <button
      type="button"
      data-box={box.id}
      data-role={p?.role}
      data-tip={tip.join("\n")}
      aria-pressed={p !== null ? me : undefined}
      aria-expanded={p === null ? box.open : undefined}
      className={cn("gvl-entry", p === null && "gvl-group", box.open && "gvl-on", box.alone && "gvl-alone", dim && "gvl-dim", me && "gvl-me", framed && "gvl-mine")}
      onClick={(e) => {
        e.stopPropagation();
        onSelect(box.id);
      }}
      onMouseEnter={() => { if (p !== null) onHover(box.id); }}
      onMouseLeave={() => { onHover(null); }}
    >
      {p === null ? <ChevronRight aria-hidden="true" className="gvl-ic" /> : box.icon ? <RoleIcon role={p.role} /> : null}
      <b>{box.name}</b>
      {box.guessed && <CircleDashed aria-label={p === null ? "Some roles inferred" : "Role inferred"} className="gvl-ic gvl-guess" />}
      <span className={cn("gvl-n", marks !== "" && "gvl-hot")}>{marks !== "" ? marks : p === null ? String(box.members.length) : ""}</span>
      {step !== null && <i className="gvl-no">{step}</i>}
    </button>
  );
});

function LineShape({ line, model, dim, hot, hover, onSelect }: { line: Line; model: PartsModel; dim: boolean; hot: boolean; hover: boolean; onSelect: (id: string) => void }) {
  return (
    <g className={cn("gvl-ln", `gvl-k-${line.back ? "back" : line.link.kind}`, dim && "gvl-dim", (hot || hover) && "gvl-hot")} data-line={line.id} data-kind={line.link.kind}>
      <path className="gvl-p" />
      <path className="gvl-arrow" />
      <path
        className="gvl-hit"
        data-tip={lineTip(model, line.link, line.back)}
        onClick={(e) => {
          e.stopPropagation();
          onSelect(line.id);
        }}
      />
      {/* A dependency has no number that could carry the mark. */}
      {line.link.kind === "dep" && line.link.inferred !== null && <circle className="gvl-inf" r="4.5" />}
    </g>
  );
}

function LineCount({ line, text, model, dim, hot, onSelect }: { line: Line; text: string; model: PartsModel; dim: boolean; hot: boolean; onSelect: (id: string) => void }) {
  const l = line.link;
  const name = (id: string) => model.byId.get(id)?.label ?? id;
  return (
    <button
      type="button"
      className={cn("gvl-lc", `gvl-k-${line.back ? "back" : l.kind}`, dim && "gvl-dim", hot && "gvl-hot")}
      data-count={line.id}
      data-tip={lineTip(model, l, line.back)}
      aria-label={`${name(l.source)} to ${name(l.target)}: ${text}`}
      onClick={(e) => {
        e.stopPropagation();
        onSelect(line.id);
      }}
    >
      {line.back && <CornerLeftUp aria-hidden="true" />}
      <span>{text}</span>
      {l.login && <KeyRound aria-hidden="true" />}
      {l.tls && <Lock aria-hidden="true" />}
      {l.yours && <UserPen aria-hidden="true" className="gvl-am" />}
      {l.stale && <History aria-hidden="true" className="gvl-am" />}
      {l.inferred !== null && <CircleDashed aria-hidden="true" className="gvl-am" />}
    </button>
  );
}
