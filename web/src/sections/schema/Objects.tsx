// What a Supabase project has besides tables (ADR 0130): the groups
// Functions, Storage buckets and Edge functions under the tables of the
// list, in the same row style, and the detail of one of them: what it is,
// where it stands and the code that uses it. GET /api/v0/schema/objects.

import { ChevronRight } from "lucide-react";
import { useState, type ReactNode } from "react";

import type { IdeStatus } from "@/api/endpoints";
import type { SchemaObject, SchemaObjects, SchemaObjectUse } from "@/api/schema";
import { PeekPopover } from "@/components/PeekPopover";
import { useFold } from "@/components/fold";
import { cn } from "@/lib/utils";
import { fileLine } from "@/sections/schema/parts";
import { RestsOn } from "@/sections/schema/RestsOn";
import { IdeOpen } from "@/sections/schema/TableDetail";
import { SourceLink } from "@/sections/schema/WhyPopover";
import { VIEW_GROUPS } from "@/sections/changes/markers";
import { NodeMarker } from "@/shell/ChangeMarker";
import { formatCount } from "@/lib/count";

/** ObjectGroup is one group of the list. */
export interface ObjectGroup {
  key: string;
  label: string;
  objects: SchemaObject[];
}

/** objectGroups are the groups that have something, in list order; test
 * records only with Include tests. */
export function objectGroups(o: SchemaObjects | null, tests: boolean): ObjectGroup[] {
  if (o === null) return [];
  const visible = (list: SchemaObject[]) => list.filter((x) => tests || x.node.attributes.scope !== "test");
  return [
    { key: "functions", label: "Functions", objects: visible(o.functions) },
    { key: "buckets", label: "Storage buckets", objects: visible(o.buckets) },
    { key: "edge_functions", label: "Edge functions", objects: visible(o.edge_functions) },
  ].filter((g) => g.objects.length > 0);
}

/** objectMatches says whether an object's name contains q. */
export function objectMatches(o: SchemaObject, q: string): boolean {
  return q === "" || objectName(o).toLowerCase().includes(q.toLowerCase());
}

interface Argument {
  name: string | null;
  type: string;
  optional: boolean;
}

/** argumentsOf reads a function's parameters, null when they were not
 * read. */
export function argumentsOf(o: SchemaObject): Argument[] | null {
  const list = o.node.attributes.arguments;
  if (!Array.isArray(list)) return null;
  return (list as unknown[]).map((x) => {
    const a = x !== null && typeof x === "object" ? (x as Record<string, unknown>) : {};
    return { name: typeof a.name === "string" ? a.name : null, type: typeof a.type === "string" ? a.type : "?", optional: a.default === true };
  });
}

/** objectName is a function with its schema where that is not public, or
 * the name of a bucket or edge function. */
export function objectName(o: SchemaObject): string {
  const schema = o.node.attributes.schema;
  return o.node.kind === "db_function" && typeof schema === "string" && schema !== "public" ? `${schema}.${o.node.name}` : o.node.name;
}

/** usesText counts the uses of a row, or the calls that may be one; ""
 * without either: the group's header says how many have a use. */
export function usesText(o: SchemaObject): string {
  const n = o.used_by.length;
  if (n > 0) return `${formatCount(n)} ${n === 1 ? "use" : "uses"}`;
  const m = isTrigger(o) ? 0 : o.possible_users.length;
  return m === 0 ? "" : `${String(m)} possible ${m === 1 ? "use" : "uses"}`;
}

/** isTrigger is a function only a trigger can run. */
function isTrigger(o: SchemaObject): boolean {
  return o.node.attributes.trigger === true;
}

/** groupUses sums a group up: how many of what a client can call have a
 * use; "" when a client can call none of it. */
export function groupUses(g: ObjectGroup): string {
  const callable = g.objects.filter((o) => !isTrigger(o));
  const used = callable.filter((o) => o.used_by.length > 0).length;
  if (callable.length === 0) return "";
  return used === 0 ? "no use found" : used === callable.length ? "all used" : `${String(used)} used`;
}

/** tagOf is the one word a row adds to its name. */
function tagOf(o: SchemaObject): string | null {
  const a = o.node.attributes;
  if (o.node.kind === "db_function") return a.trigger === true ? "trigger" : null;
  if (o.node.kind === "storage_bucket") return a.public === true ? "public" : null;
  return a.enabled === false ? "disabled" : null;
}

