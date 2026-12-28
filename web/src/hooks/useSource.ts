// useSource loads the code peek source of one node (ADR 0044).

import type { SourceClient, SourceResponse } from "@/api/source";
import { useApiRequest, type RequestResult } from "@/hooks/useApiRequest";
import { useEditor, withEditor } from "@/hooks/useEditor";

/** useSource requests node id with context lines, or nothing when id is
 * null. reload is a token that forces a new request (index changed). at asks
 * for a line of the file, of a project member. */
export function useSource(client: SourceClient, id: string | null, context: number, reload: number, at: { line?: number | null | undefined; repository?: string | undefined } = {}): RequestResult<SourceResponse> {
  const { requestEditor } = useEditor();
  const key = id === null ? null : JSON.stringify(["source", id, context, reload, requestEditor ?? null, at.line === undefined ? "span" : at.line, at.repository ?? null]);
  return useApiRequest(
    key,
    (signal) => {
      if (id === null) return Promise.reject(new Error("no node selected"));
      return client.source({ id, context, ...(at.line === undefined ? {} : { line: at.line }), ...(at.repository === undefined ? {} : { repository: at.repository }), ...withEditor(requestEditor) }, { signal });
    },
    requestEditor === undefined,
  );
}
