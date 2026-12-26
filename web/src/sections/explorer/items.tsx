// The items of a section on the operation page: a parameter, a body, a
// security requirement, a response, each with its source; and the group of
// what middleware reads or answers. What Graphvein doesn't know is said
// once below the items it holds for, never guessed.

import { Fragment, useContext } from "react";

import type { ShapeProvenance, ShapeSchema } from "@/api/routeShape";
import { AssumptionMark } from "@/components/Assumptions";
import { usePlaces } from "@/components/Places";
import { useLabelStyle } from "@/hooks/useLabels";
import { PLACE, type Assumption, type Place } from "@/lib/assumptions";
import { label } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { codeName, counted } from "@/lib/words";
import { PlaceLink } from "@/sections/explorer/chipLinks";
import { ProvenanceChip, shortFile } from "@/sections/explorer/chips";
import { Count, FoldRow } from "@/sections/explorer/FoldRow";
import { ItemContext, NOUN, rowsOf, size, unread, type MiddlewareSource, type Row } from "@/sections/explorer/shapeRows";
import type { ItemView, SectionKey } from "@/sections/explorer/model";

/** FieldLine is one field of an expanded schema: required null is "not
 * known", never "optional". */
export interface FieldLine {
  name: string;
  type: string;
  required: boolean | null;
}

/** FieldsOf reads the fields of an item's schema to expand, or null. */
export type FieldsOf = (item: ItemView) => FieldLine[] | null;

/** shapeFields lists a stored schema's fields one level deep, resolving a
 * model reference (and an array's items) through the shape's models. */
export function shapeFields(schema: ShapeSchema, models: readonly { name: string; schema: ShapeSchema }[]): FieldLine[] | null {
  let s: ShapeSchema | undefined = schema;
  if (s.type === "ref") s = models.find((m) => m.name === schema.ref)?.schema;
  if (s?.type === "array" && s.items !== undefined) return shapeFields(s.items, models);
  if (s?.fields === undefined) return null;
  return s.fields.map((f) => ({ name: f.name, type: f.schema.type === "ref" ? (f.schema.ref ?? "ref") : f.schema.type, required: f.presence === "required" ? true : f.presence === "optional" ? false : null }));
}

/** unknownNote says what is not known of n items: their type, whether they
 * must be sent, or both; null when both are known of one of them. */
export function unknownNote(n: number, noTypes: boolean, noPresence: boolean): string | null {
  if (noTypes && noPresence) return n === 1 ? "Type and whether it's required: not known" : "Types and which are required: not known";
  if (noTypes) return n === 1 ? "Type: not known" : "Types: not known";
  if (noPresence) return n === 1 ? "Whether it's required: not known" : "Which are required: not known";
  return null;
}

function Note({ children }: { children: string | null }) {
  return children === null ? null : <p className="m-0 text-[12px] text-muted-foreground">{children}</p>;
}

function FieldList({ fields }: { fields: readonly FieldLine[] }) {
  const typeUnknown = (f: FieldLine) => unread(f.type);
  const noTypes = fields.every(typeUnknown);
  const noPresence = fields.every((f) => f.required === null);
  return (
    <div className="min-w-0 text-[12.5px]" data-testid="schema-fields">
      {noTypes && noPresence ? (
        <p className="m-0 font-mono leading-5 font-medium [overflow-wrap:anywhere]">
          {fields.map((f, i) => (
            <Fragment key={f.name}>
              <span>
                {f.name}
                {i < fields.length - 1 && <span className="font-normal text-muted-foreground">,</span>}
              </span>{" "}
            </Fragment>
          ))}
        </p>
      ) : (
        <ul className="grid w-fit max-w-full grid-cols-[auto_auto_auto] gap-x-4">
          {fields.map((f) => (
            <li key={f.name} className="col-span-3 grid grid-cols-subgrid leading-[22px]">
              <span className="font-mono font-medium [overflow-wrap:anywhere]">{f.name}</span>
              {/* A type can be a long reference without a break: it wraps
                  anywhere, so it never widens the column. */}
              <span className={cn("[overflow-wrap:anywhere]", typeUnknown(f) ? "text-muted-foreground" : "font-mono text-http")} data-testid="schema-field-type">
                {typeUnknown(f) ? (noTypes ? "" : "type not known") : f.type}
              </span>
              <span className="text-muted-foreground">{f.required === true ? "required" : f.required === false ? "optional" : noPresence ? "" : "required or not: not known"}</span>
            </li>
          ))}
        </ul>
      )}
      <Note>{unknownNote(fields.length, noTypes, noPresence)}</Note>
    </div>
  );
}

