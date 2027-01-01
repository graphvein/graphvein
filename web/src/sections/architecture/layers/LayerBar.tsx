// The bar below the layered map: the kinds of links with their numbers (the
// legend at rest), what is inferred, what is not drawn or not read, and the
// zoom. What holds for every link of a kind is said here once and not on the
// lines. The whole legend opens above it.

import { ChevronRight, CircleDashed, EyeOff, History, KeyRound, Lock, Maximize, Minus, Plus, Unlink, UserPen } from "lucide-react";
import type { ReactNode } from "react";

import { Tip } from "@/components/markers/Markers";
import { TooltipProvider } from "@/components/ui/tooltip";
import { formatCount } from "@/lib/count";
import { AgentBubble } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { MARK } from "@/sections/architecture/layers/icons";
import { linkAssumptions, plural, type LineKind, type MapLink, type MarkKind, type Part, type PartsModel } from "@/sections/architecture/layers/parts";
import type { Scene } from "@/sections/architecture/layers/scene";
import { INFERRED, ipcWord, KIND_WORDS, netWords } from "@/sections/architecture/layers/words";

export interface BarFacts {
  unlinked: number;
  /** What else has no link, one line each. */
  unresolved: string[];
  notRead: string[];
  notIndexed: string[];
  older: string[];
  /** Components whose role an older index cannot tell. */
  rolesUnread: number;
}

export interface LayerBarProps {
  model: PartsModel;
  scene: Scene;
  facts: BarFacts;
  percent: number;
  legend: boolean;
  onLegend: () => void;
  /** Opens the panel with everything about the map, at a section. */
  onOverview: (section: string | null) => void;
  onZoom: (factor: number) => void;
  onFit: () => void;
}

const Sample = ({ kind }: { kind: LineKind | "back" }) => <span aria-hidden="true" className={`gvl-sample gvl-k-${kind}`} />;

/** inferredTip says how many links rest on which assumption, the most
 * frequent first. */
export function inferredTip(links: readonly MapLink[]): string {
  const by = new Map<string, number>();
  for (const l of links) {
    if (l.inferred === null) continue;
    const why = linkAssumptions(l);
    const text = why.length === 1 && why[0] !== undefined && by.size < 40 ? why[0].text : l.inferred !== "" ? `confidence ${l.inferred}` : "a package or Compose file of another repository";
    by.set(text, (by.get(text) ?? 0) + 1);
  }
  const list = [...by].sort((a, b) => b[1] - a[1]);
  return [...list.slice(0, 4).map(([t, n]) => `${plural(n, "link")}: ${t}`), ...(list.length > 4 ? [`${formatCount(list.length - 4)} more reasons`] : [])].join("\n");
}

/** rolesTip explains the inferred roles once: what each kind of assumption
 * covers, the most frequent first. */
export function rolesTip(parts: readonly Part[]): string {
  const by = new Map<string, number>();
  for (const p of parts) by.set(p.roleLabel, (by.get(p.roleLabel) ?? 0) + 1);
  const list = [...by].sort((a, b) => b[1] - a[1]).map(([role, n]) => `${role} ${formatCount(n)}`);
  return `Graphvein found signs of these roles, but no proof. Each component says what its role rests on.\n${list.slice(0, 6).join(", ")}${list.length > 6 ? ", ..." : ""}`;
}

/** unknownTip says once what no link of a kind states. */
function unknownTip(links: readonly MapLink[]): string {
  const login = links.some((l) => l.login);
  const tls = links.some((l) => l.tls);
  const some = links.length === 1 ? "it" : "any of them";
  if (login && tls) return "";
  if (login) return `TLS is not known for ${some}.`;
  if (tls) return `Login is not known for ${some}.`;
  return `Login and TLS are not known for ${some}.`;
}