/** ObjectRow is one row of the list, as a table's. */
export function ObjectRow({ o, selected }: { o: SchemaObject; selected: boolean }) {
  const tag = tagOf(o);
  const at = place(o);
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <span className="grid min-w-0 flex-1">
        <span className={cn("truncate font-mono text-[13px]", selected && "font-semibold text-brand-text")}>
          {objectName(o)}
          {tag !== null && <span className="ml-1.5 rounded-[3px] bg-muted px-1 font-sans text-[11px] font-medium text-muted-foreground">{tag}</span>}
          {o.node.attributes.scope === "test" && <span className="ml-1.5 rounded-[3px] bg-dynamic-soft px-1 font-sans text-[11px] font-semibold text-dynamic">test</span>}
        </span>
        <span className="min-w-0 truncate text-xs text-muted-foreground" title={`${at.file}:${String(at.line)}`}>
          {fileLine(at.file, at.line)}
        </span>
      </span>
      <NodeMarker id={o.node.identity} groups={VIEW_GROUPS.tables} as="decoration" />
      <span className="flex-none text-xs text-muted-foreground tabular-nums" data-testid="object-uses">
        {usesText(o)}
      </span>
    </span>
  );
}

/** ObjectGroupList is one group: its name and count in one line, closed at
 * rest, and its rows. The reader's choice is remembered per kind of group; a
 * filter or a link that names one of its rows opens it for that time. */
export function ObjectGroupList({ g, shown, query, selected, onSelect }: { g: ObjectGroup; shown: SchemaObject[]; query: string; selected: string | null; onSelect: (id: string) => void }) {
  const [kept, setKept] = useFold(`schema.${g.key}`);
  const [closedAt, setClosedAt] = useState<string | null>(null);
  const now = `${query}|${selected ?? ""}`;
  const asked = (query !== "" && shown.length > 0) || shown.some((o) => o.node.identity === selected);
  const open = closedAt !== now && (kept || asked);
  const uses = groupUses(g);
  const count = shown.length === g.objects.length ? String(shown.length) : `${formatCount(shown.length)} of ${formatCount(g.objects.length)}`;
  return (
    <div role="group" aria-label={g.label} data-testid="object-group">
      <button
        type="button"
        aria-expanded={open}
        className="sticky top-0 flex h-7 w-full items-center gap-1.5 border-b bg-muted px-3 text-left text-[12.5px] outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
        onClick={() => {
          setClosedAt(open ? now : null);
          setKept(!open);
        }}
        data-testid="object-group-header"
      >
        <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none text-muted-foreground", open && "rotate-90")} />
        <span className="truncate font-semibold">{g.label}</span>
        <span className="text-muted-foreground tabular-nums">{count}</span>
        <span className="flex-1" />
        <span className="whitespace-nowrap text-muted-foreground tabular-nums">{uses}</span>
      </button>
      {open &&
        shown.map((o) => (
          <button
            key={o.node.identity}
            type="button"
            data-table-row={o.node.identity}
            aria-current={selected === o.node.identity ? "true" : undefined}
            className={cn(
              "flex w-full items-center border-b border-l-[3px] px-3 py-1.5 text-left hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset",
              selected === o.node.identity ? "border-l-brand bg-brand-soft" : "border-l-transparent",
            )}
            onClick={() => {
              onSelect(o.node.identity);
            }}
            data-testid="object-row"
          >
            <ObjectRow o={o} selected={selected === o.node.identity} />
          </button>
        ))}
    </div>
  );
}

function place(o: SchemaObject): { file: string; line: number } {
  return o.definition ?? { file: o.node.file, line: o.node.span?.start_line ?? 1 };
}

const KIND_WORD: Record<string, string> = { db_function: "Database function", storage_bucket: "Storage bucket", edge_function: "Edge function" };

/** REASON_TEXT says why a call that may mean the object is open. */
const REASON_TEXT: Record<string, string> = {
  function_dynamic: "The name or schema is decided when the code runs.",
  edge_function_dynamic: "The name is decided when the code runs.",
  bucket_dynamic: "The bucket name is decided when the code runs.",
  ambiguous_overload: "The argument names fit more than one definition.",
  arguments_do_not_fit: "The arguments of the call do not fit this function.",
  function_uncertain: "A migration may have dropped, renamed or moved the function.",
  bucket_uncertain: "A migration may have deleted the bucket.",
  function_not_exposed: "The Supabase API cannot call a trigger function, or one whose parameters have no names or follow an OUT parameter.",
  function_list_incomplete: "A migration may create a function of this name that could not be read.",
  storage_op_unread: "This storage method is not read as a use.",
  builder_unread: "The bucket is passed on from here.",
  edge_function_unresolved: "The project declares no edge function of this name.",
  edge_function_disabled: "The call names this function, but config.toml disables it.",
  edge_function_list_incomplete: "config.toml could not be read. It may disable this function or name another entry file.",
};