const FEW_SOURCES = 3;

/** Sources are the places an item was read at: the chip of the first, and
 * a chip for each other place that sends the same; many are counted. */
export function Sources({ p }: { p: ShapeProvenance }) {
  const also = p.also ?? [];
  const more: Place[] = also.map((s) => ({ file: s.file, line: s.line, name: "" }));
  const places = usePlaces(more, counted(also.length, { one: "more place", many: "more places" }));
  const few = also.length < FEW_SOURCES;
  return (
    <div className="max-w-full min-w-0">
      <div className="flex max-w-full min-w-0 flex-wrap items-center gap-1.5 text-[12px] text-muted-foreground" data-testid="item-chips">
        <ProvenanceChip p={p} />
        {few ? also.map((s) => <ProvenanceChip key={`${s.file}:${String(s.line)}`} p={{ ...p, file: s.file, line: s.line }} />) : places.button}
      </div>
      {!few && places.list}
    </div>
  );
}

/** ItemLine is one parameter, body or security requirement. */
function ItemLine({ item, section, fieldsOf }: { item: ItemView; section: SectionKey; fieldsOf: FieldsOf }) {
  const style = useLabelStyle();
  const { of } = useContext(ItemContext);
  const fields = fieldsOf(item);
  const isBody = section === "body";
  const unnamed = isBody && item.name === "content type not read" && fields !== null && fields.length > 0;
  const middleware = item.provenance.kind === "read_in_middleware";
  const access = !middleware && item.access === "read_by_dependency" ? label(style, "shapeAccess", item.access) : null;
  const typeUnknown = unread(item.type);
  return (
    <li className="group/mrow flex min-w-0 flex-wrap items-start justify-between gap-x-4 gap-y-1 py-[3px]" data-testid="section-item" data-in-document={item.readBy !== undefined ? "scheme" : item.inDocument ? "true" : "false"}>
      <div className={cn("min-w-0", fields !== null && fields.length > 3 && fields.every((f) => unread(f.type)) ? "flex-[1_1_300px]" : "flex-[1_1_150px]")}>
        {!unnamed && (
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[12.5px]">
            <span className={cn("[overflow-wrap:anywhere]", isBody ? "text-muted-foreground" : "font-mono font-medium")}>{isBody && item.name === "content type not read" ? "Content type: not known" : item.name}</span>
            {item.readBy !== undefined ? (
              <span className="text-muted-foreground" data-testid="read-by-scheme">
                read by the security scheme {item.readBy} (see Security)
              </span>
            ) : typeUnknown ? null : (
              <span className={cn("[overflow-wrap:anywhere]", section === "security" ? "text-muted-foreground" : "font-mono text-http")}>{item.type}</span>
            )}
            {(item.presence === "required" || item.presence === "optional") && <span className="text-muted-foreground">{item.presence}</span>}
            {access !== null && (
              <span className="text-[12px] text-muted-foreground" title={access.title}>
                {access.text}
              </span>
            )}
            {item.notes.map((n) => (
              <span key={n} className="font-mono text-[11.5px] text-muted-foreground [overflow-wrap:anywhere]">
                {n}
              </span>
            ))}
          </div>
        )}
        {fields !== null && fields.length > 0 && <FieldList fields={fields} />}
        {isBody && typeUnknown && <Note>Fields: not known</Note>}
      </div>
      <div className="flex max-w-full min-w-0 items-center gap-1">
        <Sources p={item.provenance} />
        <AssumptionMark list={of(item)} />
      </div>
    </li>
  );
}

