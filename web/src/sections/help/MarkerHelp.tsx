// The Help page's icon table (T117 A'): every marker a list row can carry,
// drawn from the marker table the lists read (lib/markers.ts), plus the
// dash of an absent value and the change signs of the Changes list (the
// change chips' own table). A Help question kind shows its kind chip, the
// colour, icon and word the Help panel's rows and filters draw. One source: a list and this page cannot name
// an icon differently.

import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { ENTRY_CALLERS_TEXT } from "@/sections/api/entryParts";
import { ABSENT_GLYPH, MARKER_ORDER, MARKERS, NOT_STATED, type MarkerDef } from "@/lib/markers";
import { cn } from "@/lib/utils";
import { CHANGE_GLYPHS } from "@/sections/changes/chips";
import { MARK, ROLE_ICON } from "@/sections/architecture/layers/icons";
import type { Block } from "@/sections/help/markdown";

/** ICONS_SLUG is the section's anchor (#/help?at=icons). */
export const ICONS_SLUG = "icons";

/** ICONS_HEADING is the section's heading, drawn like a guide heading. */
export const ICONS_HEADING: Extract<Block, { t: "heading" }> = { t: "heading", level: 1, slug: ICONS_SLUG, c: [{ t: "text", v: "Icons in lists" }] };

/** MarkerHelpRow is one row of the table. */
export interface MarkerHelpRow {
  key: string;
  glyph: ReactNode;
  plain: string;
  term: string;
  full: string;
  lists: string;
}

/** markerHelpRows lists the table's rows: the markers in column order,
 * then the absent dash and the change signs. */
export function markerHelpRows(): MarkerHelpRow[] {
  const rows: MarkerHelpRow[] = MARKER_ORDER.map((k) => {
    const d: MarkerDef = MARKERS[k];
    return { key: k, glyph: <d.Icon aria-hidden="true" className={cn("size-4", d.colour)} />, plain: d.plain, term: d.term, full: d.full, lists: d.lists };
  });
  rows.push({ key: "absent", glyph: <span className="font-mono">{ABSENT_GLYPH}</span>, plain: "none: the source states no value", term: "none", full: "A value the source states as none (a column without a default). Never drawn like an unknown value.", lists: "Schema columns" });
  for (const g of CHANGE_GLYPHS) rows.push({ key: `change:${g.change}`, glyph: <span className="font-mono font-bold">{g.sign}</span>, plain: g.word, term: g.change, full: `${g.word}: the item's change between the two indexes compared (diff colours; the word is in the tooltip).`, lists: "Changes" });
  return rows;
}

/** mapHelpRows are the icons of the architecture map: the roles, then the
 * markers, each from the table the map draws. */
export function mapHelpRows(): { key: string; Icon: LucideIcon; words: string; turned: boolean }[] {
  const role = (id: string) => (id === "cli" ? "CLI" : id === "unknown" ? "Role not known" : id === "repository" ? "Other repository" : id.charAt(0).toUpperCase() + id.slice(1).replace(/_/g, " "));
  return [
    ...Object.entries(ROLE_ICON).map(([id, Icon]) => ({ key: `role:${id}`, Icon, words: role(id), turned: false })),
    ...Object.entries(MARK).filter(([, m]) => m.words !== "Gateway").map(([id, m]) => ({ key: `mark:${id}`, Icon: m.Icon, words: m.words, turned: m.turned === true })),
  ];
}

/** MarkerHelp is the section's text and table. */
export function MarkerHelp() {
  return (
    <div className="grid gap-2.5" data-testid="help-icons">
      <p className="leading-relaxed">
        Lists mark each row with small icons in a column at its right end: muted while the row is at rest, in colour when it is hovered, focused or selected. Each list names its icons once in its group header, in plain words with a count (the legend; its icons are in full colour), and a thin header pinned above the rows names each column. An
        empty slot in the column means the row does not state that marker ({NOT_STATED}); it is no &quot;not&quot;. A dash ({ABSENT_GLYPH}) is a value the source states as none, a question mark a value not known either way: they never look alike.
      </p>
      <p className="leading-relaxed">CLI commands and MCP tools: {ENTRY_CALLERS_TEXT}, so their lists show no caller count.</p>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-[13.5px]" data-testid="help-icon-table">
          <thead>
            <tr>
              {["Icon", "Meaning", "Short term", "Lists"].map((h) => (
                <th key={h} className="border-b px-2 py-1.5 text-left font-medium text-muted-foreground first:pl-0">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {markerHelpRows().map((r) => (
              <tr key={r.key} data-marker={r.key}>
                <td className="border-b px-2 py-1.5 align-top first:pl-0">{r.glyph}</td>
                <td className="border-b px-2 py-1.5 align-top">
                  <span className="font-medium">{r.plain}</span>
                  <span className="block text-[12.5px] text-muted-foreground">{r.full}</span>
                </td>
                <td className="border-b px-2 py-1.5 align-top font-mono text-[12.5px]">{r.term}</td>
                <td className="border-b px-2 py-1.5 align-top text-[12.5px]">{r.lists}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="leading-relaxed">On the architecture map an icon says what a component is, and small icons below its counts say what it has:</p>
      <ul className="flex flex-wrap gap-x-5 gap-y-1.5 text-[13.5px]" data-testid="help-map-icons">
        {mapHelpRows().map((r) => (
          <li key={r.key} className="inline-flex items-center gap-1.5">
            <r.Icon aria-hidden="true" className={cn("size-4 text-muted-foreground", r.turned && "rotate-180")} />
            {r.words}
          </li>
        ))}
      </ul>
    </div>
  );
}
