// A part opened in place: everything stored for it, by kind (its tabs), with
// a filter, and by file or by name group at the left. A folder shows its
// subfolders and the calls between them. The content comes from GET
// /api/v0/architecture/component; it is drawn as it was listed, never cut
// without saying so.

import { CircleDashed, FileText, Minimize2, Search } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";

import { ipcLabel } from "@/api/categories";
import type { ComponentResponse, Link } from "@/api/architecture";
import type { PresentedNode } from "@/api/endpoints";
import { Skeleton } from "@/components/ui/skeleton";
import { formatCount } from "@/lib/count";
import { shownRoutePath } from "@/lib/routePath";
import { cn } from "@/lib/utils";
import { RoleIcon } from "@/sections/architecture/layers/icons";
import type { Part } from "@/sections/architecture/layers/parts";
import { relative } from "@/sections/architecture/rows";
import type { DetailState } from "@/sections/architecture/useDetails";

interface Row {
  key: string;
  /** The stored node, for a row that can be selected. */
  node: PresentedNode | null;
  method: string;
  text: string;
  file: string;
  line: number | null;
  /** The number at the right ("3" callers, "12 files"). */
  right: string;
  group: string;
  test: boolean;
}

interface Tab {
  id: string;
  title: string;
  total: number;
  rows: Row[];
  /** Groups are files (with their place) or parts of a name. */
  byFile: boolean;
}

const attr = (n: PresentedNode, key: string): string => (typeof n.attributes[key] === "string" ? n.attributes[key] : "");
const first = (v: unknown): string | null => (Array.isArray(v) && typeof v[0] === "string" ? v[0] : null);

/** drawerTabs lists what a component holds, by kind. */
/** ipcFrameworks are the frameworks of IPC records. */
const ipcFrameworks = (list: readonly PresentedNode[]): string[] => [...new Set(list.map((n) => (n.attributes.framework === "electron" ? "electron" : "tauri")))];

export function drawerTabs(d: ComponentResponse, links: readonly Link[]): Tab[] {
  const callers = new Map<string, number>();
  for (const l of links) for (const m of l.members) callers.set(m.target, (callers.get(m.target) ?? 0) + 1);
  const out: Tab[] = [];
  const production = (list: readonly PresentedNode[]) => [...list].sort((a, b) => Number(a.attributes.scope === "test") - Number(b.attributes.scope === "test"));
  const add = (id: string, title: string, nodes: readonly PresentedNode[], text: (n: PresentedNode) => string, byFile: boolean, group: (n: PresentedNode, t: string) => string) => {
    if (nodes.length === 0) return;
    const rows = production(nodes).map((n): Row => {
      const t = text(n);
      const calls = callers.get(n.identity);
      return { key: n.identity, node: n, method: id === "procedures" ? (attr(n, "procedure_type") === "request" ? "" : attr(n, "procedure_type")) : attr(n, "method"), text: t, file: n.file, line: n.span?.start_line ?? null, right: calls === undefined ? "" : formatCount(calls), group: group(n, t), test: n.attributes.scope === "test" };
    });
    out.push({ id, title, total: rows.length, rows, byFile });
  };
  const file = (n: PresentedNode) => n.file;
  add("routes", "Routes", d.routes, (n) => shownRoutePath(n.attributes) ?? n.name, true, file);
  add("procedures", "Procedures", d.procedures, (n) => first(n.attributes.paths) ?? (attr(n, "path") !== "" ? attr(n, "path") : n.name), false, (_, t) => (t.includes(".") ? (t.split(".")[0] ?? "") : "other"));
  add("commands", ipcLabel("endpoints", ipcFrameworks(d.commands)), d.commands, (n) => (attr(n, "command") !== "" ? attr(n, "command") : n.name), true, file);
  add("tables", "Tables", d.tables, (n) => n.name, true, file);
  const kinds = { client_call: ["calls", "Client calls"], rpc_call: ["rpc", "RPC calls"], ipc_call: ["ipc", ipcLabel("calls", ipcFrameworks(d.calls.filter((n) => n.kind === "ipc_call")))] } as const;
  for (const [kind, [id, title]] of Object.entries(kinds)) {
    add(id, title, d.calls.filter((n) => n.kind === kind), (n) => shownRoutePath(n.attributes) ?? [attr(n, "url_expression"), attr(n, "path"), attr(n, "command"), n.name].find((t) => t !== "") ?? n.name, true, file);
  }
  const folders = new Map<string, number>();
  for (const f of d.files) {
    const parts = relative(f.path, d.component.directory).split("/");
    const name = parts.length === 1 ? "(top level)" : parts[0] === "src" && parts.length > 2 ? parts.slice(0, 2).join("/") : (parts[0] ?? "");
    folders.set(name, (folders.get(name) ?? 0) + 1);
  }
  const plain = (key: string, text: string, right: string): Row => ({ key, node: null, method: "", text, file: "", line: null, right, group: "", test: false });
  if (folders.size > 0) out.push({ id: "folders", title: "Folders", total: folders.size, byFile: false, rows: [...folders].sort((a, b) => b[1] - a[1]).map(([name, n]) => plain(name, name, `${formatCount(n)} ${n === 1 ? "file" : "files"}`)) });
  if (d.external_packages.length > 0) out.push({ id: "packages", title: "External packages", total: d.external_packages.length, byFile: false, rows: d.external_packages.map((p) => plain(p.identity, p.name, `${formatCount(p.imports)} ${p.imports === 1 ? "import" : "imports"}`)) });
  return out;
}