/** Items is a section's parameters or bodies. */
export function Items({ items, section, fieldsOf }: { items: readonly ItemView[]; section: SectionKey; fieldsOf: FieldsOf }) {
  const params = section === "path" || section === "query" || section === "header" || section === "cookie";
  const own = params ? items.filter((i) => i.readBy === undefined) : [];
  const noTypes = own.length > 0 && own.every((i) => unread(i.type));
  const noPresence = own.length > 0 && own.every((i) => i.presence === "unknown");
  const mixed = own.filter((i) => (!noTypes && unread(i.type)) || (!noPresence && i.presence === "unknown"));
  return (
    <>
      <ul className="m-0 grid grid-cols-[minmax(0,1fr)] list-none p-0">
        {items.map((i, n) => (
          <ItemLine key={`${i.name}-${String(n)}`} item={i} section={section} fieldsOf={fieldsOf} />
        ))}
      </ul>
      <Note>{unknownNote(own.length, noTypes, noPresence)}</Note>
      {mixed.length > 0 && <Note>{`Type, or whether it's required, not known: ${mixed.map((i) => i.name).join(", ")}`}</Note>}
    </>
  );
}

function contentWord(item: ItemView): string | null {
  return item.contentType === "application/json" ? "JSON" : item.contentType;
}

/** bodyWords is a response's body in a few words: its fields, its type, or
 * null when it was not read. */
function bodyWords(item: ItemView, fieldsOf: FieldsOf): { text: string; code: boolean } | null {
  if (unread(item.type)) return null;
  const fields = fieldsOf(item);
  if (fields === null || fields.length === 0) return item.type === "object" ? null : item.type.startsWith("no body") ? { text: "no body", code: false } : { text: item.type, code: true };
  const names = `{ ${fields.map((f) => `${f.name}${f.required === false ? "?" : ""}`).join(", ")} }`;
  const model = item.type.startsWith("object") ? "" : `${item.type} `;
  return { text: `${model}${names}`, code: true };
}

/** ResponseRow is one status: what it sends in a few words; opened, each
 * body the route sends with it, and where. */
export function ResponseRow({ row, id, open, fieldsOf, level }: { row: Row; id: string; open: boolean; fieldsOf: FieldsOf; level: "own" | "middleware" }) {
  const { of, slot } = useContext(ItemContext);
  const { items } = row;
  const assumed = [...new Map(items.flatMap(of).map((a) => [a.id, a])).values()];
  const mark = assumed.length > 0 ? <AssumptionMark list={assumed} /> : slot ? <span aria-hidden="true" className="size-[18px]" /> : undefined;
  const status = <span className="w-8 flex-none font-mono text-[12.5px] font-semibold">{row.name}</span>;
  const [first] = items;
  if (first === undefined) return null;
  const contents = [...new Set(items.map(contentWord).filter((c): c is string => c !== null))];
  const words = items.map((i) => bodyWords(i, fieldsOf));
  const one = items.length === 1 ? (words[0] ?? null) : null;
  const places = items.reduce((n, i) => n + 1 + (i.provenance.also?.length ?? 0), 0);
  const attrs = { "data-testid": "response-row", "data-status": row.name, "data-level": level };
  if (items.length === 1 && contents.length === 0 && places === 1 && (one === null || !one.text.includes("{"))) {
    // Nothing to open: its source is on the row.
    return (
      <li {...attrs} className="group/mrow flex min-h-7 min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 pr-1 pl-5 text-[12.5px]">
        {status}
        <span className="min-w-0 flex-1 truncate">{one !== null && <span className={cn(one.code && "font-mono text-http")}>{one.text}</span>}</span>
        <Sources p={first.provenance} />
        {mark}
      </li>
    );
  }
  return (
    <li {...attrs}>
      <FoldRow
        id={id}
        open={open}
        level="row"
        title={status}
        info={(isOpen) => (
          <>
            {contents.length > 0 && (
              <span className="flex-none" title={items.map((i) => i.contentType ?? "content type not known").join("\n")}>
                {contents.join(", ")}
              </span>
            )}
            {one !== null && !isOpen && <span className={cn("min-w-0 truncate", one.code && "font-mono text-[12px]")}>{one.text}</span>}
            {items.length > 1 && <span>{String(items.length)} different bodies</span>}
            {one === null && items.length === 1 && places > 1 && <span>{counted(places, PLACE)}</span>}
          </>
        )}
        marks={mark}
      >
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2 pl-[38px]">
          {items.map((i, n) => {
            const fields = fieldsOf(i);
            const w = words[n] ?? null;
            return (
              <div key={n} className="grid grid-cols-[minmax(0,1fr)] gap-1.5 text-[12.5px]">
                {items.length > 1 && <div className="text-muted-foreground">{contentWord(i) ?? "Content type: not known"}</div>}
                {fields !== null && fields.length > 0 ? (
                  <>
                    {!i.type.startsWith("object") && <div className="font-mono text-http [overflow-wrap:anywhere]">{i.type}</div>}
                    <FieldList fields={fields} />
                  </>
                ) : w !== null ? (
                  <div className={cn("[overflow-wrap:anywhere]", w.code && "font-mono text-http")}>{w.text}</div>
                ) : (
                  // A body nothing is known of is named once below the list.
                  (i.contentType !== null || !unread(i.type)) && <p className="m-0 text-muted-foreground">Graphvein didn&apos;t read the body&apos;s fields.</p>
                )}
                <Sources p={i.provenance} />
              </div>
            );
          })}
        </div>
      </FoldRow>
    </li>
  );
}

