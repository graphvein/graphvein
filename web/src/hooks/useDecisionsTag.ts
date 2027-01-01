// useDecisionsTag is the tag of the sidebar's Decisions entry: "none found"
// when the index was read for decision records and holds none, as the Schema
// entry has it. It asks for the counts only, once per index run; while the
// answer is awaited or has failed there is no tag.

import type { DecisionsClient } from "@/api/decisions";
import { useApiRequest } from "@/hooks/useApiRequest";
import type { StatusView } from "@/hooks/useStatus";
import type { EntryTag } from "@/sections/schema/entry";

export function useDecisionsTag(client: DecisionsClient, status: StatusView): EntryTag | null {
  const last = status.kind === "ok" ? status.status.index.last_run : null;
  const key = status.kind === "ok" && last !== null ? JSON.stringify(["decisions-tag", status.status.repository, last.finished_at]) : null;
  const { state } = useApiRequest(key, (signal) => client.list({ limit: 1 }, { signal }));
  if (state.kind !== "ok") return null;
  if (!state.data.known) return state.data.reason === "before_pass" ? { text: "re-index", tone: "muted", title: "This index was built before Graphvein read decision records; re-index" } : null;
  const left = state.data.leftOutTotal;
  if (state.data.total === 0 && left > 0) return { text: "not read", tone: "muted", title: `${String(left)} ${left === 1 ? "file" : "files"} in folders for decision records ${left === 1 ? "was" : "were"} not read` };
  return state.data.total === 0 ? { text: "none found", tone: "muted", title: "No decision record in folders such as docs/adr, docs/decisions and docs/rfcs" } : null;
}
