// The expanded operation of the Explorer (T029, variant B with variant C's
// provenance chips): handler and path facts, markers, parameters, request
// body, responses and security, each section with the state the document
// proves. Nothing here reads more than the generated document.

import { ArrowUpRight, Play, TriangleAlert, type LucideIcon } from "lucide-react";
import { useState, type ReactNode } from "react";

import type { IdeStatus } from "@/api/endpoints";
import type { DocOperation, OpenApiDocument, OpenApiSchema } from "@/api/openapi";
import { depthCapText } from "@/api/routeShape";
import type { LinkedCallDifferences } from "@/api/shapeDifferences";
import { AssumptionLine } from "@/components/Assumptions";
import { PeekPopover } from "@/components/PeekPopover";
import { RowActions } from "@/components/RowPair";
import { MARKERS } from "@/lib/markers";
import { pathAssumption } from "@/lib/routePath";
import { EdgeChip } from "@/components/precision/ProvChip";
import { Button } from "@/components/ui/button";
import { useLabelStyle } from "@/hooks/useLabels";
import { confidenceNumber, label, RANK_NOTE } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { LinkDifferences } from "@/sections/api/LinkDifferences";
import { IdeButton } from "@/sections/api/parts";
import { ChipLinksProvider, useRouteChipLinks, type ChipLinks } from "@/sections/explorer/chipLinks";
import { ProvenanceChip, shortFile } from "@/sections/explorer/chips";
import { shapeFields, type FieldLine } from "@/sections/explorer/items";
import { MiddlewareSection } from "@/sections/explorer/MiddlewareSection";
import { ShapeSections } from "@/sections/explorer/ShapeSections";
import { TryItPanel } from "@/sections/explorer/tryit/TryItPanel";
import { useTryIt } from "@/sections/explorer/tryit/TryIt";
import { handlerName, requestBodyPresence, sectionView, templateProvenance, type ItemView, type SectionKey, type SectionView } from "@/sections/explorer/model";
import { frameworkName } from "@/lib/frameworks";
import { formatCount } from "@/lib/count";

/** apiHash is the API section link of a route: its callers and impact. */
export function apiHash(route: string): string {
  return `#/api?sel=${encodeURIComponent(route)}&tab=callers`;
}

/** openapiFields lists an object schema's fields, resolving one $ref. */
function openapiFields(schema: OpenApiSchema, doc: OpenApiDocument): FieldLine[] | null {
  let s = schema;
  if (typeof s.$ref === "string") {
    const name = s.$ref.slice(s.$ref.lastIndexOf("/") + 1);
    const target = doc.schemas[name];
    if (target === undefined) return null;
    s = target;
  }
  if (typeof s.items === "object" && s.items !== null && typeof (s.items as OpenApiSchema).$ref === "string") return openapiFields(s.items as OpenApiSchema, doc);
  const props = s.properties;
  if (typeof props !== "object" || props === null) return null;
  const required = Array.isArray(s.required) ? s.required.filter((r): r is string => typeof r === "string") : [];
  return Object.entries(props as Record<string, OpenApiSchema>).map(([name, f]) => ({ name, type: typeText(f), required: required.includes(name) }));
}

function typeText(s: OpenApiSchema): string {
  if (typeof s.$ref === "string") return s.$ref.slice(s.$ref.lastIndexOf("/") + 1);
  const t = s.type;
  if (Array.isArray(t)) return t.map(String).join(" | ");
  if (typeof t === "string") return t === "array" && typeof s.items === "object" && s.items !== null ? `${typeText(s.items as OpenApiSchema)}[]` : t;
  if (Array.isArray(s.enum)) return s.enum.map((v) => JSON.stringify(v)).join(" | ");
  if (Array.isArray(s.anyOf)) return s.anyOf.map((x) => typeText(x as OpenApiSchema)).join(" | ");
  return "no constraint";
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-[12.5px]">
      <span className="text-muted-foreground">{name}</span>
      {children}
    </div>
  );
}