/** ROWS is the number of rows a list draws at first. */
const ROWS = 600;

export interface LayerDrawerProps {
  part: Part;
  detail: DetailState;
  links: readonly Link[];
  selectedItem: string | null;
  /** The place buttons of a file (code and editor). */
  pair: (node: PresentedNode) => ReactNode;
  /** The assumption the procedures share, for the marker beside their file. */
  onSelectItem: (identity: string) => void;
  onClose: () => void;
  onRetry: () => void;
}

export function LayerDrawer(p: LayerDrawerProps) {
  const { part, detail } = p;
  const [q, setQ] = useState("");
  const [chosen, setChosen] = useState<string | null>(null);
  const [group, setGroup] = useState<string | null>(null);
  const [all, setAll] = useState(false);
  const folder = part.of.type === "folder";
  const tabs = useMemo(() => (detail.kind === "ok" ? drawerTabs(detail.data, p.links) : []), [detail, p.links]);
  const own = folder && part.inside.length > 0 ? [{ id: "subfolders", title: "Folders", total: part.inside.length }] : [];
  const list = [...own, ...tabs.filter((t) => own.length === 0 || t.id !== "folders")];
  const at = list.find((t) => t.id === chosen) ?? list[0];
  const tab = tabs.find((t) => t.id === at?.id);
  const match = (r: Row) => `${r.method} ${r.text} ${r.file}`.toLowerCase().includes(q.trim().toLowerCase());
  const rows = tab?.rows.filter(match) ?? [];
  const groups = new Map<string, Row[]>();
  for (const r of rows) groups.set(r.group, [...(groups.get(r.group) ?? []), r]);
  const names = [...groups.keys()].filter((g) => g !== "").sort((a, b) => (groups.get(b)?.length ?? 0) - (groups.get(a)?.length ?? 0) || a.localeCompare(b));
  const open = group !== null && groups.has(group) ? group : null;
  const shown = open === null ? rows : (groups.get(open) ?? []);
  const cut = all ? shown : shown.slice(0, ROWS);
  const dir = part.of.type === "component" || part.of.type === "folder" ? part.of.component.directory : ".";
  const heads = tab?.byFile === true && names.length > 1;
  const row = (r: Row) => {
    const body = (
      <>
        {r.method !== "" && <em data-method={r.method} className="flex-none font-mono text-[0.82em] font-semibold text-muted-foreground not-italic">{r.method}</em>}
        <code className={cn("min-w-0 flex-1 truncate font-mono text-[0.94em]", r.test && "text-muted-foreground")}>{r.text}</code>
        <span className="flex-none text-muted-foreground tabular-nums">{r.right}</span>
      </>
    );
    const title = [r.file !== "" ? `${r.file}${r.line === null ? "" : `:${String(r.line)}`}` : r.text, r.right !== "" && r.node !== null ? `${r.right} ${r.right === "1" ? "caller" : "callers"}` : "", r.test ? "Test code" : ""].filter((t) => t !== "").join("\n");
    return (
      <li key={r.key} className="break-inside-avoid">
        {r.node === null ? (
          <span className="flex items-center gap-2 px-1.5 leading-[1.75]" title={title}>
            {body}
          </span>
        ) : (
          <button type="button" aria-pressed={p.selectedItem === r.key} title={title} data-arch-row={r.key} className={cn("flex w-full min-w-0 items-center gap-2 rounded px-1.5 text-left leading-[1.75] hover:bg-accent", p.selectedItem === r.key && "bg-brand-soft ring-1 ring-brand")} onClick={() => { p.onSelectItem(r.key); }}>
            {body}
          </button>
        )}
      </li>
    );
  };
  return (
    <section aria-label={`${part.name}, opened`} className="flex min-h-0 flex-1 flex-col" data-testid="layer-drawer">
      <div className="flex flex-none items-center gap-2 border-b px-[0.8em] py-[0.55em] whitespace-nowrap">
        <span className="gvl-tile size-[1.9em]">
          <RoleIcon role={part.role} />
        </span>
        <b className="font-semibold text-[1.12em]">{part.name}</b>
        <div role="tablist" aria-label={`Contents of ${part.name}`} className="ml-2 flex min-w-0 flex-1 gap-0.5 overflow-x-auto">
          {list.map((t) => (
            <button key={t.id} type="button" role="tab" aria-selected={t.id === at?.id} className={cn("flex-none rounded-md px-[0.7em] py-[0.2em]", t.id === at?.id ? "bg-brand-soft font-medium text-brand-text" : "text-muted-foreground hover:text-foreground")} onClick={() => { setChosen(t.id); setGroup(null); setAll(false); }}>
              {t.title} <span className="opacity-75">{formatCount(t.total)}</span>
            </button>
          ))}
        </div>
        <label className="flex flex-none items-center gap-1.5 rounded-md border border-input px-[0.6em] text-muted-foreground focus-within:ring-2 focus-within:ring-ring">
          <Search aria-hidden="true" className="size-[1.1em]" />
          <input className="h-[2em] w-[11em] bg-transparent text-foreground outline-none" placeholder="Filter" aria-label={`Filter the rows of ${part.name}`} value={q} onChange={(e) => { setQ(e.target.value); }} />
        </label>
        <button type="button" className="grid size-[2em] flex-none place-items-center rounded-md text-muted-foreground hover:bg-accent" aria-label={`Collapse ${part.name}`} title="Collapse" onClick={p.onClose}>
          <Minimize2 aria-hidden="true" className="size-[1.1em]" />
        </button>
      </div>
      {at?.id === "subfolders" ? (
        <Subfolders part={part} q={q} />
      ) : (
        <div className="flex min-h-0 flex-1">
          {detail.kind === "loading" && (
            <div className="grid flex-1 content-start gap-2 p-3" aria-label="Loading the component">
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="h-4 w-1/2" />
            </div>
          )}
          {detail.kind === "failed" && (
            <p className="p-3 text-unmatched">
              Could not load this component: {detail.error}{" "}
              <button type="button" className="font-medium text-brand-text underline" onClick={p.onRetry}>
                Retry
              </button>
            </p>
          )}
          {names.length > 1 && (
            <ul className="w-[15.5em] flex-none overflow-auto border-r p-[0.4em]">
              {[null, ...names].map((g) => (
                <li key={g ?? ""}>
                  <button type="button" aria-pressed={open === g} className={cn("flex w-full gap-2 rounded px-[0.6em] py-[0.16em] text-left hover:bg-accent", open === g && "bg-brand-soft text-brand-text")} title={g ?? undefined} onClick={() => { setGroup(g); setAll(false); }}>
                    <code className="min-w-0 flex-1 truncate font-mono text-[0.94em]">{g === null ? "All" : tab?.byFile === true ? relative(g, dir) : g}</code>
                    <span className="text-muted-foreground tabular-nums">{formatCount(g === null ? rows.length : (groups.get(g)?.length ?? 0))}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          {detail.kind === "ok" && (
            <div className="min-w-0 flex-1 overflow-auto px-[0.9em] py-[0.4em]" data-testid="drawer-rows">
              {tab?.id === "procedures" && <Handled rows={shown} dir={dir} pair={p.pair} />}
              {heads
                ? (open === null ? names : [open]).map((g) => {
                    const inside = cut.filter((r) => r.group === g);
                    const node = inside[0]?.node;
                    return inside.length === 0 ? null : (
                      <div key={g} className="group/file">
                        <h5 className="mt-[0.35em] flex items-center gap-1.5 font-medium">
                          <FileText aria-hidden="true" className="size-[1em] flex-none text-muted-foreground" />
                          <code className="truncate font-mono text-[0.94em]">{relative(g, dir)}</code>
                          {node != null && <span className="opacity-0 group-focus-within/file:opacity-100 group-hover/file:opacity-100">{p.pair(node)}</span>}
                        </h5>
                        <ul className="gap-x-[1.6em] [columns:21em]">{inside.map(row)}</ul>
                      </div>
                    );
                  })
                : <ul className="gap-x-[1.6em] [columns:21em]">{cut.map(row)}</ul>}
              {tab !== undefined && shown.length === 0 && <p className="text-muted-foreground">No match</p>}
              {tab === undefined && <p className="text-muted-foreground">No routes, calls, commands or tables are stored for this component.</p>}
              {cut.length < shown.length && (
                <button type="button" className="mt-1 font-medium text-brand-text hover:underline" onClick={() => { setAll(true); }}>
                  {formatCount(shown.length - cut.length)} more
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  );
}

/** Handled names the file that answers the procedures, once for all of them,
 * with the assumption they share. */
function Handled({ rows, dir, pair }: { rows: readonly Row[]; dir: string; pair: (node: PresentedNode) => ReactNode }) {
  const files = new Set(rows.map((r) => (r.node === null ? "" : attr(r.node, "handler_file"))).filter((f) => f !== ""));
  const node = rows[0]?.node ?? null;
  const texts = new Set(rows.flatMap((r) => (r.node !== null && Array.isArray(r.node.attributes.assumption_texts) ? r.node.attributes.assumption_texts.filter((t): t is string => typeof t === "string") : [])));
  const [file] = [...files];
  if (files.size !== 1 || file === undefined) return <p className="mb-1 flex text-muted-foreground"><span className="ml-auto">callers</span></p>;
  return (
    <p className="mb-1 flex items-center gap-1.5 text-muted-foreground">
      Handled in <code className="font-mono text-[0.94em]">{relative(file, dir)}</code>
      {node !== null && node.file === file && pair(node)}
      {texts.size > 0 && (
        <span title={`Inferred for ${formatCount(texts.size)} ${texts.size === 1 ? "procedure" : "procedures"}. ${[...texts][0] ?? ""}`}>
          <CircleDashed aria-label="Inferred" className="size-[1.1em] text-dynamic" />
        </span>
      )}
      <span className="ml-auto">callers</span>
    </p>
  );
}

function Subfolders({ part, q }: { part: Part; q: string }) {
  if (part.of.type !== "folder") return null;
  const c = part.of.component;
  const s = q.trim().toLowerCase();
  const name = (n: string) => (n === "." ? "(top level)" : n);
  const subs = c.subfolders.filter((f) => name(f.name).toLowerCase().includes(s));
  const total = c.between.reduce((n, b) => n + b.count, 0);
  const cell = "px-2 text-right tabular-nums text-muted-foreground";
  return (
    <div className="flex min-h-0 flex-1">
      <div className="min-w-0 flex-1 overflow-auto px-[0.9em]">
        <table className="w-full leading-[1.75]">
          <thead className="sticky top-0 bg-card text-muted-foreground">
            <tr className="border-b">
              <th className="text-left font-normal">Folder</th>
              {["functions", "files", "calls in", "calls out"].map((h) => (
                <th key={h} className="px-2 text-right font-normal whitespace-nowrap">{h}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {subs.map((f) => (
              <tr key={f.name}>
                <td className="font-mono text-[0.94em]">{name(f.name)}</td>
                <td className={cell}>{formatCount(f.functions)}</td>
                <td className={cell}>{formatCount(f.files)}</td>
                <td className={cell}>{formatCount(f.calls_in)}</td>
                <td className={cell}>{formatCount(f.calls_out)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {subs.length === 0 && <p className="text-muted-foreground">No match</p>}
      </div>
      <div className="w-[25em] flex-none overflow-auto border-l px-[0.8em] py-[0.4em]">
        <h5 className="font-medium">
          Between subfolders <span className="font-normal text-muted-foreground tabular-nums">{formatCount(total)}</span>
        </h5>
        <ul className="leading-[1.75]">
          {c.between.slice(0, 200).map((b) => (
            <li key={`${b.source}>${b.target}`} className="flex gap-2">
              <code className="min-w-0 flex-1 truncate font-mono text-[0.94em]">{name(b.source)} → {name(b.target)}</code>
              <span className="text-muted-foreground tabular-nums">{formatCount(b.count)}</span>
            </li>
          ))}
        </ul>
        {c.between.length > 200 && <p className="text-muted-foreground">{formatCount(c.between.length - 200)} more</p>}
      </div>
    </div>
  );
}
