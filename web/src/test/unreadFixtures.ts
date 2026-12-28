// Crafted answers of the couldn't-read page and its questions.

import type { Question, QuestionCause, QuestionsAnswer } from "@/api/questions";
import type { Cause, CauseItem, UnreadPage } from "@/api/unread";
import { EMPTY_ITEM } from "@/sections/unread/model";

export function causeItem(over: Partial<CauseItem>): CauseItem {
  return { ...EMPTY_ITEM, ...over };
}

/** cause is a row whose first view and whole list hold items; more are only
 * in the whole list. */
export function cause(id: string, title: string, items: CauseItem[], over: Partial<Cause> & { more?: CauseItem[] } = {}): Cause {
  const { more = [], ...rest } = over;
  const group = (list: CauseItem[], code: string) => ({ title: "", note: "", code, total: list.length, truncated: false, items: list });
  return { id, count: items.length + more.length, title, meaning: "Something may be missing.", about: `About ${id}.`, also: false, first: { label: "First 5", groups: [group(items, "")] }, all: { label: `All ${String(items.length + more.length)}`, groups: [group([...items, ...more], "stored_code")] }, ...rest };
}

export function unreadPage(causes: Cause[], over: Partial<UnreadPage> = {}): UnreadPage {
  return {
    repository: "app",
    scope: "production",
    ide: { available: false, error: null, label: null, editor: null, source: null },
    index: { finished_at: "2026-11-24T21:50:00Z", indexer: { name: "graphvein", version: "extractors-72" }, contract_version: 1 },
    config: "repository",
    routes: 3,
    lead: causes.length === 0 ? "Nothing is missing in routes, client calls, requests or responses." : "Graphvein read this repository, except for some things.",
    causes,
    ...over,
  };
}

export function question(over: Partial<Question> = {}): Question {
  return {
    kind: "route_prefix",
    key: "mount:server/api.go#API%20r.Route%28base%29",
    question: "What prefix does `r.Route(base,…)` (server/api.go:15) add in front of its 3 routes?",
    evidence: [{ file: "server/api.go", line: 15, text: "r.Route(base,func(...){...})" }],
    records: 3,
    answer: { form: "path", hint: "Type the path the code adds in front of these routes.", example: "/api", result: "POST /api/hrm/items", more: "A path starting with / and without a trailing /.", other: true },
    presets: [{ id: "calls:/api", value: "/api", label: "/api · 3 calls link with this prefix", source: "calls", environment: null, count: 3, evidence: [{ file: "web/calls.ts", line: 2, text: "GET" }], gain: 4 }],
    hidden: [],
    gain: { unit: "reads_more", total: 7, method: "route_prefix.preview_of_first_preset", parts: { routes_placed: 3, links_changed: 4 } },
    declared: null,
    depends_on: [],
    notes: [],
    suggested: null,
    ...over,
  };
}

export function questionCause(id: string, open: Question[], over: Partial<QuestionCause> = {}): QuestionCause {
  return { id, title: `Questions about ${id}`, meaning: "A meaning.", about: "About the questions.", help: "1 answer fixes this", open: open.length, groups: open.length === 0 ? [] : [{ title: "Answer this", note: "", questions: open.map((q) => ({ kind: q.kind, key: q.key })) }], answered: [], ...over };
}

/** questionsAnswer puts items into cause id as the server does: the open
 * ones asked, the answered ones listed as answers. */
export function questionsAnswer(items: Question[], id = "route_paths", over: Partial<QuestionsAnswer> = {}): QuestionsAnswer {
  const unused = items.filter((q) => q.declared?.used === false);
  const answered = items.filter((q) => q.declared?.used === true);
  const open = items.filter((q) => q.declared === null);
  return {
    repository: "app",
    available: true,
    reason: null,
    config_error: null,
    kinds: [],
    gain: { reads_more: 0, left_out: 0 },
    questions: { total: items.length, truncated: false, items },
    environments: { files: [], rows: [], use: "production" },
    settings: null,
    causes: [
      ...(unused.length > 0 ? [questionCause("unused_answers", unused, { title: "1 answer is no longer used", open: 0, help: "" })] : []),
      ...(open.length + answered.length > 0 ? [questionCause(id, open, { ...(open.length === 0 ? { help: "" } : {}), answered: answered.map((q) => ({ kind: q.kind, key: q.key })) })] : []),
    ],
    ...over,
  };
}
