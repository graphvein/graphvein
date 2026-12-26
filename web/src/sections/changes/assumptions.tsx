// The assumptions of a table access on I8 paths (T019b part 2): an
// inferred reads_table or writes_table edge holds only if its `assumes`
// ids hold (T018h, ADR 0060). The impact panel says them as every page
// says assumptions: once in the line above the paths and in the marker of
// each path that rests on one, with the texts of the server's catalogue
// (GET /api/v0/schema/assumptions). An id the catalogue lacks is shown
// raw; while the catalogue is missing the marker says so.

import { createContext, useContext } from "react";

import type { ImpactPath } from "@/api/changes";
import { httpSchemaClient, type AssumptionCatalogue } from "@/api/schema";
import type { LinkAssumptionItem } from "@/components/LinkAssumptions";
import { useApiRequest } from "@/hooks/useApiRequest";
import type { LabelStyle } from "@/lib/labelChoice";
import { label } from "@/lib/labels";
import { catalogueView, type CatalogueView } from "@/sections/schema/catalogue";

/** CatalogueLoader requests the catalogue; the shell passes its schema
 * client, tests their own. */
export type CatalogueLoader = (signal: AbortSignal) => Promise<AssumptionCatalogue>;

export const CatalogueLoaderContext = createContext<CatalogueLoader>((signal) => httpSchemaClient.assumptions({ signal }));

/** useAccessCatalogue loads the catalogue once a path shows an
 * assumption of a table access. */
export function useAccessCatalogue(paths: readonly ImpactPath[]): CatalogueView {
  const needed = paths.some((p) => p.steps.some((s) => (s.access?.assumes ?? []).length > 0));
  const { state } = useApiRequest<AssumptionCatalogue>(needed ? "impact-assumptions" : null, useContext(CatalogueLoaderContext));
  if (state.kind === "ok") return catalogueView(state.data, null);
  return state.kind === "failed" ? { kind: "failed", message: state.error.message } : { kind: "loading" };
}

/** accessAssumed is what a path's table accesses rest on. The technical
 * style names the id and the title before the text (T025 row 19). */
export function accessAssumed(p: ImpactPath, catalogue: CatalogueView, style: LabelStyle): LinkAssumptionItem[] {
  return [...new Set(p.steps.flatMap((s) => s.access?.assumes ?? []))].map((id) => {
    if (catalogue.kind !== "ok") return { id, text: `${id}: ${catalogue.kind === "failed" ? "assumption text unavailable (the catalogue did not load)" : "loading the text"}` };
    const a = catalogue.byId.get(id);
    if (a === undefined) return { id, text: `${id}: not in this build's catalogue` };
    const lead = label(style, "assumptionLead", { id, title: a.title }).text;
    return { id, text: `${style === "technical" ? `${id}: ` : ""}${lead === "" ? "" : `${lead} `}${a.text}` };
  });
}