const CLIENT_UNKNOWN: Record<string, string> = { db_function: "function", edge_function: "function", storage_bucket: "bucket" };

/** reasonText is a reason in one sentence, for an object of a kind. */
export function reasonText(reason: string | null, kind: string): string {
  if (reason === null) return "";
  const code = reason.split(":", 1)[0] ?? reason;
  if (code === "client_unproven") return `The call names this ${CLIENT_UNKNOWN[kind] ?? "object"}, but where its client is created could not be followed.`;
  return REASON_TEXT[code] ?? reason;
}

/** useWords says how a call uses the object, where that differs from call to
 * call: a bucket's reads and writes with their methods, and an HTTP method
 * other than POST. */
function useWords(u: SchemaObjectUse): string[] {
  const direction = u.wording === "reads bucket" ? ["reads"] : u.wording === "writes bucket" ? ["writes"] : [];
  return [...direction, ...u.operations, ...u.methods.filter((m) => m !== "POST")];
}

const USED_BY: Record<string, string> = { db_function: "Called by", edge_function: "Invoked by", storage_bucket: "Used by" };

/** PossibleUsers are the calls whose target was not decided: one closed
 * line with their count and reasons, remembered as the reader leaves it. */
function PossibleUsers({ uses, kind }: { uses: SchemaObjectUse[]; kind: string }) {
  const [open, setOpen] = useFold("schema.possible-users");
  const reasons = [...new Set(uses.map((u) => reasonText(u.reason, kind)))];
  return (
    <section className="grid gap-1 border-t px-5 py-3" data-testid="object-possible-users">
      <button type="button" aria-expanded={open} className="flex min-w-0 items-baseline gap-2 text-left text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => { setOpen(!open); }}>
        <ChevronRight aria-hidden="true" className={cn("size-3.5 flex-none self-center text-muted-foreground", open && "rotate-90")} />
        <span className="flex-none font-semibold">
          May also be used by {formatCount(uses.length)} {uses.length === 1 ? "call" : "calls"}
        </span>
        <span className="min-w-0 truncate text-xs text-muted-foreground" title={reasons.join(" ")}>
          {reasons.join(" ")}
        </span>
      </button>
      {open && (
        <ul className="m-0 p-0">
          {uses.map((u, i) => (
            <Use key={i} u={u} why={reasonText(u.reason, kind)} />
          ))}
        </ul>
      )}
    </section>
  );
}

