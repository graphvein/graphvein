// Decision records for the tests of the Decisions section: small made-up
// answers in the server's shape, read through the real guards.

import { parseDecision, parseDecisions, parseLeftOut, parseNamed, type DecisionsClient, type ListParams } from "@/api/decisions";

const index = { finished_at: "2026-12-27T08:00:00Z", contract_version: 1, indexer: { name: "graphvein", version: "extractors-73" } };
const ide = { available: true, error: null, label: "Open in VS Code", editor: "vscode", source: "repository" };

export interface Made {
  path: string;
  title: string;
  status?: string;
  group: string;
  day?: string;
  names?: Record<string, number>;
  replacedBy?: { path: string; title: string };
  declared?: { folder: string; line: number };
  row?: string;
}

export const rawId = (path: string) => `decision_record:${path}#${encodeURIComponent(path)}`;

export function rawRecord(m: Made): Record<string, unknown> {
  const folder = m.path.slice(0, m.path.lastIndexOf("/"));
  const number = /\/(\d+)-/.exec(m.path)?.[1];
  return {
    id: rawId(m.path),
    path: m.path,
    folder,
    ...(number === undefined ? {} : { number }),
    title: { text: m.title, file: m.path, line: 1, row: "DR-T3" },
    status: { ...(m.status === undefined ? { row: "DR-S8", reason: "no_status" } : { text: m.status, file: m.path, line: 3, row: "DR-S3" }), ...(m.declared === undefined ? {} : { declared: m.declared, meaning: "accepted" }) },
    status_group: m.group,
    date: m.day === undefined ? { row: "DR-D7", reason: "no_date" } : { text: m.day, label: "Date", file: m.path, line: 4, row: "DR-D3", day: m.day },
    ...(m.replacedBy === undefined ? {} : { replaced_by: [{ id: rawId(m.replacedBy.path), path: m.replacedBy.path, title: m.replacedBy.title, stated: [] }] }),
    names: m.names ?? {},
    ide: { link: `vscode://file/repo/${m.path}:1:1`, line: 1, column: 1, exact: true },
  };
}

export const SHOP: Made[] = [
  { path: "docs/adr/0001-keep-orders.md", title: "ADR 0001: Keep orders in Postgres", status: "Accepted", group: "accepted", day: "2026-01-10", names: { file: 5, route: 1, missing: 1, record: 1 } },
  { path: "docs/adr/0002-queue.md", title: "2. Send mail from a queue", status: "Accepted", group: "accepted", day: "2026-02-01", replacedBy: { path: "docs/adr/0004-provider.md", title: "Send mail through a provider" } },
  { path: "docs/adr/0003-cache.md", title: "Cache prices", status: "Accepted, for the first release only", group: "as_written" },
  { path: "docs/adr/0004-provider.md", title: "Send mail through a provider", status: "Proposed", group: "proposed", day: "2026-03-05" },
];

export function rawList(records: Made[], over: Record<string, unknown> = {}): Record<string, unknown> {
  const raw = records.map(rawRecord);
  const folders = [...new Set(raw.map((r) => r.folder as string))].sort().map((folder) => {
    const own = raw.filter((r) => r.folder === folder);
    const statuses: Record<string, number> = {};
    for (const r of own) statuses[r.status_group as string] = (statuses[r.status_group as string] ?? 0) + 1;
    return { folder, records: own.length, statuses };
  });
  return { api_version: 0, repository: "shop", index, ide, known: true, reason: null, folders, statuses: {}, total: raw.length, limit: 2000, offset: 0, records: raw, left_out_total: 0, left_out: [], reasons: { status_own_words: "Own words." }, ...over };
}

export const TEXT = `# ADR 0001: Keep orders in Postgres

Status: Accepted
Date: 2026-01-10

## Context

Orders live in [store.go](../../services/orders/store.go), see [the queue](0002-queue.md) and [the manual](https://example.com/manual).

<script>alert("x")</script>

![Diagram](https://example.com/tracker.png)
`;

const link = { link: "vscode://file/repo/x:1:1", line: 1, column: 1, exact: true };

export function rawDetail(m: Made, over: Record<string, unknown> = {}): Record<string, unknown> {
  const file = (path: string) => ({ kind: "file", written: path, line: 8, row: "DR-N1", provenance: "fact", confidence: 1, targets: [{ id: `file:${path}#${encodeURIComponent(path)}`, label: path, file: path, line: 1, ide: link }] });
  return {
    api_version: 0,
    repository: "shop",
    index,
    ide,
    record: rawRecord(m),
    text: { text: TEXT },
    relations: [],
    mentions: [
      ...["store.go", "list.go", "item.go", "total.go"].map((f) => file(`services/orders/${f}`)),
      { kind: "route", written: "GET /orders", line: 9, row: "DR-N5", provenance: "inferred", confidence: 0.3, assumption: "DR-V2", targets: [{ id: "route:services/orders/app.js#GET%20%2Forders", label: "GET /orders", file: "services/orders/app.js", line: 4, ide: link }] },
      { kind: "file", written: "services/orders/old.go", line: 12, row: "DR-N3", reason: "file_missing", targets: [] },
    ],
    named_by: [],
    assumptions: { "DR-V2": "The record means this repository's route with that address, not another system's." },
    reasons: { file_missing: "No file at this path. It may be planned, generated or an example." },
    ...over,
  };
}

/** fakeDecisionsClient answers from records; asked lists what was asked. */
export function fakeDecisionsClient(records: Made[] = SHOP, over: { list?: Record<string, unknown>; detail?: Record<string, unknown>; named?: unknown[]; leftOut?: { path: string; reason: string }[] } = {}, asked: (ListParams | string)[] = []): DecisionsClient {
  return {
    list: (p) => {
      asked.push(p);
      return Promise.resolve(parseDecisions(rawList(records, { left_out_total: over.leftOut?.length ?? 0, ...over.list })));
    },
    one: (path) => {
      asked.push(path);
      const m = records.find((r) => r.path === path);
      return m === undefined ? Promise.reject(new Error("no such record")) : Promise.resolve(parseDecision(rawDetail(m, over.detail)));
    },
    leftOut: () => {
      asked.push("left_out");
      return Promise.resolve(parseLeftOut({ api_version: 0, left_out: over.leftOut ?? [] }));
    },
    named: () =>
      Promise.resolve(
        parseNamed({
          api_version: 0,
          ide,
          known: true,
          total: 2,
          named: over.named ?? [
            { id: "file:services/orders/store.go#x", kind: "file", label: "services/orders/store.go", file: "services/orders/store.go", line: 1, records: 3, inferred: 1, ide: link },
            { id: "file:once.go#once.go", kind: "file", label: "once.go", file: "once.go", line: 1, records: 1, inferred: 0, ide: link },
          ],
        }),
      ),
  };
}