export function LayerBar(p: LayerBarProps) {
  const { model, scene, facts } = p;
  const of = (kind: LineKind) => model.links.filter((l) => l.kind === kind);
  const inferred = model.links.filter((l) => l.inferred !== null);
  const guessed = model.parts.filter((x) => x.roleAssumed);
  const reverse = [...scene.lines, ...scene.quiet].filter((l) => l.back).length;
  const folders = model.view === "folders";
  const drawable = scene.lines.length + scene.quiet.length;
  const quietDeps = scene.quiet.filter((l) => l.link.kind === "dep").length;
  const components = model.parts.filter((x) => x.of.type === "component" || x.of.type === "folder").length;
  const calls = folders ? of("code").reduce((n, l) => n + l.count, 0) : 0;
  const item = (key: string, tip: string, body: ReactNode, className?: string) => {
    const el = (
      <span key={key} className={cn("inline-flex flex-none items-center gap-1.5", className)} tabIndex={tip === "" ? undefined : 0} data-bar={key}>
        {body}
      </span>
    );
    return tip === "" ? el : <Tip key={key} content={tip} above>{el}</Tip>;
  };
  const count = (n: number) => <span className="text-muted-foreground tabular-nums">{formatCount(n)}</span>;
  const button = (key: string, tip: string, section: string | null, body: ReactNode, className?: string) => {
    const el = (
      <button key={key} type="button" data-bar={key} className={cn("inline-flex flex-none items-center gap-1.5 rounded outline-none hover:text-brand-text focus-visible:ring-2 focus-visible:ring-ring", className)} onClick={() => { p.onOverview(section); }}>
        {body}
      </button>
    );
    return tip === "" ? el : <Tip key={key} content={tip} above>{el}</Tip>;
  };
  const more = facts.notRead.length - 2;
  // With many kinds of links the names of what is not read have no room.
  const crowded = model.view === "project" || new Set(model.links.map((l) => l.kind)).size + Number(inferred.length > 0) + Number(reverse > 0) + Number(folders) > 3;
  // Below 1300 px a crowded bar keeps what the reader can't see elsewhere.
  const narrow = crowded || guessed.length > 0 ? "max-[1300px]:hidden" : undefined;
  // Several kinds take the short words; their tooltips have the long ones.
  const word = (long: string, short: string) => (crowded ? <><span className="max-[1800px]:hidden">{long}</span><span className="min-[1801px]:hidden">{short}</span></> : long);
  const codeWords = of("code").some((l) => (l.link?.by_kind.imports ?? 0) > 0) ? KIND_WORDS.code : "Calls";
  const zoom = "grid size-[26px] place-items-center rounded-md text-muted-foreground outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-3.5";
  return (
    <TooltipProvider delayDuration={150}>
      <div className="relative flex h-[34px] flex-none border-t bg-card text-[12.5px]" data-testid="layer-bar">
        {p.legend && <Legend model={model} />}
        <div className="flex min-w-0 flex-1 items-center gap-4 overflow-hidden px-3.5 whitespace-nowrap max-[1500px]:gap-2 max-[1200px]:gap-2">
          <button type="button" aria-expanded={p.legend} className="inline-flex flex-none items-center gap-1 rounded font-medium outline-none hover:text-brand-text focus-visible:ring-2 focus-visible:ring-ring" onClick={p.onLegend}>
            Legend <ChevronRight aria-hidden="true" className={cn("size-3.5 transition-transform", p.legend && "-rotate-90")} />
          </button>
          {/* What has no room wraps out of sight as a whole, never cut; the
              legend has it too. What isn't linked or read always has room. */}
          <div className="flex h-[34px] min-w-0 flex-1 flex-wrap items-center gap-x-4 overflow-hidden max-[1500px]:gap-x-2 [&>*]:h-[34px]">
          {(["code", "net", "ipc", "dep", "sql"] as const).map((k) => {
            const links = of(k);
            if (links.length === 0) return null;
            const tip = k === "code" ? "In the same process: login and TLS don't apply." : k === "dep" ? [...new Set(links.flatMap((l) => l.declared?.kinds ?? []))].map((x): string => (x === "package" ? "A package named in a manifest" : "depends_on in a Compose file")).concat(quietDeps > 0 ? ["Shown on selection"] : []).join("\n") : k === "ipc" ? "Calls from a page to its own app." : unknownTip(links);
            const words = k === "net" ? netWords(model.links) : k === "ipc" ? ipcWord(links) : k === "code" ? codeWords : KIND_WORDS[k];
            const brief = k === "code" ? "Calls" : k === "ipc" ? "IPC" : k === "dep" ? "Declared" : k === "sql" ? "Database" : words;
            return item(k, brief === words ? tip : `${words}\n${tip}`, <><Sample kind={k} />{word(words, brief)} {count(links.length)}</>, k === "dep" ? narrow : undefined);
          })}
          {inferred.length > 0 && item("inferred", inferredTip(model.links), <><CircleDashed aria-hidden="true" className="size-3.5 text-dynamic" /><span className="text-dynamic">{guessed.length > 0 ? word("Inferred links", INFERRED) : INFERRED}</span> {count(inferred.length)}</>)}
          {guessed.length > 0 && item("inferred-roles", rolesTip(guessed), <><CircleDashed aria-hidden="true" className="size-3.5 text-muted-foreground" />Inferred roles {count(guessed.length)}</>)}
          {reverse > 0 && item("reverse", "Reverse dependency\nThe main direction is down.", <><Sample kind="back" />{word("Reverse dependency", "Reverse")} {count(reverse)}</>, narrow)}
          {folders && scene.quiet.length > 0 && item("shown", "Links with less than 1% and fewer than 100 of the calls appear when you select a folder.", <>{formatCount(scene.lines.length)} of {formatCount(drawable)} {word("links shown", "shown")}</>, narrow)}
          <span className="flex-1" />
          {button("overview", folders ? `Overview\n${(codeWords === "Calls" ? plural(calls, "call") : plural(calls, "call or import", "calls and imports"))} between ${plural(components, "folder")}` : "Overview", null, folders ? <span>{plural(components, "folder")}<span className="max-[1700px]:hidden">, {(codeWords === "Calls" ? plural(calls, "call") : plural(calls, "call or import", "calls and imports"))}</span></span> : plural(components, "component"), narrow)}
          </div>
          {(facts.unlinked > 0 || facts.unresolved.length > 0) && button("unlinked", ["Calls not linked", ...facts.unresolved].join("\n"), "not-linked", <><Unlink aria-hidden="true" className="size-3.5 text-muted-foreground" />{word("Calls not linked", "Not linked")} {count(facts.unlinked)}</>)}
          {facts.notIndexed.length > 0 && button("not-indexed", facts.notIndexed.join("\n"), "not-indexed", <>Not indexed {count(facts.notIndexed.length)}</>)}
          {facts.rolesUnread > 0 && item("roles", "The index is from an older version of Graphvein. It does not hold what starts a component.", <>Index again to see {plural(facts.rolesUnread, "role")}</>)}
          {facts.older.length > 0 && button("older", facts.older.join("\n"), "not-indexed", <>Older index {count(facts.older.length)}</>)}
          {facts.notRead.length > 0 &&
            button(
              "not-read",
              `Not read: ${facts.notRead.join(", ")}`,
              "not-read",
              <>
                {!crowded && <EyeOff aria-hidden="true" className="size-3.5 flex-none" />}
                <span className="truncate">
                  {crowded ? <>Not read {formatCount(facts.notRead.length)}</> : <>Not read: {facts.notRead.slice(0, 2).join(", ")}{more > 0 && ` +${String(more)}`}</>}
                </span>
              </>,
              crowded ? "text-muted-foreground" : "min-w-0 flex-initial text-muted-foreground",
            )}
        </div>
        <div className="flex flex-none items-center gap-0.5 border-l px-2.5" data-testid="layer-zoom">
          <Tip content="Zoom out (-)" above>
            <button type="button" className={zoom} aria-label="Zoom out" onClick={() => { p.onZoom(1 / 1.2); }}>
              <Minus aria-hidden="true" />
            </button>
          </Tip>
          <span className="min-w-[36px] text-center text-xs tabular-nums" data-testid="layer-percent">{p.percent}%</span>
          <Tip content="Zoom in (+)" above>
            <button type="button" className={zoom} aria-label="Zoom in" onClick={() => { p.onZoom(1.2); }}>
              <Plus aria-hidden="true" />
            </button>
          </Tip>
          <Tip content="Fit (0)" above>
            <button type="button" className={zoom} aria-label="Fit the map" onClick={p.onFit}>
              <Maximize aria-hidden="true" />
            </button>
          </Tip>
        </div>
      </div>
    </TooltipProvider>
  );
}

