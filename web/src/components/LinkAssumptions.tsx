// The assumptions a stored link rests on, wherever links are drawn or
// listed (T033): the shared line above the list and the marker on each
// link (components/Assumptions.tsx). A link with assumptions is never
// shown as a plain link.

import { AssumptionLine, AssumptionMark } from "@/components/Assumptions";
import { assumption, parsePlace, projectAssumption, type Assumption } from "@/lib/assumptions";
import type { Noun } from "@/lib/words";

/** LinkAssumptionItem is one assumption: "origin" or a row id, with the
 * server's text and, where it sends one, its short form. */
export interface LinkAssumptionItem {
  id: string;
  text: string;
  short?: string | undefined;
  /** All the places (file:line) the assumption rests on. */
  places?: readonly string[] | undefined;
}

/** The same row can name different places on two links: its text tells
 * them apart. */
const keyOf = (a: LinkAssumptionItem) => `${a.id}|${a.text}`;

function read(list: readonly LinkAssumptionItem[]): Assumption[] {
  return [...new Map(list.map((a) => [keyOf(a), { ...assumption({ id: a.id, text: a.text, short: a.short ?? null, places: (a.places ?? []).map(parsePlace) }), id: keyOf(a) }])).values()];
}

const LINK: Noun = { one: "link", many: "links" };

/** LinkAssumptionLine is the line above a list of links, each with its
 * assumptions. */
export function LinkAssumptionLine({ lists, noun = LINK, className }: { lists: readonly (readonly LinkAssumptionItem[])[]; noun?: Noun; className?: string }) {
  return <AssumptionLine place="links" items={lists.map((l) => l.map(keyOf))} all={read(lists.flat())} noun={noun} className={className} />;
}

/** LinkAssumptionMark is the marker of one link. */
export function LinkAssumptionMark({ list, focusable }: { list: readonly LinkAssumptionItem[]; focusable?: boolean }) {
  return <AssumptionMark list={read(list)} focusable={focusable} />;
}

/** ProjectAssumptionLine is what links between repositories rest on, for
 * one line of the map or one other repository; texts are the stored ones. */
export function ProjectAssumptionLine({ texts, className }: { texts: readonly string[]; className?: string }) {
  return <AssumptionLine place="project" items={[texts]} all={texts.map(projectAssumption)} noun={{ one: "connection", many: "connections" }} className={className} />;
}

/** ProjectAssumptionMark is the same as a marker. */
export function ProjectAssumptionMark({ texts }: { texts: readonly string[] }) {
  return <AssumptionMark list={texts.map(projectAssumption)} />;
}
