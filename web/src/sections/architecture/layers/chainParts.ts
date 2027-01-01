// Which cards a chain of functions crosses, and the first step it reaches
// each one at, for a row selected inside an opened part.

import type { ChainView } from "@/sections/architecture/chain";
import { nodeOfEnd, type PartsModel } from "@/sections/architecture/layers/parts";

export type { ChainView } from "@/sections/architecture/chain";

export function cardParts(model: PartsModel, view: ChainView): Map<string, number[]> {
  const out = new Map<string, number[]>();
  for (const pos of view.positions) {
    for (const m of pos.members) {
      const end = m.database ?? (m.repository !== null ? `repository:${m.repository}` : m.component);
      if (end === null) continue;
      // In a repository opened into its folders the member's file decides.
      let id = nodeOfEnd(end);
      if (model.view === "folders" && m.file !== null && m.database === null) {
        const file = m.file;
        let best = "";
        for (const p of model.parts) if (p.of.type === "folder" && (p.end === "." || file.startsWith(`${p.end}/`)) && (best === "" || p.end.length > best.length || best === ".")) best = p.end;
        if (best !== "") id = nodeOfEnd(best);
      }
      if (!model.byId.has(id)) continue;
      const list = out.get(id) ?? [];
      if (!list.includes(pos.number)) list.push(pos.number);
      out.set(id, list);
    }
  }
  return out;
}