/** OperationDetail is the expanded operation. */
export function OperationDetail({ op, doc }: { op: DocOperation; doc: OpenApiDocument }) {
  const style = useLabelStyle();
  const views = Object.fromEntries((["path", "query", "header", "cookie", "body", "responses", "security"] as SectionKey[]).map((k) => [k, sectionView(op, k, doc)])) as Record<SectionKey, SectionView>;
  const handler = handlerName(op);
  const resolution = op.resolution !== "literal" ? label(style, "resolution", op.resolution) : null;
  const userAssumption = op.assumptions.find((a) => a.id === "set_by_you");
  const tryit = useTryIt();
  const [trying, setTrying] = useState(false);
  const links = useRouteChipLinks(op.route);
  // A written Schema Object, or a stored shape kept in x-graphvein.
  const fieldsOf = (item: ItemView): FieldLine[] | null => {
    if (item.schema === null) return null;
    return item.schema.kind === "openapi" ? openapiFields(item.schema.schema, doc) : shapeFields(item.schema.schema, op.shape?.models ?? []);
  };
  const assumed = op.assumptions.filter((a) => a.id !== "set_by_you").map((a) => pathAssumption(a.id, a.text, [...op.servedThrough, ...op.mayAnswerFirst]));
  return (
    <ChipLinksProvider value={links}>
    <div className="grid gap-4 border-t px-4 pt-3 pb-4 max-[1100px]:px-3" data-testid="operation-detail">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="grid min-w-0 gap-1.5">
          <Fact name="Handler">
            {handler !== null ? <span className="font-mono font-medium">{handler}</span> : op.handlerInline !== null ? <span className="font-medium">inline function</span> : <span className="text-muted-foreground italic">not stored</span>}
            <ProvenanceChip p={{ ...templateProvenance(op), ...(handler === null ? op.handlerInline : null) }} />
            <span className="text-[11.5px] text-muted-foreground">{frameworkName(op.framework)}</span>
          </Fact>
          {resolution !== null && (
            <Fact name="Path key">
              <span className={cn("rounded-[5px] border px-1.5 text-[12px]", op.resolution === "set_by_you" ? "border-brand/40 bg-brand-soft text-brand-text" : "border-dynamic/35 bg-dynamic-soft text-dynamic")} title={resolution.title} data-testid="resolution">
                {resolution.text}
              </span>
              {userAssumption !== undefined && (
                <span className="font-mono text-[11.5px] text-muted-foreground">
                  {userAssumption.from}: {userAssumption.value}
                </span>
              )}
              {op.resolution !== "set_by_you" && <span className="font-mono text-[11.5px] text-muted-foreground">as registered: {op.template}</span>}
            </Fact>
          )}
          <AssumptionLine place="paths" items={[assumed.map((a) => a.id)]} all={assumed} noun={{ one: "path", many: "paths" }} />
          {op.documentedBy.length > 0 && (
            <Fact name="Documented by">
              {op.documentedBy.map((d) => (
                <span key={d.operation} className="inline-flex items-center gap-1.5 rounded-[5px] border border-border pr-1.5 pl-0.5 text-[11.5px]" title={`${d.operation}: linked by an inferred documents_route edge (${confidenceNumber(d.confidence)}); the committed spec is shown beside the code, never merged. ${RANK_NOTE}`} data-testid="documented-by">
                  <EdgeChip edge={{ kind: "documents_route", provenance: "inferred", confidence: d.confidence, match: null }} size="sm" testId="documented-by-tier" />
                  <span className="font-mono text-foreground/80">{shortFile(d.file)}</span>
                </span>
              ))}
            </Fact>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button asChild variant="outline" size="sm">
            <a href={apiHash(op.route)} data-testid="callers-link">
              Callers and impact in API section
              <ArrowUpRight aria-hidden="true" />
            </a>
          </Button>
          {tryit !== null && !trying && (
            <Button
              size="sm"
              onClick={() => {
                setTrying(true);
              }}
              data-testid="try-it-slot"
            >
              <Play aria-hidden="true" />
              Try it out
            </Button>
          )}
        </div>
      </div>
      {links !== null && <LinkedCalls links={links} />}
      <Markers op={op} doc={doc} />
      {trying && (
        <TryItPanel
          op={op}
          doc={doc}
          onClose={() => {
            setTrying(false);
          }}
        />
      )}
      <ShapeSections views={views} fieldsOf={fieldsOf} assumptions={op.shape?.assumptions ?? []} bodyPresence={requestBodyPresence(op)}>
        <MiddlewareSection auth={op.auth} before={op.beforeHandler} />
      </ShapeSections>
      <p className="text-[11.5px] text-muted-foreground" data-testid="never-read">
        Not read by Graphvein for any operation: {op.notRead.filter((n) => ["operationId", "summary", "tags"].includes(n)).join(", ")}.
      </p>
    </div>
    </ChipLinksProvider>
  );
}

/** CallActions is the code and the editor of a linked call, which may be one of
 * another member. */
function CallActions({ c, status }: { c: LinkedCallDifferences; status: IdeStatus }) {
  if (c.node === undefined) return null;
  return (
    <RowActions className="w-14">
      <PeekPopover id={c.node.identity} of={c.name} repository={c.repository} />
      {c.node.ide !== null && <IdeButton ide={c.node.ide} status={c.status ?? status} place={c.node.identity} />}
    </RowActions>
  );
}

/** LinkedCalls is the operation's links area: the linked calls whose
 * request differs from what the route reads (T029 W4), each with its
 * differences; nothing when no linked call shows one. */
function LinkedCalls({ links }: { links: ChipLinks }) {
  const callers = links.callers ?? [];
  if (callers.length === 0) return null;
  return (
    <div className="grid gap-2 rounded-md border px-3 py-2" data-testid="linked-call-differences">
      <div className="text-[13px] font-semibold">Linked calls</div>
      <ul className="grid gap-3">
        {callers.map((c) => (
          <li key={`${c.name}:${c.file}`} className="group/mrow grid gap-1.5">
            <div className="flex min-w-0 flex-wrap items-center gap-x-2 text-[12.5px]">
              <span className="font-mono font-medium [overflow-wrap:anywhere]">{c.name}</span>
              <span className="font-mono text-[11.5px] text-muted-foreground">
                {c.file}
                {c.line !== null ? `:${String(c.line)}` : ""}
              </span>
              {c.line !== null && <CallActions c={c} status={links.status} />}
            </div>
            <LinkDifferences diffs={c.diffs} ide={links.status} />
          </li>
        ))}
      </ul>
    </div>
  );
}

function Marker({ Icon, testId, children }: { Icon: LucideIcon; testId?: string; children: ReactNode }) {
  return (
    <li className="flex items-start gap-1.5" data-testid={testId}>
      <Icon aria-hidden="true" className="mt-[3px] ml-0.5 size-3.5 flex-none" />
      <span className="min-w-0 [overflow-wrap:anywhere]">{children}</span>
    </li>
  );
}

/** Markers lists what may make the operation behave otherwise than its
 * path says: shadowing routes, collapsed registrations, conflicts, a shape
 * that could not be read, chains cut at the depth limit. */
function Markers({ op, doc }: { op: DocOperation; doc: OpenApiDocument }) {
  const conflicts = doc.conflicts.filter((c) => c.routes.includes(op.route));
  const items: ReactNode[] = [];
  if (op.mayBeShadowed.length > 0) {
    items.push(
      <Marker key="shadow" Icon={TriangleAlert} testId="marker-shadowed">
        <b className="font-semibold">May be shadowed</b> by {op.mayBeShadowed.map((s) => `${s.method} ${s.key}`).join(", ")}: the framework answers with the first matching route, and which is registered first is not checked.
      </Marker>,
    );
  }
  if (op.shadowing === "not_checked") {
    items.push(
      <Marker key="shadowing" Icon={TriangleAlert} testId="marker-shadowing-not-checked">
        <b className="font-semibold">Shadowing not checked</b>: this path uses a prefix set by you below a hop Graphvein could not read, so whether another pattern beside the hop answers it first was not checked.
      </Marker>,
    );
  }
  if (op.equivalentRegistrations.length > 0) {
    items.push(
      <Marker key="eq" Icon={TriangleAlert} testId="marker-equivalent">
        <b className="font-semibold">{formatCount(op.equivalentRegistrations.length)} equivalent registrations</b>, written as one operation (the first, as the matcher picks it): {op.equivalentRegistrations.join(", ")}
      </Marker>,
    );
  }
  if (op.conditional) {
    items.push(
      <Marker key="cond" Icon={MARKERS.conditional.Icon}>
        <b className="font-semibold">Conditional</b>: registered under a condition, so it may not exist at runtime.
      </Marker>,
    );
  }
  for (const c of conflicts) {
    items.push(
      <Marker key={`c-${c.reason}-${c.keys.join()}`} Icon={TriangleAlert} testId="marker-conflict">
        <b className="font-semibold">Conflict {c.reason.replace(/_/g, " ")}</b>: {c.keys.join(", ")}
      </Marker>,
    );
  }
  if (op.shapeError !== null) {
    items.push(
      <Marker key="se" Icon={TriangleAlert}>
        <b className="font-semibold">The stored shape could not be read</b>: {op.shapeError}. Every section reads as not read.
      </Marker>,
    );
  }
  if (op.shape !== null && op.shape.depthCap.length > 0) {
    items.push(
      <Marker key="dc" Icon={TriangleAlert} testId="marker-depth-cap">
        <b className="font-semibold">{depthCapText(op.shape.depthLimit)}</b> ({formatCount(op.shape.depthCap.length)} chain{op.shape.depthCap.length === 1 ? "" : "s"}: {op.shape.depthCap.map((c) => (c.at !== null ? `${c.at.function} ${c.at.file}:${String(c.at.line)}` : c.section)).join(", ")})
      </Marker>,
    );
  }
  if (items.length === 0) return null;
  return <ul className="-mt-2 grid gap-1 text-[12.5px] text-muted-foreground [&_b]:text-foreground/80">{items}</ul>;
}
