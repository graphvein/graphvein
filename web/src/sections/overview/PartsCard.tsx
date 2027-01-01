// The Overview's "Parts": what the architecture map shows, in the order and
// with the words, names and icons of its layers (ADR 0156). Four parts or
// fewer stand as rows with their counts; more by layer, with their names only.
// Packages, external systems, native modules and tooling are numbers: the map
// has their names.

import { CircleDashed } from "lucide-react";
import { Fragment } from "react";

import type { ArchitectureResponse, Component } from "@/api/architecture";
import type { RequestResult } from "@/hooks/useApiRequest";
import { formatCount } from "@/lib/count";
import { callChips, ipcCommands, type CountChip } from "@/sections/architecture/countWords";
import { RoleIcon } from "@/sections/architecture/layers/icons";
import { buildParts, plural, type MapLink, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import { planLayers } from "@/sections/architecture/layers/rules";
import { lineTip, linkWord } from "@/sections/architecture/layers/words";
import { DEFAULT_SHOW } from "@/sections/architecture/model";
import { Card, Chip, More, Pending } from "@/sections/overview/cards";

/** ROWS_MAX is how many parts are listed as rows with their counts. */
export const ROWS_MAX = 4;
/** NAMES_MAX caps the names of a layer; the map has the rest. */
export const NAMES_MAX = 8;
/** LINKS_MAX caps the links: one of each kind first, then the largest. */
export const LINKS_MAX = 5;

/** NAMED are the layers whose parts are listed by name. */
const NAMED = new Set(["apps", "client_packages", "backend", "repositories", "data", "cli_infrastructure"]);
/** PROGRAMS are the layers whose parts stand as rows while they are few. */
const PROGRAMS = new Set(["apps", "client_packages", "backend", "cli_infrastructure"]);

const INFERRED_ROLE = "Role inferred";

/** componentChips are a component row's counts; zero counts other than
 * files are left out (a zero is served, but says nothing about the part).
 * The client calls through wrappers follow the client calls, so the rows
 * add up to the Interfaces card's client calls (T096 B). */
export function componentChips(c: Component): CountChip[] {
  const out: CountChip[] = [];
  if (c.counts.routes > 0) out.push({ text: plural(c.counts.routes, "route") });
  if (c.counts.ipc_commands > 0) out.push({ text: ipcCommands(c.counts) });
  if (c.counts.rpc_procedures > 0) out.push({ text: plural(c.counts.rpc_procedures, "procedure") });
  out.push(...callChips(c.counts, false));
  if (c.counts.tables > 0) out.push({ text: plural(c.counts.tables, "table") });
  out.push({ text: plural(c.counts.files, "file") });
  return out;
}

/** mainLinks are the links of the map to name: the largest of each kind in the
 * map's order, then the largest of the others. Declared dependencies and calls
 * to external systems are left to the map. */
export function mainLinks(m: PartsModel): MapLink[] {
  const links = m.links.filter((l) => l.kind !== "dep" && l.external === null && l.count > 0).sort((a, b) => b.count - a.count || a.id.localeCompare(b.id));
  const first = new Map<string, MapLink>();
  for (const l of links) if (!first.has(linkWord(l))) first.set(linkWord(l), l);
  const order = ["HTTP", "RPC", "IPC", "Database", "Calls"];
  const rank = (l: MapLink) => order.findIndex((w) => linkWord(l).endsWith(w));
  const chosen = new Set(first.values());
  // The other direction of a link that is named already says little.
  const named = new Set([...chosen].map((l) => l.link));
  for (const l of links) {
    if (chosen.size >= 3 || named.has(l.link)) continue;
    chosen.add(l);
    named.add(l.link);
  }
  return [...chosen].sort((a, b) => rank(a) - rank(b) || b.count - a.count).slice(0, LINKS_MAX);
}

function Inferred({ text, className }: { text: string; className: string }) {
  return (
    <span title={text} className="inline-flex flex-none">
      <CircleDashed aria-label={text} className={`size-3 ${className}`} />
    </span>
  );
}

function PartRow({ part, c }: { part: Part; c: Component }) {
  const dir = c.directory === "." || c.directory === "" ? "./" : `${c.directory}/`;
  return (
    <li className="flex items-center gap-3 border-b py-2.5 first:pt-0 last:border-b-0" data-testid="overview-component">
      <span className="grid size-8 flex-none place-items-center rounded-md bg-brand-soft text-brand-text">
        <RoleIcon role={part.role} className="size-4" />
      </span>
      {/* The name keeps room for a package path; the chips wrap first (T096 B: a wrapper chip at 1280 px). */}
      <div className="min-w-[min(14rem,40%)] flex-1">
        <div className="flex flex-wrap items-baseline gap-x-2" title={part.tip}>
          <b className="font-semibold break-all">{part.label}</b>
          <span className="text-xs text-muted-foreground">{part.roleLabel}</span>
          {part.roleAssumed && <Inferred text={INFERRED_ROLE} className="text-muted-foreground" />}
        </div>
        <div className="truncate font-mono text-xs text-muted-foreground">{[dir, ...c.manifests.map((m) => m.file.split("/").pop() ?? m.file)].join(" · ")}</div>
      </div>
      <div className="flex flex-wrap justify-end gap-1.5">
        {componentChips(c).map((t) => (
          <Chip key={t.text} title={t.title}>
            {t.text}
          </Chip>
        ))}
      </div>
    </li>
  );
}

interface Layer {
  id: string;
  title: string;
  tip: string;
  parts: Part[];
}

function LayerRow({ layer }: { layer: Layer }) {
  const all = layer.parts.every((p) => p.roleAssumed);
  const more = layer.parts.length - NAMES_MAX;
  const listed = more > 1 ? layer.parts.slice(0, NAMES_MAX) : layer.parts;
  return (
    <>
      <dt className="flex items-center gap-1.5 pt-1 text-muted-foreground" title={layer.tip === "" ? undefined : layer.tip}>
        {layer.title} <span className="tabular-nums">{formatCount(layer.parts.length)}</span>
        {all && <Inferred text="Every role here is inferred" className="text-muted-foreground" />}
      </dt>
      <dd className="m-0 flex min-w-0 flex-wrap gap-1.5">
        {listed.map((p) => (
          <span key={p.id} title={[p.tip === "" ? p.place : p.tip, p.files > 0 ? plural(p.files, "file") : ""].filter((t) => t !== "").join("\n")} data-testid="overview-component" className="inline-flex h-7 max-w-full items-center gap-1.5 rounded-md border px-2">
            <RoleIcon role={p.role} className="size-3.5 flex-none text-muted-foreground" />
            <b className="truncate font-medium">{p.label}</b>
            {p.roleAssumed && !all && <Inferred text={INFERRED_ROLE} className="text-muted-foreground opacity-70" />}
          </span>
        ))}
        {more > 1 && <span className="inline-flex h-7 items-center px-1 text-muted-foreground">+ {formatCount(more)}</span>}
      </dd>
    </>
  );
}

/** PartsCard names the parts of the map and its main links
 * (/architecture). */
export function PartsCard({ request }: { request: RequestResult<ArchitectureResponse> }) {
  if (request.state.kind !== "ok") {
    return (
      <Card title="Parts" testId="overview-parts">
        <Pending request={request} what="The parts" />
      </Card>
    );
  }
  const r = request.state.data;
  const m = buildParts({ ...r, folders: null }, DEFAULT_SHOW);
  const layers: Layer[] = planLayers(m, true).layers.flatMap((l) => {
    const ids = [...l.rows.flat().map((c) => c.id), ...l.aside, ...l.below];
    const own = { id: l.id, title: l.title, tip: l.tip, parts: ids.flatMap((id) => m.byId.get(id) ?? []) };
    return l.pair === null ? [own] : [own, { id: "external", title: l.pair.title, tip: "", parts: l.pair.ids.flatMap((id) => m.byId.get(id) ?? []) }];
  });
  const components = m.parts.filter((p) => p.of.type === "component");
  const programs = layers.filter((l) => PROGRAMS.has(l.id)).flatMap((l) => l.parts);
  const candidates = programs.length > 0 ? programs : components;
  const rows = candidates.length <= ROWS_MAX ? candidates : [];
  const left = layers.map((l) => ({ ...l, parts: l.parts.filter((p) => !rows.includes(p)) })).filter((l) => l.parts.length > 0);
  const named = left.filter((l) => NAMED.has(l.id));
  const counted = left.filter((l) => !NAMED.has(l.id));
  const links = mainLinks(m);
  const hiddenBy = (why: (c: Component) => boolean) => r.components.filter((c) => c.visibility === "hidden" && why(c)).length;
  const hidden = [
    { word: "tests", n: hiddenBy((c) => c.hidden_by === "tests") },
    { word: "docs", n: hiddenBy((c) => c.hidden_by === "docs") },
    { word: "configured", n: hiddenBy((c) => c.hidden_by !== "tests" && c.hidden_by !== "docs") },
  ].filter((x) => x.n > 0);
  return (
    <Card title="Parts" sub={[plural(components.length, "component"), ...(r.links.length > 0 ? [plural(r.links.length, "link")] : [])].join(" · ")} testId="overview-parts">
      {components.length === 0 && <p className="m-0 text-muted-foreground">No component on the map.</p>}
      {rows.length > 0 && (
        <ul className="m-0 grid list-none p-0">
          {rows.map((p) => (p.of.type === "component" ? <PartRow key={p.id} part={p} c={p.of.component} /> : null))}
        </ul>
      )}
      {named.length > 0 && (
        <dl className="m-0 grid grid-cols-[minmax(7.5rem,auto)_minmax(0,1fr)] gap-x-4 gap-y-2" data-testid="overview-layers">
          {named.map((l) => (
            <Fragment key={l.id}>
              <LayerRow layer={l} />
            </Fragment>
          ))}
        </dl>
      )}
      {counted.length > 0 && (
        <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground" data-testid="overview-counted">
          {counted.map((l) => (
            <span key={l.id} className="inline-flex items-center gap-1.5">
              {l.title} <b className="font-medium text-foreground tabular-nums">{formatCount(l.parts.length)}</b>
              {l.parts.some((p) => p.roleAssumed) && <Inferred text={`Inferred roles: ${formatCount(l.parts.filter((p) => p.roleAssumed).length)} of ${formatCount(l.parts.length)}`} className="text-muted-foreground opacity-70" />}
            </span>
          ))}
        </p>
      )}
      {links.length > 0 && (
        <ul className="m-0 grid list-none grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 border-t p-0 pt-2.5" data-testid="overview-links">
          {links.map((l) => (
            <li key={l.id} className="col-span-2 grid grid-cols-subgrid items-baseline" title={lineTip(m, l, false)}>
              <span className="text-muted-foreground">{linkWord(l)}</span>
              <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
                <b className="font-medium">
                  {m.byId.get(l.source)?.label ?? l.source} → {m.byId.get(l.target)?.label ?? l.target}
                </b>
                <span className="text-muted-foreground tabular-nums">{formatCount(l.count)}</span>
                {l.inferred !== null && <CircleDashed aria-label="Inferred" className="size-3 self-center text-dynamic" />}
              </span>
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 text-muted-foreground">
        <span data-testid="overview-hidden">{hidden.length > 0 ? `Hidden on the map: ${hidden.map((x) => `${x.word} ${plural(x.n, "component")}`).join(" · ")}` : ""}</span>
        <More href="#/architecture">Open the map</More>
      </div>
    </Card>
  );
}