const COMPONENT_MARKS: MarkKind[] = ["unlinked", "unmatched", "packages", "sdk", "tests", "deploy", "tls", "gateway", "across", "unread"];
const FOLDER_MARKS: MarkKind[] = ["unlinked", "out", "in", "subfolders", "tests"];

function Legend({ model }: { model: PartsModel }) {
  const folders = model.view === "folders";
  const line = "flex items-center gap-2 leading-[23px]";
  const Mark = ({ kind }: { kind: MarkKind }) => {
    const m = MARK[kind];
    return (
      <li className={line}>
        <m.Icon aria-hidden="true" className={cn("size-3.5", m.turned === true && "rotate-180")} />
        {m.words}
      </li>
    );
  };
  return (
    <div className="absolute bottom-[calc(100%+10px)] left-3 z-[6] flex max-w-[calc(100%-24px)] gap-6 overflow-x-auto rounded-lg border bg-card px-4 py-3 whitespace-nowrap shadow-lg" data-testid="layer-legend">
      <section>
        <h4 className="mb-1 font-semibold">Links</h4>
        <ul>
          <li className={line}><Sample kind="code" />Calls and imports, same process</li>
          <li className={line}><Sample kind="net" />HTTP and RPC</li>
          <li className={line}><Sample kind="ipc" />{ipcWord(model.links)}</li>
          <li className={line}><Sample kind="sql" />Database access</li>
          <li className={line}><Sample kind="dep" />Declared dependency</li>
          <li className={line}><Sample kind="back" />Reverse dependency</li>
        </ul>
      </section>
      <section>
        <h4 className="mb-1 font-semibold">On a link</h4>
        <ul>
          <li className={line}><KeyRound aria-hidden="true" className="size-3.5" />Login check seen</li>
          <li className={line}><Lock aria-hidden="true" className="size-3.5" />TLS set in a deployment file</li>
          <li className={line}><CircleDashed aria-hidden="true" className="size-3.5 text-dynamic" />{INFERRED}</li>
          <li className={line}><UserPen aria-hidden="true" className="size-3.5 text-dynamic" />Declared by you</li>
          {model.links.some((l) => l.stale) && <li className={line}><History aria-hidden="true" className="size-3.5 text-dynamic" />Older than the last index</li>}
          <li className={line}><AgentBubble aria-hidden="true" className="size-3.5 text-agent" />Read by your agent</li>
          <li className={cn(line, "text-muted-foreground")}>No key or lock: not known</li>
        </ul>
      </section>
      <section>
        <h4 className="mb-1 font-semibold">{folders ? "On a folder" : "On a component"}</h4>
        <ul className={folders ? undefined : "grid grid-flow-col grid-rows-6 gap-x-5"}>
          {(folders ? FOLDER_MARKS : COMPONENT_MARKS).map((k) => (
            <Mark key={k} kind={k} />
          ))}
        </ul>
      </section>
      <section>
        <h4 className="mb-1 font-semibold">{folders ? "On an entry" : "On a package"}</h4>
        <ul>
          <li className={line}><b className="rounded-md border px-1.5 leading-[19px] font-medium">name-* <span className="font-normal text-muted-foreground">3</span></b>Group with its size</li>
          <li className={line}><b className="rounded-md border border-dashed px-1.5 leading-[19px] font-medium text-muted-foreground">name</b>No stored link</li>
          <li className={line}><b className="min-w-7 font-semibold text-brand-text">↓12</b>From the selection</li>
          <li className={line}><b className="min-w-7 font-semibold text-brand-text">↑3</b>To the selection</li>
        </ul>
      </section>
    </div>
  );
}