function Use({ u, why }: { u: SchemaObjectUse; why?: string }) {
  const folder = u.file.includes("/") ? u.file.slice(0, u.file.lastIndexOf("/")) : "";
  const how = [...useWords(u), ...(folder !== "" ? [folder] : [])].join(" · ");
  return (
    <li className="grid list-none gap-0.5 border-b py-1.5 last:border-b-0" data-testid={why !== undefined ? "possible-user" : "object-user"}>
      <span className="flex min-w-0 items-baseline gap-2 text-[13px]">
        <span className="min-w-0 truncate font-mono" title={u.qualified_name}>
          {u.kind === "file" ? "module code" : u.qualified_name}
        </span>
        {u.test && <span className="flex-none rounded-[3px] bg-dynamic-soft px-1 text-[11px] font-semibold text-dynamic">test</span>}
        <span className="flex-1" />
        <span className="flex-none text-xs">
          <SourceLink s={{ label: fileLine(u.file, u.line), link: u.link }} />
        </span>
        <PeekPopover id={u.id} of={u.qualified_name} className="self-center" />
      </span>
      <span className="truncate text-xs text-muted-foreground" title={why ?? u.file}>
        {how}
      </span>
    </li>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[110px_minmax(0,1fr)] gap-2 text-[13px]">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="m-0 [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

function facts(o: SchemaObject): { label: string; value: ReactNode }[] {
  const a = o.node.attributes;
  const out: { label: string; value: ReactNode }[] = [];
  const mono = (v: string) => <span className="font-mono text-[12.5px]">{v}</span>;
  if (o.node.kind === "db_function") {
    const args = argumentsOf(o);
    out.push({
      label: "Arguments",
      value: args === null ? "not read" : args.length === 0 ? "none" : (
        <span className="grid gap-0.5">
          {args.map((x, i) => (
            <span key={i}>
              {mono(`${x.name ?? "(unnamed)"} ${x.type}`)}
              {x.optional && <span className="text-xs text-muted-foreground"> optional</span>}
            </span>
          ))}
        </span>
      ),
    });
    if (typeof a.returns === "string") out.push({ label: "Returns", value: mono(`${a.returns_set === true && !/^table/i.test(a.returns) ? "set of " : ""}${a.returns}`) });
    if (typeof a.language === "string") out.push({ label: "Language", value: a.language });
    out.push({ label: "Runs as", value: a.security === "definer" ? "the function's owner (security definer)" : "the caller" });
  } else if (o.node.kind === "storage_bucket") {
    out.push({ label: "Access", value: a.public === true ? "public: files can be read without a login" : a.public === false ? "private" : "unknown" });
    if (Array.isArray(a.declared_in)) out.push({ label: "Declared in", value: (a.declared_in as unknown[]).map((d) => (d === "config" ? "config.toml" : "migrations")).join(" and ") });
  } else {
    if (typeof a.path === "string") out.push({ label: "Address", value: mono(a.path) });
    if (typeof a.entry === "string") out.push({ label: "Entry file", value: a.entry_unresolved === true ? <>{mono(a.entry)} was not found</> : mono(a.entry) });
    if (typeof a.verify_jwt === "boolean") out.push({ label: "Login token", value: a.verify_jwt ? "checked before the function runs" : "not checked before the function runs" });
    if (a.enabled === false) out.push({ label: "State", value: "disabled in config.toml, so it is not deployed" });
  }
  return out;
}

/** ObjectDetail is the detail pane of one function, bucket or edge
 * function. */
export function ObjectDetail({ o, ide }: { o: SchemaObject; ide: IdeStatus | null }) {
  const at = place(o);
  const assumes = [...new Set(o.used_by.flatMap((u) => u.assumes))].sort();
  const link = o.definition !== null ? o.definition.link : o.node.ide;
  return (
    <div data-testid="object-detail">
      <header className="flex flex-wrap items-start gap-3 px-5 py-4">
        <div className="min-w-0 flex-1">
          <p className="m-0 text-xs text-muted-foreground">{KIND_WORD[o.node.kind] ?? o.node.kind}</p>
          <h2 className="m-0 font-mono text-[17px] font-semibold [overflow-wrap:anywhere]">{objectName(o)}</h2>
          <p className="m-0 text-xs text-muted-foreground [overflow-wrap:anywhere]">
            {at.file}:{at.line}
          </p>
        </div>
        <PeekPopover id={o.node.identity} of={objectName(o)} />
        <IdeOpen ide={link} status={ide} testId="object-ide" place={`object:${o.node.identity}`} />
      </header>
      <dl className="m-0 grid gap-1.5 border-t px-5 py-3.5">
        {facts(o).map((f) => (
          <Fact key={f.label} label={f.label}>
            {f.value}
          </Fact>
        ))}
        {o.node.attributes.uncertain === true && <Fact label="State">{o.node.kind === "storage_bucket" ? "A migration may have deleted it." : "A migration may have dropped, renamed or moved it."}</Fact>}
      </dl>
      <section className="grid gap-1 border-t px-5 py-3.5" data-testid="object-users">
        <h3 className="m-0 flex flex-wrap items-baseline gap-x-2 text-[14px] font-semibold">
          {USED_BY[o.node.kind] ?? "Used by"}
          {o.used_by.length > 0 && <span className="text-xs font-normal text-muted-foreground tabular-nums">{formatCount(o.used_by.length)}</span>}
          {assumes.length > 0 && <RestsOn ids={assumes} source="table_access" testId="object-rests-on" />}
        </h3>
        {o.used_by.length === 0 ? (
          <p className="m-0 text-[13px] text-muted-foreground">{isTrigger(o) ? "A trigger runs this function. The Supabase client cannot call it." : o.possible_users.length > 0 ? "No certain use found through the Supabase client." : "No use found through the Supabase client."}</p>
        ) : (
          <ul className="m-0 p-0">
            {o.used_by.map((u, i) => (
              <Use key={i} u={u} />
            ))}
          </ul>
        )}
      </section>
      {o.possible_users.length > 0 && <PossibleUsers uses={o.possible_users} kind={o.node.kind} />}
    </div>
  );
}