/** conditionWords says that a middleware may not run, from the reason the
 * server stored. A reason without words here is the tooltip. */
function conditionWords(reason: string): { text: string; title?: string } {
  if (reason.startsWith("conditional registration")) return { text: "registered only under a condition" };
  if (reason.includes("on some mount chains only")) return { text: "registered on only some of the routers that lead here" };
  return { text: "may not run for every request", title: reason };
}

function Condition({ reason }: { reason: string }) {
  const { text, title } = conditionWords(reason);
  return (
    <span className="text-[12px] text-muted-foreground" title={title}>
      {text}
    </span>
  );
}

/** MiddlewareItems is one middleware after the other, each with where it
 * is registered. */
export function MiddlewareItems({ sources, section, fieldsOf }: { sources: readonly MiddlewareSource[]; section: SectionKey; fieldsOf: FieldsOf }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
      {sources.map((s) => (
        <div key={s.id} data-testid="from-middleware">
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[12.5px]">
            <span className="font-mono font-medium [overflow-wrap:anywhere]" title={s.name}>
              {codeName(s.name)}
            </span>
            <span className="font-mono text-[11.5px] text-muted-foreground" title={`Registered at ${s.file}:${String(s.line)}`}>
              {shortFile(s.file)}
              <PlaceLink file={s.file} line={s.line} />
            </span>
            {s.condition !== null && <Condition reason={s.condition} />}
          </div>
          <div className="pl-3">
            {section === "responses" ? (
              <ul className="m-0 -ml-5 list-none p-0">
                {rowsOf(s.items).map((r) => (
                  <ResponseRow key={r.name} row={r} id={`responses:${s.id}:${r.name}`} open={false} fieldsOf={fieldsOf} level="middleware" />
                ))}
              </ul>
            ) : (
              <Items items={s.items} section={section} fieldsOf={fieldsOf} />
            )}
          </div>
        </div>
      ))}
    </div>
  );
}

/** MiddlewareGroup is "From middleware · 3", closed, in a section the
 * handler has items of its own in. */
export function MiddlewareGroup({ sources, section, fieldsOf, marks }: { sources: readonly MiddlewareSource[]; section: SectionKey; fieldsOf: FieldsOf; marks: readonly Assumption[] }) {
  const { slot } = useContext(ItemContext);
  const items = sources.flatMap((s) => s.items);
  const n = section === "responses" ? sources.reduce((sum, s) => sum + rowsOf(s.items).length, 0) : size(items, section, fieldsOf);
  const names = sources.map((s) => (section === "responses" ? `${rowsOf(s.items).map((r) => r.name).join(", ")} ${codeName(s.name)}` : codeName(s.name)));
  return (
    <FoldRow
      id={`section:${section}:middleware`}
      open={false}
      remember
      level="block"
      title={<span className="flex-none text-[12.5px]">From middleware</span>}
      info={(open) => (
        <>
          <span className="flex-none" title={counted(n, NOUN[section])}>
            · <Count n={n} />
          </span>
          {!open && (
            <span className="min-w-0 truncate" title={names.join("\n")}>
              {[...new Set(names)].join(", ")}
            </span>
          )}
        </>
      )}
      marks={marks.length > 0 ? <AssumptionMark list={marks} /> : slot ? <span aria-hidden="true" className="size-[18px]" /> : undefined}
    >
      <MiddlewareItems sources={sources} section={section} fieldsOf={fieldsOf} />
    </FoldRow>
  );
}
