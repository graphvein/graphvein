// The text search of the jump-to palette: at most one request at a time.
// A new search aborts the one before it; what was found stays until the new
// answer is here.

import { useEffect, useState } from "react";

import type { TextAnswer, TextFetcher, TextSearchParams } from "@/api/searchText";
import { addPage, loadedLines, type TextAsked } from "@/shell/textModel";

/** TEXT_PAGE is how many matching lines a request asks for, TEXT_PAGE_MAX
 * the most the server gives at once. */
export const TEXT_PAGE = 100;
const TEXT_PAGE_MAX = 500;

/** Found is an answer with the search it answers. */
export interface Found {
  asked: TextAsked;
  answer: TextAnswer;
}

export interface TextSearchState {
  found: Found | null;
  /** The search that runs, null when none does. more: the next page of what
   * is shown. */
  running: { asked: TextAsked; more: boolean } | null;
  /** more: only the next page failed, what is shown stays. */
  failed: { asked: TextAsked; message: string; more: boolean } | null;
}

export interface TextSearch extends TextSearchState {
  ask: (asked: TextAsked) => void;
  more: () => void;
  stop: () => void;
}

type Scope = TextSearchParams["project"];

/** Request is what is asked of the server now. */
interface Request {
  asked: TextAsked;
  offset: number;
  limit: number;
  /** The answer the new page is joined to; null for a new search. */
  join: TextAnswer | null;
  /** The same lines again, for another editor's links: not shown as a
   * search, and a failure keeps the lines. */
  quiet: boolean;
}

/** useTextSearch runs searches with fetcher. chosen builds the links; when it
 * changes, the lines shown are asked for again. project turns the asked
 * member into the request's; it must keep its identity between renders. */
export function useTextSearch(fetcher: TextFetcher, chosen: string | null | undefined, project: (member: string) => Scope): TextSearch {
  // While the editor list loads the links are the default ones.
  const editor = chosen ?? null;
  const [request, setRequest] = useState<Request | null>(null);
  const [found, setFound] = useState<(Found & { editor: string | null }) | null>(null);
  const [failed, setFailed] = useState<TextSearchState["failed"]>(null);

  // Another editor was chosen: the links of the lines shown are its.
  if (request === null && found !== null && found.editor !== editor) {
    setFound({ ...found, editor });
    setRequest({ asked: found.asked, offset: 0, limit: Math.min(TEXT_PAGE_MAX, Math.max(TEXT_PAGE, loadedLines(found.answer))), join: null, quiet: true });
  }

  // One request at a time: a new one, stop and closing the palette (which
  // unmounts it) abort the one before.
  useEffect(() => {
    if (request === null) return;
    const controller = new AbortController();
    const { asked, offset, limit, join, quiet } = request;
    const { member, ...pattern } = asked;
    const scope = project(member);
    fetcher({ ...pattern, offset, limit, ...(editor !== null ? { editor } : {}), ...(scope !== undefined ? { project: scope } : {}) }, { signal: controller.signal }).then(
      (answer) => {
        if (controller.signal.aborted) return;
        setFound({ asked, answer: join === null ? answer : addPage(join, answer), editor });
        setRequest(null);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        if (!quiet) setFailed({ asked, message: err instanceof Error ? err.message : String(err), more: join !== null });
        setRequest(null);
      },
    );
    return () => {
      controller.abort();
    };
  }, [request, editor, fetcher, project]);

  return {
    found,
    running: request === null || request.quiet ? null : { asked: request.asked, more: request.join !== null },
    failed,
    ask: (asked) => {
      setFailed(null);
      setRequest({ asked, offset: 0, limit: TEXT_PAGE, join: null, quiet: false });
    },
    more: () => {
      if (found === null || request !== null) return;
      setFailed(null);
      setRequest({ asked: found.asked, offset: loadedLines(found.answer), limit: TEXT_PAGE, join: found.answer, quiet: false });
    },
    stop: () => {
      setRequest(null);
    },
  };
}
